package tui

import (
	"context"
	"fmt"
	"image/color"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/progress"
	"charm.land/bubbles/v2/spinner"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
	"charm.land/lipgloss/v2"

	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/component"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/driver"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/engine"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/manifest"
	"github.com/kunalPisolkar24/detectAI/tools/orbit/internal/secretsverify"
)

// footerReservedLines estimates how many terminal lines the footer
// block (separator newline + possibly wrapped footer text) occupies.
func (m *Model) footerReservedLines(width int) int {
	text := m.footerText()
	if width <= 0 {
		width = defaultTermW
	}
	lines := (len([]rune(text)) + width - 1) / width
	if lines < 1 {
		lines = 1
	}
	return lines + 1
}

func (m *Model) footerText() string {
	switch m.screen {
	case screenPlane:
		return "↑/↓ move · enter continue · esc back · q quit"
	case screenVerb:
		return "↑/↓ move · pgup/pgdn scroll · enter continue · s state · esc back · q quit"
	case screenState:
		if m.stateMenuOpen {
			return "↑/↓ move · enter select · b/r/i/v/c/f run · esc close"
		}
		return "↑/↓ snapshot · pgup/pgdn scroll · x actions · esc back · q quit"
	case screenQuit, screenApplyConfirm, screenStateConfirm:
		return "←/→ choose · enter confirm · esc cancel · ctrl+c quit"
	case screenMFA:
		return "enter submit · esc back · ctrl+c quit"
	case screenDestroyOptions:
		return "tab/enter next · esc back · ctrl+c quit"
	case screenCheck:
		return "esc back · q quit"
	case screenRun:
		if m.finished {
			return "↑/↓ pgup/pgdn scroll · enter continue · esc back · q quit"
		}
		return "↑/↓ pgup/pgdn scroll · esc back · q quit"
	default:
		return "↑/↓ move · pgup/pgdn scroll · space select · enter continue · esc back · q quit"
	}
}

func (m *Model) newBar() progress.Model {
	width := m.textWidth() / 3
	if width < 10 {
		width = 10
	}
	if width > 40 {
		width = 40
	}
	return progress.New(
		progress.WithFillCharacters(progress.DefaultFullCharFullBlock, progress.DefaultEmptyCharBlock),
		progress.WithColors(
			color.RGBA{R: 0x63, G: 0x66, B: 0xF1, A: 0xFF},
			color.RGBA{R: 0xC0, G: 0x84, B: 0xFC, A: 0xFF},
		),
		progress.WithScaled(true),
		progress.WithWidth(width),
	)
}

func (m *Model) progressPercent() float64 {
	if m.total <= 0 {
		return 0
	}
	return float64(m.done) / float64(m.total)
}

// Finished runs render the recounted progress directly; the animated
// value can lag or stall behind the final count.
func (m *Model) renderBar() string {
	if m.finished {
		return m.bar.ViewAs(m.progressPercent())
	}
	return m.bar.View()
}

// prepareTimeout bounds carrier session preparation before a run so a
// wedged emulator route cannot freeze the run screen on pending.
const prepareTimeout = 90 * time.Second

type runResultMsg struct {
	results []engine.Result
	err     error
	gen     int
}

type runItem struct {
	id           string
	label        string
	layer        string
	stack        string
	status       string
	detail       string
	line         string
	notes        []string
	errText      string
	verification []secretsverify.Row
}

type stackPhase struct {
	stack        string
	slug         string
	role         string
	seeder       string
	seederDetail string
	state        string
	stateDetail  string
}

type checkMsg struct {
	account    string
	serial     string
	needsToken bool
	notes      []string
	err        error
	gen        int
}

type stateMsg struct {
	view    []engine.StackState
	notes   []string
	reports map[string][]secretsverify.Row
	err     error
	gen     int
}

type Model struct {
	manifest  *manifest.Manifest
	runner    Runner
	carrier   Carrier
	preflight Preflight
	approval  Approval
	state     State
	graph     *component.Graph

	screen   screen
	cursor   int
	plane    int
	verb     int
	selected map[string]bool
	manual   map[string]bool
	visible  []manifest.Component

	account          string
	serial           string
	token            string
	checkErr         string
	preflightNotes   []string
	stateView        []engine.StackState
	stateNotes       []string
	stateVerify      map[string][]secretsverify.Row
	stateErr         string
	stateCursor      int
	stateMenuOpen    bool
	stateMenuCursor  int
	restorePath      string
	restoreStack     string
	destroyOptions   engine.DestroyOptions
	destroySelection []string
	refreshPending   bool
	refreshClear     bool
	form             *huh.Form
	confirm          *huh.Form
	quit             bool
	applyConfirmed   bool
	stateRestore     bool
	confirmAction    string
	previous         screen

	running  bool
	finished bool
	results  []engine.Result
	runErr   error

	events     chan engine.Event
	ctx        context.Context
	cancelRun  context.CancelFunc
	runCtx     context.Context
	runDone    chan struct{}
	runGen     int
	checkGen   int
	stateGen   int
	planeNames []string
	runItems   []runItem
	phases     []stackPhase
	phaseDrop  bool
	phasePurge bool
	spin       spinner.Model
	busy       bool
	busyText   string
	bar        progress.Model
	done       int
	total      int

	height       int
	vp           viewport.Model
	viewScreen   screen
	hasSynced    bool
	followCursor bool
}

func New(m *manifest.Manifest, runner Runner, carrier Carrier) *Model {
	vp := viewport.New(viewport.WithWidth(80), viewport.WithHeight(24))
	vp.SoftWrap = true
	vp.KeyMap = viewport.KeyMap{
		PageDown: key.NewBinding(key.WithKeys("pgdown")),
		PageUp:   key.NewBinding(key.WithKeys("pgup")),
	}
	model := &Model{
		manifest: m,
		runner:   runner,
		carrier:  carrier,
		graph:    component.New(m),
		selected: map[string]bool{},
		manual:   map[string]bool{},
		spin:     spinner.New(spinner.WithSpinner(spinner.Dot)),
		vp:       vp,
		ctx:      context.Background(),
	}
	if m != nil && len(m.Planes) > 0 {
		// Canonical planes first in their established order, then any
		// manifest-only planes alphabetically.
		for _, name := range defaultPlanes {
			if _, ok := m.Planes[name]; ok {
				model.planeNames = append(model.planeNames, name)
			}
		}
		for _, name := range slices.Sorted(maps.Keys(m.Planes)) {
			if !slices.Contains(model.planeNames, name) {
				model.planeNames = append(model.planeNames, name)
			}
		}
	}
	return model
}

func (m *Model) planesList() []string {
	if len(m.planeNames) > 0 {
		return m.planeNames
	}
	return defaultPlanes
}

func (m *Model) planeName() string {
	list := m.planesList()
	if m.plane >= 0 && m.plane < len(list) {
		return list[m.plane]
	}
	if len(list) > 0 {
		return list[0]
	}
	return "floci"
}

func (m *Model) drainEvents() {
	if m.events == nil {
		return
	}
	for {
		select {
		case <-m.events:
		default:
			return
		}
	}
}

// SetContext sets the base context that run and busy operations derive
// from. main wires a signal-aware context here so interrupts cancel
// in-flight work instead of orphaning subprocesses.
func (m *Model) SetContext(ctx context.Context) {
	if ctx != nil {
		m.ctx = ctx
	}
}

func (m *Model) baseCtx() context.Context {
	if m.ctx != nil {
		return m.ctx
	}
	return context.Background()
}

// cancelInFlightRun cancels the current run's context and invalidates its
// generation, so late events/results from the abandoned run are ignored.
func (m *Model) cancelInFlightRun() {
	if m.cancelRun != nil {
		m.cancelRun()
		m.cancelRun = nil
	}
	m.runGen++
	m.drainEvents()
	m.running = false
}

func (m *Model) SetProgress(events chan engine.Event) {
	m.events = events
}

func (m *Model) SetPreflight(preflight Preflight) {
	m.preflight = preflight
}

func (m *Model) SetApproval(approval Approval) {
	m.approval = approval
}

func (m *Model) SetState(state State) {
	m.state = state
}

func (m *Model) Init() tea.Cmd {
	return nil
}

func (m *Model) withBusy(label string, cmd tea.Cmd) tea.Cmd {
	m.busy = true
	m.busyText = label
	return tea.Batch(m.spin.Tick, cmd)
}

func (m *Model) clearBusy() {
	m.busy = false
	m.busyText = ""
}

