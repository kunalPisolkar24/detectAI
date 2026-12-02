package tui

import (
	"context"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/engine"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
)

type runResultMsg struct {
	results []engine.Result
	err     error
}

type checkMsg struct {
	account    string
	serial     string
	needsToken bool
	err        error
}

type Model struct {
	manifest *manifest.Manifest
	runner   Runner
	carrier  Carrier

	screen   screen
	cursor   int
	plane    int
	verb     int
	selected map[string]bool

	account string
	serial  string
	token   string
	form    *huh.Form

	running bool
	results []engine.Result
	runErr  error
}

func New(m *manifest.Manifest, runner Runner, carrier Carrier) *Model {
	return &Model{
		manifest: m,
		runner:   runner,
		carrier:  carrier,
		selected: map[string]bool{},
	}
}

func (m *Model) Init() tea.Cmd {
	return nil
}

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch message := msg.(type) {
	case checkMsg:
		return m.updateCheck(message)
	case runResultMsg:
		m.results = message.results
		m.runErr = message.err
		m.running = false
		m.screen = screenSummary
		return m, nil
	case tea.KeyPressMsg:
		if m.screen == screenMFA && m.form != nil && !isGlobalKey(message) {
			return m.updateForm(message)
		}
		return m.updateKey(message)
	default:
		if m.screen == screenMFA && m.form != nil {
			return m.updateForm(msg)
		}
	}
	return m, nil
}

func isGlobalKey(msg tea.KeyPressMsg) bool {
	return msg.String() == "ctrl+c" || msg.Key().Code == 'q' || msg.Key().Code == tea.KeyEsc
}

func (m *Model) updateForm(msg tea.Msg) (tea.Model, tea.Cmd) {
	updated, cmd := m.form.Update(msg)
	if form, ok := updated.(*huh.Form); ok {
		m.form = form
	}
	switch m.form.State {
	case huh.StateCompleted:
		m.screen = screenVerb
		m.cursor = 0
	case huh.StateAborted:
		m.back()
	}
	return m, cmd
}

func (m *Model) updateCheck(message checkMsg) (tea.Model, tea.Cmd) {
	if message.err != nil {
		m.runErr = message.err
		m.screen = screenSummary
		return m, nil
	}
	m.account = message.account
	m.serial = message.serial
	if message.needsToken {
		m.token = ""
		m.form = huh.NewForm(huh.NewGroup(
			huh.NewInput().
				Title("MFA code for " + m.serial).
				Prompt("> ").
				EchoMode(huh.EchoModePassword).
				Validate(huh.ValidateLength(6, 6)).
				Value(&m.token),
		)).WithShowHelp(false)
		m.screen = screenMFA
		return m, m.form.Init()
	}
	m.screen = screenVerb
	m.cursor = 0
	return m, nil
}

func (m *Model) updateKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	key := msg.Key().Code
	switch {
	case msg.String() == "ctrl+c" || key == 'q':
		return m, tea.Quit
	case key == tea.KeyEsc:
		m.back()
		return m, nil
	}

	switch m.screen {
	case screenPlane:
		switch key {
		case tea.KeyUp:
			m.move(-1, len(planes))
		case tea.KeyDown:
			m.move(1, len(planes))
		case tea.KeyEnter:
			m.plane = m.cursor
			m.screen = screenStacks
			m.cursor = 0
		}
	case screenStacks:
		switch key {
		case tea.KeyUp:
			m.move(-1, len(m.manifest.Stacks))
		case tea.KeyDown:
			m.move(1, len(m.manifest.Stacks))
		case tea.KeySpace:
			name := m.manifest.Stacks[m.cursor].Name
			if m.selected[name] {
				delete(m.selected, name)
			} else {
				m.selected[name] = true
			}
		case tea.KeyEnter:
			if len(m.selected) > 0 {
				m.screen = screenCheck
				return m, m.checkCmd()
			}
		}
	case screenVerb:
		switch key {
		case tea.KeyUp:
			m.move(-1, len(verbs))
		case tea.KeyDown:
			m.move(1, len(verbs))
		case tea.KeyEnter:
			m.verb = m.cursor
			m.running = true
			m.screen = screenRun
			return m, m.runCmd()
		}
	case screenSummary:
		if key == tea.KeyEnter {
			m.screen = screenStacks
			m.cursor = 0
		}
	}
	return m, nil
}

func (m *Model) move(delta, size int) {
	if size == 0 {
		return
	}
	m.cursor = (m.cursor + delta + size) % size
}

func (m *Model) back() {
	switch m.screen {
	case screenStacks:
		m.screen = screenPlane
	case screenCheck, screenMFA, screenVerb, screenSummary:
		m.screen = screenStacks
		m.cursor = 0
	}
}

