package grep

import (
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func searchFixture(t *testing.T, x *Index) *picker {
	t.Helper()
	p := &picker{ctx: t.Context(), index: x, q: Query{Words: true, Text: "kicad"}, width: 218, height: 58}
	p.Update(p.Init()())
	t.Cleanup(func() { p.cancel() })
	return p
}

func TestFieldRelevance(t *testing.T) {
	x := &Index{}
	var logs strings.Builder
	for i := range 60 {
		fmt.Fprintf(&logs, "[11:32:%02d] Checking KiCad\n", i)
	}
	x.addPane(Pane{BlockID: "poll"}, logs.String(), nil)
	x.addPane(Pane{BlockID: "content"}, "KiCad schematic", nil)
	x.addPane(Pane{BlockID: "prompt"}, "$ kicad-cli run", nil)
	x.addPane(Pane{BlockID: "folder", Cwd: "/tmp/kicad/artifacts"}, "", nil)
	x.addPane(Pane{BlockID: "session", Session: "KiCad"}, "", nil)
	x.addPane(Pane{BlockID: "project", Cwd: "/src/github.com/example/kicad-symbols-ttf/src"}, "", nil)
	x.addPane(Pane{BlockID: "program", ProgramTitle: "KiCad Electrical Symbols TTF Creation"}, "KiCad preview", nil)
	x.addPane(Pane{BlockID: "window", Window: "kicad-symbols-ttf"}, "", nil)
	x.addPane(Pane{BlockID: "exact", Title: "KiCad"}, "", nil)
	p := searchFixture(t, x)
	want := []string{"exact", "program", "window", "project", "folder", "session", "prompt", "content", "poll"}
	if len(p.results) != len(want) {
		t.Fatal(len(p.results))
	}
	for i, id := range want {
		r := p.results[i]
		if r.BlockID != id {
			t.Errorf("position %d got %s, want %s", i, r.BlockID, id)
		}
		p.selectRow(i)
		if p.reader.count() == 0 {
			t.Fatal("no occurrence", id)
		}
		if id == "window" && (r.rank.contentLines != 0 || p.reader.count() != 1) {
			t.Fatal("metadata inflated counts")
		}
		if id == "poll" && (r.rank.distinctDirect != 1 || p.reader.count() != 60) {
			t.Fatal("lost log repetitions")
		}
	}
	order(p.results, true)
	if p.results[0].BlockID != "poll" {
		t.Fatal("raw sort lost lines")
	}
}

func TestKiCadRendering(t *testing.T) {
	x := &Index{}
	x.addPane(Pane{ProgramTitle: "KiCad Electrical Symbols TTF Creation", Window: "design", Title: "KiCad task", Session: "KiCad", Label: "Editor", Cwd: "/src/github.com/example/workspace", Tab: 8}, "  •  ~/src/github.com/example/kicad-symbols-ttf/file.py\n  KiCad and KiCad", nil)
	x.addPane(Pane{Window: "kicad-symbols-ttf", Cwd: "/src/github.com/example/kicad-symbols-ttf/src", Tab: 1}, "", nil)
	p := searchFixture(t, x)
	if p.results[0].rank.contentLines != 2 || p.reader.count() != 6 {
		t.Fatal("lines and occurrences must be separate")
	}
	for _, size := range [][2]int{{218, 58}, {105, 25}, {80, 24}, {42, 16}} {
		p.width, p.height = size[0], size[1]
		for i := range p.results {
			p.selectRow(i)
			for pos := range p.reader.count() {
				p.reader.pos = pos
				view := strings.SplitN(p.View().Content, "\n", 2)[1]
				plain := strings.ToLower(ansi.Strip(view))
				v := strings.ToLower(view)
				hits := strings.Count(v, mark+"kicad") + strings.Count(v, activeMark+"kicad")
				if hits != strings.Count(plain, "kicad") || !strings.Contains(v, activeMark+"kicad") || !strings.Contains(plain, "▌") || !strings.Contains(plain, "›") {
					t.Fatalf("lost highlight at %v %d/%d: %s", size, i, pos, plain)
				}
				if size[0] == 218 && i == 0 && (!strings.Contains(plain, "workspace") || !strings.Contains(plain, "kicad-symbols-ttf/file.py") || !strings.Contains(plain, "occurrence ")) {
					t.Fatal(plain)
				}
			}
		}
	}
}

func TestListSpacing(t *testing.T) {
	x := &Index{}
	for i := range 17 {
		x.addPane(Pane{Window: fmt.Sprintf("KiCad %d", i)}, "KiCad", nil)
	}
	p := searchFixture(t, x)
	for _, tc := range []struct {
		height, rows, spaces int
		compact              bool
	}{{55, 51, 16, false}, {51, 51, 16, false}, {50, 35, 0, false}, {35, 35, 0, false}, {55, 18, 0, true}} {
		p.compact = tc.compact
		lines := p.list(90, tc.height)
		blank := 0
		for _, line := range lines {
			if line == "" {
				blank++
			}
		}
		if len(lines) != tc.rows || blank != tc.spaces {
			t.Errorf("%+v got %d rows, %d spaces", tc, len(lines), blank)
		}
	}
}
