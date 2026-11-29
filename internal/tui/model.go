// Package tui is Spout's full-screen UI: one Bubble Tea program that shows
// every List, ActionPanel, Alert and Detail of a chain and runs the commands
// in between.
package tui

import (
	"context"
	"fmt"
	"image"
	"slices"
	"strings"
	"time"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	uv "github.com/charmbracelet/ultraviolet"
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

	// maxPanelRows is how many actions the ActionPanel shows before it scrolls.
	maxPanelRows = 8
)

type viewKind int

const (
	listView viewKind = iota
	detailView
)

// overlayKind is what a List shows over itself, about one of its Items.
type overlayKind int

const (
	noOverlay overlayKind = iota
	panelOverlay
	alertOverlay
)

// step is one view on the navigation stack, with the state it is restored to
// when the user comes back to it.
type step struct {
	title string
	// command and args produced this view, so it can be run again after a
	// `toast` command. An empty command means the root List.
	command string
	args    []string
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

	// overlay is the ActionPanel or Alert open over this List, about
	// overlayItem. The panel has its own cursor; the Alert asks whether to
	// run confirm, asking with its title.
	overlay     overlayKind
	overlayItem spout.Item
	panelCursor int
	panelOffset int
	confirm     spout.Action

	// details holds the Item details shown so far, by detailKey, until the
	// List is replaced. hasDetail says whether any of its Items has one,
	// which gives the List a detail pane.
	details   map[string]*itemDetail
	hasDetail bool

	text     string
	image    *picture
	exitCode int
	scroll   int
}

// itemDetail is the outcome of an Item's detail command, as the pane next to
// its List shows it.
type itemDetail struct {
	out     spout.Outcome
	picture *picture
}

// detailKey identifies an Item's detail by what it runs, so Items that show
// the same detail share it.
func detailKey(a *spout.Action) string {
	return a.Command + "\x00" + strings.Join(a.Args, "\x00")
}

// detailRun is the detail command running for the Item under the cursor.
type detailRun struct {
	id     int
	key    string
	step   *step
	cancel context.CancelFunc
}

// runKind says what happens when a run finishes.
type runKind int

const (
	// pushRun runs an action of a picked Item and pushes its result, unless
	// the action finishes the chain.
	pushRun runKind = iota
	// rerunRun runs the top List's command again after a `toast`
	// command and shows that command's message as a Toast.
	rerunRun
)

type running struct {
	id      int
	kind    runKind
	name    string
	args    []string
	cancel  context.CancelFunc
	spinner bool
	// picked is the Item whose action runs; its title names the new step.
	picked  spout.Item
	message string
}

