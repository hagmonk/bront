package agent

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/hagmonk/bront/internal/recovery/proc"
	"github.com/klauspost/compress/zstd"
)

func TestCodexForksAndParent(t *testing.T) {
	home := t.TempDir()
	const original = "11111111-1111-1111-1111-111111111111"
	const child = "22222222-2222-2222-2222-222222222222"
	const empty = "33333333-3333-3333-3333-333333333333"
	const title = "Shared task"
	ms := t0.UnixMilli()
	root := codexThread{ID: original, Name: title, CreatedMS: ms + 200, UpdatedMS: ms + 9000, Rollout: filepath.Join(home, "root.jsonl")}
	fork := codexThread{ID: child, Name: title, CreatedMS: ms + 6000, UpdatedMS: ms + 8000, Rollout: filepath.Join(home, "child.jsonl")}
	writeFile(t, root.Rollout, fmt.Sprintf(`{"type":"session_meta","payload":{"id":%q}}`, original))
	w, err := zstd.NewWriter(nil)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	meta := fmt.Sprintf(`{"type":"session_meta","payload":{"id":%q,"forked_from_id":%q}}`, child, original)
	writeFile(t, fork.Rollout+".zst", string(w.EncodeAll([]byte(meta), nil)))
	codexDB(t, home, root, fork, codexThread{ID: empty, CreatedMS: ms + 7000, UpdatedMS: ms + 7000})
	for _, tc := range []struct {
		name, title string
		args        []string
		start       time.Time
		want        string
	}{
		{"original alongside fork", title, nil, t0, original},
		{"picker fork", "[ . ] Action Required | " + title, []string{"fork"}, t0.Add(5 * time.Second), child},
		{"fork given parent", title, []string{"fork", original, "prompt"}, t0.Add(5 * time.Second), child},
		{"pre-existing fork", title, []string{"fork", original}, t0.Add(7 * time.Second), ""},
		{"wrong parent", title, []string{"fork", empty}, t0.Add(5 * time.Second), ""},
		{"explicit resume", title, []string{"resume", child}, t0, child},
		{"UUID for empty pane", "⠋ " + empty, nil, t0, empty},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o := Observation{Pane: pane("codex", "/src", tc.title, 42), Proc: proc.Info{PID: 42, Start: tc.start, Argv: append([]string{"codex"}, tc.args...)}}
			s, ok, err := (Codex{Home: home}).Detect(o)
			if err != nil || !ok || s.ID != tc.want || s.Restorable() != (tc.want != "") {
				t.Fatalf("got %+v, ok=%t err=%v, want %q", s, ok, err, tc.want)
			}
		})
	}
	if err := os.Remove(fork.Rollout + ".zst"); err != nil {
		t.Fatal(err)
	}
	for _, data := range []string{"", "bad metadata", `{"type":"session_meta","payload":{"id":"different"}}`, `{"type":"session_meta","payload":{"id":"22222222-2222-2222-2222-222222222222"}}`} {
		if data != "" {
			writeFile(t, fork.Rollout, data)
		}
		if id, _, why := pickCodexThread([]codexThread{root, fork}, "", title, ms); id != "" || why == "" {
			t.Fatalf("ambiguous original: %s %s", id, why)
		}
		if id, why := pickCodexFork([]codexThread{root, fork}, original, title, ms); id != "" || why == "" {
			t.Fatalf("ambiguous fork: %s %s", id, why)
		}
	}
}