func (m *Model) busyLine() string {
	if m.busyText == "" {
		return m.spin.View() + " " + mutedStyle.Render("working…") + "\n"
	}
	return m.spin.View() + " " + mutedStyle.Render(m.fit(m.busyText+"…")) + "\n"
}

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch message := msg.(type) {
	case tea.WindowSizeMsg:
		return m.resize(message)
	case tea.MouseWheelMsg:
		if m.stateMenuOpen {
			return m, nil
		}
		if m.height == 0 {
			return m, nil
		}
		var cmd tea.Cmd
		m.vp, cmd = m.vp.Update(message)
		return m, cmd
	case checkMsg:
		return m.updateCheck(message)
	case stateMsg:
		return m.updateState(message)
	case runResultMsg:
		if message.gen != 0 && message.gen != m.runGen {
			return m, nil
		}
		if m.cancelRun != nil {
			m.cancelRun()
			m.cancelRun = nil
		}
		m.clearBusy()
		m.token = ""
		m.results = message.results
		m.runErr = message.err
		m.running = false
		m.finished = true
		m.mergeResults(message.results)
		m.failOpenPhases()
		return m, nil
	case engine.Event:
		if message.Gen != 0 && message.Gen != m.runGen {
			// Drop the stale event but keep exactly one waiter
			// armed for the active run: the delivery spent the
			// previous waitForEventGen, so not re-arming here
			// would freeze the run screen on pending forever.
			if m.running {
				return m, m.waitForEventGen(m.runGen)
			}
			return m, nil
		}
		return m.updateProgress(message)
	case spinner.TickMsg:
		if !m.busy && (m.screen != screenRun || m.finished) {
			return m, nil
		}
		var cmd tea.Cmd
		m.spin, cmd = m.spin.Update(message)
		if cmd == nil {
			// Stale tick (superseded by a newer chain): let it die
			// instead of resurrecting an immediate tick.
			return m, nil
		}
		return m, cmd
	case tea.KeyPressMsg:
		if m.screen == screenQuit && m.confirm != nil && message.String() != "ctrl+c" {
			if message.Key().Code == tea.KeyEsc {
				m.cancelQuit()
				return m, nil
			}
			return m.updateConfirm(message)
		}
		if m.screen == screenApplyConfirm && m.confirm != nil && message.String() != "ctrl+c" {
			if message.Key().Code == tea.KeyEsc {
				m.cancelApplyConfirm()
				return m, nil
			}
			return m.updateApplyConfirm(message)
		}
		if m.screen == screenStateConfirm && m.confirm != nil && message.String() != "ctrl+c" {
			if message.Key().Code == tea.KeyEsc {
				m.cancelStateConfirm()
				return m, nil
			}
			return m.updateStateConfirm(message)
		}
		if m.screen == screenState && m.stateMenuOpen && message.String() != "ctrl+c" {
			return m.updateStateMenuKey(message)
		}
		if m.screen == screenMFA && m.form != nil && !isGlobalKey(message) {
			return m.updateForm(message)
		}
		if m.screen == screenDestroyOptions && m.form != nil && !isGlobalKey(message) {
			return m.updateDestroyOptions(message)
		}
		if m.height > 0 {
			switch message.Key().Code {
			case tea.KeyPgUp:
				m.vp.PageUp()
				return m, nil
			case tea.KeyPgDown:
				m.vp.PageDown()
				return m, nil
			}
		}
		return m.updateKey(message)
	default:
		if m.screen == screenRun {
			var cmd tea.Cmd
			m.bar, cmd = m.bar.Update(msg)
			return m, cmd
		}
		if m.screen == screenQuit && m.confirm != nil {
			return m.updateConfirm(msg)
		}
		if m.screen == screenApplyConfirm && m.confirm != nil {
			return m.updateApplyConfirm(msg)
		}
		if m.screen == screenStateConfirm && m.confirm != nil {
			return m.updateStateConfirm(msg)
		}
		if m.screen == screenDestroyOptions && m.form != nil {
			return m.updateDestroyOptions(msg)
		}
		if m.screen == screenMFA && m.form != nil {
			return m.updateForm(msg)
		}
	}
	return m, nil
}

func (m *Model) resize(msg tea.WindowSizeMsg) (tea.Model, tea.Cmd) {
	m.height = msg.Height
	m.vp.SetWidth(msg.Width)
	m.vp.SetHeight(max(1, msg.Height-m.footerReservedLines(msg.Width)))
	var cmds []tea.Cmd
	if m.total > 0 {
		m.bar = m.newBar()
		cmds = append(cmds, m.bar.SetPercent(m.progressPercent()))
	}
	if m.form != nil {
		updated, cmd := m.form.Update(msg)
		if form, ok := updated.(*huh.Form); ok {
			m.form = form
		}
		if cmd != nil {
			cmds = append(cmds, cmd)
		}
	}
	if m.confirm != nil {
		updated, cmd := m.confirm.Update(msg)
		if form, ok := updated.(*huh.Form); ok {
			m.confirm = form
		}
		if cmd != nil {
			cmds = append(cmds, cmd)
		}
	}
	if len(cmds) == 0 {
		return m, nil
	}
	return m, tea.Batch(cmds...)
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
		m.form = nil
		if m.refreshPending {
			m.refreshPending = false
			m.screen = screenState
			return m, m.withBusy("refreshing session", m.refreshStateCmd())
		}
		m.screen = screenVerb
		m.cursor = 0
	case huh.StateAborted:
		m.form = nil
		m.back()
	}
	return m, cmd
}

func (m *Model) confirmQuit() tea.Cmd {
	m.previous = m.screen
	m.quit = false
	m.confirm = huh.NewForm(huh.NewGroup(
		huh.NewConfirm().
			Title("Quit orbit?").
			Affirmative("Quit").
			Negative("Cancel").
			Value(&m.quit),
	)).WithShowHelp(false)
	m.screen = screenQuit
	return m.confirm.Init()
}

func (m *Model) updateConfirm(msg tea.Msg) (tea.Model, tea.Cmd) {
	updated, cmd := m.confirm.Update(msg)
	if form, ok := updated.(*huh.Form); ok {
		m.confirm = form
	}
	switch m.confirm.State {
	case huh.StateCompleted:
		if m.quit {
			m.cancelInFlightRun()
			return m, tea.Quit
		}
		m.cancelQuit()
	case huh.StateAborted:
		m.cancelQuit()
	}
	return m, cmd
}

func (m *Model) cancelQuit() {
	m.screen = m.previous
	m.confirm = nil
	m.quit = false
}

func (m *Model) needsApplyConfirmation() bool {
	if m.approval == nil {
		return false
	}
	plane := m.planeName()
	for _, stack := range m.selectedStacks() {
		if m.approval.NeedsConfirmation(plane, stack) {
			return true
		}
	}
	return false
}

func (m *Model) openApplyConfirm() tea.Cmd {
	m.previous = m.screen
	m.applyConfirmed = false
	title := "Apply changes on " + m.planeName() + "?"
	affirmative := "Apply"
	if verbs[m.verb] == "destroy" {
		title = "Destroy on " + m.planeName() + "?"
		affirmative = "Destroy"
	}
	m.confirm = huh.NewForm(huh.NewGroup(
		huh.NewConfirm().
			Title(title).
			Affirmative(affirmative).
			Negative("Cancel").
			Value(&m.applyConfirmed),
	)).WithShowHelp(false)
	m.screen = screenApplyConfirm
	return m.confirm.Init()
}

func (m *Model) updateApplyConfirm(msg tea.Msg) (tea.Model, tea.Cmd) {
	updated, cmd := m.confirm.Update(msg)
	if form, ok := updated.(*huh.Form); ok {
		m.confirm = form
	}
	switch m.confirm.State {
	case huh.StateCompleted:
		if m.applyConfirmed {
			if m.approval != nil {
				m.approval.ConfirmFor(verbs[m.verb], m.planeName(), m.selectedStacks())
			}
			m.confirm = nil
			m.applyConfirmed = false
			return m, m.startRun()
		}
		m.cancelApplyConfirm()
	case huh.StateAborted:
		m.cancelApplyConfirm()
	}
	return m, cmd
}

func (m *Model) cancelApplyConfirm() {
	m.screen = screenVerb
	m.cursor = m.verb
	m.confirm = nil
	m.applyConfirmed = false
}

func (m *Model) startRun() tea.Cmd {
	if m.cancelRun != nil {
		m.cancelRun()
	}
	m.runGen++
	gen := m.runGen
	ctx, cancel := context.WithCancel(m.baseCtx())
	ctx = engine.WithGen(ctx, gen)
	m.cancelRun = cancel
	m.runCtx = ctx
	prevDone := m.runDone
	done := make(chan struct{})
	m.runDone = done
	m.drainEvents()
	m.running = true
	m.finished = false
	m.busy = true
	m.busyText = "preparing sessions"
	if verbs[m.verb] == "destroy" {
		m.busyText = "checking state"
	}
	m.prepareRun()
	m.screen = screenRun
	return tea.Batch(m.spin.Tick, m.waitForEventGen(gen), m.runCmdFor(gen, ctx, prevDone, done))
}

func (m *Model) updateState(message stateMsg) (tea.Model, tea.Cmd) {
	if message.gen != 0 && message.gen != m.stateGen {
		return m, nil
	}
	m.clearBusy()
	m.stateErr = ""
	if message.err != nil {
		m.stateErr = message.err.Error()
	}
	m.stateNotes = message.notes
	m.stateVerify = message.reports
	if message.view != nil {
		m.stateView = message.view
		if refs := m.snapshotRefs(); m.stateCursor >= len(refs) {
			m.stateCursor = max(0, len(refs)-1)
			m.followCursor = true
		}
	}
	return m, nil
}

type snapshotRef struct {
	stack string
	path  string
}

func (m *Model) snapshotRefs() []snapshotRef {
	var refs []snapshotRef
	for _, view := range m.stateView {
		for _, snapshot := range displaySnapshots(view.Snapshots) {
			refs = append(refs, snapshotRef{stack: view.Stack, path: snapshot.Path})
		}
	}
	return refs
}

func (m *Model) prepareCarrier(ctx context.Context, carrier Carrier, stacks []manifest.Stack, plane, account, serial, token string) error {
	if carrier == nil {
		return fmt.Errorf("carrier is not wired")
	}
	return carrier.Prepare(ctx, stacks, plane, account, serial, token)
}

