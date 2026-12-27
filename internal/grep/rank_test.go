package grep

import (
	"strings"
	"testing"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestPickerRanking(t *testing.T) {
	x := &Index{}
	add := func(id, title, text string) {
		x.addPane(Pane{BlockID: id, Title: title}, text, nil)
	}
	add("incidental", "", "KiCad connector")
	add("partial", "", strings.Repeat("kicadviewer\n", 50))
	add("active", "", strings.Repeat("KiCad board\n", 30)+"https://example.org/KiCad/file")
	add("project", "KiCad", "unrelated")
	add("tools", "", "")
	x.panes[4].tools = prepare("context", strings.Repeat("KiCad\n", 100), nil)
	add("chat", "", "")
	x.panes[5].said = prepare("said", "Talking about KiCad", nil)
	add("tie", "", "KiCad")
	q := Query{Words: true, Text: "kicad"}
	got, _, err := x.ranked(t.Context(), q)
	if err != nil || len(got) != 7 {
		t.Fatal(len(got), err)
	}
	for i, id := range []string{"project", "chat", "active", "incidental", "tie", "partial", "tools"} {
		if got[i].BlockID != id {
			t.Fatalf("rank %d: %s, want %s", i, got[i].BlockID, id)
		}
	}
	a := got[2]
	if a.Count != 31 || a.rank.whole != 31 || len(a.rank.hits) != previewLimit || a.rank.hits[0].line != 29 {
		t.Fatal(a.rank)
	}
	order(got, true)
	if got[0].BlockID != "tools" {
		t.Fatal(got[0])
	}
	order(got, false)
	if got[0].BlockID != "project" {
		t.Fatal(got[0])
	}
	cli, err := x.search(t.Context(), q, 0)
	if err != nil || cli[0].BlockID != "incidental" || len(cli[2].Hits) != 31 || cli[2].Hits[0].Line != 1 {
		t.Fatal(cli, err)
	}
}

func TestTogetherAndBoundaries(t *testing.T) {
	x := &Index{}
	x.addPane(Pane{BlockID: "split", Title: "KiCad"}, "board", nil)
	x.addPane(Pane{BlockID: "together"}, "KiCad board", nil)
	got, _, err := x.ranked(t.Context(), Query{Words: true, Text: "kicad board"})
	if err != nil || len(got) != 2 || got[0].BlockID != "together" || got[0].rank.hits[0].terms != 2 {
		t.Fatal(got, err)
	}
	for line, want := range map[string]bool{"kicadkicad": false, "kicad_foo": false, "λkicad": false, "kicadview → kicad": true, "(kicad)": true} {
		if wholeWord(line, "kicad", strings.Index(line, "kicad")) != want {
			t.Error(line)
		}
	}
}

func TestCenteredSnippet(t *testing.T) {
	for _, tt := range []struct {
		q              Query
		line, expected string
	}{
		{Query{Text: "kicad"}, strings.Repeat("界", 1000) + "KiCad layout", "KiCad"},
		{Query{Text: "alpha alphabet", Words: true}, "Å ALPHABET", "ALPHABET"},
		{Query{Text: "k[iI]cad", Regex: true}, "é\t\x1b[2J KiCad", "KiCad"},
		{Query{Text: "^$", Regex: true}, "other\n", "│"},
		{Query{Text: "board"}, "The word is board", "board"},
	} {
		x := &Index{}
		x.addPane(Pane{}, tt.line, nil)
		rows, m, err := x.ranked(t.Context(), tt.q)
		if err != nil || len(rows) != 1 {
			t.Fatal(rows, err)
		}
		text := m.snippet(rows[0].rank.hits[0], 20, "")
		if !strings.Contains(text, mark+tt.expected+reset) || !utf8.ValidString(text) || strings.Contains(text, "\x1b[2J") || ansi.StringWidth(text) > 20 {
			t.Errorf("bad snippet %q", text)
		}
		if tt.expected == "board" && ansi.Strip(text) != tt.line {
			t.Error(text)
		}
	}
}

func TestPickerLayoutAndSort(t *testing.T) {
	x := &Index{}
	x.addPane(Pane{Session: "design", Title: "KiCad", BlockID: "one"}, "before\nKiCad project\nafter", nil)
	x.addPane(Pane{Session: "build", BlockID: "two"}, strings.Repeat("debug KiCad\n", 30), nil)
	p := &picker{ctx: t.Context(), index: x, q: Query{Text: "kicad", Words: true}}
	p.Update(p.Init()())
	defer func() { p.cancel() }()
	for _, size := range [][2]int{{218, 58}, {106, 21}, {85, 24}, {42, 14}, {23, 8}, {4, 28}, {1, 1}} {
		p.width, p.height = size[0], size[1]
		view := p.View().Content
		lines := strings.Split(view, "\n")
		if len(lines) > p.height {
			t.Fatal("too many rows", size)
		}
		for _, line := range lines {
			if !utf8.ValidString(line) || ansi.StringWidth(line) > p.width {
				t.Fatalf("%v: line width %d: %q", size, ansi.StringWidth(line), line)
			}
		}
		if p.width >= 80 && (!strings.Contains(view, mark+"KiCad") || !strings.Contains(view, underline+"Relevance") || !strings.Contains(view, "2/2 panes")) {
			t.Fatal(ansi.Strip(view))
		}
	}
	p.width, p.height = 150, 36
	p.Update(tea.KeyPressMsg{Code: 'n', Mod: tea.ModCtrl})
	if p.reader.pos != 1 || !strings.Contains(p.View().Content, "before") {
		t.Fatal(ansi.Strip(p.View().Content))
	}
	p.Update(tea.KeyPressMsg{Code: 't', Mod: tea.ModCtrl})
	if p.results[0].BlockID != "two" || p.reader.count() != 30 {
		t.Fatal(p.results)
	}
	p.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if p.selected == nil || p.selected.BlockID != "two" {
		t.Fatal("wrong destination")
	}
}

func BenchmarkRankedPicker(b *testing.B) {
	x := &Index{}
	for i := range 64 {
		x.addPane(Pane{Tab: i + 1, Session: "build"}, logScreen(i, 32768), nil)
	}
	for b.Loop() {
		r, _, err := x.ranked(b.Context(), Query{Text: "retry", Words: true})
		if err != nil || len(r) != 64 || r[0].Count != 1025 {
			b.Fatal(err)
		}
	}
}
