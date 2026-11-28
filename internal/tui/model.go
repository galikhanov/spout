// Package tui is Spout's full-screen UI: one Bubble Tea program that shows
// every List, Detail and Alert of a chain and runs the commands in between.
package tui

import (
	"context"
	"fmt"
	"time"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"

	"spout/internal/spout"
)

const (
	// spinnerDelay keeps fast commands from flashing a spinner.
	spinnerDelay = 150 * time.Millisecond
	spinnerFrame = 80 * time.Millisecond
	toastTTL     = 3 * time.Second

	// ExitBack is the exit status when the user leaves with Esc or Ctrl-C.
	ExitBack = 130
)

type viewKind int

const (
	listView viewKind = iota
	detailView
	alertView
)

// step is one view on the navigation stack, with the state it is restored to
// when the user comes back to it.
type step struct {
	title string
	// command and args produced this view, so it can be run again after a
	// `return` final command. An empty command means the root List.
	command string
	args    []string
	// actions marks an ActionPanel or Alert, which `return` skips.
	actions bool
	kind    viewKind

	items     []spout.Item
	search    string
	searchPos int
	matches   []match
	cursor    int
	offset    int
	// picked is the Item last run from this List, found again by identity
	// when the List re-runs.
	picked *spout.Item

	text     string
	exitCode int
	scroll   int

	confirm spout.Item
}

// runKind says what happens when a run finishes.
type runKind int

const (
	// pushRun runs a picked Item and pushes its result.
	pushRun runKind = iota
	// rerunRun runs the top List's command again after a `return` final
	// command and shows that command's message as a Toast.
	rerunRun
)

type running struct {
	id      int
	kind    runKind
	name    string
	cancel  context.CancelFunc
	spinner bool
	picked  spout.Item
	message string
}

type (
	runDoneMsg struct {
		id  int
		out spout.Outcome
	}
	spinnerShowMsg  struct{ id int }
	spinnerTickMsg  struct{ id int }
	toastExpiredMsg struct{ id int }
)

// Executor runs a command; it is spout.Execute bound to a registry.
type Executor func(ctx context.Context, name string, args []string) spout.Outcome

// Model is the Bubble Tea model for a whole Spout session.
type Model struct {
	reg           *spout.Registry
	execute       Executor
	stack         []*step
	input         textinput.Model
	width         int
	height        int
	startWarnings []string

	// What the terminal reported about itself: whether its background is
	// dark, how many colours it shows, and whether it measures text by
	// grapheme clusters (Unicode core mode, 2027).
	dark      bool
	profile   colorprofile.Profile
	graphemes bool

	run       *running
	nextRunID int
	frame     int

	toast   string
	toastID int

	// after delivers msg once d has passed. Tests replace it to control time.
	after func(d time.Duration, msg tea.Msg) tea.Cmd

	exitCode int
	message  string
}

// New returns a Model whose root List holds the start commands of reg. dir is
// only used to explain where start commands go when there are none.
func New(reg *spout.Registry, dir string) *Model {
	in := textinput.New()
	in.Prompt = ""
	in.SetVirtualCursor(false)
	in.Focus()
	m := &Model{
		reg: reg,
		execute: func(ctx context.Context, name string, args []string) spout.Outcome {
			return spout.Execute(ctx, reg, name, args)
		},
		input:         in,
		width:         80,
		height:        24,
		startWarnings: reg.Warnings,
		dark:          true,
		profile:       colorprofile.TrueColor,
		after: func(d time.Duration, msg tea.Msg) tea.Cmd {
			return tea.Tick(d, func(time.Time) tea.Msg { return msg })
		},
		exitCode: ExitBack,
	}
	m.stack = []*step{rootStep(reg, dir)}
	m.enter()
	return m
}

// ExitCode is the status Spout exits with once the program has ended.
func (m *Model) ExitCode() int { return m.exitCode }

// Message is the result message of a `hide` final command, printed once the
// program has ended. It is empty when there is none.
func (m *Model) Message() string { return m.message }

func rootStep(reg *spout.Registry, dir string) *step {
	starts := reg.StartCommands()
	if len(starts) == 0 {
		return &step{title: "Spout", kind: detailView, exitCode: 1,
			text: fmt.Sprintf("No start commands in %s.\n\nAdd a command folder there whose main file has a line containing @spout.start.", dir)}
	}
	items := make([]spout.Item, len(starts))
	for i, c := range starts {
		items[i] = spout.Item{Command: c.Name, Title: c.Title}
	}
	s := &step{title: "Spout", kind: listView, items: items}
	s.matches = filter(items, "")
	return s
}

