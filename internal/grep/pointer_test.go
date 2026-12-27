package grep

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func press(p *picker, x, y int) tea.Cmd {
	_, cmd := p.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: x, Y: y})
	p.View()
	return cmd
}
func wheel(p *picker, x, y int, b tea.MouseButton) {
	p.Update(tea.MouseWheelMsg{Button: b, X: x, Y: y})
	p.View()
}

func TestPickerMouse(t *testing.T) {
	x := &Index{}
	for i := range 19 {
		x.addPane(Pane{Window: fmt.Sprint("pane ", i), BlockID: fmt.Sprint(i)}, "KiCad", nil)
	}
	for _, tc := range []struct {
		width, height int
		compact       bool
	}{{218, 65, false}, {161, 22, false}, {80, 24, false}, {72, 24, true}} {
		p := searchFixture(t, x)
		p.width, p.height, p.compact = tc.width, tc.height, tc.compact
		if p.View().MouseMode != tea.MouseModeCellMotion {
			t.Fatal("missing SGR")
		}
		y := p.frame.body + 1 + p.frame.stride
		if p.frame.stride == 3 {
			press(p, 5, y-1)
			if p.pos != 0 {
				t.Fatal("clicked spacer")
			}
		}
		press(p, 5, y)
		if p.pos != 1 || p.selected != nil {
			t.Fatal(tc, p.pos)
		}
		wheel(p, 5, y, tea.MouseWheelDown)
		if p.pos != 2 {
			t.Fatal(p.pos)
		}
		for range 20 {
			wheel(p, 5, y, tea.MouseWheelDown)
		}
		if p.pos != 18 {
			t.Fatal("wrapped list")
		}
		f := p.frame
		y = f.body + 1
		if f.stride > 1 {
			y++
		}
		press(p, 5, y)
		if p.pos != f.start || p.top != f.start {
			t.Fatal("list shifted", tc, p.pos, p.top, f.start)
		}
		if press(p, 5, y) == nil || p.selected == nil || p.selected.BlockID != fmt.Sprint(f.start) {
			t.Fatal("double-click", tc)
		}
	}
}

func TestPreviewWheelAndMatchClicks(t *testing.T) {
	var lines strings.Builder
	for i := range 120 {
		fmt.Fprintf(&lines, "row%03d hit 界 hit\n", i)
	}
	for _, width := range []int{160, 80} {
		p := readingFixture(t, "hit", strings.TrimSuffix(lines.String(), "\n"))
		p.width, p.height = width, 25
		p.reader.pos = 0
		first := p.View().Content
		x, y := p.frame.previewX+10, p.frame.textY
		if len(p.frame.targets) < 4 {
			t.Fatal("missing hit boxes")
		}
		second := p.frame.targets[1]
		press(p, second.x, second.y)
		if p.reader.pos != 1 || p.pos != 0 {
			t.Fatal("wrong occurrence", p.reader.pos)
		}
		preview := func() string {
			line := strings.Split(ansi.Strip(p.View().Content), "\n")[p.frame.textY]
			return line
		}
		for i := range 120 {
			if !strings.Contains(preview(), fmt.Sprintf("row%03d", min(i, 120-p.frame.page))) {
				t.Fatalf("skipped row %d %s", i, preview())
			}
			wheel(p, x, y, tea.MouseWheelDown)
		}
		if p.pos != 0 || p.reader.pos != 1 || p.cursor != 3 {
			t.Fatal("wheel changed selection")
		}
		for range 120 {
			wheel(p, x, y, tea.MouseWheelUp)
		}
		if !strings.Contains(preview(), "row000") {
			t.Fatal("did not return to start")
		}
		p.keypress("ctrl+p", "")
		if p.pin != nil || p.View().Content != first {
			t.Fatal("navigation did not restore follow mode")
		}
	}
}

