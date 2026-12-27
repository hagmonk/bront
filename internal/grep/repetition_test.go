package grep

import (
	"fmt"
	"strings"
	"testing"
)

func TestDistinctMatchesOutrankPolling(t *testing.T) {
	x := &Index{}
	x.addPane(Pane{BlockID: "poll"}, strings.Repeat("KiCad available\n", 60), nil)
	x.addPane(Pane{BlockID: "work"}, "KiCad schematic\nKiCad board", nil)
	x.addPane(Pane{BlockID: "mixed"}, "KiCad project\nKiCadViewer", nil)
	rows, _, err := x.ranked(t.Context(), Query{Text: "kicad", Words: true})
	if err != nil || len(rows) != 3 {
		t.Fatal(rows, err)
	}
	for i, want := range []string{"work", "mixed", "poll"} {
		if rows[i].BlockID != want {
			t.Fatalf("rank %d: got %q, want %q", i, rows[i].BlockID, want)
		}
	}
	order(rows, true)
	poll := rows[0]
	if poll.BlockID != "poll" || poll.Count != 60 || poll.rank.direct != 60 || poll.rank.whole != 60 {
		t.Fatal("count sort lost the raw match totals", poll)
	}
	if poll.rank.distinctDirect != 1 || poll.rank.distinctWhole != 1 || poll.rank.seen != nil {
		t.Fatal("expected one distinct line and no retained map", poll.rank)
	}
}

func TestDistinctCountsBoundedIndependently(t *testing.T) {
	// The picker scans from the bottom. A run of partial matches must not
	// use up the distinct whole-word budget.
	var body strings.Builder
	for _, prefix := range []string{"build ", "build_"} {
		for i := range distinctLimit + 1 {
			fmt.Fprintln(&body, prefix+fmt.Sprint(i))
		}
	}
	x := &Index{}
	x.addPane(Pane{}, body.String(), nil)
	rows, _, err := x.ranked(t.Context(), Query{Text: "build", Words: true})
	if err != nil || len(rows) != 1 {
		t.Fatal(rows, err)
	}
	r := rows[0].rank
	if r.distinctWhole != distinctLimit || r.distinctDirect != distinctLimit ||
		r.whole != distinctLimit+1 || r.direct != 2*(distinctLimit+1) {
		t.Fatal(r)
	}
}

func TestPreferMatchingProjectPath(t *testing.T) {
	for _, path := range []string{"~/src/KiCad-symbols/board.go", "C:\\dev\\KiCad-symbols\\board.go"} {
		x := &Index{}
		x.addPane(Pane{}, path+"\nKiCad current\nKiCad found in /tmp/unrelated/file\nhttps://example.com/KiCad/test", nil)
		rows, _, err := x.ranked(t.Context(), Query{Text: "kicad", Words: true})
		if err != nil || len(rows) != 1 {
			t.Fatal(rows, err)
		}
		if got := rows[0].rank.hits[0].text(); got != path {
			t.Fatalf("got %q, want path %q", got, path)
		}
	}
}
