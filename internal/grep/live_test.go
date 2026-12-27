package grep

import (
	"context"
	"encoding/json"
	"errors"
	"runtime"
	"strings"
	"testing"
	"testing/synctest"

	tea "charm.land/bubbletea/v2"
)

func TestOriginalOffsets(t *testing.T) {
	x := &Index{}
	x.addPane(Pane{BlockID: "one"}, "K\nÉCHO\nİ\n", nil)
	for _, q := range []Query{{Text: "écho", Context: 1}, {Text: "^écho$", Regex: true, Context: 1}} {
		rows, err := x.search(t.Context(), q, 0)
		if err != nil || len(rows) != 1 || len(rows[0].Hits) != 1 || rows[0].Hits[0] != (Hit{"screen", 2, "K\nÉCHO\nİ"}) {
			t.Fatal(rows, err)
		}
	}
	rows, err := x.search(t.Context(), Query{Text: "^$", Regex: true}, 0)
	if err != nil || len(rows) != 1 || len(rows[0].Hits) != 1 || rows[0].Hits[0] != (Hit{"screen", 4, ""}) {
		t.Fatal(rows, err)
	}
}

func TestParallelResults(t *testing.T) {
	x := &Index{}
	for i := range 64 {
		x.addPane(Pane{Tab: i + 1, Title: "first"}, strings.Repeat("second second\n", i+8), nil)
		p := &x.panes[i]
		p.said = prepare("said", "third", nil)
		p.tools = prepare("context", "fourth", nil)
	}
	for _, limit := range []int{-1, 0, 8} {
		q := Query{Text: "first second third fourth", Words: true}
		rows, err := x.search(t.Context(), q, limit)
		if err != nil || len(rows) != 64 {
			t.Fatal(len(rows), err)
		}
		for i, r := range rows {
			if r.Tab != i+1 || r.Count != i+11 {
				t.Fatal(i, r)
			}
			switch limit {
			case -1:
				if r.Hits != nil {
					t.Fatal(r)
				}
			case 0:
				if len(r.Hits) != r.Count || r.Hits[r.Count-2].Source != "said" || r.Hits[r.Count-1].Source != "context" {
					t.Fatal(r)
				}
			case 8:
				if len(r.Hits) != 8 || r.Hits[0].Source != "header" || r.Hits[7].Line != 7 {
					t.Fatal(r)
				}
			}
		}
	}
}

func TestRefreshByBlock(t *testing.T) {
	prev := fixture(t)
	prev.addPane(Pane{BlockID: "closed"}, "obsolete", nil)
	prev.addPane(Pane{BlockID: "failed"}, "obsolete", nil)
	prev.panes[0].said = prepare("said", "obsolete", nil)
	next := &Index{}
	d := json.NewDecoder(strings.NewReader(`
	{"block_id":"two","session":"production","screen":"zeta gamma"}
	{"block_id":"one","title":"renamed","screen":"alpha\nbeta gamma\nother\nalpha"}
	{"block_id":"failed","error":"unavailable"}
	{"block_id":"new","screen":"beta gamma"}`))
	if err := next.decodePanes(d, prev.byBlock()); err != nil {
		t.Fatal(err)
	}
	if len(next.panes) != 4 || len(next.problems) != 1 {
		t.Fatal(next)
	}
	a, b := next.panes[0], next.panes[1]
	if a.header != prev.panes[1].header || a.screen == prev.panes[1].screen ||
		b.header == prev.panes[0].header || b.screen != prev.panes[0].screen {
		t.Fatal("wrong source reused after reorder")
	}
	if b.said != nil || next.panes[2].screen != nil || next.byBlock()["closed"] != nil {
		t.Fatal("stale content retained")
	}
	for _, tc := range []struct {
		x          *Index
		text, want string
	}{
		{prev, "beta gamma production", "two"}, {next, "zeta production", "two"},
		{next, "renamed alpha", "one"}, {next, "obsolete", ""},
	} {
		r, err := tc.x.search(t.Context(), Query{Text: tc.text, Words: true}, 0)
		if err != nil || (tc.want == "" && len(r) != 0) || (tc.want != "" && (len(r) != 1 || r[0].BlockID != tc.want)) {
			t.Fatal(tc.text, r, err)
		}
	}
}

func TestScanCancellation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		entered := make(chan int, 32)
		gate, done := make(chan struct{}), make(chan struct{})
		go func() {
			scan(ctx, cap(entered), func(i int) { entered <- i; <-gate })
			close(done)
		}()
		synctest.Wait()
		want := min(4, runtime.GOMAXPROCS(0))
		if len(entered) != want {
			t.Errorf("active workers = %d, want %d", len(entered), want)
		}
		cancel()
		close(gate)
		<-done
		if len(entered) != want {
			t.Fatal("more panes scheduled after cancellation")
		}
	})
}

func TestTypingDuringRefresh(t *testing.T) {
	p := &picker{ctx: t.Context(), index: fixture(t), width: 80, height: 20}
	old := p.Init()
	if p.reload() == nil || p.reload() != nil {
		t.Fatal("expected one capture in flight")
	}
	stale := old().(matches)
	if !errors.Is(stale.err, context.Canceled) {
		t.Fatal(stale.err)
	}
	p.Update(stale)
	if _, cmd := p.Update(tea.KeyPressMsg{Text: "new"}); cmd != nil {
		t.Fatal("searched before capture")
	}
	p.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if p.selected != nil || !p.waiting {
		t.Fatal("accepted stale results")
	}
	next := &Index{}
	next.addPane(Pane{BlockID: "fresh"}, "new", nil)
	_, cmd := p.Update(captured{index: next})
	p.Update(cmd())
	defer p.cancel()
	if p.waiting || len(p.results) != 1 || p.results[0].BlockID != "fresh" || p.results[0].Count != 1 {
		t.Fatal(p.results)
	}
}

func TestInitialCaptureError(t *testing.T) {
	p := &picker{ctx: t.Context(), width: 80, height: 20}
	p.Init()
	p.View()
	err := errors.New("capture failed")
	_, quit := p.Update(captured{err: err})
	p.View()
	if quit == nil || p.loadErr != err {
		t.Fatal("missing capture error")
	}
	if _, cmd := p.Update(tea.KeyPressMsg{Text: "z"}); cmd != nil {
		t.Fatal("searched after failed capture")
	}
}
