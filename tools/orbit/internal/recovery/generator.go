package recovery

// Go counterpart of observability/scripts/recover_state.py — keep the resource
// mapping in sync with that script until it is removed.

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/guard"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/newrelic"
)

var conditionAliases = map[string]string{
	"Chats RPC error share high": "Chats Redis degraded",
}

var (
	areaPoliciesRE   = regexp.MustCompile(`area_policies\s*=\s*\{`)
	areaPairRE       = regexp.MustCompile(`([\w-]+)\s*=\s*"([^"]+)"`)
	moduleHeaderRE   = regexp.MustCompile(`module\s+"([\w-]+)"\s*\{`)
	resourceHeaderRE = regexp.MustCompile(`resource\s+"([\w-]+)"\s+"([\w-]+)"\s*\{`)
	nameValueRE      = regexp.MustCompile(`^\s*name\s*=\s*"([^"]+)"`)
	heredocRE        = regexp.MustCompile(`<<[-]?([A-Za-z_][A-Za-z0-9_]*)`)
)

type blockMatch struct {
	groups [][]byte
	body   []byte
}

// blockEnd returns the index just past the brace matching the opening
// brace at data[start], skipping braces inside strings, comments, and
// heredocs. Unbalanced input returns len(data).
func blockEnd(data []byte, start int) int {
	depth := 0
	i := start
	for i < len(data) {
		c := data[i]
		switch {
		case c == '"':
			i++
			for i < len(data) && data[i] != '"' {
				if data[i] == '\\' {
					i++
				}
				i++
			}
			i++
		case c == '#' || (c == '/' && i+1 < len(data) && data[i+1] == '/'):
			for i < len(data) && data[i] != '\n' {
				i++
			}
		case c == '/' && i+1 < len(data) && data[i+1] == '*':
			i += 2
			for i+1 < len(data) && !(data[i] == '*' && data[i+1] == '/') {
				i++
			}
			i += 2
		case c == '<' && i+1 < len(data) && data[i+1] == '<':
			if m := heredocRE.FindSubmatchIndex(data[i:]); m != nil && m[0] == 0 {
				marker := string(data[i+m[2] : i+m[3]])
				nl := i + m[1]
				for nl < len(data) && data[nl] != '\n' {
					nl++
				}
				line := nl + 1
				for line <= len(data) {
					end := line
					for end < len(data) && data[end] != '\n' {
						end++
					}
					if strings.TrimSpace(string(data[line:end])) == marker {
						i = end + 1
						break
					}
					line = end + 1
				}
				if line > len(data) {
					return len(data)
				}
			} else {
				i++
			}
		case c == '{':
			depth++
			i++
		case c == '}':
			depth--
			i++
			if depth == 0 {
				return i
			}
		default:
			i++
		}
	}
	return len(data)
}

func blockMatches(data []byte, header *regexp.Regexp) []blockMatch {
	locs := header.FindAllSubmatchIndex(data, -1)
	matches := make([]blockMatch, 0, len(locs))
	for _, loc := range locs {
		end := blockEnd(data, loc[1]-1)
		var groups [][]byte
		for g := 0; g+1 < len(loc); g += 2 {
			groups = append(groups, data[loc[g]:loc[g+1]])
		}
		matches = append(matches, blockMatch{groups: groups, body: data[loc[1]:end]})
	}
	return matches
}

// topLevelName returns the string value of the top-level name
// attribute of a block body (depth 0), never a nested block's attribute.
func topLevelName(body []byte) (string, bool) {
	depth := 0
	for line := range strings.SplitSeq(string(body), "\n") {
		if depth == 0 {
			if m := nameValueRE.FindStringSubmatch(line); m != nil {
				return m[1], true
			}
		}
		depth += strings.Count(line, "{") - strings.Count(line, "}")
		if depth < 0 {
			depth = 0
		}
	}
	return "", false
}

type Live interface {
	LiveBoards(ctx context.Context, apiKey, region, accountID string) ([]newrelic.Board, error)
	AccountAlerts(ctx context.Context, apiKey, region, accountID string) (newrelic.Alerts, error)
}

type Generator struct {
	Live Live
}

func New(live Live) *Generator {
	return &Generator{Live: live}
}

