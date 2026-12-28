package grep

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestRoleScope(t *testing.T) {
	const text = "────\n> why is stickybeak burning a core?\n\n○ Thought for 37s (stickybeak core)\n" +
		"stickybeak uses a core\n  └ stickybeak core\n\n$ inspect stickybeak\n  > quoted core\nnew stickybeak output"
	x := &Index{}
	x.addPane(Pane{BlockID: "one", ProgramTitle: "Stickybeak architecture"}, text, nil)
	x.addPane(Pane{BlockID: "mixed", ProgramTitle: "core"}, "› stickybeak\n\ncore", nil)
	x.addPane(Pane{BlockID: "meta", Window: "stickybeak core"}, "", nil)
	x.panes[1].said = prepare("said", "stickybeak core", nil)
	x.panes[1].tools = prepare("context", "stickybeak core", nil)
	p := &picker{ctx: t.Context(), index: x, q: Query{Text: "stickybeak core", Words: true}, width: 185, height: 35, opts: options{order: "newest"}}
	p.Update(p.Init()())
	defer func() { p.cancel() }()
	var first Result
	for _, r := range p.results {
		if r.BlockID == "one" {
			first = r
		}
	}
	if first.rank == nil || first.rank.hits[0].tier != request || !strings.Contains(ansi.Strip(p.excerpt(first, 72, "")), "burning a core") {
		t.Fatal("partial log displaced the user question")
	}
	for _, tc := range []struct {
		scope            string
		lines, n, active int
	}{
		{"input", 2, 3, 8}, {"output", 4, 6, 10}, {"thinking", 1, 2, 4},
	} {
		view := ansi.Strip(p.View().Content)
		col := strings.Index(strings.Split(view, "\n")[0], "F2 ")
		if col < 0 {
			t.Fatal(view)
		}
		cmd := press(p, col, 0)
		if cmd == nil {
			t.Fatal("scope click ignored")
		}
		p.Update(cmd())
		if p.q.Scope != tc.scope || len(p.results) != 1 || p.results[0].BlockID != "one" || p.results[0].rank.contentLines != tc.lines || p.reader.count() != tc.n {
			t.Fatalf("%s: %v, %d occurrences", tc.scope, p.results, p.reader.count())
		}
		_, line, _ := p.reader.current()
		if line+1 != tc.active {
			t.Fatal(line + 1)
		}
		if strings.Contains(p.field("stickybeak", normal, "", 50), mark) {
			t.Fatal("matched metadata outside scope")
		}
		cli, err := x.search(t.Context(), p.q, 0)
		if err != nil || len(cli) != 1 || cli[0].Count != tc.lines || cli[0].Hits[tc.lines-1].Line != tc.active {
			t.Fatal(cli, err)
		}
		p.only = true
		if got := strings.Join(p.passages(110, 26), "\n"); strings.Count(got, mark)+strings.Count(got, activeMark) != tc.n {
			t.Fatal(got)
		}
	}
	p.Update(p.keypress("f2", "")())
	if p.q.Scope != "" || len(p.results) != 3 {
		t.Fatal(p.q, p.results)
	}
}

func TestRoleRefresh(t *testing.T) {
	x, y := &Index{}, &Index{}
	x.addPane(Pane{}, "> hello", nil)
	y.addPane(Pane{Label: "Antigravity"}, "> hello", &x.panes[0])
	if x.panes[0].screen.roles[0] != output || y.panes[0].screen.roles[0] != request {
		t.Fatal("stale capture")
	}
}

func TestWordEditing(t *testing.T) {
	p := readingFixture(t, "stickybeak core", "")
	key := func(k string) {
		if cmd := p.keypress(k, ""); cmd != nil {
			p.Update(cmd())
		}
	}
	_, cmd := p.Update(tea.KeyPressMsg{Code: tea.KeyBackspace, Mod: tea.ModAlt})
	if cmd == nil {
		t.Fatal("missing Alt-Backspace")
	}
	p.Update(cmd())
	if p.q.Text != "stickybeak " {
		t.Fatal(p.q.Text)
	}
	key("ctrl+y")
	key("alt+b")
	key("ctrl+u")
	if p.q.Text != "core" || p.cursor != 0 {
		t.Fatal(p.q.Text, p.cursor)
	}
	key("ctrl+f")
	key("ctrl+k")
	if p.q.Text != "c" {
		t.Fatal(p.q.Text)
	}
	key("ctrl+y")
	key("ctrl+b")
	key("alt+d")
	if p.q.Text != "cor" {
		t.Fatal(p.q.Text)
	}
	p.q.Text = "test /tmp/cafe\u0301-day   道路"
	p.cursor = len(p.q.Text)
	key("alt+left")
	key("ctrl+w")
	if p.q.Text != "test 道路" {
		t.Fatal(p.q.Text)
	}
	key("ctrl+y")
	key("alt+backspace")
	key("alt+backspace")
	if p.q.Text != "test /tmp/道路" {
		t.Fatal(p.q.Text)
	}
	key("alt+right")
	if p.cursor != len(p.q.Text) {
		t.Fatal(p.cursor)
	}
}
