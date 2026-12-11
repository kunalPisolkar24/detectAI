package tui

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
)

const (
	maxErrorLines  = 3
	maxErrorRunes  = 100
	maxNotesShown  = 4
	defaultTermW   = 80
	minLabelCol    = 12
	maxLabelCol    = 28
	fallbackLabelC = 24
)

// textWidth is the current terminal width budget for rendered lines.
func (m *Model) textWidth() int {
	if w := m.vp.Width(); w > 0 {
		return w
	}
	return defaultTermW
}

// truncateLine shortens s to at most max runes, ending with an ellipsis
// when it had to cut. It operates on plain text (before styling).
func truncateLine(s string, max int) string {
	if max <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	if max == 1 {
		return "…"
	}
	return string(runes[:max-1]) + "…"
}

func (m *Model) fit(s string) string {
	return truncateLine(s, m.textWidth())
}

func (m *Model) fitBudget(s string, budget int) string {
	if budget < 1 {
		budget = 1
	}
	return truncateLine(s, budget)
}

// padCol truncates s to w runes and right-pads to exactly w.
func padCol(s string, w int) string {
	s = truncateLine(s, w)
	if n := len([]rune(s)); n < w {
		s += strings.Repeat(" ", w-n)
	}
	return s
}

// labelCol picks a column width for labels: as long as the longest
// content, clamped, and never wider than the terminal can afford.
func (m *Model) labelCol(maxContent int) int {
	w := maxContent
	if w < minLabelCol {
		w = minLabelCol
	}
	if w > maxLabelCol {
		w = maxLabelCol
	}
	if avail := m.textWidth() - 14; avail >= 8 && w > avail {
		w = avail
	}
	return w
}

func longestRunes(items []string) int {
	longest := 0
	for _, item := range items {
		if n := len([]rune(item)); n > longest {
			longest = n
		}
	}
	return longest
}

// leanErrorLines caps error text to maxLines lines plus a "+N more" tail,
// with each kept line limited to maxErrorRunes.
func leanErrorLines(text string, maxLines int) []string {
	lines := errorLines(text)
	for i := range lines {
		lines[i] = truncateLine(lines[i], maxErrorRunes)
	}
	if len(lines) <= maxLines {
		return lines
	}
	out := append([]string{}, lines[:maxLines]...)
	return append(out, fmt.Sprintf("+%d more lines", len(lines)-maxLines))
}

// errorSummary reduces error text to its first line (capped at
// maxErrorRunes) plus a count of the rest.
func errorSummary(text string) string {
	lines := errorLines(text)
	switch len(lines) {
	case 0:
		return truncateLine(strings.TrimSpace(text), maxErrorRunes)
	case 1:
		return truncateLine(lines[0], maxErrorRunes)
	default:
		return fmt.Sprintf("%s (+%d more lines)", truncateLine(lines[0], maxErrorRunes), len(lines)-1)
	}
}

var tfstatePathRE = regexp.MustCompile(`/[^\s]*\.tfstate`)

// shortenNote renders long filesystem paths in notes as basenames.
func shortenNote(note string) string {
	return tfstatePathRE.ReplaceAllStringFunc(note, func(path string) string {
		return filepath.Base(path)
	})
}

// leanNotes dedupes notes, shortens paths, and caps the count. The
// second return value is how many notes were hidden by the cap.
func leanNotes(notes []string, max int) ([]string, int) {
	seen := map[string]bool{}
	var deduped []string
	for _, note := range notes {
		note = shortenNote(strings.TrimSpace(note))
		if note == "" || seen[note] {
			continue
		}
		seen[note] = true
		deduped = append(deduped, note)
	}
	if len(deduped) <= max {
		return deduped, 0
	}
	return deduped[:max], len(deduped) - max
}

// mfaUser extracts the username from an MFA serial ARN for display.
func mfaUser(serial string) string {
	if idx := strings.Index(serial, ":mfa/"); idx >= 0 {
		user := serial[idx+len(":mfa/"):]
		if user != "" {
			return user
		}
	}
	return "your MFA device"
}