func (m *Model) selectedStacks() []manifest.Stack {
	selected := make([]manifest.Stack, 0, len(m.selected))
	for _, stack := range m.manifest.Stacks {
		if m.selected[stack.Name] {
			selected = append(selected, stack)
		}
	}
	return selected
}

func (m *Model) checkCmd() tea.Cmd {
	selected, plane, carrier := m.selectedStacks(), planes[m.plane], m.carrier
	return func() tea.Msg {
		account, serial, needsToken, err := carrier.Check(context.Background(), selected, plane)
		return checkMsg{account: account, serial: serial, needsToken: needsToken, err: err}
	}
}

func (m *Model) runCmd() tea.Cmd {
	selected, plane, verb := m.selectedStacks(), planes[m.plane], verbs[m.verb]
	runner, carrier := m.runner, m.carrier
	account, serial, token := m.account, m.serial, m.token
	return func() tea.Msg {
		ctx := context.Background()
		if err := carrier.Prepare(ctx, selected, plane, account, serial, token); err != nil {
			return runResultMsg{err: err}
		}
		results, err := runner.Run(ctx, selected, plane, verb, account)
		return runResultMsg{results: results, err: err}
	}
}

func (m *Model) View() tea.View {
	var b strings.Builder
	switch m.screen {
	case screenPlane:
		fmt.Fprintf(&b, "%s\n\n", titleStyle.Render("Select plane"))
		for i, plane := range planes {
			cursor := "  "
			if i == m.cursor {
				cursor = cursorStyle.Render("> ")
			}
			marker := ""
			if i == m.plane {
				marker = selectedStyle.Render("selected")
			}
			fmt.Fprintf(&b, "%s%-8s %s\n", cursor, plane, marker)
		}
	case screenStacks:
		fmt.Fprintf(&b, "%s\n\n", titleStyle.Render("Select stacks"))
		for i, stack := range m.manifest.Stacks {
			cursor := "  "
			if i == m.cursor {
				cursor = cursorStyle.Render("> ")
			}
			box := "[ ]"
			if m.selected[stack.Name] {
				box = selectedStyle.Render("[x]")
			}
			fmt.Fprintf(&b, "%s%s %s\n", cursor, box, stack.Name)
		}
	case screenCheck:
		fmt.Fprintf(&b, "%s\n\n", titleStyle.Render("Checking sessions"))
		fmt.Fprintf(&b, "%s\n", mutedStyle.Render(fmt.Sprintf("%d stack(s) selected", len(m.selected))))
	case screenMFA:
		fmt.Fprintf(&b, "%s\n\n", titleStyle.Render("Enter MFA code"))
		if m.form != nil {
			b.WriteString(m.form.View())
			b.WriteString("\n")
		}
	case screenVerb:
		fmt.Fprintf(&b, "%s\n\n", titleStyle.Render("Select action"))
		for i, verb := range verbs {
			cursor := "  "
			if i == m.cursor {
				cursor = cursorStyle.Render("> ")
			}
			fmt.Fprintf(&b, "%s%s\n", cursor, verb)
		}
	case screenRun:
		fmt.Fprintf(&b, "%s\n\n", titleStyle.Render(fmt.Sprintf("Running %s on %s", verbs[m.verb], planes[m.plane])))
		fmt.Fprintf(&b, "%s\n", mutedStyle.Render(fmt.Sprintf("%d stack(s) selected", len(m.selected))))
	case screenSummary:
		fmt.Fprintf(&b, "%s\n\n", titleStyle.Render("Summary"))
		for _, result := range m.results {
			fmt.Fprintf(&b, "  %-22s %-12s exit %d\n", result.Stack, result.Status, result.Driver.ExitCode)
			if result.Err != nil {
				fmt.Fprintf(&b, "    %s\n", errorStyle.Render(result.Err.Error()))
			}
		}
		if m.runErr != nil {
			fmt.Fprintf(&b, "%s\n", errorStyle.Render(m.runErr.Error()))
		}
	}
	fmt.Fprintf(&b, "\n%s", mutedStyle.Render("↑/↓ move · space select · enter continue · esc back · q quit"))
	return tea.NewView(b.String())
}

func (m *Model) Screen() string {
	return screenNames[m.screen]
}

func (m *Model) Plane() string {
	return planes[m.plane]
}

func (m *Model) Verb() string {
	return verbs[m.verb]
}

func (m *Model) Selection() []string {
	names := []string{}
	for _, stack := range m.manifest.Stacks {
		if m.selected[stack.Name] {
			names = append(names, stack.Name)
		}
	}
	return names
}

func (m *Model) Results() []engine.Result {
	return m.results
}

func (m *Model) Token() string {
	return m.token
}

func (m *Model) Account() string {
	return m.account
}

func (m *Model) Serial() string {
	return m.serial
}