func TestMatchOrderBeyondExcerptCap(t *testing.T) {
	p := readingFixture(t, "hit", "> hit oldest\n"+strings.Repeat("hit other\n", 100)+"hit latest hit")
	p.View()
	button := func(key string) {
		for _, c := range p.frame.controls {
			if c.key == key {
				press(p, c.x, c.y)
				return
			}
		}
		t.Fatal("control missing", key)
	}
	button("ctrl+d")
	if p.reader.pos != 102 || !strings.Contains(ansi.Strip(p.excerpt(p.results[0], 60, "")), "latest") {
		t.Fatal("newest", p.reader.pos)
	}
	p.keypress("ctrl+n", "")
	if p.reader.pos != 101 {
		t.Fatal(p.reader.pos)
	}
	button("ctrl+d")
	if p.reader.pos != 0 || !strings.Contains(ansi.Strip(p.excerpt(p.results[0], 60, "")), "oldest") {
		t.Fatal("oldest", p.reader.pos)
	}
	button("ctrl+d")
	if p.opts.order != "best" {
		t.Fatal(p.opts.order)
	}
	button("ctrl+t")
	if p.opts.sort != "lines" {
		t.Fatal(p.opts.sort)
	}
	button("f1")
	if !p.help {
		t.Fatal("help")
	}
	button("esc")
	if p.help {
		t.Fatal("help stayed open")
	}
}

func TestQueryPointer(t *testing.T) {
	p := readingFixture(t, "界éabc", "界éabc")
	p.View()
	press(p, p.frame.promptX+3, 0)
	if p.cursor != len("界é") {
		t.Fatal(p.cursor)
	}
	p.waiting = true
	if press(p, 5, 3) != nil || press(p, 5, 3) != nil || p.selected != nil {
		t.Fatal("activated stale result")
	}
}
func TestOrderDefaultAndHeader(t *testing.T) {
	x := &Index{}
	x.addPane(Pane{ProgramTitle: "KiCad design", BlockID: "first"}, "kicad original\nlatest KiCad", nil)
	x.addPane(Pane{Window: "KiCad design", BlockID: "second"}, "kicad original\nlatest KiCad", nil)
	p := &picker{ctx: t.Context(), index: x, q: Query{Text: "kicad"}, width: 180, height: 25, opts: options{order: "newest", sort: "recent", input: map[string]int{"second": 1, "first": 2}}}
	p.Update(p.Init()())
	defer p.cancel()
	p.View()
	if p.results[0].BlockID != "second" || p.reader.pos != 2 {
		t.Fatal("defaults ignored")
	}
	press(p, p.frame.previewX+1, p.frame.previewY)
	if p.reader.pos != 0 {
		t.Fatal("title occurrence")
	}
	p.keypress("ctrl+t", "")
	if p.results[0].BlockID != "first" || p.opts.sort != "oldest" {
		t.Fatal("oldest input")
	}
	p.keypress("ctrl+t", "")
	if p.results[0].BlockID != "first" || p.opts.sort != "relevance" {
		t.Fatal("restore capture order")
	}
}

func TestPreviewWheelWithoutQuery(t *testing.T) {
	p := readingFixture(t, "", strings.Repeat("body\n", 64)+"last line")
	p.View()
	wheel(p, p.frame.previewX+1, p.frame.previewY+4, tea.MouseWheelUp)
	if p.tail != 1 || strings.Contains(p.View().Content, "last line") {
		t.Fatal("end stayed pinned")
	}
	wheel(p, p.frame.previewX+1, p.frame.previewY+4, tea.MouseWheelDown)
	if p.tail != 0 || !strings.Contains(p.View().Content, "last line") {
		t.Fatal("missed end")
	}
}
func TestLateClickOnClippedLine(t *testing.T) {
	p := readingFixture(t, "needle", strings.Repeat("needle ", 900))
	p.reader.pos = 899
	p.View()
	for _, target := range p.frame.targets {
		if target.pos == 898 {
			press(p, target.x+target.width-1, target.y)
			if p.reader.pos != 898 {
				t.Fatal(p.reader.pos)
			}
			return
		}
	}
	t.Fatal("clipped occurrences lost their original offsets")
}
