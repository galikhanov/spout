package tui

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/ansi/kitty"

	"spout/internal/spout"
)

// harness drives a Model without a terminal. Commands run synchronously, and
// timers are collected instead of waiting, so tests decide when time passes.
type harness struct {
	t      *testing.T
	m      *Model
	timers []tea.Msg
	// hold keeps the next command runs in held instead of running them, so a
	// test can press keys while a command is still running.
	hold bool
	held []tea.Cmd
	quit bool
	// raw is what the model wrote to the terminal past the view.
	raw []string
}

// fakeCommand is a command of the test registry: its outcome for given args.
type fakeCommand struct {
	root bool
	// confirm is the question a root command asks before it runs, if any.
	confirm string
	// title titles a root command, which is otherwise titled by its name.
	title string
	run   func(args []string) spout.Outcome
}

// rootCommand builds the registry entry of a fake command.
func (c fakeCommand) rootCommand(name string) *spout.Command {
	title := c.title
	if title == "" {
		title = name
	}
	return &spout.Command{Name: name, Title: title, Root: c.root, Confirm: c.confirm}
}

func newHarness(t *testing.T, cmds map[string]fakeCommand) *harness {
	t.Helper()
	reg := &spout.Registry{Commands: map[string]*spout.Command{}}
	for name, c := range cmds {
		reg.Commands[name] = c.rootCommand(name)
	}
	h := &harness{t: t}
	h.m = New(reg, "/commands")
	h.m.after = func(_ time.Duration, msg tea.Msg) tea.Cmd {
		h.timers = append(h.timers, msg)
		return nil
	}
	h.m.execute = func(_ context.Context, name string, args []string) spout.Outcome {
		if name == detailCommand {
			return fakeDetail(args)
		}
		return cmds[name].run(args)
	}
	h.send(tea.WindowSizeMsg{Width: 80, Height: 12})
	return h
}

// The built-ins the fake commands' actions run.
const (
	detailCommand = "spout/detail"
	copyCommand   = "spout/copy"
)

// fakeDetail stands in for the spout/detail built-in, which the test
// registry does not install.
func fakeDetail(args []string) spout.Outcome {
	return spout.Outcome{Kind: spout.ShowDetail, Text: strings.Join(args, "\n")}
}

func (h *harness) send(msg tea.Msg) {
	_, cmd := h.m.Update(msg)
	h.exec(cmd)
}

func (h *harness) exec(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	if h.hold {
		h.held = append(h.held, cmd)
		return
	}
	switch msg := cmd().(type) {
	case tea.BatchMsg:
		for _, c := range msg {
			h.exec(c)
		}
	case tea.QuitMsg:
		h.quit = true
	case tea.RawMsg:
		h.raw = append(h.raw, fmt.Sprint(msg.Msg))
	case nil:
	default:
		h.send(msg)
	}
}

// release runs the commands held while hold was set.
func (h *harness) release() {
	h.hold = false
	held := h.held
	h.held = nil
	for _, c := range held {
		h.exec(c)
	}
}

// fire delivers every pending timer message of type T.
func fire[T tea.Msg](h *harness) {
	pending := h.timers
	h.timers = nil
	for _, msg := range pending {
		if _, ok := msg.(T); ok {
			h.send(msg)
		} else {
			h.timers = append(h.timers, msg)
		}
	}
}

var namedKeys = map[string]tea.KeyPressMsg{
	"enter":      {Code: tea.KeyEnter},
	"esc":        {Code: tea.KeyEscape},
	"up":         {Code: tea.KeyUp},
	"down":       {Code: tea.KeyDown},
	"pgdown":     {Code: tea.KeyPgDown},
	"space":      {Code: tea.KeySpace, Text: " "},
	"ctrl+c":     {Code: 'c', Mod: tea.ModCtrl},
	"ctrl+k":     {Code: 'k', Mod: tea.ModCtrl},
	"ctrl+enter": {Code: tea.KeyEnter, Mod: tea.ModCtrl},
	"ctrl+n":     {Code: 'n', Mod: tea.ModCtrl},
	"ctrl+u":     {Code: 'u', Mod: tea.ModCtrl},
}

func (h *harness) press(keys ...string) {
	for _, k := range keys {
		msg, ok := namedKeys[k]
		if !ok {
			h.t.Fatalf("unknown key %q", k)
		}
		h.send(msg)
	}
}

