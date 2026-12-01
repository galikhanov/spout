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

// step is one view on the navigation stack, with the state it is restored to
// when the user comes back to it. It is a List or a Detail: exactly one of
// list and detail is set.
type step struct {
	title string
	// command and args produced this view, so it can be run again after a
	// `toast` command. An empty command means the root List.
	command string
	args    []string
	list    *listState
	detail  *detailState
}

// listState is a List: its Items, its search and cursor, and the
// ActionPanel or Alert open over it.
type listState struct {
	items   []spout.Item
	search  textinput.Model
	matches []match
	cursor  int
	offset  int
	// picked is the Item last run from this List, found again by identity
	// when the List re-runs.
	picked *spout.Item
	// overlay is the ActionPanel or Alert open over the List, or nil.
	overlay overlay

	// docs holds the Item details shown so far, by their text, until the
	// List is replaced. hasDetail says whether any of its Items has one,
	// which gives the List a detail pane. dir is the folder of the command
	// that printed the Items, which their images' relative paths start from.
	docs      map[string]*document
	hasDetail bool
	dir       string
}

// detailState is a Detail: its document, how far it is scrolled, and the
// status Spout exits with when Enter closes it.
type detailState struct {
	doc      *document
	scroll   int
	exitCode int
}

// overlay is what a List shows over itself, about one of its Items.
type overlay interface{ about() spout.Item }

// actionPanel is the ActionPanel of item, with its own cursor.
type actionPanel struct {
	item           spout.Item
	cursor, offset int
}

// alert asks whether to run action, an action of item.
type alert struct {
	item   spout.Item
	action spout.Action
}

func (p *actionPanel) about() spout.Item { return p.item }
func (a *alert) about() spout.Item       { return a.item }

// newList is a List of items, printed by the command in folder dir, with an
// empty search.
func newList(items []spout.Item, dir string) *listState {
	in := textinput.New()
	in.Prompt = ""
	in.SetVirtualCursor(false)
	in.Focus()
	return &listState{
		items: items, search: in, matches: filter(items, ""),
		docs: map[string]*document{}, dir: dir,
		hasDetail: slices.ContainsFunc(items, func(it spout.Item) bool { return it.Detail != "" }),
	}
}

