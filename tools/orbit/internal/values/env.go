package values

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
)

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
	lines := map[string]int{}
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), 10*1024*1024)
	lineNo := 0
	for scanner.Scan() {
		lineNo++
		line := strings.TrimSpace(strings.TrimPrefix(scanner.Text(), "\ufeff"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		key, value, found := strings.Cut(line, "=")
		if !found {
			return nil, fmt.Errorf("line %d: malformed entry %q (expected KEY=value)", lineNo, line)
		}
		key = strings.TrimSpace(key)
		if key == "" {
			return nil, fmt.Errorf("line %d: empty key", lineNo)
		}
		if first, exists := lines[key]; exists {
			return nil, fmt.Errorf("line %d: duplicate key %s (first set on line %d); remove one definition", lineNo, key, first)
		}
		lines[key] = lineNo
		values[key] = parseValue(value)
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return values, nil
}

func parseValue(raw string) string {
	value := stripInlineComment(raw)
	value = strings.TrimSpace(value)
	if len(value) >= 2 {
		if (value[0] == '"' && value[len(value)-1] == '"') ||
			(value[0] == '\'' && value[len(value)-1] == '\'') {
			return value[1 : len(value)-1]
		}
	}
	return value
}

func stripInlineComment(value string) string {
	inSingle, inDouble := false, false
	for i := 0; i < len(value); i++ {
		c := value[i]
		if inDouble && c == '\\' {
			i++
			continue
		}
		switch c {
		case '\'':
			if !inDouble {
				inSingle = !inSingle
			}
		case '"':
			if !inSingle {
				inDouble = !inDouble
			}
		case '#':
			if !inSingle && !inDouble && i > 0 && (value[i-1] == ' ' || value[i-1] == '\t') {
				return value[:i]
			}
		}
	}
	return value
}