func (h *harness) typeText(s string) {
	for _, r := range s {
		h.send(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
}

// selected is the title of the Item under the cursor of the top List.
func (h *harness) selected() string {
	it, _ := current(h.m.top().list)
	return it.Title
}

// search is the search text of the top List.
func (h *harness) search() string { return h.m.top().list.search.Value() }

func (h *harness) breadcrumb() string { return h.m.breadcrumb() }

// asking reports whether an Alert is open over the top List.
func asking(h *harness) bool {
	_, ok := h.m.top().list.overlay.(*alert)
	return ok
}

func list(items ...spout.Item) spout.Outcome {
	return spout.Outcome{Kind: spout.ShowList, Items: items}
}

// item is an Item of the kind "k" with the given arguments and actions.
func item(title string, args []string, actions ...spout.Action) spout.Item {
	return spout.Item{Kind: "k", Title: title, Args: args, Actions: actions}
}

func act(title, command string, args ...string) spout.Action {
	return spout.Action{Title: title, Command: command, Args: args}
}

// processes returns commands modelled on the Kill Process example: a start
// List of processes whose actions quit, force quit after an Alert, or show
// a Detail about the process.
func processes(alive map[string]bool) map[string]fakeCommand {
	return map[string]fakeCommand{
		"o/procs": {root: true, run: func([]string) spout.Outcome {
			var items []spout.Item
			for _, p := range []string{"alpha", "beta", "gamma", "delta"} {
				if alive[p] {
					force := act("Force quit "+p, "o/kill", p)
					force.Confirm = "Force quit " + p + "? Unsaved changes are lost."
					items = append(items, item(p, []string{p}, act("Quit "+p, "o/kill", p), force, act("Info", detailCommand, "about "+p)))
				}
			}
			return list(items...)
		}},
		"o/kill": {run: func(args []string) spout.Outcome {
			alive[args[0]] = false
			return spout.Outcome{Kind: spout.ShowToast, Text: "Quit " + args[0]}
		}},
	}
}

func allAlive() map[string]bool {
	return map[string]bool{"alpha": true, "beta": true, "gamma": true, "delta": true}
}

func TestPopRestoresSearchAndCursor(t *testing.T) {
	h := newHarness(t, map[string]fakeCommand{
		"o/list": {root: true, run: func([]string) spout.Outcome {
			return list(item("one", nil, act("Open", "o/sub")), item("two", nil, act("Open", "o/sub")), item("three", nil, act("Open", "o/sub")))
		}},
		"o/sub": {run: func([]string) spout.Outcome { return list(item("inner", nil, act("Show", detailCommand))) }},
	})
	h.press("enter")
	if got := h.breadcrumb(); got != "Spout › o/list" {
		t.Fatalf("breadcrumb = %q", got)
	}
	h.typeText("t")
	h.press("down")
	before := h.selected()
	h.press("enter")
	if got := h.breadcrumb(); got != "Spout › o/list › "+before {
		t.Fatalf("breadcrumb = %q", got)
	}
	if h.search() != "" {
		t.Errorf("a pushed List starts with empty search text, got %q", h.search())
	}
	h.press("esc")
	if h.search() != "t" || h.selected() != before {
		t.Errorf("after pop: search %q, selected %q; want %q, %q", h.search(), h.selected(), "t", before)
	}
}

func TestReturnRerunsListAndKeepsPosition(t *testing.T) {
	alive := allAlive()
	h := newHarness(t, processes(alive))
	h.press("enter")         // o/procs
	h.press("down", "enter") // Quit beta
	if got := h.breadcrumb(); got != "Spout › o/procs" {
		t.Fatalf("return stays on the List, breadcrumb = %q", got)
	}
	if alive["beta"] || h.selected() != "gamma" {
		t.Errorf("beta is gone, so the cursor should stay at its position on gamma, got %q", h.selected())
	}
	if h.m.toast != "Quit beta" {
		t.Errorf("toast = %q", h.m.toast)
	}
	fire[toastExpiredMsg](h)
	if h.m.toast != "" {
		t.Errorf("toast should fade, got %q", h.m.toast)
	}
}

func TestReturnFollowsItemThatMoved(t *testing.T) {
	names := []string{"a", "b", "c", "d"}
	h := newHarness(t, map[string]fakeCommand{
		"o/list": {root: true, run: func([]string) spout.Outcome {
			var items []spout.Item
			for _, n := range names {
				items = append(items, item(n, []string{n}, act("Touch", "o/touch", n)))
			}
			return list(items...)
		}},
		"o/touch": {run: func([]string) spout.Outcome {
			names = names[1:]
			return spout.Outcome{Kind: spout.ShowToast}
		}},
	})
	h.press("enter")
	h.press("down", "down", "enter")
	if h.selected() != "c" || h.m.top().list.cursor != 1 {
		t.Errorf("selected %q at %d; the cursor should follow c to position 1", h.selected(), h.m.top().list.cursor)
	}
}

func TestActionPanel(t *testing.T) {
	alive := allAlive()
	h := newHarness(t, processes(alive))
	h.press("enter")
	h.typeText("a")
	h.press("down")
	item := h.selected()
	h.press("ctrl+k")
	top := h.m.top().list
	if p, ok := top.overlay.(*actionPanel); !ok || p.item.Title != item {
		t.Fatalf("Ctrl-K opens the ActionPanel of %s: %#v", item, top.overlay)
	}
	if got := h.breadcrumb(); got != "Spout › o/procs › "+item {
		t.Errorf("breadcrumb = %q", got)
	}
	h.typeText("x")
	if h.search() != "a" {
		t.Error("typing does not reach the List's search while the panel is open")
	}
	h.press("esc")
	if top.overlay != nil || h.search() != "a" || h.selected() != item {
		t.Errorf("Esc closes the panel and keeps the List as it was")
	}
	h.press("ctrl+k", "ctrl+k")
	if top.overlay != nil {
		t.Error("Ctrl-K closes the panel again")
	}

	h.press("ctrl+k", "down", "down", "down", "enter") // Info, the last action
	if d := h.m.top().detail; d == nil || d.doc.src != "about "+item {
		t.Fatalf("the panel runs the action under its cursor: %#v", h.m.top())
	}
	if got := h.breadcrumb(); got != "Spout › o/procs › "+item {
		t.Errorf("breadcrumb = %q", got)
	}
	h.press("esc")
	if h.m.top().list.overlay != nil || h.selected() != item {
		t.Error("coming back shows the List without the panel")
	}

	h.press("ctrl+k", "enter")
	if alive[item] || h.m.top().list.overlay != nil || h.m.toast != "Quit "+item {
		t.Errorf("the primary action from the panel returns to the List: alive %v, toast %q", alive[item], h.m.toast)
	}
}

func TestConfirm(t *testing.T) {
	alive := allAlive()
	h := newHarness(t, processes(alive))
	h.press("enter", "ctrl+k", "down", "enter") // Force quit alpha from the panel
	if v := h.m.View().Content; !asking(h) || !strings.Contains(v, "Force quit alpha? Unsaved changes are lost.") || !strings.Contains(v, "↵ Force quit alpha") {
		t.Fatalf("want an Alert asking its question, with Enter named by the action:\n%s", v)
	}
	h.press("esc")
	if h.m.top().list.overlay != nil || !alive["alpha"] {
		t.Fatal("Esc cancels the Alert and goes back to the List")
	}
	h.press("ctrl+enter")
	if !asking(h) {
		t.Fatal("Ctrl-Enter runs the second action, which asks first")
	}
	h.press("enter")
	if alive["alpha"] {
		t.Fatal("confirming runs the action")
	}
	if got := h.breadcrumb(); got != "Spout › o/procs" || h.m.top().list.overlay != nil {
		t.Errorf("return lands on the List, breadcrumb = %q", got)
	}
	if h.selected() != "beta" {
		t.Errorf("selected = %q, want beta", h.selected())
	}
}

func TestConfirmRoot(t *testing.T) {
	emptied := false
	h := newHarness(t, map[string]fakeCommand{
		"o/trash": {root: true, confirm: "Empty the Trash?", title: "Empty Trash", run: func([]string) spout.Outcome {
			emptied = true
			return spout.Outcome{Kind: spout.ShowHUD, Text: "Trash emptied"}
		}},
	})
	h.press("enter")
	// This fake command is not final, so its root action is Open.
	if v := h.m.View().Content; !asking(h) || !strings.Contains(v, "Empty the Trash?") || !strings.Contains(v, "↵ Open") {
		t.Fatalf("a --confirm root command asks its question first, with Enter named by its action:\n%s", v)
	}
	h.press("esc")
	if emptied || h.m.top().list.overlay != nil || h.quit {
		t.Fatal("Esc cancels and stays on the root List")
	}
	h.press("enter", "enter")
	if !emptied || !h.quit || h.m.Message() != "Trash emptied" {
		t.Errorf("confirming runs it: emptied %v, quit %v, message %q", emptied, h.quit, h.m.Message())
	}
}

func TestCtrlEnterWithoutSecondAction(t *testing.T) {
	h := newHarness(t, map[string]fakeCommand{
		"o/list": {root: true, run: func([]string) spout.Outcome {
			return list(item("one", nil, act("Show", detailCommand, "hi")))
		}},
	})
	h.press("enter", "ctrl+enter")
	if h.m.run != nil || h.breadcrumb() != "Spout › o/list" {
		t.Errorf("Ctrl-Enter does nothing without a second action, breadcrumb = %q", h.breadcrumb())
	}
}

func TestItemWithoutActions(t *testing.T) {
	h := newHarness(t, map[string]fakeCommand{
		"o/list": {root: true, run: func([]string) spout.Outcome { return list(item("just shown", nil)) }},
	})
	h.press("enter", "enter", "ctrl+enter", "ctrl+k")
	if h.m.run != nil || h.breadcrumb() != "Spout › o/list" || h.m.top().list.overlay != nil {
		t.Errorf("an Item without actions does nothing, breadcrumb = %q", h.breadcrumb())
	}
	if hints := h.m.hints(h.m.top()); len(hints) != 1 || hints[0][0] != "esc" {
		t.Errorf("only the Esc hint is shown: %q", hints)
	}
}

func TestEscStopsRunningCommand(t *testing.T) {
	h := newHarness(t, processes(allAlive()))
	h.press("enter")
	h.hold = true
	h.press("enter")
	if h.m.run == nil {
		t.Fatal("the command should be running")
	}
	fire[spinnerShowMsg](h)
	if !h.m.run.spinner {
		t.Error("the spinner should show once the delay has passed")
	}
	h.press("down")
	if h.m.top().list.cursor != 0 {
		t.Error("keys other than Esc are ignored while a command runs")
	}
	h.press("esc")
	h.release()
	if h.m.run != nil || h.breadcrumb() != "Spout › o/procs" {
		t.Errorf("after Esc the finished run is ignored, breadcrumb = %q", h.breadcrumb())
	}
}

func TestEscDuringRerunStillShowsToast(t *testing.T) {
	cmds := processes(allAlive())
	h := newHarness(t, cmds)
	kill := cmds["o/kill"].run
	h.m.execute = func(ctx context.Context, name string, args []string) spout.Outcome {
		if name == "o/kill" {
			// Hold the re-run that follows, as if o/procs were slow.
			h.hold = true
			return kill(args)
		}
		return cmds[name].run(args)
	}
	h.press("enter", "enter") // o/procs, Quit alpha
	if h.m.run == nil || h.m.run.kind != rerunRun {
		t.Fatal("o/procs should be re-running")
	}
	h.hold = false
	h.press("esc")
	if h.m.run != nil || h.m.toast != "Quit alpha" {
		t.Errorf("run %v, toast %q", h.m.run, h.m.toast)
	}
	h.release()
	if h.selected() != "alpha" {
		t.Error("the stopped re-run leaves the old List in place")
	}
}

func TestCtrlCQuitsFromAnyView(t *testing.T) {
	h := newHarness(t, processes(allAlive()))
	h.press("enter", "ctrl+k")
	h.press("ctrl+c")
	if !h.quit || h.m.ExitCode() != ExitBack {
		t.Errorf("quit %v, exit %d", h.quit, h.m.ExitCode())
	}
}

func TestEscOnRootQuits(t *testing.T) {
	h := newHarness(t, processes(allAlive()))
	h.press("esc")
	if !h.quit || h.m.ExitCode() != ExitBack {
		t.Errorf("quit %v, exit %d", h.quit, h.m.ExitCode())
	}
}

func TestHideFinalQuitsWithMessage(t *testing.T) {
	h := newHarness(t, map[string]fakeCommand{
		"o/list": {root: true, run: func([]string) spout.Outcome {
			return list(item("Done", nil, act("Finish", "o/done")))
		}},
		"o/done": {run: func([]string) spout.Outcome {
			return spout.Outcome{Kind: spout.ShowHUD, Text: "All done"}
		}},
	})
	h.press("enter", "enter")
	if !h.quit || h.m.ExitCode() != 0 || h.m.Message() != "All done" {
		t.Errorf("quit %v, exit %d, message %q", h.quit, h.m.ExitCode(), h.m.Message())
	}
}

func TestDetail(t *testing.T) {
	long := strings.Repeat("line\n", 30)
	h := newHarness(t, map[string]fakeCommand{
		"o/list": {root: true, run: func([]string) spout.Outcome {
			return list(item("Show", nil, act("Show", detailCommand, long)), item("Fail", nil, act("Fail", "o/fail")))
		}},
		"o/fail": {run: func([]string) spout.Outcome {
			return spout.Outcome{Kind: spout.ShowError, Text: "broken"}
		}},
	})
	h.press("enter", "enter")
	if h.m.top().detail == nil {
		t.Fatal("want a Detail")
	}
	h.press("up")
	if h.m.top().detail.scroll != 0 {
		t.Error("scroll should stop at the top")
	}
	h.press("space", "pgdown", "pgdown", "pgdown")
	if want := len(h.m.detailLines(h.m.top().detail)) - h.m.detailRows(); h.m.top().detail.scroll != want {
		t.Errorf("scroll = %d, want the bottom, %d", h.m.top().detail.scroll, want)
	}
	h.press("esc", "down", "enter")
	h.press("enter")
	if !h.quit || h.m.ExitCode() != 1 {
		t.Errorf("Enter on an error Detail closes with status 1: quit %v, exit %d", h.quit, h.m.ExitCode())
	}
}

func TestNoMatches(t *testing.T) {
	h := newHarness(t, processes(allAlive()))
	h.press("enter")
	h.typeText("zzz")
	if len(h.m.top().list.matches) != 0 {
		t.Fatal("nothing should match")
	}
	h.press("enter")
	if h.breadcrumb() != "Spout › o/procs" || h.m.run != nil {
		t.Error("Enter does nothing when nothing matches")
	}
	if !strings.Contains(h.m.View().Content, "No matches") {
		t.Error("the EmptyView should say No matches")
	}
	h.press("ctrl+u")
	if len(h.m.top().list.matches) != 4 {
		t.Errorf("clearing the search shows every Item, got %d", len(h.m.top().list.matches))
	}
}

func TestNoResults(t *testing.T) {
	h := newHarness(t, map[string]fakeCommand{
		"o/empty": {root: true, run: func([]string) spout.Outcome { return list() }},
	})
	h.press("enter")
	if !strings.Contains(h.m.View().Content, "No results") {
		t.Error("an empty List shows No results")
	}
	h.press("esc")
	if h.breadcrumb() != "Spout" {
		t.Errorf("Esc pops, breadcrumb = %q", h.breadcrumb())
	}
}

func TestNoRootCommands(t *testing.T) {
	h := newHarness(t, map[string]fakeCommand{})
	if h.m.top().detail == nil || !strings.Contains(h.m.top().detail.doc.src, "/commands") {
		t.Errorf("root = %#v", h.m.top())
	}

	reg := &spout.Registry{Commands: map[string]*spout.Command{}, Warnings: []string{"o/x: @spout.root \"x: unclosed quote, ignored"}}
	if src := New(reg, "/commands").top().detail.doc.src; !strings.Contains(src, "unclosed quote") {
		t.Errorf("the warnings explain why there are no root commands:\n%s", src)
	}
}

// withDetail gives it a detail, Markdown.
func withDetail(it spout.Item, md string) spout.Item {
	it.Detail = md
	return it
}

// dataURI is img as a data: URI of a PNG.
func dataURI(img image.Image) string {
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		panic(err)
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
}

// picture is Markdown showing a w×h pixel gradient.
func pictureMD(w, h int) string { return "![](" + dataURI(gradient(w, h)) + ")" }

func TestItemDetail(t *testing.T) {
	h := newHarness(t, map[string]fakeCommand{
		"o/files": {root: true, run: func([]string) spout.Outcome {
			return list(
				withDetail(item("a", nil, act("Open", "o/open")), "# About a\n\nfirst line\nsecond line"),
				item("b", nil, act("Open", "o/open")),
			)
		}},
	})
	h.send(tea.WindowSizeMsg{Width: 100, Height: 12})
	h.press("enter")
	v := ansi.Strip(h.m.View().Content)
	if !strings.Contains(v, "About a") || !strings.Contains(v, "first line") || !strings.Contains(v, "second line") ||
		strings.Contains(v, "# About") || strings.Contains(v, "first line second line") {
		t.Errorf("the pane renders the Markdown detail of the Item under the cursor, keeping its line breaks:\n%s", v)
	}
	if i := strings.Index(strings.Split(v, "\n")[2], "│"); i != 50 {
		t.Errorf("the List takes half the window, the rule is at column %d", i)
	}
	h.press("down")
	if v := h.m.View().Content; strings.Contains(v, "About") {
		t.Errorf("an Item without a detail leaves the pane blank:\n%s", v)
	}

	h.send(tea.WindowSizeMsg{Width: 60, Height: 12})
	if strings.Contains(h.m.View().Content, "│") {
		t.Errorf("a narrow window shows no pane:\n%s", h.m.View().Content)
	}
}

func TestDetailIsMarkdown(t *testing.T) {
	h := newHarness(t, map[string]fakeCommand{
		"o/list": {root: true, run: func([]string) spout.Outcome {
			return list(item("Show", nil, act("Show", "o/show")), item("Fail", nil, act("Fail", "o/fail")))
		}},
		"o/show": {run: func([]string) spout.Outcome {
			return spout.Outcome{Kind: spout.ShowDetail, Text: "**bold** text\n\n- one\n- two"}
		}},
		"o/fail": {run: func([]string) spout.Outcome {
			return spout.Outcome{Kind: spout.ShowError, Text: "o/fail failed\n\n# @spout.item x title"}
		}},
	})
	h.press("enter", "enter")
	if v := ansi.Strip(h.m.View().Content); strings.Contains(v, "**") || !strings.Contains(v, "bold text") || !strings.Contains(v, "• one") {
		t.Errorf("a Detail renders Markdown:\n%s", v)
	}
	h.press("esc", "down", "enter")
	if v := ansi.Strip(h.m.View().Content); !strings.Contains(v, "# @spout.item x title") {
		t.Errorf("an error is plain text:\n%s", v)
	}
}

func TestImagesThatCannotBeShown(t *testing.T) {
	h := newHarness(t, map[string]fakeCommand{
		"o/files": {root: true, run: func([]string) spout.Outcome {
			return list(withDetail(item("a", nil, act("Open", "o/open")),
				"![shot](/no/such/shot.png)\n\n![](https://example.com/web.png)\n\n![](data:image/png;base64,AAAA)\n\nafter"))
		}},
	})
	h.send(tea.WindowSizeMsg{Width: 120, Height: 12})
	h.press("enter")
	v := ansi.Strip(h.m.View().Content)
	for _, want := range []string{"shot: open /no/such/shot.png: no such file", "web.png: https: only local files and data: URIs",
		"image: not a PNG, JPEG or GIF image", "after"} {
		if !strings.Contains(v, want) {
			t.Errorf("the pane says %q:\n%s", want, v)
		}
	}
}

func TestImageSizes(t *testing.T) {
	h := newHarness(t, map[string]fakeCommand{
		"o/files": {root: true, run: func([]string) spout.Outcome {
			return list(
				withDetail(item("small", nil, act("Open", "o/open")), pictureMD(64, 32)),
				withDetail(item("wide", nil, act("Open", "o/open")), pictureMD(720, 112)),
			)
		}},
	})
	h.send(tea.WindowSizeMsg{Width: 100, Height: 12})
	h.press("enter")
	// 8×16 pixel cells: a 64×32 image is 8×2 cells, and keeps that size.
	if v := h.m.View().Content; strings.Count(v, "▀") != 8*2 {
		t.Errorf("a small image is not enlarged:\n%s", v)
	}
	h.press("down")
	// The pane's content is 45×7 cells, and the image 90×7 at its own size.
	if v := h.m.View().Content; strings.Count(v, "▀") != 45*4 {
		t.Errorf("a wide image shrinks to the pane's width:\n%s", v)
	}
	h.send(tea.WindowSizeMsg{Width: 240, Height: 12})
	// The pane's content stops at 80 columns, however wide the pane.
	if v := h.m.View().Content; strings.Count(v, "▀") != 80*6 {
		t.Errorf("an image is no wider than the pane's measure:\n%s", v)
	}
}

// pictures is a List of Items whose details are images, which open a Detail
// showing the same image.
func pictures() map[string]fakeCommand {
	wide, small := pictureMD(720, 112), pictureMD(64, 32)
	return map[string]fakeCommand{
		"o/files": {root: true, run: func([]string) spout.Outcome {
			return list(
				withDetail(item("wide", nil, act("Open", "o/show", wide)), wide),
				withDetail(item("small", nil, act("Open", "o/show", small)), small),
			)
		}},
		"o/show": {run: func(args []string) spout.Outcome {
			return spout.Outcome{Kind: spout.ShowDetail, Text: args[0]}
		}},
	}
}

// kittyTerminal answers the startup queries as a terminal with the kitty
// graphics protocol and 8×16 pixel cells does.
func kittyTerminal(h *harness) {
	h.send(uv.KittyGraphicsEvent{Options: kitty.Options{ID: kittyQueryID}, Payload: []byte("OK")})
	h.send(uv.CellSizeEvent{Width: 8, Height: 16})
}

// graphics is what the model wrote to the terminal with the kitty graphics
// protocol since raw was last cleared.
func (h *harness) graphics() []string {
	var out []string
	for _, r := range h.raw {
		if strings.HasPrefix(r, "\x1b_G") {
			out = append(out, r)
		}
	}
	return out
}

func TestKittyImages(t *testing.T) {
	h := newHarness(t, pictures())
	kittyTerminal(h)
	h.send(tea.WindowSizeMsg{Width: 100, Height: 12})
	h.raw = nil
	h.press("enter")
	// The pane's content is 45×7 cells; the image shrinks to its width.
	if g := h.graphics(); len(g) != 1 || !strings.Contains(g[0], "a=T,U=1,f=100,q=2,i=16,p=1,c=45,r=4,") {
		t.Fatalf("the image under the cursor is sent once, placed to fit the pane: %q", g)
	}
	v := h.m.View().Content
	if strings.Count(v, string(kitty.Placeholder)) != 45*4 || !strings.Contains(v, "\x1b[38;5;16m") {
		t.Errorf("the pane draws the image with placeholder cells of its ID:\n%q", v)
	}
	if strings.Contains(v, "▀") {
		t.Error("no half blocks are drawn where the terminal draws the image")
	}

	h.press("down")
	if g := h.graphics(); len(g) != 2 || !strings.Contains(g[1], "i=17,p=1,c=8,r=2,") {
		t.Errorf("another image gets another ID, at its own size: %q", g[1:])
	}
	h.press("up")
	if g := h.graphics(); len(g) != 2 {
		t.Errorf("an image the terminal holds is not sent again: %q", g[2:])
	}

	h.send(tea.WindowSizeMsg{Width: 100, Height: 8})
	if g := h.graphics(); g[len(g)-1] != kittyPlace(16, image.Pt(39, 3)) {
		t.Errorf("a resize moves the placement without sending the image: %q", g[len(g)-1])
	}
	if strings.Count(h.m.View().Content, string(kitty.Placeholder)) != 39*3 {
		t.Errorf("the placeholders follow the new placement:\n%q", h.m.View().Content)
	}

	h.press("enter")
	if g := h.graphics(); g[len(g)-1] != kittyPlace(16, image.Pt(64, 5)) {
		t.Errorf("a Detail showing the same image moves its placement: %q", g[len(g)-1])
	}
	if !strings.Contains(h.m.View().Content, "\x1b[38;5;16m") {
		t.Error("the Detail draws the image with placeholder cells")
	}

	release := h.m.ReleaseImages()
	for _, id := range []int{16, 17} {
		if !strings.Contains(release, kittyDelete(id)) {
			t.Errorf("image %d is freed at the end: %q", id, release)
		}
	}
}

func TestPicturesAreLetGo(t *testing.T) {
	var items []spout.Item
	for i := range maxPictures + 1 {
		items = append(items, withDetail(item(fmt.Sprint(i), nil, act("Open", "o/open")), pictureMD(i+2, 2)))
	}
	h := newHarness(t, map[string]fakeCommand{
		"o/files": {root: true, run: func([]string) spout.Outcome { return list(items...) }},
	})
	kittyTerminal(h)
	h.send(tea.WindowSizeMsg{Width: 100, Height: 12})
	h.press("enter")
	for range maxPictures {
		h.press("down")
	}
	if len(h.m.pictures) != maxPictures || !slices.Contains(h.raw, kittyDelete(16)) {
		t.Fatalf("past %d pictures the one used longest ago goes, and leaves the terminal, %d kept", maxPictures, len(h.m.pictures))
	}
	// Its ID went to the last picture, which is now the one used longest
	// ago, so coming back to the first takes the ID back.
	h.raw = nil
	for range maxPictures {
		h.press("up")
	}
	if g := h.graphics(); len(g) != 2 || g[0] != kittyDelete(16) || !strings.Contains(g[1], "a=T,") || !strings.Contains(g[1], "i=16,") {
		t.Errorf("a picture let go is read and sent again: %q", g)
	}
}

func TestNoKittyWithoutAnswer(t *testing.T) {
	h := newHarness(t, pictures())
	h.send(uv.KittyGraphicsEvent{Options: kitty.Options{ID: kittyQueryID}, Payload: []byte("ENOTSUPPORTED:")})
	h.send(tea.WindowSizeMsg{Width: 100, Height: 12})
	h.press("enter")
	v := h.m.View().Content
	if len(h.graphics()) != 0 || strings.ContainsRune(v, kitty.Placeholder) || !strings.Contains(v, "▀") {
		t.Errorf("a terminal that does not answer OK gets half blocks, graphics = %q:\n%s", h.graphics(), v)
	}
	if h.m.ReleaseImages() != "" {
		t.Error("nothing is freed when nothing was sent")
	}
}

func TestKittyNeeds256Colours(t *testing.T) {
	h := newHarness(t, pictures())
	kittyTerminal(h)
	h.send(tea.ColorProfileMsg{Profile: colorprofile.ANSI})
	h.send(tea.WindowSizeMsg{Width: 100, Height: 12})
	h.press("enter")
	if strings.ContainsRune(h.m.View().Content, kitty.Placeholder) {
		t.Error("16 colours cannot carry an image ID, so the pane uses half blocks")
	}
}

func TestReloadAfterInstall(t *testing.T) {
	h := newHarness(t, map[string]fakeCommand{
		"o/shop": {root: true, run: func([]string) spout.Outcome {
			return list(item("thing", nil, act("Install", "o/install")))
		}},
		"o/install": {run: func([]string) spout.Outcome {
			return spout.Outcome{Kind: spout.ShowToast, Text: "Installed Thing", Reload: true}
		}},
	})
	// The commands the registry loads again: the built-ins, and one that the
	// install added.
	dir := t.TempDir()
	path := filepath.Join(dir, "o", "thing", "main.sh")
	os.MkdirAll(filepath.Dir(path), 0o755)
	os.WriteFile(path, []byte("#!/bin/sh\n# @spout.root Thing\n# @spout.output hud\n"), 0o755)
	h.m.reg.Paths = spout.Paths{Commands: dir}

	h.press("enter", "enter")
	if h.m.toast != "Installed Thing" || h.breadcrumb() != "Spout › o/shop" {
		t.Fatalf("toast = %q, breadcrumb = %q", h.m.toast, h.breadcrumb())
	}
	var roots []string
	for _, it := range h.m.stack[0].list.items {
		roots = append(roots, it.Title)
	}
	if !slices.Equal(roots, []string{"Store", "Thing"}) {
		t.Errorf("the root List is built again from the loaded commands: %v", roots)
	}
}

func TestCursorFollowsAnItemWhoseKindChanged(t *testing.T) {
	installed := false
	h := newHarness(t, map[string]fakeCommand{
		"o/shop": {root: true, run: func([]string) spout.Outcome {
			thing := item("Thing", []string{"thing"}, act("Install", "o/install"))
			var items []spout.Item
			if installed {
				thing.Kind = "installed"
			} else {
				items = append(items, item("Update all", nil))
			}
			return list(append(items, item("Other", []string{"other"}), thing, item("Last", []string{"last"}))...)
		}},
		"o/install": {run: func([]string) spout.Outcome {
			installed = true
			return spout.Outcome{Kind: spout.ShowToast, Text: "Installed Thing"}
		}},
	})
	// Installing changes Thing's kind, and the Item above it goes away.
	h.press("enter", "down", "down", "enter")
	if h.m.toast != "Installed Thing" || h.selected() != "Thing" {
		t.Errorf("the cursor stays on Thing, found by its title: selected %q, toast %q", h.selected(), h.m.toast)
	}
}
