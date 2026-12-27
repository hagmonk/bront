package grep

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func readingFixture(t *testing.T, q, body string) *picker {
	t.Helper()
	x := &Index{}
	x.addPane(Pane{Session: "work", Tab: 8, Window: "board", Label: "Editor"}, body, nil)
	p := &picker{ctx: t.Context(), index: x, q: Query{Words: true, Text: q}, width: 145, height: 34}
	p.Update(p.Init()())
	t.Cleanup(func() { p.cancel() })
	return p
}

func TestQueryEditor(t *testing.T) {
	p := readingFixture(t, "a💻e\u0301", "a💻e\u0301")
	for _, k := range []tea.KeyPressMsg{{Code: tea.KeyTab}, {Code: tea.KeyTab, Mod: tea.ModShift}, {Code: tea.KeyLeft}} {
		p.Update(k)
	}
	if p.cursor != len("a💻") || p.reader.pos != 0 || p.waiting {
		t.Fatal("Tab or Left navigated matches")
	}
	_, cmd := p.Update(tea.KeyPressMsg{Code: tea.KeyBackspace})
	p.Update(cmd())
	_, cmd = p.Update(tea.PasteMsg{Content: "💻"})
	p.Update(cmd())
	if p.q.Text != "a💻e\u0301" || p.cursor != len("a💻") {
		t.Fatal(p.q.Text, p.cursor)
	}
	p.Update(tea.KeyPressMsg{Code: tea.KeyRight})
	if p.cursor != len(p.q.Text) {
		t.Fatal("cursor split combining sequence")
	}
	p.Update(tea.KeyPressMsg{Code: tea.KeyHome})
	_, cmd = p.Update(tea.KeyPressMsg{Code: tea.KeyDelete})
	p.Update(cmd())
	if p.q.Text != "💻e\u0301" || p.cursor != 0 {
		t.Fatal(p.q.Text)
	}
}

func TestPreviewRegions(t *testing.T) {
	p := readingFixture(t, "hit", "zero\nhit first\nbridge\nhit second\nfour\nfive\nsix\nseven\neight\nhit last hit\nend")
	d := &p.reader
	if d.count() != 4 {
		t.Fatal(d)
	}
	d.pos = 0
	rows := strings.Join(p.passages(85, 40), "\n")
	text := ansi.Strip(rows)
	if strings.Count(text, "bridge") != 1 || !strings.Contains(text, "⋯") || strings.Contains(text, "six") ||
		strings.Index(text, "first") > strings.Index(text, "last") || strings.Count(rows, activeMark) != 1 {
		t.Fatal(text)
	}
	d.pos = 2
	p.Update(tea.KeyPressMsg{Code: 'n', Mod: tea.ModCtrl})
	rows = strings.Join(p.passages(85, 40), "\n")
	if !strings.Contains(rows, "last "+activeMark+"hit") {
		t.Fatal(rows)
	}
	p.Update(tea.KeyPressMsg{Code: tea.KeyF3})
	if d.pos != 0 {
		t.Fatal("did not wrap")
	}
	p.Update(tea.KeyPressMsg{Code: 'p', Mod: tea.ModCtrl})
	if d.pos != 3 {
		t.Fatal("did not reverse")
	}
	p.Update(tea.KeyPressMsg{Code: 'o', Mod: tea.ModCtrl})
	text = ansi.Strip(strings.Join(p.passages(85, 40), "\n"))
	if strings.Contains(text, "bridge") || strings.Contains(text, "zero") || strings.Count(text, "hit") != 4 {
		t.Fatal(text)
	}
}

func TestLongAndRepeatedPreview(t *testing.T) {
	p := readingFixture(t, "hit", strings.Repeat("hit here\n", 60)+strings.Repeat("hit ", 85))
	if p.reader.count() != 145 || len(p.reader.spots) != 2 {
		t.Fatal(p.reader)
	}
	p.reader.pos = 59
	rows := strings.Join(p.passages(65, 20), "\n")
	if !strings.Contains(ansi.Strip(rows), "×60") || !strings.Contains(ansi.Strip(rows), "60  hit here") {
		t.Fatal(rows)
	}
	p.reader.pos = 143
	rows = strings.Join(p.passages(50, 20), "\n")
	if !strings.Contains(rows, activeMark+"hit") {
		t.Fatal("late match missing", rows)
	}
	var body strings.Builder
	for i := range 120 {
		fmt.Fprintf(&body, "hit %d\n", i)
	}
	p = readingFixture(t, "hit", body.String())
	p.reader.pos = 72
	lines := p.passages(50, 15)
	if len(lines) != 15 || !strings.Contains(lines[7], activeMark+"hit") {
		t.Fatal(lines)
	}
}

func TestPathAndHierarchy(t *testing.T) {
	path := "~/src/github.com/example/kicad-symbols-ttf/src/kicad_symbols_ttf/specimen.py"
	p := readingFixture(t, "kicad", path)
	view := p.View().Content
	if project(p.results[0].Pane) != "" || project(Pane{Cwd: path}) != "kicad-symbols-ttf" {
		t.Fatal("only the working directory identifies a checkout")
	}
	for _, s := range []string{bold + "board", italic + "Editor", dim + " / ", bold + "specimen.py", mark + "kicad", activeMark + "kicad", underline + "Relevance", bold + "Enter"} {
		if !strings.Contains(view, s) {
			t.Fatalf("missing %q in %q", s, view)
		}
	}
	if strings.Contains(view, " ms") || strings.Contains(view, "whole-word") {
		t.Fatal("diagnostic noise")
	}
	styled := styledLine(path, []interval{{25, 30}}, 0, 120, "")
	if ansi.Strip(styled) != path || !strings.Contains(styled, dim+"~/src/github.com/example/") {
		t.Fatal(styled)
	}
	p.Update(tea.KeyPressMsg{Code: tea.KeyF1})
	if !p.help || !strings.Contains(p.View().Content, "Query and ranking") {
		t.Fatal("missing help")
	}
	p.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	p.Update(tea.KeyPressMsg{Code: 'l', Mod: tea.ModCtrl})
	if !p.compact || len(p.list(80, 12)) != 2 {
		t.Fatal("compact mode")
	}
}

func TestFloatingDismissal(t *testing.T) {
	p := readingFixture(t, "ok", "ok")
	if _, cmd := p.Update(focusEnded{errors.New("unavailable")}); cmd != nil || p.watchErr == nil {
		t.Fatal("watch error dismissed search")
	}
	if _, cmd := p.Update(focusEnded{}); cmd == nil || p.selected != nil {
		t.Fatal("did not cancel on focus loss")
	}
}
