package driver

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"sync"
)

type ExecRunner struct{}

func (ExecRunner) Run(ctx context.Context, name string, args []string, overlay map[string]string) (Result, error) {
	return run(ctx, name, args, overlay, nil)
}

func (ExecRunner) RunStreaming(ctx context.Context, name string, args []string, overlay map[string]string, onLine OutputFunc) (Result, error) {
	return run(ctx, name, args, overlay, onLine)
}

func run(ctx context.Context, name string, args []string, overlay map[string]string, onLine OutputFunc) (Result, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = os.Environ()
	for key, value := range overlay {
		cmd.Env = append(cmd.Env, key+"="+value)
	}

	var stdout, stderr bytes.Buffer
	var emitMu sync.Mutex
	outWriter := &lineWriter{buf: &stdout, onLine: onLine, emitMu: &emitMu}
	errWriter := &lineWriter{buf: &stderr, onLine: onLine, emitMu: &emitMu}
	cmd.Stdout = outWriter
	cmd.Stderr = errWriter

	err := cmd.Run()
	outWriter.flush()
	errWriter.flush()
	result := Result{Stdout: stdout.String(), Stderr: stderr.String()}
	if err == nil {
		return result, nil
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		result.ExitCode = exit.ExitCode()
		return result, nil
	}
	return Result{}, err
}

type lineWriter struct {
	mu     sync.Mutex
	emitMu *sync.Mutex
	buf    *bytes.Buffer
	onLine OutputFunc
	part   []byte
}

func (w *lineWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	w.buf.Write(p)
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
