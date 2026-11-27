package tui

import (
	"context"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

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
}

// fakeCommand is a command of the test registry: its outcome for given args.
type fakeCommand struct {
	start, actions bool
	run            func(args []string) spout.Outcome
}

func newHarness(t *testing.T, cmds map[string]fakeCommand) *harness {
	t.Helper()
	reg := &spout.Registry{Commands: map[string]*spout.Command{}}
	for name, c := range cmds {
		reg.Commands[name] = &spout.Command{Name: name, Title: name, Start: c.start, Actions: c.actions}
	}
	h := &harness{t: t}
	h.m = New(reg, "/commands")
	h.m.after = func(_ time.Duration, msg tea.Msg) tea.Cmd {
		h.timers = append(h.timers, msg)
		return nil
	}
	h.m.execute = func(_ context.Context, name string, args []string) spout.Outcome {
		if strings.HasPrefix(name, "spout/") {
			return spout.Execute(context.Background(), reg, name, args)
		}
		return cmds[name].run(args)
	}
	h.send(tea.WindowSizeMsg{Width: 80, Height: 12})
	return h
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
	"enter":  {Code: tea.KeyEnter},
	"esc":    {Code: tea.KeyEscape},
	"up":     {Code: tea.KeyUp},
	"down":   {Code: tea.KeyDown},
	"pgdown": {Code: tea.KeyPgDown},
	"space":  {Code: tea.KeySpace, Text: " "},
	"ctrl+c": {Code: 'c', Mod: tea.ModCtrl},
	"ctrl+n": {Code: 'n', Mod: tea.ModCtrl},
	"ctrl+u": {Code: 'u', Mod: tea.ModCtrl},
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
	t := h.m.top()
	if len(t.matches) == 0 {
		return ""
	}
	return t.items[t.matches[t.cursor].index].Title
}

func (h *harness) breadcrumb() string { return h.m.breadcrumb() }

func list(items ...spout.Item) spout.Outcome {
	return spout.Outcome{Kind: spout.ShowList, Items: items}
}

func item(command, title string, args ...string) spout.Item {
	return spout.Item{Command: command, Title: title, Args: args}
}

// processes returns commands modelled on the Kill Process example: a start
// List of processes, an ActionPanel per process, and a kill that returns.
func processes(alive map[string]bool) map[string]fakeCommand {
	return map[string]fakeCommand{
		"o/procs": {start: true, run: func([]string) spout.Outcome {
			var items []spout.Item
			for _, p := range []string{"alpha", "beta", "gamma", "delta"} {
				if alive[p] {
					items = append(items, item("o/actions", p, p))
				}
			}
			return list(items...)
		}},
		"o/actions": {actions: true, run: func(args []string) spout.Outcome {
			return list(
				item("o/kill", "Quit "+args[0], args[0]),
				item(spout.ConfirmAlertCommand, "Force quit "+args[0], "o/kill", args[0]),
			)
		}},
		"o/kill": {run: func(args []string) spout.Outcome {
			alive[args[0]] = false
			return spout.Outcome{Kind: spout.Finish, Then: spout.Return, Message: "Quit " + args[0]}
		}},
	}
}

func allAlive() map[string]bool {
	return map[string]bool{"alpha": true, "beta": true, "gamma": true, "delta": true}
}

func TestPopRestoresSearchAndCursor(t *testing.T) {
	h := newHarness(t, processes(allAlive()))
	h.press("enter")
	if got := h.breadcrumb(); got != "Spout › o/procs" {
		t.Fatalf("breadcrumb = %q", got)
	}
	h.typeText("a")
	h.press("down")
	before := h.selected()
	h.press("enter")
	if got := h.breadcrumb(); got != "Spout › o/procs › "+before {
		t.Fatalf("breadcrumb = %q", got)
	}
	if h.m.input.Value() != "" {
		t.Errorf("a pushed List starts with empty search text, got %q", h.m.input.Value())
	}
	h.press("esc")
	if h.m.input.Value() != "a" || h.selected() != before {
		t.Errorf("after pop: search %q, selected %q; want %q, %q", h.m.input.Value(), h.selected(), "a", before)
	}
}

