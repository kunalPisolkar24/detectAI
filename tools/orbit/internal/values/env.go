package values

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
)

var inlineCommentRE = regexp.MustCompile(`\s+#.*$`)

type EnvFileSource struct{}

func (EnvFileSource) Load(_ context.Context, stack manifest.Stack, lc LoadContext) (Values, error) {
	path := stack.ValuesFile
	if !filepath.IsAbs(path) {
		path = filepath.Join(lc.Root, path)
	}
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("%w: %s", ErrMissingValues, path)
	}
	if err != nil {
		return nil, fmt.Errorf("cannot read %s: %w", path, err)
	}
	defer file.Close()
	return Parse(file)
}

func Parse(r io.Reader) (Values, error) {
	values := Values{}
	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, found := strings.Cut(line, "=")
		if !found {
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(inlineCommentRE.ReplaceAllString(value, ""))
		if key == "" {
			continue
		}
		if _, exists := values[key]; exists {
			continue
		}
		values[key] = value
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return values, nil
}