// newStep turns the outcome of running command into a view titled title.
func (m *Model) newStep(title, command string, args []string, out spout.Outcome) *step {
	s := &step{title: title, command: command, args: args, actions: m.reg.IsActions(command)}
	switch out.Kind {
	case spout.ShowList:
		s.kind = listView
		s.items = out.Items
		s.matches = filter(s.items, "")
	case spout.ShowAlert:
		s.kind = alertView
		s.confirm = out.Confirm
	default:
		s.kind = detailView
		s.text = out.Text
		s.exitCode = out.ExitCode
	}
	return s
}

func (m *Model) top() *step { return m.stack[len(m.stack)-1] }

// enter loads the top view's saved search text into the search bar.
func (m *Model) enter() {
	t := m.top()
	m.input.SetValue(t.search)
	m.input.SetCursor(t.searchPos)
	m.ensureVisible()
}

// leave saves the search bar into the top view before another view covers it.
func (m *Model) leave() {
	t := m.top()
	t.search = m.input.Value()
	t.searchPos = m.input.Position()
}

func (m *Model) Init() tea.Cmd { return tea.RequestBackgroundColor }

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.input.SetWidth(max(1, m.width))
		m.ensureVisible()
		return m, nil
	case runDoneMsg:
		if m.run == nil || msg.id != m.run.id {
			return m, nil
		}
		r := m.run
		m.run = nil
		r.cancel()
		return m, m.finish(r, msg.out)
	case spinnerShowMsg:
		if m.run != nil && m.run.id == msg.id {
			m.run.spinner = true
			return m, m.after(spinnerFrame, spinnerTickMsg{msg.id})
		}
		return m, nil
	case spinnerTickMsg:
		if m.run != nil && m.run.id == msg.id {
			m.frame++
			return m, m.after(spinnerFrame, spinnerTickMsg{msg.id})
		}
		return m, nil
	case toastExpiredMsg:
		if msg.id == m.toastID {
			m.toast = ""
		}
		return m, nil
	case tea.BackgroundColorMsg:
		m.dark = msg.IsDark()
		return m, nil
	case tea.ColorProfileMsg:
		m.profile = msg.Profile
		return m, nil
	case tea.ModeReportMsg:
		// Bubble Tea switches its renderer to grapheme widths on any answer
		// but "not recognised", so the views measure the same way.
		if msg.Mode == ansi.ModeUnicodeCore {
			m.graphemes = msg.Value == ansi.ModeSet || msg.Value == ansi.ModeReset || msg.Value == ansi.ModePermanentlySet
		}
		return m, nil
	case tea.KeyPressMsg:
		return m, m.key(msg)
	}
	return m, nil
}

func (m *Model) key(msg tea.KeyPressMsg) tea.Cmd {
	k := msg.String()
	if k == "ctrl+c" {
		m.cancelRun()
		m.exitCode = ExitBack
		return tea.Quit
	}
	if m.run != nil {
		if k == "esc" {
			r := m.run
			m.cancelRun()
			if r.kind == rerunRun {
				return m.showToast(r.message)
			}
		}
		return nil
	}
	switch m.top().kind {
	case listView:
		return m.listKey(msg)
	case detailView:
		return m.detailKey(k)
	default:
		return m.alertKey(k)
	}
}

func (m *Model) listKey(msg tea.KeyPressMsg) tea.Cmd {
	t := m.top()
	switch msg.String() {
	case "esc":
		return m.pop()
	case "enter":
		if len(t.matches) == 0 {
			return nil
		}
		picked := t.items[t.matches[t.cursor].index]
		t.picked = &picked
		return m.start(&running{kind: pushRun, name: picked.Command, picked: picked}, picked.Command, picked.Args)
	case "up", "ctrl+p", "ctrl+k":
		m.moveCursor(-1)
	case "down", "ctrl+n", "ctrl+j":
		m.moveCursor(1)
	case "pgup":
		m.moveCursor(-m.listRows())
	case "pgdown":
		m.moveCursor(m.listRows())
	default:
		before := m.input.Value()
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
		if m.input.Value() != before {
			t.search = m.input.Value()
			t.matches = filter(t.items, t.search)
			t.cursor, t.offset = 0, 0
		}
		t.searchPos = m.input.Position()
		return cmd
	}
	return nil
}

