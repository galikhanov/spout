package tui

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/golden"
	"github.com/charmbracelet/x/exp/teatest/v2"

	"spout/internal/spout"
)

// The tests in this file run the whole program with teatest and compare the
// rendered view, ANSI styles included, with a golden file in testdata.
// Regenerate the files with `go test ./internal/tui -run TestView -update`.

// gallery is a set of fake commands with every kind of view: a List with
// subtitles and accessories whose Items have an ActionPanel and an Alert, a
// Toast, a long Detail, an error, emoji, and a command that blocks until
// release is closed.
func gallery(release chan struct{}) map[string]fakeCommand {
	long := strings.Repeat("Commands print lines; each line names the next command to run and the arguments to give it.\n\n", 12)
	return map[string]fakeCommand{
		"o/procs": {root: true, run: func([]string) spout.Outcome {
			proc := func(name, pid, usage string) spout.Item {
				force := act("Force quit "+name, "o/kill", name)
				force.Confirm = true
				return spout.Item{Kind: "proc", Title: name, Subtitle: "pid " + pid, Accessories: usage, Args: []string{name},
					Actions: []spout.Action{act("Quit "+name, "o/kill", name), force, act("Copy PID", spout.CopyCommand, pid)}}
			}
			return list(
				proc("Safari", "412", "12.5% CPU · 820 MB"),
				proc("Terminal", "98", "3.1% CPU · 210 MB"),
				proc("sleep", "68453", "0.0% CPU · 1 MB"),
				proc("a process with a very long name that will not fit on one line", "7", "0.1% CPU · 4 MB"),
				spout.Item{Kind: "task", Title: "Refresh", Subtitle: "takes a moment", Actions: []spout.Action{act("Refresh", "o/slow")}},
				spout.Item{Kind: "task", Title: "Fail on purpose", Actions: []spout.Action{act("Fail", "o/fail")}},
				spout.Item{Kind: "task", Title: "Read the manual", Actions: []spout.Action{act("Read", spout.DetailCommand, long)}},
			)
		}},
		"o/kill": {run: func(args []string) spout.Outcome {
			return spout.Outcome{Kind: spout.Finish, Output: spout.Toast, Message: "Quit " + args[0] + " (68453)"}
		}},
		"o/slow": {run: func([]string) spout.Outcome {
			<-release
			return list()
		}},
		"o/fail": {run: func([]string) spout.Outcome {
			return spout.Outcome{Kind: spout.ShowDetail, ExitCode: 1, Text: "o/fail failed: exit status 3\n\nsomething went wrong on purpose"}
		}},
		"o/emoji": {root: true, run: func([]string) spout.Outcome {
			return list(
				spout.Item{Kind: "emoji", Title: "☀️  sun", Accessories: "☀️ ⚓️ ♌️", Actions: []spout.Action{act("Copy", spout.CopyCommand, "☀️")}},
				spout.Item{Kind: "emoji", Title: "⚓️  anchor", Actions: []spout.Action{act("Copy", spout.CopyCommand, "⚓️")}},
				spout.Item{Kind: "emoji", Title: "😀  grinning face", Actions: []spout.Action{act("Copy", spout.CopyCommand, "😀")}},
			)
		}},
		"o/empty": {root: true, run: func([]string) spout.Outcome { return list() }},
		"o/files": {root: true, run: func([]string) spout.Outcome {
			open := act("Open", "o/open")
			return list(
				withDetail(spout.Item{Kind: "file", Title: "notes.txt", Subtitle: "~/Documents", Accessories: "2 KB", Actions: []spout.Action{open}},
					"o/about", "notes.txt"),
				withDetail(spout.Item{Kind: "file", Title: "sunset.png", Subtitle: "~/Pictures", Accessories: "1.2 MB", Actions: []spout.Action{act("Open", "o/picture")}},
					"o/picture"),
			)
		}},
		"o/about": {run: func(args []string) spout.Outcome {
			return spout.Outcome{Kind: spout.ShowDetail, Text: args[0] + "\n\nShopping list for the weekend, with a line long enough to wrap in the pane."}
		}},
		"o/picture": {run: func([]string) spout.Outcome {
			return spout.Outcome{Kind: spout.ShowDetail, Image: gradient(16, 8)}
		}},
	}
}

// gradient is a w×h image that fades from red on the left to blue on the
// right, and darkens towards the bottom.
func gradient(w, h int) image.Image {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			shade := 255 - y*128/h
			img.SetNRGBA(x, y, color.NRGBA{uint8(shade * (w - 1 - x) / (w - 1)), 64, uint8(shade * x / (w - 1)), 255})
		}
	}
	return img
}

// viewStep is one thing a view test does: send messages, then wait until the
// program has drawn text containing until.
type viewStep struct {
	send  []tea.Msg
	until string
}

func keys(names ...string) []tea.Msg {
	var out []tea.Msg
	for _, n := range names {
		if k, ok := namedKeys[n]; ok {
			out = append(out, k)
			continue
		}
		for _, r := range n {
			out = append(out, tea.KeyPressMsg{Code: r, Text: string(r)})
		}
	}
	return out
}

type viewCase struct {
	name          string
	width, height int
	warnings      []string
	steps         []viewStep
}