func TestReturnSkipsActionsAndKeepsPosition(t *testing.T) {
	alive := allAlive()
	h := newHarness(t, processes(alive))
	h.press("enter")         // o/procs
	h.press("down", "enter") // beta's ActionPanel
	h.press("enter")         // Quit beta
	if got := h.breadcrumb(); got != "Spout › o/procs" {
		t.Fatalf("return should skip the ActionPanel, breadcrumb = %q", got)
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
		"o/list": {start: true, run: func([]string) spout.Outcome {
			var items []spout.Item
			for _, n := range names {
				items = append(items, item("o/touch", n, n))
			}
			return list(items...)
		}},
		"o/touch": {run: func([]string) spout.Outcome {
			names = names[1:]
			return spout.Outcome{Kind: spout.Finish, Then: spout.Return}
		}},
	})
	h.press("enter")
	h.press("down", "down", "enter")
	if h.selected() != "c" || h.m.top().cursor != 1 {
		t.Errorf("selected %q at %d; the cursor should follow c to position 1", h.selected(), h.m.top().cursor)
	}
}

func TestAlertReturnSkipsAlertAndActions(t *testing.T) {
	alive := allAlive()
	h := newHarness(t, processes(alive))
	h.press("enter", "enter") // alpha's ActionPanel
	h.press("down", "enter")  // Force quit alpha
	if h.m.top().kind != alertView || !strings.Contains(h.m.View().Content, "Force quit alpha?") {
		t.Fatalf("want an Alert asking to force quit alpha:\n%s", h.m.View().Content)
	}
	h.press("esc")
	if h.m.top().kind != listView || !alive["alpha"] {
		t.Fatal("Esc cancels the Alert")
	}
	h.press("enter", "enter")
	if alive["alpha"] {
		t.Fatal("confirming runs the command")
	}
	if got := h.breadcrumb(); got != "Spout › o/procs" {
		t.Errorf("return should skip the Alert and the ActionPanel, breadcrumb = %q", got)
	}
	if h.selected() != "beta" {
		t.Errorf("selected = %q, want beta", h.selected())
	}
}

func TestReturnKeepsSearchAndFindsSameItem(t *testing.T) {
	h := newHarness(t, map[string]fakeCommand{
		"o/list": {start: true, run: func([]string) spout.Outcome {
			return list(item("o/act", "one", "1"), item("o/act", "two", "2"), item("o/act", "three", "3"))
		}},
		"o/act": {run: func([]string) spout.Outcome {
			return spout.Outcome{Kind: spout.Finish, Then: spout.Return, Message: "done"}
		}},
	})
	h.press("enter")
	h.typeText("t")
	h.press("down")
	want := h.selected()
	h.press("enter")
	if h.m.input.Value() != "t" || h.selected() != want {
		t.Errorf("search %q, selected %q; want %q, %q", h.m.input.Value(), h.selected(), "t", want)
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
	if h.m.top().cursor != 0 {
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
	h.press("enter", "enter", "enter") // o/procs, alpha's ActionPanel, Quit alpha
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
	h.press("enter", "enter")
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
		"o/list": {start: true, run: func([]string) spout.Outcome {
			return list(item("o/done", "Done"))
		}},
		"o/done": {run: func([]string) spout.Outcome {
			return spout.Outcome{Kind: spout.Finish, Then: spout.Hide, Message: "All done"}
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
		"o/list": {start: true, run: func([]string) spout.Outcome {
			return list(item(spout.DetailCommand, "Show", long), item("o/fail", "Fail"))
		}},
		"o/fail": {run: func([]string) spout.Outcome {
			return spout.Outcome{Kind: spout.ShowDetail, Text: "broken", ExitCode: 1}
		}},
	})
	h.press("enter", "enter")
	if h.m.top().kind != detailView {
		t.Fatal("want a Detail")
	}
	h.press("up")
	if h.m.top().scroll != 0 {
		t.Error("scroll should stop at the top")
	}
	h.press("space", "pgdown", "pgdown", "pgdown")
	if want := len(h.m.detailLines(h.m.top())) - h.m.detailRows(); h.m.top().scroll != want {
		t.Errorf("scroll = %d, want the bottom, %d", h.m.top().scroll, want)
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
	if len(h.m.top().matches) != 0 {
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
	if len(h.m.top().matches) != 4 {
		t.Errorf("clearing the search shows every Item, got %d", len(h.m.top().matches))
	}
}

func TestNoResults(t *testing.T) {
	h := newHarness(t, map[string]fakeCommand{
		"o/empty": {start: true, run: func([]string) spout.Outcome { return list() }},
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

func TestNoStartCommands(t *testing.T) {
	h := newHarness(t, map[string]fakeCommand{})
	if h.m.top().kind != detailView || !strings.Contains(h.m.top().text, "/commands") {
		t.Errorf("root = %#v", h.m.top())
	}
}