func (m *Model) detailKey(k string) tea.Cmd {
	t := m.top()
	switch k {
	case "esc":
		return m.pop()
	case "enter":
		m.exitCode = t.exitCode
		return tea.Quit
	case "up":
		m.scrollDetail(-1)
	case "down":
		m.scrollDetail(1)
	case "pgup":
		m.scrollDetail(-m.detailRows())
	case "pgdown", "space":
		m.scrollDetail(m.detailRows())
	}
	return nil
}

func (m *Model) alertKey(k string) tea.Cmd {
	t := m.top()
	switch k {
	case "esc":
		return m.pop()
	case "enter":
		c := t.confirm
		c.Title = t.title
		return m.start(&running{kind: pushRun, name: c.Command, picked: c}, c.Command, c.Args)
	}
	return nil
}

func (m *Model) pop() tea.Cmd {
	if len(m.stack) == 1 {
		m.exitCode = ExitBack
		return tea.Quit
	}
	m.stack = m.stack[:len(m.stack)-1]
	m.enter()
	return nil
}

func (m *Model) start(r *running, name string, args []string) tea.Cmd {
	m.nextRunID++
	r.id = m.nextRunID
	ctx, cancel := context.WithCancel(context.Background())
	r.cancel = cancel
	m.run = r
	m.frame = 0
	execute, id := m.execute, r.id
	return tea.Batch(
		func() tea.Msg { return runDoneMsg{id: id, out: execute(ctx, name, args)} },
		m.after(spinnerDelay, spinnerShowMsg{id}),
	)
}

func (m *Model) cancelRun() {
	if m.run != nil {
		m.run.cancel()
		m.run = nil
	}
}

// finish acts on the outcome of run r.
func (m *Model) finish(r *running, out spout.Outcome) tea.Cmd {
	if out.Kind == spout.Canceled {
		return nil
	}
	if r.kind == rerunRun {
		m.replaceTop(out)
		return m.showToast(r.message)
	}
	if out.Kind != spout.Finish {
		m.leave()
		m.stack = append(m.stack, m.newStep(r.picked.Title, r.picked.Command, r.picked.Args, out))
		m.enter()
		return nil
	}
	if out.Then != spout.Return {
		m.message = out.Message
		m.exitCode = 0
		return tea.Quit
	}
	// The Item was picked from the top view; land on the nearest List at or
	// below it that is not an ActionPanel or Alert.
	target := len(m.stack) - 1
	for target > 0 && m.stack[target].actions {
		target--
	}
	m.stack = m.stack[:target+1]
	m.enter()
	t := m.top()
	if t.command == "" {
		return m.showToast(out.Message)
	}
	return m.start(&running{kind: rerunRun, name: t.command, message: out.Message}, t.command, t.args)
}

// replaceTop swaps the top view for the re-run result of its command, keeping
// the search text and the cursor's Item.
func (m *Model) replaceTop(out spout.Outcome) {
	old := m.top()
	s := m.newStep(old.title, old.command, old.args, out)
	if s.kind == listView && old.kind == listView {
		s.search, s.searchPos = old.search, old.searchPos
		s.matches = filter(s.items, s.search)
		s.cursor, s.offset = min(old.cursor, max(0, len(s.matches)-1)), old.offset
		if old.picked != nil {
			for i, mt := range s.matches {
				if s.items[mt.index].SameAs(*old.picked) {
					s.cursor = i
					break
				}
			}
		}
	}
	m.stack[len(m.stack)-1] = s
	m.enter()
}

func (m *Model) showToast(text string) tea.Cmd {
	if text == "" {
		return nil
	}
	m.toastID++
	m.toast = text
	return m.after(toastTTL, toastExpiredMsg{m.toastID})
}

func (m *Model) moveCursor(delta int) {
	t := m.top()
	if len(t.matches) == 0 {
		return
	}
	t.cursor = min(max(t.cursor+delta, 0), len(t.matches)-1)
	m.ensureVisible()
}

// ensureVisible scrolls the top List so its cursor is on screen.
func (m *Model) ensureVisible() {
	t := m.top()
	if t.kind != listView {
		return
	}
	rows := m.listRows()
	if t.cursor < t.offset {
		t.offset = t.cursor
	}
	if t.cursor >= t.offset+rows {
		t.offset = t.cursor - rows + 1
	}
	t.offset = max(0, min(t.offset, len(t.matches)-rows))
}

func (m *Model) scrollDetail(delta int) {
	t := m.top()
	lines := len(m.detailLines(t))
	t.scroll = max(0, min(t.scroll+delta, lines-m.detailRows()))
}