func (m *Model) prepareSessionOnlyCarrier(ctx context.Context, carrier Carrier, stacks []manifest.Stack, plane, account, serial, token string) error {
	if carrier == nil {
		return fmt.Errorf("carrier is not wired")
	}
	return carrier.PrepareSessionOnly(ctx, stacks, plane, account, serial, token)
}

func (m *Model) stateStatusCmd() tea.Cmd {
	m.stateGen++
	gen := m.stateGen
	stacks, plane, account, serial, token, carrier, stateOps := m.selectedStacks(), m.planeName(), m.account, m.serial, m.token, m.carrier, m.state
	ctx := m.baseCtx()
	return func() tea.Msg {
		if stateOps == nil {
			return stateMsg{gen: gen, err: fmt.Errorf("state operations are not wired")}
		}
		if err := m.prepareSessionOnlyCarrier(ctx, carrier, stacks, plane, account, serial, token); err != nil {
			return stateMsg{gen: gen, err: err}
		}
		view, err := stateOps.StateStatus(ctx, plane, account, stacks)
		return stateMsg{gen: gen, view: view, err: err}
	}
}

func (m *Model) backupStateCmd() tea.Cmd {
	m.stateGen++
	gen := m.stateGen
	stacks, plane, account, serial, token, carrier, stateOps := m.selectedStacks(), m.planeName(), m.account, m.serial, m.token, m.carrier, m.state
	ctx := m.baseCtx()
	return func() tea.Msg {
		if stateOps == nil {
			return stateMsg{gen: gen, err: fmt.Errorf("state operations are not wired")}
		}
		if err := m.prepareCarrier(ctx, carrier, stacks, plane, account, serial, token); err != nil {
			return stateMsg{gen: gen, err: err}
		}
		var notes []string
		for _, stack := range stacks {
			ran, err := stateOps.BackupState(ctx, plane, account, stack.Name)
			notes = append(notes, ran...)
			if err != nil {
				return stateMsg{gen: gen, notes: notes, err: err}
			}
		}
		view, err := stateOps.StateStatus(ctx, plane, account, stacks)
		return stateMsg{gen: gen, view: view, notes: notes, err: err}
	}
}

func (m *Model) restoreStateCmd() tea.Cmd {
	m.stateGen++
	gen := m.stateGen
	stacks, plane, account, serial, token, carrier, stateOps := m.selectedStacks(), m.planeName(), m.account, m.serial, m.token, m.carrier, m.state
	ctx := m.baseCtx()
	stackName, path := m.restoreStack, m.restorePath
	return func() tea.Msg {
		if stateOps == nil {
			return stateMsg{gen: gen, err: fmt.Errorf("state operations are not wired")}
		}
		if err := m.prepareCarrier(ctx, carrier, stacks, plane, account, serial, token); err != nil {
			return stateMsg{gen: gen, err: err}
		}
		notes, err := stateOps.RestoreState(ctx, plane, account, stackName, path, true)
		if err != nil {
			return stateMsg{gen: gen, notes: notes, err: err}
		}
		view, err := stateOps.StateStatus(ctx, plane, account, stacks)
		return stateMsg{gen: gen, view: view, notes: notes, err: err}
	}
}

func (m *Model) recoverStateCmd() tea.Cmd {
	m.stateGen++
	gen := m.stateGen
	stacks, plane, account, serial, token, carrier, stateOps := m.selectedStacks(), m.planeName(), m.account, m.serial, m.token, m.carrier, m.state
	ctx := m.baseCtx()
	return func() tea.Msg {
		if stateOps == nil {
			return stateMsg{gen: gen, err: fmt.Errorf("state operations are not wired")}
		}
		if err := m.prepareCarrier(ctx, carrier, stacks, plane, account, serial, token); err != nil {
			return stateMsg{gen: gen, err: err}
		}
		var notes []string
		for _, stack := range stacks {
			ran, err := stateOps.RecoverState(ctx, plane, account, stack.Name)
			notes = append(notes, ran...)
			if err != nil {
				return stateMsg{gen: gen, notes: notes, err: err}
			}
		}
		view, err := stateOps.StateStatus(ctx, plane, account, stacks)
		return stateMsg{gen: gen, view: view, notes: notes, err: err}
	}
}

func (m *Model) verifyStateCmd() tea.Cmd {
	m.stateGen++
	gen := m.stateGen
	stacks, plane, account, serial, token, carrier, stateOps := m.selectedStacks(), m.planeName(), m.account, m.serial, m.token, m.carrier, m.state
	ctx := m.baseCtx()
	return func() tea.Msg {
		if stateOps == nil {
			return stateMsg{gen: gen, err: fmt.Errorf("state operations are not wired")}
		}
		if err := m.prepareCarrier(ctx, carrier, stacks, plane, account, serial, token); err != nil {
			return stateMsg{gen: gen, err: err}
		}
		var notes []string
		reports := map[string][]secretsverify.Row{}
		for _, stack := range stacks {
			rows, ran, err := stateOps.VerifyReports(ctx, plane, account, stack.Name)
			if len(rows) > 0 {
				reports[stack.Name] = rows
			}
			notes = append(notes, ran...)
			if err != nil {
				return stateMsg{gen: gen, notes: notes, reports: reports, err: err}
			}
		}
		view, err := stateOps.StateStatus(ctx, plane, account, stacks)
		return stateMsg{gen: gen, view: view, notes: notes, reports: reports, err: err}
	}
}

func (m *Model) clearStateCmd() tea.Cmd {
	m.stateGen++
	gen := m.stateGen
	stacks, plane, account, carrier := m.selectedStacks(), m.planeName(), m.account, m.carrier
	ctx := m.baseCtx()
	return func() tea.Msg {
		if carrier == nil {
			return stateMsg{gen: gen, err: fmt.Errorf("session clearing is not wired")}
		}
		notes, err := carrier.Clear(ctx, stacks, plane, account)
		return stateMsg{gen: gen, notes: notes, err: err}
	}
}

func (m *Model) startRefresh() tea.Cmd {
	m.refreshPending = true
	m.refreshClear = true
	m.screen = screenCheck
	return m.checkCmd()
}

func (m *Model) refreshStateCmd() tea.Cmd {
	m.stateGen++
	gen := m.stateGen
	stacks, plane, account, serial, token := m.selectedStacks(), m.planeName(), m.account, m.serial, m.token
	carrier, stateOps := m.carrier, m.state
	ctx := m.baseCtx()
	return func() tea.Msg {
		if carrier == nil {
			return stateMsg{gen: gen, err: fmt.Errorf("session refresh is not wired")}
		}
		if stateOps == nil {
			return stateMsg{gen: gen, err: fmt.Errorf("state operations are not wired")}
		}
		notes, err := carrier.Refresh(ctx, stacks, plane, account, serial, token)
		if err != nil {
			return stateMsg{gen: gen, notes: notes, err: err}
		}
		view, err := stateOps.StateStatus(ctx, plane, account, stacks)
		return stateMsg{gen: gen, view: view, notes: notes, err: err}
	}
}

func (m *Model) needsDestroyOptions() bool {
	if plane := m.planeName(); plane != "floci" && plane != "aws" {
		return false
	}
	for _, stack := range m.selectedStacks() {
		if stack.Driver == "terraform" {
			return true
		}
	}
	return false
}

func (m *Model) openDestroyOptions() tea.Cmd {
	m.previous = m.screen
	m.destroySelection = nil
	m.form = huh.NewForm(huh.NewGroup(
		huh.NewMultiSelect[string]().
			Title("Destroy options").
			Options(
				huh.NewOption("Purge state bucket", "purge"),
				huh.NewOption("Drop seeder role", "drop-seeder"),
				huh.NewOption("Force-delete secret (skip recovery window)", "force-delete"),
			).
			Height(8).
			Value(&m.destroySelection),
	)).WithShowHelp(false)
	m.screen = screenDestroyOptions
	return m.form.Init()
}

func (m *Model) updateDestroyOptions(msg tea.Msg) (tea.Model, tea.Cmd) {
	updated, cmd := m.form.Update(msg)
	if form, ok := updated.(*huh.Form); ok {
		m.form = form
	}
	switch m.form.State {
	case huh.StateCompleted:
		m.destroyOptions = engine.DestroyOptions{
			PurgeState:  slices.Contains(m.destroySelection, "purge"),
			DropSeeder:  slices.Contains(m.destroySelection, "drop-seeder"),
			ForceDelete: slices.Contains(m.destroySelection, "force-delete"),
		}
		m.form = nil
		if m.approval != nil {
			return m, m.openApplyConfirm()
		}
		return m, m.startRun()
	case huh.StateAborted:
		m.form = nil
		m.screen = screenVerb
		m.cursor = m.verb
	}
	return m, cmd
}

type stateMenuItem struct {
	id      string
	label   string
	hint    string
	detail  string
	enabled bool
}

func (m *Model) cursorSnapshot() (engine.SnapshotInfo, bool) {
	idx := 0
	for _, view := range m.stateView {
		for _, snapshot := range displaySnapshots(view.Snapshots) {
			if idx == m.stateCursor {
				return snapshot, true
			}
			idx++
		}
	}
	return engine.SnapshotInfo{}, false
}

