package guard

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
)

var (
	createRE = regexp.MustCompile(`#\s*module\.dashboards\.module\.(\w+)\.newrelic_one_dashboard_json\.board\s+will be created`)
	nameRE   = regexp.MustCompile(`"name":\s*"([^"]+)"`)
	ansiRE   = regexp.MustCompile("\x1b\\[[0-9;]*m")
)

type Boards interface {
	LiveBoardNames(ctx context.Context, apiKey, accountID string) ([]string, error)
}

type PlanGuard struct {
	Boards Boards
}

func (g *PlanGuard) Check(ctx context.Context, stack manifest.Stack, env map[string]string, planOutput string) ([]string, error) {
	declared, err := DeclaredBoards(stack.TerraformRoot)
	if err != nil {
		return nil, err
	}
	if len(declared) == 0 {
		return nil, nil
	}

	created := map[string]bool{}
	for _, match := range createRE.FindAllStringSubmatch(ansiRE.ReplaceAllString(planOutput, ""), -1) {
		if name, ok := declared[match[1]]; ok {
			created[name] = true
		}
	}
	if len(created) == 0 {
		return nil, nil
	}

	apiKey := env["TF_VAR_newrelic_api_key"]
	if apiKey == "" {
		return nil, fmt.Errorf("NEW_RELIC_API_KEY is required to guard an apply that would create boards")
	}
	live, err := g.Boards.LiveBoardNames(ctx, apiKey, env["TF_VAR_newrelic_account_id"])
	if err != nil {
		return nil, fmt.Errorf("check live New Relic boards: %w", err)
	}

	var duplicates []string
	for _, name := range live {
		if created[name] {
			duplicates = append(duplicates, name)
		}
	}
	if len(duplicates) > 0 {
		slices.Sort(duplicates)
		return nil, fmt.Errorf("board(s) already live would be duplicated: %s; recover the state instead of applying", strings.Join(duplicates, ", "))
	}
	return []string{"note: plan guard cleared — no live board would be duplicated"}, nil
}

func DeclaredBoards(root string) (map[string]string, error) {
	if root == "" {
		return nil, nil
	}
	paths, err := filepath.Glob(filepath.Join(root, "dashboards", "*", "*.tftpl"))
	if err != nil {
		return nil, fmt.Errorf("find dashboard templates: %w", err)
	}
	declared := map[string]string{}
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("read dashboard template %s: %w", path, err)
		}
		match := nameRE.FindSubmatch(data)
		if match == nil {
			return nil, fmt.Errorf("no dashboard name found in %s", path)
		}
		key := strings.ReplaceAll(filepath.Base(filepath.Dir(path)), "-", "_")
		stem := strings.TrimSuffix(filepath.Base(path), ".tftpl")
		if stem != "prod" {
			key += "_" + stem
		}
		declared[key] = strings.ReplaceAll(string(match[1]), "${environment}", "prod")
	}
	return declared, nil
}