func (g *Generator) Generate(ctx context.Context, stack manifest.Stack, env map[string]string) (string, int, error) {
	if g.Live == nil {
		return "", 0, fmt.Errorf("live New Relic listing is not wired")
	}
	apiKey := env["TF_VAR_newrelic_api_key"]
	if apiKey == "" {
		return "", 0, fmt.Errorf("NEW_RELIC_API_KEY is required to recover state by import")
	}
	accountID := env["TF_VAR_newrelic_account_id"]
	if accountID == "" {
		return "", 0, fmt.Errorf("NEW_RELIC_ACCOUNT_ID is required to recover state by import")
	}
	region := env["TF_VAR_newrelic_region"]
	if region == "" {
		return "", 0, fmt.Errorf("NEW_RELIC_REGION is required to recover state by import")
	}
	root := stack.TerraformRoot
	if root == "" {
		return "", 0, fmt.Errorf("stack %s has no terraform root", stack.Name)
	}

	declaredBoards, err := guard.DeclaredBoards(root)
	if err != nil {
		return "", 0, err
	}
	policyAreas, err := policyAreas(filepath.Join(root, "alerts", "shared.tf"))
	if err != nil {
		return "", 0, err
	}
	conditionModules, err := conditionModules(filepath.Join(root, "alerts"))
	if err != nil {
		return "", 0, err
	}
	notificationNames, err := notificationNames(filepath.Join(root, "alerts", "notifications.tf"))
	if err != nil {
		return "", 0, err
	}

	boards, err := g.Live.LiveBoards(ctx, apiKey, region, accountID)
	if err != nil {
		return "", 0, fmt.Errorf("list live boards: %w", err)
	}
	alerts, err := g.Live.AccountAlerts(ctx, apiKey, region, accountID)
	if err != nil {
		return "", 0, fmt.Errorf("list live alert resources: %w", err)
	}

	liveBoards := map[string]string{}
	for _, board := range boards {
		if prev, dup := liveBoards[board.Name]; dup {
			return "", 0, fmt.Errorf("duplicate live board %q (%s, %s); refusing to pick one arbitrarily", board.Name, prev, board.ID)
		}
		liveBoards[board.Name] = board.ID
	}
	livePolicies := map[string]string{}
	for _, policy := range alerts.Policies {
		if prev, dup := livePolicies[policy.Name]; dup {
			return "", 0, fmt.Errorf("duplicate live policy %q (%s, %s); refusing to pick one arbitrarily", policy.Name, prev, policy.ID)
		}
		livePolicies[policy.Name] = policy.ID
	}
	liveConditions := map[string]newrelic.Condition{}
	for _, condition := range alerts.Conditions {
		if prev, dup := liveConditions[condition.Name]; dup {
			return "", 0, fmt.Errorf("duplicate live condition %q (%s, %s); refusing to pick one arbitrarily", condition.Name, prev.ID, condition.ID)
		}
		liveConditions[condition.Name] = condition
	}
	liveNamed := func(kind string, items []newrelic.Policy) (map[string]string, error) {
		byName := map[string]string{}
		for _, item := range items {
			if prev, dup := byName[item.Name]; dup {
				return nil, fmt.Errorf("duplicate live %s %q (%s, %s); refusing to pick one arbitrarily", kind, item.Name, prev, item.ID)
			}
			byName[item.Name] = item.ID
		}
		return byName, nil
	}
	destinations, err := liveNamed("destination", alerts.Destinations)
	if err != nil {
		return "", 0, err
	}
	channels, err := liveNamed("channel", alerts.Channels)
	if err != nil {
		return "", 0, err
	}
	workflows, err := liveNamed("workflow", alerts.Workflows)
	if err != nil {
		return "", 0, err
	}

	var missing []string
	var lines []string
	lines = append(lines, fmt.Sprintf("# Generated by orbit recovery on account %s.", accountID), "")
	emit := func(address, id string) {
		lines = append(lines, "import {", "  to = "+address, fmt.Sprintf("  id = %q", id), "}", "")
	}

	for _, module := range sortedKeys(declaredBoards) {
		name := declaredBoards[module]
		id, ok := liveBoards[name]
		if !ok {
			missing = append(missing, fmt.Sprintf("board %q", name))
			continue
		}
		emit("module.dashboards.module."+module+".newrelic_one_dashboard_json.board", id)
	}
	for _, area := range sortedKeys(policyAreas) {
		name := "detectai-" + policyAreas[area] + "-prod"
		id, ok := livePolicies[name]
		if !ok {
			missing = append(missing, fmt.Sprintf("policy %q", name))
			continue
		}
		emit(fmt.Sprintf("module.alerts.newrelic_alert_policy.area[%q]", area), id)
	}
	for _, module := range sortedKeys(conditionModules) {
		name := conditionModules[module]
		condition, ok := liveConditions[name]
		if !ok {
			if alias, hasAlias := conditionAliases[name]; hasAlias {
				condition, ok = liveConditions[alias]
			}
		}
		if !ok {
			missing = append(missing, fmt.Sprintf("condition %q", name))
			continue
		}
		emit("module.alerts.module."+module+".newrelic_nrql_alert_condition.condition", condition.PolicyID+":"+condition.ID)
	}
	// Every declared notification resource is a required import target,
	// classified by its Terraform type — nothing is silently omitted
	// because it does not match a hardcoded address.
	notificationSources := map[string]map[string]string{
		"newrelic_notification_destination": destinations,
		"newrelic_notification_channel":     channels,
		"newrelic_workflow":                 workflows,
	}
	for _, address := range sortedKeys(notificationNames) {
		parts := strings.Split(address, ".")
		resourceType := ""
		if len(parts) == 4 {
			resourceType = parts[2]
		}
		source, known := notificationSources[resourceType]
		if !known {
			return "", 0, fmt.Errorf("declared notification resource %s has unsupported type %q; recovery cannot import it", address, resourceType)
		}
		name := notificationNames[address]
		id, ok := source[name]
		if !ok {
			missing = append(missing, fmt.Sprintf("%s %q", address, name))
			continue
		}
		emit(address, id)
	}

	if len(missing) > 0 {
		return "", 0, fmt.Errorf("live New Relic resources missing: %s", strings.Join(missing, ", "))
	}
	count := 0
	for _, line := range lines {
		if line == "import {" {
			count++
		}
	}
	if count == 0 {
		return "", 0, fmt.Errorf("generated no import blocks from the declared boards, policies, conditions, and notifications; refusing to write an empty recovery file")
	}
	return strings.Join(lines, "\n"), count, nil
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}