func (m *Model) stateMenuItems() []stateMenuItem {
	refs := m.snapshotRefs()
	restoreDetail := "no snapshots"
	if len(refs) > 0 {
		if snapshot, ok := m.cursorSnapshot(); ok {
			restoreDetail = filepath.Base(snapshot.Path)
			if snapshot.Serial > 0 {
				restoreDetail += fmt.Sprintf(" · serial %d", snapshot.Serial)
			}
			if snapshot.Latest {
				restoreDetail += " · latest"
			}
		} else {
			restoreDetail = filepath.Base(refs[0].path)
		}
	}
	return []stateMenuItem{
		{id: "backup", label: "Backup", hint: "b", enabled: true},
		{id: "restore", label: "Restore", hint: "r", detail: restoreDetail, enabled: len(refs) > 0},
		{id: "recover", label: "Import · recover", hint: "i", enabled: true},
		{id: "verify", label: "Verify", hint: "v", enabled: true},
		{id: "clear", label: "Clear session", hint: "c", enabled: true},
		{id: "refresh", label: "Refresh session", hint: "f", enabled: true},
	}
}

func (m *Model) openStateMenu() {
	m.stateMenuOpen = true
	m.stateMenuCursor = 0
	for i, item := range m.stateMenuItems() {
		if item.enabled {
			m.stateMenuCursor = i
			break
		}
	}
}

func (m *Model) closeStateMenu() {
	m.stateMenuOpen = false
}

func (m *Model) moveStateMenu(delta int) {
	items := m.stateMenuItems()
	if len(items) == 0 {
		return
	}
	if m.stateMenuCursor < 0 || m.stateMenuCursor >= len(items) {
		m.stateMenuCursor = 0
	}
	for range len(items) {
		m.stateMenuCursor = (m.stateMenuCursor + delta + len(items)) % len(items)
		if items[m.stateMenuCursor].enabled {
			return
		}
	}
}

func (m *Model) updateStateMenuKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	key := msg.Key().Code
	items := m.stateMenuItems()
	if m.stateMenuCursor < 0 || m.stateMenuCursor >= len(items) {
		m.stateMenuCursor = 0
	}
	switch key {
	case tea.KeyUp:
		m.moveStateMenu(-1)
	case tea.KeyDown:
		m.moveStateMenu(1)
	case tea.KeyEnter:
		if item := items[m.stateMenuCursor]; item.enabled {
			return m, m.dispatchStateMenuAction(item.id)
		}
	case tea.KeyEsc, 'x', 'q':
		m.closeStateMenu()
	case 'b', 'r', 'i', 'v', 'c', 'f':
		for _, item := range items {
			if item.hint == string(key) && item.enabled {
				return m, m.dispatchStateMenuAction(item.id)
			}
		}
	}
	return m, nil
}

func (m *Model) dispatchStateMenuAction(id string) tea.Cmd {
	m.closeStateMenu()
	switch id {
	case "backup":
		return m.openStateConfirm("backup", "Backup state on "+m.planeName()+"?", "Backup")
	case "restore":
		return m.openStateRestoreConfirm()
	case "recover":
		return m.openRecoverConfirm()
	case "verify":
		return m.withBusy("verifying", m.verifyStateCmd())
	case "clear":
		return m.openStateConfirm("clear", "Clear cached sessions on "+m.planeName()+"?", "Clear")
	case "refresh":
		return m.openStateConfirm("refresh", "Refresh session on "+m.planeName()+"?", "Refresh")
	}
	return nil
}

func (m *Model) renderStateMenu() string {
	items := m.stateMenuItems()
	compact := m.vp.Height() > 0 && m.vp.Height() < 10
	labels := make([]string, 0, len(items))
	for _, item := range items {
		labels = append(labels, item.label)
	}
	labelW := longestRunes(labels)
	detailBudget := m.textWidth() - labelW - 14
	if detailBudget < 0 {
		detailBudget = 0
	}
	var lines []string
	if !compact {
		lines = append(lines, mutedStyle.Render("ACTIONS"))
	}
	for i, item := range items {
		if i == 4 && !compact {
			lines = append(lines, mutedStyle.Render(strings.Repeat("─", max(8, labelW))))
		}
		detail := ""
		if item.detail != "" && detailBudget > 0 {
			if truncated := truncateLine(item.detail, detailBudget); truncated != "" {
				detail = "  " + truncated
			}
		}
		label := padCol(item.label, labelW)
		hint := "[" + item.hint + "]"
		if !item.enabled {
			lines = append(lines, mutedStyle.Render(menuCursorText(i == m.stateMenuCursor)+label+" "+hint+detail))
			continue
		}
		cursor := "  "
		if i == m.stateMenuCursor {
			cursor = cursorStyle.Render("> ")
		}
		row := cursor + label + " " + mutedStyle.Render(hint)
		if detail != "" {
			row += mutedStyle.Render(detail)
		}
		lines = append(lines, row)
	}
	return menuBoxStyle.Render(strings.Join(lines, "\n"))
}

func menuCursorText(selected bool) string {
	if selected {
		return "> "
	}
	return "  "
}

func overlayCentered(content, overlay string, width, height int) string {
	if width <= 0 || height <= 0 {
		return content
	}
	x := max(0, (width-lipgloss.Width(overlay))/2)
	y := max(0, (height-lipgloss.Height(overlay))/2)
	compositor := lipgloss.NewCompositor(
		lipgloss.NewLayer(content),
		lipgloss.NewLayer(overlay).X(x).Y(y).Z(1),
	)
	return compositor.Render()
}

func (m *Model) openStateRestoreConfirm() tea.Cmd {
	refs := m.snapshotRefs()
	if len(refs) == 0 {
		return nil
	}
	if m.stateCursor >= len(refs) {
		m.stateCursor = len(refs) - 1
	}
	ref := refs[m.stateCursor]
	m.restoreStack = ref.stack
	m.restorePath = ref.path
	return m.openStateConfirm("restore", "Restore "+ref.path+"? Existing ledger will be overwritten.", "Restore")
}

func (m *Model) openRecoverConfirm() tea.Cmd {
	return m.openStateConfirm("recover", "Recover state by importing live New Relic resources?", "Recover")
}

func (m *Model) openStateConfirm(action, title, affirmative string) tea.Cmd {
	m.previous = m.screen
	m.stateRestore = false
	m.confirmAction = action
	m.confirm = huh.NewForm(huh.NewGroup(
		huh.NewConfirm().
			Title(title).
			Affirmative(affirmative).
			Negative("Cancel").
			Value(&m.stateRestore),
	)).WithShowHelp(false)
	m.screen = screenStateConfirm
	return m.confirm.Init()
}

func (m *Model) updateStateConfirm(msg tea.Msg) (tea.Model, tea.Cmd) {
	updated, cmd := m.confirm.Update(msg)
	if form, ok := updated.(*huh.Form); ok {
		m.confirm = form
	}
	switch m.confirm.State {
	case huh.StateCompleted:
		if m.stateRestore {
			action := m.confirmAction
			m.confirm = nil
			m.stateRestore = false
			m.confirmAction = ""
			m.screen = screenState
			switch action {
			case "recover":
				if m.approval != nil {
					m.approval.ConfirmFor("recover", m.planeName(), m.selectedStacks())
				}
				return m, m.withBusy("recovering state", m.recoverStateCmd())
			case "backup":
				return m, m.withBusy("backing up", m.backupStateCmd())
			case "clear":
				return m, m.withBusy("clearing session", m.clearStateCmd())
			case "refresh":
				return m, m.withBusy("refreshing session", m.startRefresh())
			}
			return m, m.withBusy("restoring snapshot", m.restoreStateCmd())
		}
		m.cancelStateConfirm()
	case huh.StateAborted:
		m.cancelStateConfirm()
	}
	return m, cmd
}

func (m *Model) cancelStateConfirm() {
	m.screen = screenState
	m.stateMenuOpen = false
	m.confirm = nil
	m.stateRestore = false
	m.confirmAction = ""
	m.restorePath = ""
	m.restoreStack = ""
}

func (m *Model) updateCheck(message checkMsg) (tea.Model, tea.Cmd) {
	if message.gen != 0 && message.gen != m.checkGen {
		return m, nil
	}
	m.clearBusy()
	if message.err != nil {
		m.checkErr = message.err.Error()
		m.screen = screenCheck
		return m, nil
	}
	m.checkErr = ""
	m.account = message.account
	m.serial = message.serial
	m.preflightNotes = message.notes
	if message.needsToken {
		m.token = ""
		m.form = huh.NewForm(huh.NewGroup(
			huh.NewInput().
				Title("MFA code for " + mfaUser(m.serial)).
				Prompt("> ").
				EchoMode(huh.EchoModePassword).
				Validate(huh.ValidateLength(6, 6)).
				Value(&m.token),
		)).WithShowHelp(false)
		m.screen = screenMFA
		return m, m.form.Init()
	}
	if m.refreshPending {
		m.refreshPending = false
		m.screen = screenState
		cmd := m.withBusy("refreshing session", m.refreshStateCmd())
		m.token = ""
		return m, cmd
	}
	m.token = ""
	m.screen = screenVerb
	m.cursor = 0
	return m, nil
}

