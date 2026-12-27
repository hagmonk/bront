package grep

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/hagmonk/bront/internal/recovery"
)

func fixture(t testing.TB) *Index {
	t.Helper()
	x := &Index{}
	x.addPane(Pane{BlockID: "one", Session: "build", Title: "café"}, "alpha\nbeta gamma\nother\nalpha", nil)
	x.addPane(Pane{BlockID: "two", Session: "production"}, "beta gamma", nil)
	return x
}

func TestSearch(t *testing.T) {
	x := fixture(t)
	ctx := t.Context()
	x.panes[0].said = prepare("said", "asked", nil)
	x.panes[0].tools = prepare("context", "tool reply", nil)
	for _, tc := range []struct {
		q           Query
		panes, hits int
	}{
		{Query{Text: "alpha"}, 1, 2},
		{Query{Text: "alpha production", Words: true}, 0, 0},
		{Query{Text: "CAFÉ \"beta gamma\" asked", Words: true}, 1, 3},
		{Query{Text: "CAFÉ", Sensitive: true}, 0, 0},
		{Query{Text: "tool", Said: true}, 0, 0},
		{Query{Text: "TOOL"}, 1, 1},
		{Query{Text: "beta gamma"}, 2, 1},
		{Query{Text: "^alpha$", Regex: true}, 1, 2},
		{Query{Text: "' OR 1=1 --"}, 0, 0},
	} {
		r, err := x.search(ctx, tc.q, 1)
		if err != nil || len(r) != tc.panes || len(r) > 0 && (r[0].Count != tc.hits || len(r[0].Hits) != 1) {
			t.Errorf("%+v: %+v %v", tc.q, r, err)
		}
	}
	r, err := x.search(ctx, Query{Text: "other", Context: 1}, 0)
	if err != nil || r[0].Hits[0].Text != "beta gamma\nother\nalpha" {
		t.Fatal(r, err)
	}
	if _, err := x.search(ctx, Query{Text: "(", Regex: true}, 0); err == nil {
		t.Fatal("invalid pattern accepted")
	}
}

func TestProviderRollback(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix provider fixture")
	}
	x := fixture(t)
	bin := filepath.Join(t.TempDir(), "provider")
	ids := map[string]recovery.Identity{"one": {Agent: "pi", ID: "abc"}}
	row := `{"block_id":"one","agent":"pi","id":"abc","said":"reply"}`
	for _, bad := range []bool{true, false} {
		body := "#!/bin/sh\ncat >/dev/null\necho '" + row + "'\n"
		if bad {
			body += "echo '" + row + "'\n"
		}
		if err := os.WriteFile(bin, []byte(body), 0700); err != nil {
			t.Fatal(err)
		}
		if err := x.enrich(t.Context(), bin, ids, nil); (err != nil) != bad {
			t.Fatal(err)
		}
		r, err := x.search(t.Context(), Query{Text: "reply"}, 0)
		if err != nil || (len(r) == 0) != bad {
			t.Fatal(r, err)
		}
	}
}

func TestPickerRejectsStaleResults(t *testing.T) {
	p := &picker{ctx: t.Context(), index: fixture(t), width: 80, height: 10, q: Query{Text: "alpha"}}
	old := p.Init()()
	_, cmd := p.Update(tea.KeyPressMsg{Text: "z"})
	p.Update(old)
	p.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if p.selected != nil || !p.waiting {
		t.Fatal("stale result selected")
	}
	p.Update(cmd())
	if len(p.results) != 0 || p.waiting {
		t.Fatal("wrong results")
	}
	p.cancel()
	if strings.Contains(plain("a\x1b]8;\x07\x9b"), "\x1b") {
		t.Fatal("unescaped terminal sequence")
	}
}

// tests/scratch.sh supplies the disposable socket and the result from the
// real picker backend. No general test run should change terminal focus.
func TestFocusScratchResult(t *testing.T) {
	path := os.Getenv("BRONT_SCRATCH_RESULTS")
	if path == "" {
		t.Skip("requires tests/scratch.sh")
	}
	dir := filepath.Dir(path)
	if !strings.HasPrefix(dir, "/tmp/bront-test.") || os.Getenv("BRONT_SOCKET") != "unix://"+dir+"/test.sock" {
		t.Fatal("expected an isolated scratch socket")
	}
	t.Setenv("REX_SERVER", os.Getenv("BRONT_SOCKET"))
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var rows []Result
	if err := json.Unmarshal(data, &rows); err != nil || len(rows) != 1 {
		t.Fatal("expected one matching terminal", err)
	}
	if err := focus(t.Context(), rows[0].Pane, ""); err != nil {
		t.Fatal(err)
	}
}