func TestView(t *testing.T) {
	cases := []viewCase{
		{name: "root", steps: []viewStep{{until: "Spout"}}},
		{name: "root_warnings", warnings: []string{"o/old: unknown header @spout.preview", "o/new: names o/missing, which is not installed"},
			steps: []viewStep{{until: "not installed"}}},
		{name: "list", steps: []viewStep{{send: keys("procs", "enter"), until: "Safari"}, {send: keys("down"), until: "Terminal"}}},
		{name: "search", steps: []viewStep{{send: keys("procs", "enter"), until: "Safari"}, {send: keys("sa"), until: "of 7"}}},
		{name: "search_long", width: 40, steps: []viewStep{{send: keys("procs", "enter"), until: "Safari"},
			{send: keys("a very long search text that scrolls"), until: "No matches"}}},
		{name: "no_matches", steps: []viewStep{{send: keys("procs", "enter"), until: "Safari"}, {send: keys("zzz"), until: "No matches"}}},
		{name: "no_results", steps: []viewStep{{send: keys("o/empty", "enter"), until: "No results"}}},
		{name: "actions", steps: []viewStep{{send: keys("procs", "enter"), until: "Safari"}, {send: keys("down", "ctrl+k"), until: "Force quit"}}},
		{name: "actions_ascii", steps: []viewStep{{send: []tea.Msg{tea.ColorProfileMsg{Profile: colorprofile.Ascii}}},
			{send: keys("procs", "enter"), until: "Safari"}, {send: keys("ctrl+k", "down"), until: "Force quit"}}},
		{name: "alert", steps: []viewStep{{send: keys("procs", "enter"), until: "Safari"}, {send: keys("ctrl+k"), until: "Force quit"},
			{send: keys("down", "enter"), until: "Confirm"}}},
		{name: "toast", steps: []viewStep{{send: keys("procs", "enter"), until: "Safari"}, {send: keys("down", "down", "enter"), until: "(68453)"}}},
		{name: "spinner", steps: []viewStep{{send: keys("procs", "enter"), until: "Safari"}, {send: keys("Refresh", "enter"), until: "⠋"}}},
		{name: "detail", steps: []viewStep{{send: keys("procs", "enter"), until: "Safari"}, {send: keys("manual", "enter"), until: "scroll"},
			{send: keys("pgdown"), until: "▐"}}},
		{name: "error", steps: []viewStep{{send: keys("procs", "enter"), until: "Safari"}, {send: keys("Fail", "enter"), until: "on purpose"}}},
		{name: "narrow", width: 40, height: 12, steps: []viewStep{{send: keys("procs", "enter"), until: "Safari"}, {send: keys("down", "down", "ctrl+k"), until: "Force"}}},
		{name: "light", steps: []viewStep{{send: []tea.Msg{tea.BackgroundColorMsg{Color: color.White}}}, {send: keys("procs", "enter"), until: "Safari"}}},
		{name: "ansi16", steps: []viewStep{{send: []tea.Msg{tea.ColorProfileMsg{Profile: colorprofile.ANSI}}}, {send: keys("procs", "enter"), until: "Safari"}}},
		{name: "no_color", steps: []viewStep{{send: []tea.Msg{tea.ColorProfileMsg{Profile: colorprofile.Ascii}}}, {send: keys("procs", "enter"), until: "Safari"}}},
		{name: "item_detail", width: 100, steps: []viewStep{{send: keys("o/files", "enter"), until: "Shopping"}}},
		{name: "item_detail_image", width: 100, steps: []viewStep{{send: keys("o/files", "enter"), until: "Shopping"},
			{send: keys("down"), until: "▀"}}},
		{name: "detail_image", steps: []viewStep{{send: keys("o/files", "enter"), until: "Shopping"},
			{send: keys("down", "enter"), until: "close"}}},
		{name: "emoji_wcwidth", steps: []viewStep{{send: keys("o/emoji", "enter"), until: "grinning"}}},
		{name: "emoji_graphemes", steps: []viewStep{{send: []tea.Msg{tea.ModeReportMsg{Mode: ansi.ModeUnicodeCore, Value: ansi.ModeSet}}},
			{send: keys("o/emoji", "enter"), until: "grinning"}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) { runViewCase(t, c) })
	}
}

func runViewCase(t *testing.T, c viewCase) {
	release := make(chan struct{})
	defer close(release)
	cmds := gallery(release)
	reg := &spout.Registry{Commands: map[string]*spout.Command{}, Warnings: c.warnings}
	for name, fc := range cmds {
		reg.Commands[name] = fc.rootCommand(name)
	}
	m := New(reg, "/commands")
	m.execute = func(ctx context.Context, name string, args []string) spout.Outcome {
		if name == spout.DetailCommand {
			return fakeDetail(args)
		}
		return cmds[name].run(args)
	}
	// Show the spinner at once and freeze it, and keep Toasts on screen, so
	// every run draws the same frame.
	m.after = func(_ time.Duration, msg tea.Msg) tea.Cmd {
		if _, ok := msg.(spinnerShowMsg); ok {
			return func() tea.Msg { return msg }
		}
		return nil
	}

	w, h := c.width, c.height
	if w == 0 {
		w = 80
	}
	if h == 0 {
		h = 20
	}
	tm := teatest.NewTestModel(t, m, teatest.WithInitialTermSize(w, h),
		teatest.WithProgramOptions(tea.WithColorProfile(colorprofile.TrueColor)))
	// A ColorProfileMsg from the program's own detection may arrive first;
	// pin the profile before the steps, which may change it.
	tm.Send(tea.ColorProfileMsg{Profile: colorprofile.TrueColor})
	for _, s := range c.steps {
		for _, msg := range s.send {
			tm.Send(msg)
		}
		if s.until != "" {
			until := s.until
			teatest.WaitFor(t, tm.Output(), func(b []byte) bool { return bytes.Contains(b, []byte(until)) },
				teatest.WithDuration(3*time.Second), teatest.WithCheckInterval(5*time.Millisecond))
		}
	}
	// Messages sent without a wait are applied before Quit is handled.
	if err := tm.Quit(); err != nil {
		t.Fatal(err)
	}
	final := tm.FinalModel(t, teatest.WithFinalTimeout(3*time.Second)).(*Model)
	golden.RequireEqual(t, final.View().Content)
}