func (m *Model) updateKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	key := msg.Key().Code
	switch {
	case msg.String() == "ctrl+c":
		m.cancelInFlightRun()
		return m, tea.Quit
	case key == 'q':
		return m, m.confirmQuit()
	case key == tea.KeyEsc:
		m.back()
		return m, nil
	}

	switch m.screen {
	case screenPlane:
		switch key {
		case tea.KeyUp:
			m.move(-1, len(m.planesList()))
		case tea.KeyDown:
			m.move(1, len(m.planesList()))
		case tea.KeyEnter:
			m.plane = m.cursor
			m.selected = map[string]bool{}
			m.manual = map[string]bool{}
			m.screen = screenStacks
			m.cursor = 0
			m.refreshVisible()
		}
	case screenStacks:
		switch key {
		case tea.KeyUp:
			m.move(-1, len(m.visible))
		case tea.KeyDown:
			m.move(1, len(m.visible))
		case tea.KeySpace:
			if len(m.visible) == 0 {
				return m, nil
			}
			m.toggle(m.visible[m.cursor].ID)
		case tea.KeyEnter:
			if len(m.selected) > 0 {
				m.screen = screenCheck
				return m, m.withBusy("checking sessions", m.checkCmd())
			}
		}
	case screenVerb:
		switch key {
		case 's':
			m.screen = screenState
			return m, m.withBusy("loading state", m.stateStatusCmd())
		case tea.KeyUp:
			m.move(-1, len(verbs))
		case tea.KeyDown:
			m.move(1, len(verbs))
		case tea.KeyEnter:
			m.verb = m.cursor
			if verbs[m.verb] == "apply" && m.needsApplyConfirmation() {
				return m, m.openApplyConfirm()
			}
			if verbs[m.verb] == "destroy" {
				if m.needsDestroyOptions() {
					return m, m.openDestroyOptions()
				}
				if m.approval != nil {
					return m, m.openApplyConfirm()
				}
			}
			return m, m.startRun()
		}
	case screenState:
		if m.busy && key != tea.KeyUp && key != tea.KeyDown {
			return m, nil
		}
		switch key {
		case tea.KeyUp:
			if refs := m.snapshotRefs(); len(refs) > 0 {
				m.stateCursor = (m.stateCursor - 1 + len(refs)) % len(refs)
				m.followCursor = true
			}
		case tea.KeyDown:
			if refs := m.snapshotRefs(); len(refs) > 0 {
				m.stateCursor = (m.stateCursor + 1) % len(refs)
				m.followCursor = true
			}
		case 'x':
			m.openStateMenu()
		}
	case screenRun:
		switch key {
		case tea.KeyUp:
			m.vp.ScrollUp(1)
		case tea.KeyDown:
			m.vp.ScrollDown(1)
		case tea.KeyEnter:
			if m.finished {
				m.screen = screenStacks
				m.cursor = 0
			}
		}
	}
	return m, nil
}

func (m *Model) toggle(id string) {
	if m.selected[id] {
		delete(m.selected, id)
		delete(m.manual, id)
		return
	}
	m.selected[id] = true
	m.manual[id] = true
	for _, dependency := range m.graph.Expand([]string{id}) {
		if dependency == id {
			continue
		}
		if dep, ok := m.component(dependency); ok {
			if len(dep.Planes) > 0 && !slices.Contains(dep.Planes, m.planeName()) {
				continue
			}
			m.selected[dependency] = true
			m.manual[dependency] = false
		}
	}
}

func (m *Model) stackByName(name string) (manifest.Stack, bool) {
	for _, stack := range m.manifest.Stacks {
		if stack.Name == name {
			return stack, true
		}
	}
	return manifest.Stack{}, false
}

func (m *Model) component(id string) (manifest.Component, bool) {
	for _, item := range m.manifest.Components {
		if item.ID == id {
			return item, true
		}
	}
	return manifest.Component{}, false
}

func (m *Model) move(delta, size int) {
	if size == 0 {
		return
	}
	m.cursor = (m.cursor + delta + size) % size
	m.followCursor = true
}

func (m *Model) back() {
	switch m.screen {
	case screenStacks:
		m.screen = screenPlane
	case screenApplyConfirm:
		m.cancelApplyConfirm()
	case screenStateConfirm:
		m.cancelStateConfirm()
	case screenState:
		m.stateGen++
		m.stateMenuOpen = false
		m.screen = screenVerb
		m.cursor = m.verb
	case screenDestroyOptions:
		m.form = nil
		m.screen = screenVerb
		m.cursor = m.verb
	case screenMFA:
		m.refreshPending = false
		m.token = ""
		m.form = nil
		m.screen = screenStacks
		m.cursor = 0
		m.refreshVisible()
	case screenCheck:
		m.checkGen++
		m.screen = screenStacks
		m.cursor = 0
		m.refreshVisible()
	case screenVerb:
		m.screen = screenStacks
		m.cursor = 0
		m.refreshVisible()
	case screenRun:
		m.cancelInFlightRun()
		m.finished = false
		m.screen = screenStacks
		m.cursor = 0
		m.refreshVisible()
	}
}

func (m *Model) refreshVisible() {
	plane := m.planeName()
	m.visible = nil
	for _, item := range m.manifest.Components {
		if len(item.Planes) == 0 || slices.Contains(item.Planes, plane) {
			m.visible = append(m.visible, item)
		}
	}
}

func (m *Model) selectedComponents() []manifest.Component {
	out := make([]manifest.Component, 0, len(m.selected))
	for _, item := range m.manifest.Components {
		if m.selected[item.ID] {
			out = append(out, item)
		}
	}
	return out
}

func (m *Model) selectedStacks() []manifest.Stack {
	stacks := make([]manifest.Stack, 0, len(m.selected))
	seen := map[string]bool{}
	for _, item := range m.manifest.Stacks {
		for _, selected := range m.selectedComponents() {
			if item.Name == selected.Stack && !seen[item.Name] {
				seen[item.Name] = true
				stacks = append(stacks, item)
			}
		}
	}
	return stacks
}

func (m *Model) checkCmd() tea.Cmd {
	m.checkGen++
	m.checkErr = ""
	gen := m.checkGen
	stacks, plane, carrier, preflight := m.selectedStacks(), m.planeName(), m.carrier, m.preflight
	account := m.account
	clearFirst := m.refreshClear
	m.refreshClear = false
	ctx := m.baseCtx()
	return func() tea.Msg {
		if carrier == nil {
			return checkMsg{gen: gen, err: fmt.Errorf("carrier is not wired")}
		}
		if clearFirst && carrier != nil {
			if _, err := carrier.Clear(ctx, stacks, plane, account); err != nil {
				return checkMsg{gen: gen, err: err}
			}
		}
		account, serial, needsToken, err := carrier.Check(ctx, stacks, plane)
		if err != nil {
			return checkMsg{gen: gen, err: err}
		}
		var notes []string
		if preflight != nil {
			notes, err = preflight.Check(ctx, stacks, plane, account)
			if err != nil {
				return checkMsg{gen: gen, err: err}
			}
		}
		return checkMsg{gen: gen, account: account, serial: serial, needsToken: needsToken, notes: notes}
	}
}

func (m *Model) prepareRun() {
	plane := m.planeName()
	m.runItems = nil
	for _, component := range m.selectedComponents() {
		if len(component.Planes) > 0 && !slices.Contains(component.Planes, plane) {
			continue
		}
		m.runItems = append(m.runItems, runItem{
			id: component.ID, label: component.Label, layer: component.Layer, stack: component.Stack, status: "pending",
		})
	}
	m.phases = nil
	m.phaseDrop = m.destroyOptions.DropSeeder
	m.phasePurge = m.destroyOptions.PurgeState
	seen := map[string]bool{}
	for _, item := range m.runItems {
		if seen[item.stack] {
			continue
		}
		seen[item.stack] = true
		phase := stackPhase{stack: item.stack, slug: item.stack, seeder: "pending", state: "pending"}
		if st, ok := m.stackByName(item.stack); ok {
			phase.slug = st.Slug
			phase.role = st.SeederRole
			// Carrier Prepare runs before the first engine event;
			// show the seeder working instead of a frozen pending.
			if plane != "dev" && phase.role != "" {
				phase.seeder = "running"
				phase.seederDetail = "working…"
			}
		}
		m.phases = append(m.phases, phase)
	}
	m.done = 0
	m.total = len(m.runItems)
	m.spin = spinner.New(spinner.WithSpinner(spinner.Dot))
	m.bar = m.newBar()
}

func (m *Model) waitForEventGen(gen int) tea.Cmd {
	events := m.events
	if events == nil {
		return nil
	}
	ctx := m.runCtx
	if ctx == nil {
		ctx = m.baseCtx()
	}
	return func() tea.Msg {
		select {
		case event := <-events:
			return event
		case <-ctx.Done():
			return nil
		}
	}
}

// awaitingStart reports whether no engine start event has landed yet
// (all rows still pending), while pre-run preparation may be in flight.
func (m *Model) awaitingStart() bool {
	for _, item := range m.runItems {
		if item.status != "pending" {
			return false
		}
	}
	return len(m.runItems) > 0
}

func (m *Model) phaseForComponent(id string) *stackPhase {
	for _, item := range m.runItems {
		if item.id != id {
			continue
		}
		for i := range m.phases {
			if m.phases[i].stack == item.stack {
				return &m.phases[i]
			}
		}
	}
	return nil
}

func (m *Model) phaseStart(id string) {
	p := m.phaseForComponent(id)
	if p == nil {
		return
	}
	verb := verbs[m.verb]
	if verb == "destroy" {
		if m.phaseDrop {
			p.seeder = "running"
			p.seederDetail = "working…"
		}
	} else {
		p.seeder = "done"
		p.seederDetail = "session ready"
	}
	// State transitions arrive as engine phase events (see
	// updateProgress), not from component start/done.
}

