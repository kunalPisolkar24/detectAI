package tui

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"charm.land/lipgloss/v2/table"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/engine"
)

func displaySnapshots(snapshots []engine.SnapshotInfo) []engine.SnapshotInfo {
	latest := map[string]bool{}
	for _, snapshot := range snapshots {
		if snapshot.Latest {
			latest[fmt.Sprintf("%d|%s", snapshot.Serial, snapshot.SavedAt)] = true
		}
	}
	var out []engine.SnapshotInfo
	for _, snapshot := range snapshots {
		if !snapshot.Latest && latest[fmt.Sprintf("%d|%s", snapshot.Serial, snapshot.SavedAt)] {
			continue
		}
		out = append(out, snapshot)
	}
	return out
}

func renderStackSnapshots(view engine.StackState, cursor, refStart int) (string, int, int) {
	var b strings.Builder
	if view.Err != "" {
		fmt.Fprintf(&b, "%s\n", view.Slug)
		for _, line := range errorLines(view.Err) {
			fmt.Fprintf(&b, "  %s\n", errorStyle.Render("✗ "+line))
		}
		return b.String(), refStart, -1
	}
	ledger := errorStyle.Render("EMPTY")
	if view.LedgerPresent {
		ledger = selectedStyle.Render("present")
	}
	versions := ""
	if view.Versions > 1 {
		versions = mutedStyle.Render(fmt.Sprintf(" · %d versions", view.Versions))
	}
	fmt.Fprintf(&b, "%s  ledger %s%s\n", view.Slug, ledger, versions)
	fmt.Fprintf(&b, "  %s\n", mutedStyle.Render(view.Bucket+"/"+view.Key))

	snapshots := displaySnapshots(view.Snapshots)
	if len(snapshots) == 0 {
		b.WriteString("  " + mutedStyle.Render("snapshots: none") + "\n")
		return b.String(), refStart, -1
	}

	tbl := table.New().
		Headers("", "SERIAL", "SAVED", "SNAPSHOT").
		Border(lipgloss.RoundedBorder()).
		BorderStyle(mutedStyle).
		BorderColumn(true).
		BorderHeader(true).
		BorderRow(false).
		StyleFunc(func(row, col int) lipgloss.Style {
			if row == table.HeaderRow {
				return mutedStyle.Bold(true).Padding(0, 1)
			}
			if refStart+row == cursor {
				if col == 0 {
					return cursorStyle.Padding(0, 1)
				}
				return selectedStyle.Padding(0, 1)
			}
			return lipgloss.NewStyle().Padding(0, 1)
		})
	data := make([][]string, 0, len(snapshots))
	for i, snapshot := range snapshots {
		marker := ""
		if refStart+i == cursor {
			marker = ">"
		}
		name := filepath.Base(snapshot.Path)
		if snapshot.Latest {
			name += " [latest]"
		}
		data = append(data, []string{marker, fmt.Sprint(snapshot.Serial), formatSaved(snapshot.SavedAt), name})
	}
	tbl.Rows(data...)
	tableLines := strings.Split(tbl.Render(), "\n")
	for _, line := range tableLines {
		b.WriteString("  " + line + "\n")
	}
	cursorLine := -1
	if cursor >= refStart && cursor < refStart+len(data) {
		firstRow := len(tableLines) - len(data) - 1
		cursorLine = strings.Count(b.String(), "\n") - len(tableLines) + firstRow + (cursor - refStart)
	}
	return b.String(), refStart + len(snapshots), cursorLine
}

func formatSaved(savedAt string) string {
	parsed, err := time.Parse(time.RFC3339, savedAt)
	if err != nil {
		return savedAt
	}
	return parsed.UTC().Format("2006-01-02 15:04") + " UTC"
}
