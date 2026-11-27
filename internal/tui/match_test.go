package tui

import (
	"reflect"
	"testing"

	"spout/internal/spout"
)

func titles(items []spout.Item, ms []match) []string {
	var out []string
	for _, m := range ms {
		out = append(out, items[m.index].Title)
	}
	return out
}

func TestFilter(t *testing.T) {
	items := []spout.Item{
		{Title: "sleep", Keywords: "68453"},
		{Title: "Safari", Keywords: "browser web"},
		{Title: "sshd", Subtitle: "pid 12", Keywords: "12"},
		{Title: "Slack"},
	}
	tests := []struct {
		search string
		want   []string
	}{
		{"", []string{"sleep", "Safari", "sshd", "Slack"}},
		{"   ", []string{"sleep", "Safari", "sshd", "Slack"}},
		{"sl", []string{"sleep", "Slack"}},
		{"browser", []string{"Safari"}},
		{"sleep 684", []string{"sleep"}},
		{"sleep 12", nil},
		{"pid", nil}, // subtitles are not matched
	}
	for _, tt := range tests {
		if got := titles(items, filter(items, tt.search)); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("filter(%q) = %v, want %v", tt.search, got, tt.want)
		}
	}
}

func TestFilterRanksKeywords(t *testing.T) {
	items := []spout.Item{
		{Title: "anchor", Keywords: "ship tool"},
		{Title: "grinning face", Keywords: "face grin happy laugh"},
		{Title: "face with tears of joy", Keywords: "crying face feels funny haha happy hehe hilarious joy laugh lmao lol rofl"},
		{Title: "ship", Keywords: "boat passenger travel"},
	}
	for search, want := range map[string]string{
		"lol":  "face with tears of joy", // a long keyword list does not bury an exact keyword
		"ship": "ship",                   // a title match beats an equal keyword match
	} {
		if got := titles(items, filter(items, search)); len(got) == 0 || got[0] != want {
			t.Errorf("filter(%q) = %v, want %q first", search, got, want)
		}
	}
}

func TestFilterHighlightsTitleOnly(t *testing.T) {
	items := []spout.Item{{Title: "sleep", Keywords: "68453"}}
	ms := filter(items, "sp 684")
	if len(ms) != 1 || !reflect.DeepEqual(ms[0].highlight, []int{0, 4}) {
		t.Errorf("filter = %#v", ms)
	}
}