func (m *Model) applyPhaseDone(result engine.Result) {
	p := m.phaseForComponent(result.Component)
	if p == nil {
		return
	}
	verb := verbs[m.verb]
	if verb == "destroy" {
		if m.phaseDrop {
			switch {
			case result.Cleanup.DropSeeder == "already gone":
				p.seeder = "skipped"
				p.seederDetail = "already gone"
			case result.Cleanup.DropSeeder == "ok":
				p.seeder = "done"
				p.seederDetail = "dropped"
			case result.Cleanup.DropSeeder != "":
				p.seeder = "failed"
				p.seederDetail = "drop failed: " + errorSummary(result.Cleanup.DropSeeder)
			default:
				p.seeder = "skipped"
				p.seederDetail = "not attempted"
			}
		} else {
			p.seeder = "skipped"
			p.seederDetail = "kept"
		}
	} else {
		p.seeder = "done"
		p.seederDetail = "session ready"
	}
	switch {
	case verb == "destroy":
		if m.phasePurge {
			switch {
			case result.Cleanup.Purge == "ok" && result.StateAlreadyGone:
				p.state = "skipped"
				p.stateDetail = purgeDetail(result)
			case result.Cleanup.Purge == "ok":
				p.state = "done"
				p.stateDetail = purgeDetail(result)
			case result.Cleanup.Purge != "":
				p.state = "failed"
				p.stateDetail = "not purged: " + errorSummary(result.Cleanup.Purge)
			default:
				p.state = "skipped"
				p.stateDetail = "not attempted"
			}
		} else {
			p.state = "skipped"
			p.stateDetail = "kept"
		}
	}
	// Apply/plan state transitions come from engine phase events, so a
	// fast compose unit finishing never ticks its stack's state.
}

func purgeDetail(result engine.Result) string {
	detail := "purged"
	if result.StateAlreadyGone {
		detail = "already gone"
	}
	if result.PurgedVersions > 1 {
		detail += fmt.Sprintf(" · %d versions removed", result.PurgedVersions)
	}
	if result.LocalSnapshotsRemoved > 0 {
		noun := "local snapshots removed"
		if result.LocalSnapshotsRemoved == 1 {
			noun = "local snapshot removed"
		}
		detail += fmt.Sprintf(" · %d %s", result.LocalSnapshotsRemoved, noun)
	}
	return detail
}

func isPhaseNote(note string) bool {
	if strings.HasPrefix(note, "removed ") && strings.Contains(note, "local snapshots") {
		return true
	}
	if strings.HasPrefix(note, "seeder role ") && strings.HasSuffix(note, " already gone") {
		return true
	}
	for _, prefix := range []string{
		"purged state bucket ",
		"note: state bucket ",
		"dropped seeder role ",
		"note: seeder role ",
	} {
		if strings.HasPrefix(note, prefix) {
			return true
		}
	}
	return false
}

func (m *Model) failOpenPhases() {
	for i := range m.phases {
		if m.phases[i].seeder == "pending" || m.phases[i].seeder == "running" {
			m.phases[i].seeder = "failed"
			m.phases[i].seederDetail = "failed"
		}
		if m.phases[i].state == "pending" || m.phases[i].state == "running" {
			m.phases[i].state = "failed"
			m.phases[i].stateDetail = "failed"
		}
	}
}

func (m *Model) phaseIndicator(status string) string {
	switch status {
	case "running":
		return m.spin.View()
	case "done":
		return selectedStyle.Render("✓")
	case "failed":
		return errorStyle.Render("✗")
	case "skipped":
		return mutedStyle.Render("⊘")
	}
	return "  "
}

func (m *Model) renderPhases() string {
	var b strings.Builder
	hasSeeders := false
	var names []string
	for _, p := range m.phases {
		if p.role != "" {
			hasSeeders = true
			names = append(names, p.role)
		}
		names = append(names, p.slug)
	}
	col := m.labelCol(longestRunes(names))
	detailBudget := max(8, m.textWidth()-col-4)
	if hasSeeders {
		fmt.Fprintf(&b, "%s\n", mutedStyle.Render("SEEDERS"))
		for _, p := range m.phases {
			if p.role == "" {
				continue
			}
			detail := p.seederDetail
			if detail == "" {
				detail = p.seeder
			}
			fmt.Fprintf(&b, "%s %s %s\n", m.phaseIndicator(p.seeder), padCol(p.role, col), m.fitBudget(detail, detailBudget))
		}
	}
	if len(m.phases) > 0 {
		fmt.Fprintf(&b, "%s\n", mutedStyle.Render("STATES"))
		for _, p := range m.phases {
			detail := p.stateDetail
			if detail == "" {
				detail = p.state
			}
			fmt.Fprintf(&b, "%s %s %s\n", m.phaseIndicator(p.state), padCol(p.slug, col), m.fitBudget(detail, detailBudget))
		}
	}
	return b.String()
}

func (m *Model) updateProgress(event engine.Event) (tea.Model, tea.Cmd) {
	switch event.Type {
	case "start":
		for _, id := range event.Components {
			m.setStatus(id, "running")
			m.phaseStart(id)
		}
		return m, m.waitForEventGen(event.Gen)
	case "output":
		m.setLine(event.Component, event.Line)
		return m, m.waitForEventGen(event.Gen)
	case "phase":
		if p := m.phaseForComponent(event.Component); p != nil {
			if event.Line == "working…" {
				p.state = "running"
				p.stateDetail = event.Line
			} else {
				p.state = "done"
				p.stateDetail = event.Line
			}
		}
		return m, m.waitForEventGen(event.Gen)
	case "done":
		m.setStatus(event.Result.Component, resultStatus(event.Result))
		m.setDetail(event.Result.Component, event.Result.Detail)
		m.setNotes(event.Result.Component, event.Result.Notes)
		m.setVerification(event.Result.Component, event.Result.Verification)
		m.setError(event.Result.Component, event.Result)
		m.applyPhaseDone(event.Result)
		m.done++
		return m, tea.Batch(m.waitForEventGen(event.Gen), m.bar.SetPercent(m.progressPercent()))
	case "complete":
		if m.cancelRun != nil {
			m.cancelRun()
			m.cancelRun = nil
		}
		m.clearBusy()
		m.token = ""
		m.results = event.Results
		m.runErr = event.Err
		m.running = false
		m.finished = true
		m.mergeResults(event.Results)
		m.failOpenPhases()
		return m, nil
	}
	return m, m.waitForEventGen(event.Gen)
}

// mergeResults folds final run results into the run rows and recounts
// progress from row states, so both completion paths (direct result
// message and progress-channel complete event) converge on one truth.
func (m *Model) mergeResults(results []engine.Result) {
	for _, result := range results {
		m.setStatus(result.Component, resultStatus(result))
		m.setDetail(result.Component, result.Detail)
		m.setNotes(result.Component, result.Notes)
		m.setVerification(result.Component, result.Verification)
		m.setError(result.Component, result)
		m.applyPhaseDone(result)
	}
	// A finished run must never leave rows pending: an early failure
	// (e.g. session preparation) produces no per-component results.
	for i := range m.runItems {
		if m.runItems[i].status != "pending" && m.runItems[i].status != "running" {
			continue
		}
		m.runItems[i].status = "failed"
		if m.runItems[i].detail == "" {
			if m.runErr != nil {
				m.runItems[i].detail = errorSummary(m.runErr.Error())
			} else {
				m.runItems[i].detail = "run finished without a result for this component"
			}
		}
	}
	m.done = 0
	for _, item := range m.runItems {
		if item.status != "pending" && item.status != "running" {
			m.done++
		}
	}
}

func (m *Model) setStatus(id, status string) {
	for i := range m.runItems {
		if m.runItems[i].id == id {
			m.runItems[i].status = status
		}
	}
}

func (m *Model) setLine(id, line string) {
	for i := range m.runItems {
		if m.runItems[i].id == id {
			m.runItems[i].line = line
		}
	}
}

func (m *Model) setDetail(id, detail string) {
	for i := range m.runItems {
		if m.runItems[i].id == id {
			m.runItems[i].detail = detail
		}
	}
}

func (m *Model) setError(id string, result engine.Result) {
	if resultStatus(result) != "failed" {
		return
	}
	for i := range m.runItems {
		if m.runItems[i].id == id {
			m.runItems[i].errText = statusError(result)
		}
	}
}

func errorLines(text string) []string {
	var lines []string
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "error: "))
		if line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

func (m *Model) setVerification(id string, rows []secretsverify.Row) {
	for i := range m.runItems {
		if m.runItems[i].id == id {
			m.runItems[i].verification = rows
		}
	}
}

func (m *Model) setNotes(id string, notes []string) {
	for i := range m.runItems {
		if m.runItems[i].id == id {
			m.runItems[i].notes = append([]string(nil), notes...)
		}
	}
}

func resultStatus(result engine.Result) string {
	if result.Status == "failed" || result.Err != nil || result.Driver.ExitCode != 0 {
		return "failed"
	}
	if result.Status == "skipped" {
		return "skipped"
	}
	return "done"
}

