package driver

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
)

type ExecRunner struct{}

func (ExecRunner) Run(ctx context.Context, name string, args []string, overlay map[string]string) (Result, error) {
	return run(ctx, name, args, overlay, nil)
}

func (ExecRunner) RunStreaming(ctx context.Context, name string, args []string, overlay map[string]string, onLine OutputFunc) (Result, error) {
	return run(ctx, name, args, overlay, onLine)
}

// baseEnvAllowlist lists the parent-environment variables child processes
// (terraform, docker) may inherit. Secrets that happen to be in the user's
// shell (ORBIT_MFA_TOKEN, GH_TOKEN, ...) are deliberately not forwarded;
// tool-specific variables arrive via the explicit overlay instead.
var baseEnvExact = map[string]bool{
	"PATH": true, "HOME": true, "USER": true, "LOGNAME": true, "SHELL": true,
	"TERM": true, "LANG": true, "TZ": true, "TMPDIR": true, "SSH_AUTH_SOCK": true,
	"DISPLAY": true, "KUBECONFIG": true,
	"HTTP_PROXY": true, "HTTPS_PROXY": true, "NO_PROXY": true,
	"http_proxy": true, "https_proxy": true, "no_proxy": true,
	"SSL_CERT_FILE": true, "SSL_CERT_DIR": true,
}

var baseEnvPrefixes = []string{"AWS_", "DOCKER_", "LC_", "XDG_"}

func childEnv(overlay map[string]string) []string {
	env := map[string]string{}
	for _, entry := range os.Environ() {
		key, value, ok := strings.Cut(entry, "=")
		if !ok {
			continue
		}
		if baseEnvExact[key] || slices.ContainsFunc(baseEnvPrefixes, func(prefix string) bool {
			return strings.HasPrefix(key, prefix)
		}) {
			env[key] = value
		}
	}
	for key, value := range overlay {
		if value == "" {
			delete(env, key)
			continue
		}
		env[key] = value
	}
	keys := make([]string, 0, len(env))
	for key := range env {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	out := make([]string, 0, len(keys))
	for _, key := range keys {
		out = append(out, key+"="+env[key])
	}
	return out
}

const maxCapturedOutput = 8 << 20
const maxPartialLine = 1 << 20

func run(ctx context.Context, name string, args []string, overlay map[string]string, onLine OutputFunc) (Result, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = childEnv(overlay)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		// Kill the whole process group so grandchildren (providers,
		// compose helpers) die with the direct child.
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	cmd.WaitDelay = 10 * time.Second

	var stdout, stderr bytes.Buffer
	var emitMu sync.Mutex
	outWriter := &lineWriter{buf: &stdout, onLine: onLine, emitMu: &emitMu}
	errWriter := &lineWriter{buf: &stderr, onLine: onLine, emitMu: &emitMu}
	cmd.Stdout = outWriter
	cmd.Stderr = errWriter

	err := cmd.Run()
	outWriter.flush()
	errWriter.flush()
	result := Result{Stdout: stdout.String(), Stderr: stderr.String(), Truncated: outWriter.truncated || errWriter.truncated}
	if err == nil {
		return result, nil
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return result, fmt.Errorf("command %s: %w", name, ctxErr)
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		result.ExitCode = exit.ExitCode()
		return result, nil
	}
	return Result{}, err
}

type lineWriter struct {
	mu        sync.Mutex
	emitMu    *sync.Mutex
	buf       *bytes.Buffer
	onLine    OutputFunc
	part      []byte
	truncated bool
}

func (w *lineWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	if w.buf.Len() < maxCapturedOutput {
		w.buf.Write(p)
		if w.buf.Len() > maxCapturedOutput {
			w.buf.Truncate(maxCapturedOutput)
			w.truncated = true
		}
	} else {
		w.truncated = true
	}
	lines := w.drainLines(p)
	w.mu.Unlock()
	w.emit(lines)
	return len(p), nil
}

func (w *lineWriter) flush() {
	w.mu.Lock()
	rest := w.part
	w.part = nil
	w.mu.Unlock()
	if len(rest) > 0 {
		w.emit([]string{string(rest)})
	}
}

func (w *lineWriter) drainLines(p []byte) []string {
	w.part = append(w.part, p...)
	var lines []string
	for {
		i := bytes.IndexByte(w.part, '\n')
		if i < 0 {
			break
		}
		lines = append(lines, string(bytes.TrimRight(w.part[:i], "\r")))
		w.part = w.part[i+1:]
	}
	if len(w.part) > maxPartialLine {
		lines = append(lines, string(w.part))
		w.part = nil
	}
	return lines
}

func (w *lineWriter) emit(lines []string) {
	if w.onLine == nil {
		return
	}
	w.emitMu.Lock()
	defer w.emitMu.Unlock()
	for _, line := range lines {
		w.onLine(line)
	}
}
