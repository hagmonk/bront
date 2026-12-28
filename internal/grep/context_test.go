package grep

import (
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestRequestAndToolEvidence(t *testing.T) {
	x := &Index{}
	var diff strings.Builder
	for i := range 100 {
		fmt.Fprintf(&diff, "    %d +    addPane(\"kicad-%d\")\n        \"kicad fixture %d\"\n", i, i, i)
	}
	diff.WriteString("  └ test output\n    kicad symbols\n    kicad project\n\n  > borrowed kicad quote")
	x.addPane(Pane{BlockID: "diff", Window: "Codex"}, diff.String(), nil)
	x.addPane(Pane{BlockID: "design", ProgramTitle: "SVG design"}, "render KiCad symbols\nuse KiCad font", nil)
	x.addPane(Pane{BlockID: "example", ProgramTitle: "Fix terminal search"}, "> fix terminal search for the active pane. For example I looked for a kicad question\n"+strings.Repeat("kicad result\n", 66), nil)
	x.addPane(Pane{BlockID: "wiring", ProgramTitle: "Controller Wiring Diagram"}, "> please draw a\n  kicad wiring diagram of the controller\n\nresult", nil)
	x.addPane(Pane{BlockID: "font", ProgramTitle: "KiCad Symbols", Window: "design", Label: "Antigravity", Session: "work", Tab: 2, Cwd: "/src/font"},
		"────\n> please use the kicad symbol library to create a TTF\n\n"+
			strings.Repeat("/src/github.com/example/kicad-symbols/README.md\n", 80)+
			"> latest kicad follow-up", nil)
	x.addPane(Pane{BlockID: "title", Window: "kicad"}, "", nil)
	p := searchFixture(t, x)
	want := []string{"title", "font", "wiring", "example", "design", "diff"}
	if len(p.results) != len(want) {
		t.Fatal(len(p.results))
	}
	for i, id := range want {
		if r := p.results[i]; r.BlockID != id {
			t.Errorf("rank %d got %s, want %s", i+1, r.BlockID, id)
		}
	}
	p.selectRow(1)
	if got := ansi.Strip(p.excerpt(p.results[1], 85, "")); got != "Input  please use the kicad symbol library to create a TTF" {
		t.Fatal(got)
	}
	rows := p.detail(100, 30)
	if !strings.Contains(rows[0], activeMark+"KiCad") || !strings.Contains(ansi.Strip(rows[1]), "design · Antigravity · work / 2  ·  /src/font") || strings.Contains(ansi.Strip(rows[0]), "Program title") {
		t.Fatal(ansi.Strip(strings.Join(rows, "\n")))
	}
	p.reader.step(1)
	rows = p.detail(100, 30)
	if !strings.Contains(rows[0], mark+"KiCad") || !strings.Contains(ansi.Strip(strings.Join(rows, "\n")), "> please use the kicad") {
		t.Fatal("preview dropped original prompt or title")
	}
	if p.results[2].rank.support != 3 || p.results[3].rank.support != 0 {
		t.Fatal("title evidence")
	}
	if p.results[5].rank.distinctDirect != 1 {
		t.Fatal("wrapped tool output inflated evidence", p.results[5].rank.distinctDirect)
	}
	order(p.results, true)
	if p.results[0].BlockID != "diff" || p.results[0].rank.contentLines != 203 || p.matcher.read(p.results[0]).count() != 203 {
		t.Fatal("lost raw occurrences")
	}
}

func TestAdaptiveProjects(t *testing.T) {
	const title = "Drawing a controller board and power distribution diagram"
	x := &Index{}
	for i := range 16 {
		dir := "/src/shared-project"
		if i >= 14 {
			dir = "/src/other"
		}
		x.addPane(Pane{Cwd: dir, ProgramTitle: title, Label: "Editor", Session: "work", Tab: i + 1}, "KiCad", nil)
	}
	p := searchFixture(t, x)
	rows := p.list(90, 55)
	if strings.Contains(ansi.Strip(rows[0]), "Project") || !strings.Contains(ansi.Strip(rows[1]), title) || strings.Contains(ansi.Strip(rows[1]), "shared-project") {
		t.Fatal(ansi.Strip(rows[1]))
	}
	p.selectRow(15)
	if !strings.Contains(ansi.Strip(strings.Join(p.detail(100, 25), "\n")), "/src/other") {
		t.Fatal("exception missing from preview")
	}
	for i := range 8 {
		p.results[i].Cwd = "/src/another"
	}
	if !strings.Contains(ansi.Strip(p.list(90, 55)[0]), "Project") {
		t.Fatal("lost useful column")
	}
}

func TestRequestBoundaries(t *testing.T) {
	for _, tc := range []struct {
		body string
		want relevance
	}{
		{"› draw the kicad schematic", request},
		{"────\n> draw a\n  kicad schematic", request},
		{"> kicad quotation", output},
		{"› another question\n  > kicad quoted prompt", output},
		{"› another question\n\n  kicad response", output},
		{"  └ build\n    kicad output", toolTranscript},
	} {
		got := readingFixture(t, "kicad", tc.body).results[0].rank.hits[0].tier
		if got != tc.want {
			t.Errorf("%q got %d want %d", tc.body, got, tc.want)
		}
	}
}