func (m *Model) runCmdFor(gen int, ctx context.Context, prevDone, done chan struct{}) tea.Cmd {
	selected, plane, verb := m.selectedComponents(), m.planeName(), verbs[m.verb]
	selected = slices.DeleteFunc(slices.Clone(selected), func(component manifest.Component) bool {
		return len(component.Planes) > 0 && !slices.Contains(component.Planes, plane)
	})
	stacks, runner, carrier, stateOps := m.selectedStacks(), m.runner, m.carrier, m.state
	account, serial, token := m.account, m.serial, m.token
	runOpts := engine.RunOptions{Destroy: m.destroyOptions}
	m.destroyOptions = engine.DestroyOptions{}
	events := m.events
	sendComplete := func(event engine.Event) {
		if events == nil {
			return
		}
		select {
		case events <- event:
		case <-ctx.Done():
		}
	}
	fail := func(err error) tea.Msg {
		if events == nil {
			return runResultMsg{err: err, gen: gen}
		}
		sendComplete(engine.Event{Type: "complete", Err: err, Gen: gen})
		return nil
	}
	return func() tea.Msg {
		defer close(done)
		// Single-flight: never overlap two engine runs on the shared
		// Runner; a superseding run waits for the previous one to unwind.
		if prevDone != nil {
			select {
			case <-prevDone:
			case <-ctx.Done():
				return nil
			}
		}
		if carrier == nil {
			return fail(fmt.Errorf("carrier is not wired"))
		}
		if runner == nil {
			return fail(fmt.Errorf("runner is not wired"))
		}
		runPrepare := func(fn func(context.Context, []manifest.Stack, string, string, string, string) error, list []manifest.Stack) error {
			if len(list) == 0 {
				return nil
			}
			prepareCtx, cancelPrepare := context.WithTimeout(ctx, prepareTimeout)
			defer cancelPrepare()
			return fn(prepareCtx, list, plane, account, serial, token)
		}
		// A destroy with no ledger needs no session: preparing would
		// recreate seeder roles only for cleanup to drop them again.
		// A stack whose ledger cannot be verified gets a session-only
		// prepare instead of converging a role: it assumes an existing
		// role and creates nothing, and the engine re-probes the
		// ledger before deciding whether terraform destroy can run.
		if verb == "destroy" {
			var presentStacks, unknownStacks []manifest.Stack
			if stateOps != nil {
				// Bound the pre-pass: on a fresh emulator the status
				// reads can stall.
				statusCtx, cancelStatus := context.WithTimeout(ctx, 10*time.Second)
				views, perr := stateOps.StateStatus(statusCtx, plane, account, stacks)
				cancelStatus()
				if perr == nil {
					byName := make(map[string]engine.StackState, len(views))
					for _, view := range views {
						byName[view.Stack] = view
					}
					for _, s := range stacks {
						view, ok := byName[s.Name]
						switch {
						case !ok || view.Err != "":
							unknownStacks = append(unknownStacks, s)
						case view.LedgerPresent:
							presentStacks = append(presentStacks, s)
						}
					}
				} else {
					unknownStacks = append(unknownStacks, stacks...)
				}
			} else {
				unknownStacks = append(unknownStacks, stacks...)
			}
			if err := runPrepare(carrier.Prepare, presentStacks); err != nil {
				return fail(err)
			}
			if err := runPrepare(carrier.PrepareSessionOnly, unknownStacks); err != nil {
				return fail(err)
			}
		} else if len(stacks) > 0 {
			// A read-only plan on the emulator needs no converged
			// seeder session (static test credentials serve it);
			// converging one on a fresh emulator can stall the run.
			prepare := carrier.Prepare
			if plane == "floci" && verb == "plan" {
				prepare = carrier.PrepareSessionOnly
			}
			if err := runPrepare(prepare, stacks); err != nil {
				return fail(err)
			}
		}
		results, err := runner.Run(ctx, selected, plane, verb, account, runOpts)
		if events == nil {
			return runResultMsg{results: results, err: err, gen: gen}
		}
		sendComplete(engine.Event{Type: "complete", Results: results, Err: err, Gen: gen})
		return nil
	}
}

