package audit

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/guard"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/newrelic"
)

type BoardLister interface {
	LiveBoards(ctx context.Context, apiKey, region, accountID string) ([]newrelic.Board, error)
}

type Auditor struct {
	Boards BoardLister
}

func New(boards BoardLister) *Auditor {
	return &Auditor{Boards: boards}
}

func (a *Auditor) Check(ctx context.Context, stack manifest.Stack, env map[string]string) ([]string, error) {
	declaredByKey, err := guard.DeclaredBoards(stack.TerraformRoot)
	if err != nil {
		return nil, err
	}
	if len(declaredByKey) == 0 {
		if stack.IsObservability() {
			return nil, fmt.Errorf("no dashboard templates found under %s/dashboards; audit cannot verify boards", stack.TerraformRoot)
		}
		return []string{"note: audit skipped — stack declares no dashboard templates"}, nil
	}
	declared := map[string]bool{}
	for _, name := range declaredByKey {
		declared[name] = true
	}

	apiKey := env["TF_VAR_newrelic_api_key"]
	if apiKey == "" {
		return nil, fmt.Errorf("NEW_RELIC_API_KEY is required to audit boards")
	}
	accountID := env["TF_VAR_newrelic_account_id"]
	if accountID == "" {
		return nil, fmt.Errorf("NEW_RELIC_ACCOUNT_ID is required to audit boards")
	}
	if a.Boards == nil {
		return nil, fmt.Errorf("live New Relic board listing is not wired")
	}
	live, err := a.Boards.LiveBoards(ctx, apiKey, env["TF_VAR_newrelic_region"], accountID)
	if err != nil {
		return nil, fmt.Errorf("list live boards for audit: %w", err)
	}

	tagged := map[string]bool{}
	byName := map[string][]newrelic.Board{}
	for _, board := range live {
		byName[board.Name] = append(byName[board.Name], board)
		if board.TerraformManaged {
			tagged[board.Name] = true
		}
	}

	var failures []string
	var duplicateNames []string
	for name, copies := range byName {
		if len(copies) > 1 {
			duplicateNames = append(duplicateNames, name)
		}
	}
	slices.Sort(duplicateNames)
	for _, name := range duplicateNames {
		var guids []string
		for _, copy := range byName[name] {
			guids = append(guids, copy.ID)
		}
		failures = append(failures, fmt.Sprintf("duplicated board %q (%d copies: %s)", name, len(guids), strings.Join(guids, ", ")))
	}
	for _, name := range sortedDifference(declared, tagged) {
		failures = append(failures, fmt.Sprintf("missing declared board %q", name))
	}
	for _, name := range sortedDifference(tagged, declared) {
		failures = append(failures, fmt.Sprintf("unexpected terraform-managed board %q", name))
	}

	var notes []string
	liveNames := map[string]bool{}
	for _, board := range live {
		liveNames[board.Name] = true
	}
	for _, name := range sortedDifference(liveNames, declared) {
		notes = append(notes, fmt.Sprintf("warning: board not managed by this stack: %s", name))
	}

	if len(failures) > 0 {
		return notes, fmt.Errorf("board audit failed: %s", strings.Join(failures, "; "))
	}
	notes = append(notes, fmt.Sprintf("audit: clean — %d boards", len(tagged)))
	return notes, nil
}

func sortedDifference(a, b map[string]bool) []string {
	var out []string
	for name := range a {
		if !b[name] {
			out = append(out, name)
		}
	}
	slices.Sort(out)
	return out
}
