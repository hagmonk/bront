package grep

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
)

func TestListExcerpt(t *testing.T) {
	for _, tc := range []struct {
		q              Query
		raw, want, hit string
		width          int
	}{
		{Query{Text: "kicad"}, "    │  • **KiCad**   │  PCB\t viewer  │", "KiCad PCB viewer", "KiCad", 45},
		{Query{Text: "kicad"}, "  | KiCad       |  board |", "KiCad board", "KiCad", 22},
		{Query{Text: "kicad"}, "  - kicad **/*.sch", "kicad **/*.sch", "kicad", 22},
		{Query{Text: "kicad"}, "C:\\dev\\KiCad\\sources\\multiple\\long\\directories\\board.pcb", "…\\KiCad\\…\\board.pcb", "KiCad", 24},
		{Query{Text: "kicad"}, "   ●  shelf:   KiCad    pins", "shelf: KiCad pins", "KiCad", 28},
		{Query{Words: true, Text: "\"kicad   11\""}, "  KiCad   11    schematic", "KiCad 11 schematic", "KiCad 11", 25},
		{Query{Text: "KiCad$", Regex: true}, "   │ test   KiCad", "test KiCad", "KiCad", 20},
		{Query{Text: "kicad"}, "  • **~/src/github.com/example/kicad-symbols-ttf/src/kicad_symbols_ttf/specimen.py** builds", "…/kicad-symbols-ttf/…/specimen.py", "kicad", 36},
		{Query{Text: "kicad"}, strings.Repeat("界", 300) + "  KiCad schematic", "", "KiCad", 18},
		{Query{Text: "kicad"}, "│   Some  very long text about KiCad board state followup", "", "KiCad", 25},
	} {
		m, err := compile(tc.q)
		if err != nil {
			t.Fatal(err)
		}
		h := excerpt{src: prepare("screen", tc.raw, nil)}
		s := m.listExcerpt(h, tc.width, selected)
		if !utf8.ValidString(s) || !strings.Contains(s, mark+tc.hit+reset) || ansi.StringWidth(s) > tc.width || tc.want != "" && ansi.Strip(s) != tc.want {
			t.Errorf("got %q (%q), want %q", ansi.Strip(s), s, tc.want)
		}
		if h.text() != tc.raw {
			t.Fatal("preview text changed")
		}
	}
}

func TestListHighlightEveryMatch(t *testing.T) {
	m, _ := compile(Query{Text: "kicad"})
	h := excerpt{src: prepare("screen", "  • **kicad**   │   KiCad  and   KICAD", nil)}
	if got := m.listExcerpt(h, 60, ""); strings.Count(got, mark) != 3 || strings.Contains(got, activeMark) {
		t.Fatal(got)
	}
}
