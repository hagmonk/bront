package grep

import (
	"strings"
	"testing"
)

func TestObservedInputSort(t *testing.T) {
	x := &Index{}
	x.addPane(Pane{BlockID: "untouched"}, "topic", nil)
	x.addPane(Pane{BlockID: "new"}, "topic\ntopic\ntopic", nil)
	x.addPane(Pane{BlockID: "title", Window: "topic"}, "", nil)
	x.addPane(Pane{BlockID: "old"}, "topic one\ntopic two", nil)
	rows, _, err := x.ranked(t.Context(), Query{Text: "topic"})
	if err != nil || len(rows) != 4 {
		t.Fatal(err, len(rows))
	}
	var o options
	check := func(mode, want string) {
		t.Helper()
		o.sort = mode
		o.sortResults(rows)
		var got []string
		for _, row := range rows {
			got = append(got, row.BlockID)
		}
		if strings.Join(got, " ") != want {
			t.Fatalf("%s sort got %v, want %s", mode, got, want)
		}
	}
	check("recent", "title old untouched new")
	if err := o.parseInput("closed,new,old,new"); err != nil {
		t.Fatal(err)
	}
	if !o.hasInput(rows) || o.hasInput([]Result{{Pane: Pane{BlockID: "untouched"}}}) {
		t.Fatal("input coverage")
	}
	check("recent", "new old title untouched")
	check("oldest", "old new title untouched")
	check("lines", "new old untouched title")
	check("relevance", "title old untouched new")
}

func TestSortOptions(t *testing.T) {
	for _, sort := range []string{"recent", "lines", "relevance", "oldest"} {
		for _, order := range []string{"best", "newest", "oldest"} {
			if err := (options{pick: true, sort: sort, order: order}).validateSort(); err != nil {
				t.Fatal(err)
			}
		}
	}
	var o options
	if o.parseInput(strings.Repeat("x", 12289)) == nil {
		t.Fatal("accepted oversized input order")
	}
	for _, args := range [][]string{{"--pick", "--sort=newest"}, {"--pick", "--order=recent"}, {"--sort=recent", "topic"}, {"--order=oldest", "topic"}} {
		if err := Run(t.Context(), args); err == nil {
			t.Fatal("accepted invalid picker flags")
		}
	}
}
