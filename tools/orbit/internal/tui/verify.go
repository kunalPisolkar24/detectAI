package tui

import (
	"strings"

	"charm.land/lipgloss/v2"
	"charm.land/lipgloss/v2/table"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/secretsverify"
)

func renderVerifyTables(rows []secretsverify.Row, indent string) string {
	groups := []struct {
		title string
		kind  string
	}{{"Secrets", "secret"}, {"SSM", "ssm"}}
	var b strings.Builder
	for _, group := range groups {
		var grouped []secretsverify.Row
		for _, row := range rows {
			if row.Kind == group.kind {
				grouped = append(grouped, row)
			}
		}
		if len(grouped) == 0 {
			continue
		}
		b.WriteString(indent + mutedStyle.Render(strings.ToUpper(group.title)) + "\n")
		tbl := table.New().
			Headers("KEY", "STATUS").
			Border(lipgloss.RoundedBorder()).
			BorderStyle(mutedStyle).
			BorderColumn(true).
			BorderHeader(true).
			BorderRow(false).
			StyleFunc(func(row, col int) lipgloss.Style {
				if row == table.HeaderRow {
					return mutedStyle.Bold(true).Padding(0, 1)
				}
				style := lipgloss.NewStyle()
				if col == 1 {
					switch grouped[row].Status {
					case "matched":
						style = selectedStyle
					case "missing", "mismatch", "scheduled deletion":
						style = errorStyle
					default:
						style = mutedStyle
					}
				}
				return style.Padding(0, 1)
			})
		data := make([][]string, 0, len(grouped))
		for _, row := range grouped {
			data = append(data, []string{row.Name, row.Status})
		}
		tbl.Rows(data...)
		for _, line := range strings.Split(tbl.Render(), "\n") {
			b.WriteString(indent + line + "\n")
		}
	}
	return b.String()
}