// docFor is the document of detail, the detail of one of l's Items.
func (l *listState) docFor(detail string) *document {
	d := l.docs[detail]
	if d == nil {
		d = newDocument(detail, false, l.dir)
		l.docs[detail] = d
	}
	return d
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
	}
	// pictureLoadedMsg is the picture read from src, the destination of a
	// Markdown image.
	pictureLoadedMsg struct {
		src string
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
	// reg holds the commands, and is loaded again when a command changes
	// the installed ones. dir is only used to explain where root commands
	// go when there are none.
	reg           *spout.Registry
	dir           string
	execute       Executor
	stack         []*step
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

	// pictures holds the images of documents by their destination, and
	// recent their destinations from the one used longest ago, which goes
	// first when there are more than maxPictures. loading is the
	// destination being read, as one is at a time.
	pictures map[string]*picture
	recent   []string
	loading  string
	// images holds the picture the terminal keeps under each kitty image ID.
	images [lastKittyID + 1]*picture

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

// New returns a Model whose root List holds the root commands of reg. dir is
// only used to explain where root commands go when there are none.
func New(reg *spout.Registry, dir string) *Model {
	m := &Model{
		reg:           reg,
		dir:           dir,
		width:         80,
		height:        24,
		startWarnings: reg.Warnings,
		dark:          true,
		profile:       colorprofile.TrueColor,
		cell:          image.Pt(8, 16),
		pictures:      map[string]*picture{},
		after: func(d time.Duration, msg tea.Msg) tea.Cmd {
			return tea.Tick(d, func(time.Time) tea.Msg { return msg })
		},
		exitCode: ExitBack,
	}
	// A run reads the registry when it starts, which is after any reload.
	m.execute = func(ctx context.Context, name string, args []string) spout.Outcome {
		return spout.Execute(ctx, m.reg, name, args)
	}
	m.stack = []*step{rootStep(reg, dir)}
	return m
}

// reload loads the commands again after a command changed the installed
// ones, and rebuilds the root List from them, keeping its search and the
// Item under its cursor.
func (m *Model) reload() {
	reg, err := spout.Discover(m.reg.Paths)
	if err != nil {
		return
	}
	m.reg, m.startWarnings = reg, reg.Warnings
	old, s := m.stack[0], rootStep(reg, m.dir)
	if old.list != nil && s.list != nil {
		keepPosition(s.list, old.list)
	}
	m.stack[0] = s
}

// ExitCode is the status Spout exits with once the program has ended.
func (m *Model) ExitCode() int { return m.exitCode }

// Message is the result message of a `hud` command, printed once the
// program has ended. It is empty when there is none.
func (m *Model) Message() string { return m.message }

func rootStep(reg *spout.Registry, dir string) *step {
	items := reg.RootItems()
	if len(items) == 0 {
		// The warnings usually say why no command made it to the root List,
		// and this Detail stands in for that List.
		text := fmt.Sprintf("No root commands in %s.\n\nAdd a command folder there whose main file has a line containing @spout.root.", dir)
		if len(reg.Warnings) > 0 {
			text += "\n\nWarnings:\n\n" + strings.Join(reg.Warnings, "\n")
		}
		return &step{title: "Spout", detail: &detailState{doc: newDocument(text, true, ""), exitCode: 1}}
	}
	return &step{title: "Spout", list: newList(items, "")}
}

// newStep turns the outcome of running command, a List, Detail or error,
// into a view titled title. A Detail shows Markdown, and an error plain text.
func (m *Model) newStep(title, command string, args []string, out spout.Outcome) *step {
	s := &step{title: title, command: command, args: args}
	switch out.Kind {
	case spout.ShowList:
		s.list = newList(out.Items, out.Dir)
	case spout.ShowDetail:
		s.detail = &detailState{doc: newDocument(out.Text, false, out.Dir)}
	default:
		s.detail = &detailState{doc: newDocument(out.Text, true, ""), exitCode: 1}
	}
	return s
}

func (m *Model) top() *step { return m.stack[len(m.stack)-1] }

func (m *Model) Init() tea.Cmd {
	return tea.Batch(tea.RequestBackgroundColor, tea.Raw(kittyQuery))
}

// Update handles msg, then starts reading the next image the view shows
// that Spout does not have yet, and sends the terminal the images on screen
// if the terminal draws images itself.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	_, cmd := m.update(msg)
	if l := m.syncPictures(); l != nil {
		cmd = tea.Batch(cmd, l)
	}
	if i := m.syncImages(); i != nil {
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

// shownDocument is the document on screen and the cells it may take: a
// Detail's, or the detail of the Item under the cursor in a List's pane.
func (m *Model) shownDocument() (*document, int, int) {
	t := m.top()
	switch {
	case t.detail != nil:
		return t.detail.doc, m.detailWidth(), m.detailRows()
	case m.showsPane(t):
		if it, ok := current(t.list); ok && it.Detail != "" {
			cols, rows := m.paneBox()
			return t.list.docFor(it.Detail), cols, rows
		}
	}
	return nil, 0, 0
}

// shownPicture is a picture on screen and its size in cells.
type shownPicture struct {
	pic  *picture
	size image.Point
}

// shownPictures are the pictures of the document on screen that Spout has
// read, each once, at the size the first of its images takes.
func (m *Model) shownPictures() []shownPicture {
	d, cols, rows := m.shownDocument()
	if d == nil {
		return nil
	}
	var out []shownPicture
	for _, p := range d.layout(cols, m.dark, m.graphemes) {
		pic := m.pictures[p.image]
		if p.image == "" || pic == nil || pic.err != nil ||
			slices.ContainsFunc(out, func(s shownPicture) bool { return s.pic == pic }) {
			continue
		}
		out = append(out, shownPicture{pic, pic.cellsFor(cols-p.indent, rows, m.cell)})
	}
	return out
}

// syncPictures starts reading the first image of the document on screen
// that Spout does not have, unless it is reading one already, and marks the
// ones it has as just used.
func (m *Model) syncPictures() tea.Cmd {
	d, cols, _ := m.shownDocument()
	if d == nil {
		return nil
	}
	var missing string
	for _, src := range d.images(cols, m.dark, m.graphemes) {
		if _, ok := m.pictures[src]; ok {
			m.used(src)
		} else if missing == "" {
			missing = src
		}
	}
	if missing == "" || m.loading != "" {
		return nil
	}
	m.loading = missing
	kitty := m.drawsKitty()
	return func() tea.Msg {
		img, err := loadImage(missing)
		if err != nil {
			return pictureLoadedMsg{missing, &picture{err: err}}
		}
		return pictureLoadedMsg{missing, prepare(img, kitty)}
	}
}

// used moves src to the end of the pictures used longest ago.
func (m *Model) used(src string) {
	if i := slices.Index(m.recent, src); i >= 0 && i < len(m.recent)-1 {
		m.recent = append(slices.Delete(m.recent, i, i+1), src)
	}
}

// addPicture keeps p as the picture of src. When that makes too many, it
// lets go of the one used longest ago and frees it in the terminal.
func (m *Model) addPicture(src string, p *picture) tea.Cmd {
	if _, ok := m.pictures[src]; !ok {
		m.recent = append(m.recent, src)
	}
	m.pictures[src] = p
	var cmds []tea.Cmd
	for len(m.recent) > maxPictures {
		old := m.pictures[m.recent[0]]
		delete(m.pictures, m.recent[0])
		m.recent = m.recent[1:]
		if old.id != 0 {
			m.images[old.id] = nil
			cmds = append(cmds, tea.Raw(kittyDelete(old.id)))
		}
	}
	return tea.Batch(cmds...)
}

// syncImages sends the terminal the pictures on screen, or placements of the
// sizes they now take, when the terminal draws images itself. A picture is
// sent once and keeps its ID while Spout keeps it.
func (m *Model) syncImages() tea.Cmd {
	if !m.drawsKitty() {
		return nil
	}
	var cmds []tea.Cmd
	for _, s := range m.shownPictures() {
		p := s.pic
		if p.png == nil || s.size == (image.Point{}) || (p.id != 0 && p.placed == s.size) {
			continue
		}
		p.placed = s.size
		if p.id != 0 {
			cmds = append(cmds, tea.Raw(kittyPlace(p.id, s.size)))
			continue
		}
		id := slices.Index(m.images[firstKittyID:], nil)
		if id < 0 {
			continue
		}
		id += firstKittyID
		m.images[id], p.id = p, id
		cmds = append(cmds, tea.Raw(kittyTransmit(id, p.png, s.size)))
	}
	return tea.Batch(cmds...)
}

func (m *Model) update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.ensureVisible()
		// A new window size may come with a new font size, which changes
		// the cells an image takes.
		return m, tea.Raw(cellSizeQuery)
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
		return m, m.finish(r, msg.out)
	case pictureLoadedMsg:
		if msg.src == m.loading {
			m.loading = ""
		}
		return m, m.addPicture(msg.src, msg.pic)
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
	if t.detail != nil {
		return m.detailKey(t.detail, k)
	}
	switch o := t.list.overlay.(type) {
	case *actionPanel:
		return m.panelKey(t.list, o, k)
	case *alert:
		return m.alertKey(t.list, o, k)
	}
	return m.listKey(t.list, msg)
}

// current is the Item under the cursor of List l.
func current(l *listState) (spout.Item, bool) {
	if len(l.matches) == 0 {
		return spout.Item{}, false
	}
	return l.items[l.matches[l.cursor].index], true
}

func (m *Model) listKey(l *listState, msg tea.KeyPressMsg) tea.Cmd {
	switch msg.String() {
	case "esc":
		return m.pop()
	case "enter", "ctrl+enter":
		it, ok := current(l)
		n := 0
		if msg.String() == "ctrl+enter" {
			n = 1
		}
		if !ok || n >= len(it.Actions) {
			return nil
		}
		return m.runAction(l, it, it.Actions[n])
	case "ctrl+k":
		if it, ok := current(l); ok && len(it.Actions) > 0 {
			l.overlay = &actionPanel{item: it}
		}
	case "up", "ctrl+p":
		m.moveCursor(-1)
	case "down", "ctrl+n", "ctrl+j":
		m.moveCursor(1)
	case "pgup":
		m.moveCursor(-m.listRows())
	case "pgdown":
		m.moveCursor(m.listRows())
	default:
		before := l.search.Value()
		var cmd tea.Cmd
		l.search, cmd = l.search.Update(msg)
		if l.search.Value() != before {
			l.matches = filter(l.items, l.search.Value())
			l.cursor, l.offset = 0, 0
		}
		return cmd
	}
	return nil
}

func (m *Model) detailKey(d *detailState, k string) tea.Cmd {
	switch k {
	case "esc":
		return m.pop()
	case "enter":
		m.exitCode = d.exitCode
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

func (m *Model) panelKey(l *listState, p *actionPanel, k string) tea.Cmd {
	actions := p.item.Actions
	switch k {
	case "esc", "ctrl+k":
		l.overlay = nil
	case "enter", "ctrl+enter":
		return m.runAction(l, p.item, actions[p.cursor])
	case "up", "ctrl+p":
		p.cursor = max(p.cursor-1, 0)
	case "down", "ctrl+n":
		p.cursor = min(p.cursor+1, len(actions)-1)
	}
	rows := min(len(actions), maxPanelRows)
	p.offset = min(p.offset, p.cursor)
	p.offset = max(p.offset, p.cursor-rows+1)
	return nil
}

func (m *Model) alertKey(l *listState, a *alert, k string) tea.Cmd {
	switch k {
	case "esc":
		l.overlay = nil
	case "enter":
		return m.runAction(l, a.item, a.action)
	}
	return nil
}

// runAction runs action a of Item it, picked from List l, the top one. An
// action that asks first opens an Alert, unless the Alert is what asks.
func (m *Model) runAction(l *listState, it spout.Item, a spout.Action) tea.Cmd {
	if _, asking := l.overlay.(*alert); a.Confirm != "" && !asking {
		l.overlay = &alert{item: it, action: a}
		return nil
	}
	l.overlay = nil
	l.picked = &it
	return m.start(&running{kind: pushRun, name: a.Command, picked: it}, a.Command, a.Args)
}

func (m *Model) pop() tea.Cmd {
	if len(m.stack) == 1 {
		m.exitCode = ExitBack
		return tea.Quit
	}
	m.stack = m.stack[:len(m.stack)-1]
	// The window may have changed size while the List was covered.
	m.ensureVisible()
	return nil
}

func (m *Model) start(r *running, name string, args []string) tea.Cmd {
	m.nextRunID++
	r.id, r.args = m.nextRunID, args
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
	if out.Reload {
		m.reload()
	}
	var clip tea.Cmd
	if out.Clipboard != "" {
		clip = tea.SetClipboard(out.Clipboard)
	}
	if r.kind == rerunRun {
		m.replaceTop(out)
		return m.showToast(r.message)
	}
	switch out.Kind {
	case spout.ShowHUD:
		m.message = out.Text
		m.exitCode = 0
		// The terminal sets the clipboard before Spout lets go of it.
		return tea.Sequence(clip, tea.Quit)
	case spout.ShowToast:
		// The action ran from the top List, which stays and runs again.
		t := m.top()
		if t.command == "" {
			return tea.Batch(clip, m.showToast(out.Text))
		}
		return tea.Batch(clip, m.start(&running{kind: rerunRun, name: t.command, message: out.Text}, t.command, t.args))
	}
	m.stack = append(m.stack, m.newStep(r.picked.Title, r.name, r.args, out))
	return clip
}

// replaceTop swaps the top view for the re-run result of its command, keeping
// the search text and the cursor's Item.
func (m *Model) replaceTop(out spout.Outcome) {
	old := m.top()
	s := m.newStep(old.title, old.command, old.args, out)
	if s.list != nil && old.list != nil {
		keepPosition(s.list, old.list)
	}
	m.stack[len(m.stack)-1] = s
	m.ensureVisible()
}

// keepPosition gives List l, a new run of the command that printed List o,
// o's search text and cursor. The cursor stays on the Item last picked from
// o when l still has it, and at the same position otherwise.
func keepPosition(l, o *listState) {
	l.search = o.search
	l.matches = filter(l.items, l.search.Value())
	l.cursor, l.offset = min(o.cursor, max(0, len(l.matches)-1)), o.offset
	if o.picked == nil {
		return
	}
	for i, mt := range l.matches {
		if l.items[mt.index].SameAs(*o.picked) {
			l.cursor = i
			return
		}
	}
	// The action may have changed the Item's kind, as installing a command
	// does in the Store, so it is found by what it shows.
	for i, mt := range l.matches {
		if it := l.items[mt.index]; it.Title == o.picked.Title && it.Subtitle == o.picked.Subtitle {
			l.cursor = i
			return
		}
	}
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
	l := m.top().list
	if len(l.matches) == 0 {
		return
	}
	l.cursor = min(max(l.cursor+delta, 0), len(l.matches)-1)
	m.ensureVisible()
}

// ensureVisible scrolls the top List so its cursor is on screen.
func (m *Model) ensureVisible() {
	l := m.top().list
	if l == nil {
		return
	}
	rows := m.listRows()
	if l.cursor < l.offset {
		l.offset = l.cursor
	}
	if l.cursor >= l.offset+rows {
		l.offset = l.cursor - rows + 1
	}
	l.offset = max(0, min(l.offset, len(l.matches)-rows))
}

func (m *Model) scrollDetail(delta int) {
	d := m.top().detail
	lines := len(m.detailLines(d))
	d.scroll = max(0, min(d.scroll+delta, lines-m.detailRows()))
}