func (m *Model) View() tea.View {
	var b strings.Builder
	cursorLine := -1
	switch m.screen {
	case screenPlane:
		fmt.Fprintf(&b, "%s\n\n", titleStyle.Render("Select plane"))
		for i, plane := range m.planesList() {
			cursor := "  "
			if i == m.cursor {
				cursor = cursorStyle.Render("> ")
				cursorLine = 2 + i
			}
			marker := ""
			if i == m.plane {
				marker = selectedStyle.Render("selected")
			}
			fmt.Fprintf(&b, "%s%s %s\n", cursor, padCol(plane, 8), marker)
		}
	case screenStacks:
		fmt.Fprintf(&b, "%s\n\n", titleStyle.Render("Select components"))
		if len(m.visible) == 0 {
			fmt.Fprintf(&b, "%s\n", mutedStyle.Render("no components apply to plane "+m.planeName()))
		}
		stackCol := m.labelCol(longestRunes(func() []string {
			labels := make([]string, 0, len(m.visible))
			for _, item := range m.visible {
				labels = append(labels, item.Label)
			}
			return labels
		}()))
		lastLayer := ""
		lineIdx := 2
		for i, item := range m.visible {
			if item.Layer != lastLayer {
				fmt.Fprintf(&b, "%s\n", mutedStyle.Render(strings.ToUpper(item.Layer)))
				lastLayer = item.Layer
				lineIdx++
			}
			cursor := "  "
			if i == m.cursor {
				cursor = cursorStyle.Render("> ")
				cursorLine = lineIdx
			}
			lineIdx++
			box := "[ ]"
			if m.selected[item.ID] {
				box = selectedStyle.Render("[x]")
			}
			dep := ""
			if d := m.dependencyMarker(item.ID); d != "" {
				dep = mutedStyle.Render(" " + d)
			}
			fmt.Fprintf(&b, "%s%s %s %s%s\n", cursor, box, padCol(item.Label, stackCol), m.fitBudget(item.ID+dep, max(8, m.textWidth()-stackCol-8)), "")
		}
	case screenCheck:
		fmt.Fprintf(&b, "%s\n\n", titleStyle.Render("Checking sessions"))
		if m.busy {
			b.WriteString(m.busyLine())
		}
		if m.checkErr != "" {
			for _, line := range leanErrorLines(m.checkErr, maxErrorLines) {
				fmt.Fprintf(&b, "%s\n", errorStyle.Render("✗ "+m.fitBudget(line, max(8, m.textWidth()-2))))
			}
		}
		fmt.Fprintf(&b, "%s\n", mutedStyle.Render(fmt.Sprintf("%d component(s) selected", len(m.selected))))
	case screenMFA:
		fmt.Fprintf(&b, "%s\n\n", titleStyle.Render("Enter MFA code"))
		if m.form != nil {
			b.WriteString(m.form.View())
			b.WriteString("\n")
		} else {
			fmt.Fprintf(&b, "%s\n", mutedStyle.Render(m.fit("No MFA prompt is available right now — esc to go back.")))
		}
	case screenVerb:
		fmt.Fprintf(&b, "%s\n\n", titleStyle.Render("Select action"))
		shownNotes, hiddenNotes := leanNotes(m.preflightNotes, maxNotesShown)
		for _, note := range shownNotes {
			fmt.Fprintf(&b, "%s\n", mutedStyle.Render(m.fit(note)))
		}
		noteLines := len(shownNotes)
		if hiddenNotes > 0 {
			fmt.Fprintf(&b, "%s\n", mutedStyle.Render(fmt.Sprintf("+%d more notes", hiddenNotes)))
			noteLines++
		}
		if len(shownNotes) > 0 {
			b.WriteString("\n")
			noteLines++
		}
		for i, verb := range verbs {
			cursor := "  "
			if i == m.cursor {
				cursor = cursorStyle.Render("> ")
				cursorLine = 2 + noteLines + i
			}
			fmt.Fprintf(&b, "%s%s\n", cursor, verb)
		}
	case screenRun:
		verb := verbs[m.verb]
		if verb != "" {
			verb = strings.ToUpper(verb[:1]) + verb[1:]
		}
		fmt.Fprintf(&b, "%s\n\n", titleStyle.Render(fmt.Sprintf("%s on %s", verb, m.planeName())))
		if m.busy && !m.finished && m.awaitingStart() {
			b.WriteString(m.busyLine())
		}
		runLabels := make([]string, 0, len(m.runItems))
		for _, item := range m.runItems {
			runLabels = append(runLabels, item.label)
		}
		runCol := m.labelCol(longestRunes(runLabels))
		lastLayer := ""
		shownErr := map[string]bool{}
		for _, item := range m.runItems {
			if item.layer != lastLayer {
				fmt.Fprintf(&b, "%s\n", mutedStyle.Render(strings.ToUpper(item.layer)))
				lastLayer = item.layer
			}
			indicator := m.phaseIndicator(item.status)
			text := item.status
			if item.detail != "" {
				text = item.detail
			}
			if item.status == "running" && item.line != "" {
				text = item.line
			}
			textBudget := max(8, m.textWidth()-runCol-4)
			fmt.Fprintf(&b, "%s %s %s\n", indicator, padCol(item.label, runCol), m.fitBudget(text, textBudget))
			if item.errText != "" {
				errKey := item.stack + "\x00" + item.errText
				if !shownErr[errKey] {
					shownErr[errKey] = true
					for _, line := range leanErrorLines(item.errText, maxErrorLines) {
						fmt.Fprintf(&b, "      %s\n", errorStyle.Render("✗ "+m.fitBudget(line, max(8, m.textWidth()-8))))
					}
				}
			}
			var visibleNotes []string
			for _, note := range item.notes {
				if m.planeName() != "dev" && isPhaseNote(note) {
					continue
				}
				visibleNotes = append(visibleNotes, note)
			}
			shownNotes, hiddenNotes := leanNotes(visibleNotes, maxNotesShown)
			for _, note := range shownNotes {
				fmt.Fprintf(&b, "      %s\n", mutedStyle.Render(m.fitBudget(note, max(8, m.textWidth()-6))))
			}
			if hiddenNotes > 0 {
				fmt.Fprintf(&b, "      %s\n", mutedStyle.Render(fmt.Sprintf("+%d more notes", hiddenNotes)))
			}
			if len(item.verification) > 0 {
				b.WriteString(renderVerifyTables(item.verification, "      ", m.textWidth()))
			}
		}
		if m.planeName() != "dev" {
			b.WriteString(m.renderPhases())
		}
		fmt.Fprintf(&b, "\n%s  %d/%d\n", m.renderBar(), m.done, m.total)
		if m.finished {
			verb := strings.ToLower(verbs[m.verb])
			if m.runErr != nil {
				fmt.Fprintf(&b, "\n%s\n", errorStyle.Render(m.fit("Done — "+verb+" finished with errors: "+errorSummary(m.runErr.Error()))))
			} else {
				failedCount := 0
				for _, result := range m.results {
					if result.Status == "failed" || result.Err != nil || result.Driver.ExitCode != 0 {
						failedCount++
					}
				}
				if failedCount == 0 && len(m.results) > 0 {
					fmt.Fprintf(&b, "\n%s\n", selectedStyle.Render("Done — "+verb+" completed successfully."))
				} else if len(m.results) == 0 {
					fmt.Fprintf(&b, "\n%s\n", errorStyle.Render("Done — "+verb+" produced no results; nothing was run."))
				} else {
					fmt.Fprintf(&b, "\n%s\n", errorStyle.Render(fmt.Sprintf("Done — %s finished with errors (%d failed).", verb, failedCount)))
				}
			}
		}
	case screenState:
		fmt.Fprintf(&b, "%s\n\n", titleStyle.Render("State on "+m.planeName()))
		headerLines := 2
		if m.busy {
			b.WriteString(m.busyLine())
			headerLines++
		} else if len(m.stateView) == 0 && m.stateErr == "" {
			fmt.Fprintf(&b, "%s\n", mutedStyle.Render("no state loaded"))
			headerLines++
		}
		refIndex := 0
		lineIdx := headerLines
		for _, view := range m.stateView {
			var rendered string
			var localCursor int
			rendered, refIndex, localCursor = renderStackSnapshots(view, m.stateCursor, refIndex, m.textWidth())
			if localCursor >= 0 {
				cursorLine = lineIdx + localCursor
			}
			b.WriteString(rendered)
			lineIdx += strings.Count(rendered, "\n")
			if rows := m.stateVerify[view.Stack]; len(rows) > 0 {
				tables := renderVerifyTables(rows, "  ", m.textWidth())
				b.WriteString(tables)
				lineIdx += strings.Count(tables, "\n")
			}
		}
		if m.planeName() != "dev" {
			hasSeeders := false
			for _, view := range m.stateView {
				if view.SeederRole != "" {
					hasSeeders = true
					break
				}
			}
			if hasSeeders {
				b.WriteString("\n")
				fmt.Fprintf(&b, "%s\n", mutedStyle.Render("SEEDERS"))
				roleNames := make([]string, 0, len(m.stateView))
				for _, view := range m.stateView {
					if view.SeederRole != "" {
						roleNames = append(roleNames, view.SeederRole)
					}
				}
				roleCol := m.labelCol(longestRunes(roleNames))
				for _, view := range m.stateView {
					if view.SeederRole == "" {
						continue
					}
					indicator := mutedStyle.Render("⊘")
					text := "no session"
					if view.SessionCached {
						indicator = selectedStyle.Render("✓")
						text = "session cached"
					}
					fmt.Fprintf(&b, "  %s %s %s\n", indicator, padCol(view.SeederRole, roleCol), text)
				}
			}
		}
		if m.stateErr != "" {
			b.WriteString("\n")
			for _, line := range leanErrorLines(m.stateErr, maxErrorLines) {
				fmt.Fprintf(&b, "%s\n", errorStyle.Render("✗ "+m.fitBudget(line, max(8, m.textWidth()-2))))
			}
		}
		shownStateNotes, hiddenStateNotes := leanNotes(m.stateNotes, maxNotesShown)
		for _, note := range shownStateNotes {
			fmt.Fprintf(&b, "%s\n", mutedStyle.Render(m.fit(note)))
		}
		if hiddenStateNotes > 0 {
			fmt.Fprintf(&b, "%s\n", mutedStyle.Render(fmt.Sprintf("+%d more notes", hiddenStateNotes)))
		}
	case screenStateConfirm:
		action := m.confirmAction
		if action == "" {
			action = "restore"
		}
		fmt.Fprintf(&b, "%s\n\n", titleStyle.Render("Confirm "+action))
		if m.confirm != nil {
			b.WriteString(m.confirm.View())
			b.WriteString("\n")
		}
	case screenDestroyOptions:
		fmt.Fprintf(&b, "%s\n\n", titleStyle.Render("Destroy options"))
		if m.form != nil {
			b.WriteString(m.form.View())
			b.WriteString("\n")
		}
	case screenApplyConfirm:
		fmt.Fprintf(&b, "%s\n\n", titleStyle.Render("Confirm "+strings.ToLower(verbs[m.verb])))
		if m.confirm != nil {
			b.WriteString(m.confirm.View())
			b.WriteString("\n")
		}
	case screenQuit:
		if m.confirm != nil {
			b.WriteString(m.confirm.View())
			b.WriteString("\n")
		}
	}
	footer := m.footerText()
	if m.height > 0 {
		footer = m.fit(footer)
	}
	menuOpen := m.screen == screenState && m.stateMenuOpen
	var menu string
	if menuOpen {
		menu = m.renderStateMenu()
	}
	if m.height == 0 {
		if menuOpen {
			fmt.Fprintf(&b, "\n%s\n", menu)
		}
		fmt.Fprintf(&b, "\n%s", mutedStyle.Render(footer))
		return tea.NewView(b.String())
	}
	overlayFits := menuOpen && lipgloss.Height(menu) <= m.vp.Height() && lipgloss.Width(menu) <= m.vp.Width()
	if menuOpen && !overlayFits {
		fmt.Fprintf(&b, "\n%s\n", menu)
	}
	m.syncViewport(b.String(), cursorLine)
	content := m.vp.View()
	if overlayFits {
		content = overlayCentered(content, menu, m.vp.Width(), m.vp.Height())
	}
	view := tea.NewView(content + "\n" + mutedStyle.Render(footer))
	view.MouseMode = tea.MouseModeCellMotion
	return view
}

func (m *Model) syncViewport(body string, cursorLine int) {
	wasBottom := m.vp.AtBottom()
	changed := !m.hasSynced || m.viewScreen != m.screen
	m.vp.SetContent(body)
	switch {
	case changed && m.screen == screenRun:
		m.vp.GotoBottom()
	case changed:
		m.vp.GotoTop()
		if cursorLine >= 0 {
			m.ensureCursorVisible(body, cursorLine)
		}
	case m.followCursor && cursorLine >= 0:
		m.ensureCursorVisible(body, cursorLine)
	case wasBottom:
		m.vp.GotoBottom()
	}
	m.followCursor = false
	m.viewScreen = m.screen
	m.hasSynced = true
}

func (m *Model) ensureCursorVisible(body string, logical int) {
	visual := visualLine(strings.Split(body, "\n"), logical, m.vp.Width())
	height := m.vp.Height()
	if height <= 0 {
		return
	}
	offset := m.vp.YOffset()
	switch {
	case visual < offset:
		m.vp.SetYOffset(visual)
	case visual >= offset+height:
		m.vp.SetYOffset(visual - height + 1)
	}
}

func visualLine(lines []string, logical, width int) int {
	if width <= 0 || logical < 0 {
		return logical
	}
	offset := 0
	for i := 0; i < logical && i < len(lines); i++ {
		rows := (lipgloss.Width(lines[i]) + width - 1) / width
		offset += max(1, rows)
	}
	return offset
}

func statusError(result engine.Result) string {
	if result.Err != nil {
		return result.Err.Error()
	}
	if result.Driver.Stderr != "" {
		return driver.StderrTail(result.Driver.Stderr)
	}
	return fmt.Sprintf("exit code %d", result.Driver.ExitCode)
}

func (m *Model) dependencyMarker(id string) string {
	componentItem, ok := m.component(id)
	if !ok || !m.selected[id] || componentItem.Layer != "deployment" {
		return ""
	}
	deps := m.graph.Dependencies(componentItem)
	if len(deps) == 0 {
		return ""
	}
	allSelected := true
	for _, dependency := range deps {
		if !m.selected[dependency] {
			allSelected = false
			break
		}
	}
	if allSelected && m.manual[id] {
		shown := deps
		suffix := ""
		if len(shown) > 3 {
			suffix = fmt.Sprintf(" +%d", len(shown)-3)
			shown = shown[:3]
		}
		return "[deps: " + strings.Join(shown, ", ") + suffix + "]"
	}
	return ""
}

func (m *Model) Screen() string {
	return screenNames[m.screen]
}

func (m *Model) Plane() string {
	return m.planeName()
}

func (m *Model) Selection() []string {
	ids := make([]string, 0, len(m.selected))
	for id := range m.selected {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids
}

func (m *Model) Results() []engine.Result {
	return m.results
}

func (m *Model) Token() string {
	return m.token
}