func policyAreas(path string) (map[string]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	loc := areaPoliciesRE.FindSubmatchIndex(data)
	if loc == nil {
		return nil, fmt.Errorf("could not read area_policies from %s", path)
	}
	end := blockEnd(data, loc[1]-1)
	areas := map[string]string{}
	for _, match := range areaPairRE.FindAllSubmatch(data[loc[1]:end], -1) {
		area := string(match[1])
		if _, dup := areas[area]; dup {
			return nil, fmt.Errorf("duplicate area %q in area_policies in %s", area, path)
		}
		areas[area] = string(match[2])
	}
	if len(areas) == 0 {
		return nil, fmt.Errorf("area_policies in %s declares no areas", path)
	}
	return areas, nil
}

func conditionModules(alertsDir string) (map[string]string, error) {
	paths, err := filepath.Glob(filepath.Join(alertsDir, "*.tf"))
	if err != nil {
		return nil, fmt.Errorf("find alert modules: %w", err)
	}
	slices.Sort(paths)
	modules := map[string]string{}
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", path, err)
		}
		for _, match := range blockMatches(data, moduleHeaderRE) {
			label := string(match.groups[1])
			name, ok := topLevelName(match.body)
			if !ok {
				return nil, fmt.Errorf("module %q in %s has no top-level name attribute; cannot recover it", label, path)
			}
			if prev, dup := modules[label]; dup {
				return nil, fmt.Errorf("duplicate module %q in alerts (%s and %q in %s); refusing to drop one silently", label, prev, name, path)
			}
			modules[label] = name
		}
	}
	return modules, nil
}

func notificationNames(path string) (map[string]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	names := map[string]string{}
	for _, match := range blockMatches(data, resourceHeaderRE) {
		name, ok := topLevelName(match.body)
		if !ok {
			return nil, fmt.Errorf("resource %s.%s in %s has no top-level name attribute; cannot recover it", string(match.groups[1]), string(match.groups[2]), path)
		}
		address := "module.alerts." + string(match.groups[1]) + "." + string(match.groups[2])
		if _, dup := names[address]; dup {
			return nil, fmt.Errorf("duplicate resource %s in %s; refusing to drop one silently", address, path)
		}
		names[address] = strings.ReplaceAll(name, "${var.environment}", "prod")
	}
	return names, nil
}