type (
	runDoneMsg struct {
		id  int
		out spout.Outcome
		pic *picture
	}
	detailDoneMsg struct {
		id  int
		out spout.Outcome
		pic *picture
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
	// kitty says whether the terminal draws images with the kitty graphics
	// protocol, and cell is the size of a cell in pixels.
	kitty bool
	cell  image.Point

	// images holds the picture the terminal keeps under each kitty image
	// ID, and nextImage is the ID to take next, once all are taken.
	images    [lastKittyID + 1]*picture
	nextImage int

	run       *running
	nextRunID int
	detail    *detailRun
	frame     int

	toast   string
	toastID int

	// after delivers msg once d has passed. Tests replace it to control time.
	after func(d time.Duration, msg tea.Msg) tea.Cmd

	exitCode int
	message  string
}

// New returns a Model whose root List holds the root commands of reg. dir is
// only used to explain where root commands go when there are none.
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
		cell:          image.Pt(8, 16),
		nextImage:     firstKittyID,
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

// Message is the result message of a `hud` command, printed once the
// program has ended. It is empty when there is none.
func (m *Model) Message() string { return m.message }

func rootStep(reg *spout.Registry, dir string) *step {
	roots := reg.RootCommands()
	if len(roots) == 0 {
		return &step{title: "Spout", kind: detailView, exitCode: 1,
			text: fmt.Sprintf("No root commands in %s.\n\nAdd a command folder there whose main file has a line containing @spout.root.", dir)}
	}
	items := make([]spout.Item, len(roots))
	for i, c := range roots {
		items[i] = spout.Item{Kind: c.Name, Title: c.Title,
			Actions: []spout.Action{{Title: c.ActionTitle, Command: c.Name, Confirm: c.Confirm}}}
	}
	s := &step{title: "Spout", kind: listView, items: items}
	s.matches = filter(items, "")
	return s
}

// newStep turns the outcome of running command, and the picture it printed,
// into a view titled title.
func (m *Model) newStep(title, command string, args []string, out spout.Outcome, pic *picture) *step {
	s := &step{title: title, command: command, args: args}
	switch out.Kind {
	case spout.ShowList:
		s.kind = listView
		s.items = out.Items
		s.matches = filter(s.items, "")
		s.details = map[string]*itemDetail{}
		s.hasDetail = slices.ContainsFunc(s.items, func(it spout.Item) bool { return it.Detail != nil })
	default:
		s.kind = detailView
		s.text = out.Text
		s.image = pic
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

func (m *Model) Init() tea.Cmd {
	return tea.Batch(tea.RequestBackgroundColor, tea.Raw(kittyQuery))
}

// Update handles msg, then starts the detail command of the Item now under
// the cursor if its detail pane has nothing to show for it yet, and sends
// the terminal the image on screen if the terminal draws images itself.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	_, cmd := m.update(msg)
	if d := m.syncDetail(); d != nil {
		cmd = tea.Batch(cmd, d)
	}
	if i := m.syncImage(); i != nil {
		cmd = tea.Batch(cmd, i)
	}
	return m, cmd
}

// ReleaseImages frees, in the terminal, the images Spout sent it. It is
// empty when there are none. Write it once the program has ended.
func (m *Model) ReleaseImages() string {
	var b strings.Builder
	for id, p := range m.images {
		if p != nil {
			b.WriteString(kittyDelete(id))
		}
	}
	return b.String()
}

// drawsKitty says whether images go to the terminal to draw. Placeholder
// cells carry the image ID in a 256-colour index, which needs 256 colours.
func (m *Model) drawsKitty() bool {
	return m.kitty && m.profile >= colorprofile.ANSI256
}

// shownPicture is the picture on screen and the cells it may take.
func (m *Model) shownPicture() (*picture, int, int) {
	t := m.top()
	switch {
	case t.kind == detailView && t.image != nil:
		return t.image, m.detailWidth(), m.detailRows()
	case t.kind == listView && m.showsPane(t):
		it, ok := current(t)
		if !ok || it.Detail == nil {
			return nil, 0, 0
		}
		if d := t.details[detailKey(it.Detail)]; d != nil && d.picture != nil {
			cols, rows := m.paneBox()
			return d.picture, cols, rows
		}
	}
	return nil, 0, 0
}

// syncImage sends the terminal the picture on screen, or a placement of the
// size it now takes, when the terminal draws images itself. A picture is
// sent once and keeps its ID until the IDs run out and another takes it.
func (m *Model) syncImage() tea.Cmd {
	if !m.drawsKitty() {
		return nil
	}
	p, cols, rows := m.shownPicture()
	if p == nil || p.png == nil {
		return nil
	}
	size := p.cellsFor(cols, rows, m.cell)
	if size == (image.Point{}) || (p.id != 0 && p.placed == size) {
		return nil
	}
	p.placed = size
	if p.id != 0 {
		return tea.Raw(kittyPlace(p.id, size))
	}
	id := m.nextImage
	m.nextImage++
	if m.nextImage > lastKittyID {
		m.nextImage = firstKittyID
	}
	if old := m.images[id]; old != nil {
		old.id, old.placed = 0, image.Point{}
	}
	m.images[id], p.id = p, id
	return tea.Raw(kittyTransmit(id, p.png, size))
}

func (m *Model) update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.input.SetWidth(max(1, m.width))
		m.ensureVisible()
		if m.kitty {
			// A new window size may come with a new font size.
			return m, tea.Raw(cellSizeQuery)
		}
		return m, nil
	case uv.KittyGraphicsEvent:
		if msg.Options.ID == kittyQueryID && string(msg.Payload) == "OK" {
			m.kitty = true
		}
		return m, nil
	case uv.CellSizeEvent:
		if msg.Width > 0 && msg.Height > 0 {
			m.cell = image.Pt(msg.Width, msg.Height)
		}
		return m, nil
	case runDoneMsg:
		if m.run == nil || msg.id != m.run.id {
			return m, nil
		}
		r := m.run
		m.run = nil
		r.cancel()
		return m, m.finish(r, msg.out, msg.pic)
	case detailDoneMsg:
		d := m.detail
		if d == nil || msg.id != d.id {
			return m, nil
		}
		m.detail = nil
		d.cancel()
		if msg.out.Kind != spout.Canceled {
			d.step.details[d.key] = newItemDetail(d.key, msg.out, msg.pic)
		}
		return m, nil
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
	t := m.top()
	switch {
	case t.kind == detailView:
		return m.detailKey(k)
	case t.overlay == panelOverlay:
		return m.panelKey(k)
	case t.overlay == alertOverlay:
		return m.alertKey(k)
	}
	return m.listKey(msg)
}

// current is the Item under the cursor of List t.
func current(t *step) (spout.Item, bool) {
	if len(t.matches) == 0 {
		return spout.Item{}, false
	}
	return t.items[t.matches[t.cursor].index], true
}

func (m *Model) listKey(msg tea.KeyPressMsg) tea.Cmd {
	t := m.top()
	switch msg.String() {
	case "esc":
		return m.pop()
	case "enter", "ctrl+enter":
		it, ok := current(t)
		n := 0
		if msg.String() == "ctrl+enter" {
			n = 1
		}
		if !ok || n >= len(it.Actions) {
			return nil
		}
		return m.runAction(it, it.Actions[n])
	case "ctrl+k":
		it, ok := current(t)
		if !ok || len(it.Actions) == 0 {
			return nil
		}
		m.leave()
		t.overlay, t.overlayItem = panelOverlay, it
		t.panelCursor, t.panelOffset = 0, 0
	case "up", "ctrl+p":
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

func (m *Model) panelKey(k string) tea.Cmd {
	t := m.top()
	actions := t.overlayItem.Actions
	switch k {
	case "esc", "ctrl+k":
		t.overlay = noOverlay
	case "enter", "ctrl+enter":
		return m.runAction(t.overlayItem, actions[t.panelCursor])
	case "up", "ctrl+p":
		t.panelCursor = max(t.panelCursor-1, 0)
	case "down", "ctrl+n":
		t.panelCursor = min(t.panelCursor+1, len(actions)-1)
	}
	rows := min(len(actions), maxPanelRows)
	t.panelOffset = min(t.panelOffset, t.panelCursor)
	t.panelOffset = max(t.panelOffset, t.panelCursor-rows+1)
	return nil
}

func (m *Model) alertKey(k string) tea.Cmd {
	t := m.top()
	switch k {
	case "esc":
		t.overlay = noOverlay
	case "enter":
		return m.runAction(t.overlayItem, t.confirm)
	}
	return nil
}

// runAction runs action a of Item it, picked from the top List. An action
// that asks first opens an Alert, unless the Alert is what asks.
func (m *Model) runAction(it spout.Item, a spout.Action) tea.Cmd {
	t := m.top()
	if a.Confirm && t.overlay != alertOverlay {
		m.leave()
		t.overlay, t.overlayItem, t.confirm = alertOverlay, it, a
		return nil
	}
	t.overlay = noOverlay
	t.picked = &it
	return m.start(&running{kind: pushRun, name: a.Command, picked: it}, a.Command, a.Args)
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
	r.id, r.args = m.nextRunID, args
	ctx, cancel := context.WithCancel(context.Background())
	r.cancel = cancel
	m.run = r
	m.frame = 0
	execute, id, kitty := m.execute, r.id, m.drawsKitty()
	return tea.Batch(
		func() tea.Msg {
			out, pic := prepare(execute(ctx, name, args), kitty)
			return runDoneMsg{id: id, out: out, pic: pic}
		},
		m.after(spinnerDelay, spinnerShowMsg{id}),
	)
}

// syncDetail starts the detail command of the Item under the cursor when the
// top List shows a detail pane and has not shown that Item's detail yet. Only
// one detail command runs at a time: moving on stops the previous one.
func (m *Model) syncDetail() tea.Cmd {
	t := m.top()
	var want *spout.Action
	if it, ok := current(t); ok && m.showsPane(t) {
		want = it.Detail
	}
	key := ""
	if want != nil {
		key = detailKey(want)
		if _, done := t.details[key]; done {
			want = nil
		}
	}
	if d := m.detail; d != nil {
		if want != nil && d.key == key && d.step == t {
			return nil
		}
		d.cancel()
		m.detail = nil
	}
	if want == nil {
		return nil
	}
	m.nextRunID++
	ctx, cancel := context.WithCancel(context.Background())
	m.detail = &detailRun{id: m.nextRunID, key: key, step: t, cancel: cancel}
	execute, id, name, args, kitty := m.execute, m.nextRunID, want.Command, want.Args, m.drawsKitty()
	return func() tea.Msg {
		out, pic := prepare(execute(ctx, name, args), kitty)
		return detailDoneMsg{id: id, out: out, pic: pic}
	}
}

func newItemDetail(key string, out spout.Outcome, pic *picture) *itemDetail {
	d := &itemDetail{out: out}
	switch {
	case out.Kind == spout.ShowDetail:
		d.picture = pic
	default:
		name, _, _ := strings.Cut(key, "\x00")
		d.out = spout.Outcome{Kind: spout.ShowDetail, ExitCode: 1,
			Text: name + " is not a @spout.output detail command, so it cannot show an Item detail"}
	}
	return d
}

func (m *Model) cancelRun() {
	if m.run != nil {
		m.run.cancel()
		m.run = nil
	}
}

// finish acts on the outcome of run r and the picture it printed.
func (m *Model) finish(r *running, out spout.Outcome, pic *picture) tea.Cmd {
	if out.Kind == spout.Canceled {
		return nil
	}
	if r.kind == rerunRun {
		m.replaceTop(out, pic)
		return m.showToast(r.message)
	}
	if out.Kind != spout.Finish {
		m.leave()
		m.stack = append(m.stack, m.newStep(r.picked.Title, r.name, r.args, out, pic))
		m.enter()
		return nil
	}
	if out.Output != spout.Toast {
		m.message = out.Message
		m.exitCode = 0
		return tea.Quit
	}
	// The action ran from the top List, which stays and runs again.
	m.enter()
	t := m.top()
	if t.command == "" {
		return m.showToast(out.Message)
	}
	return m.start(&running{kind: rerunRun, name: t.command, message: out.Message}, t.command, t.args)
}

// replaceTop swaps the top view for the re-run result of its command, keeping
// the search text and the cursor's Item.
func (m *Model) replaceTop(out spout.Outcome, pic *picture) {
	old := m.top()
	s := m.newStep(old.title, old.command, old.args, out, pic)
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
