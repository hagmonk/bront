package grep

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"
)

// Fixed-width synthetic logs keep common and rare hit counts predictable.
func logScreen(n, lines int) string {
	buf := make([]byte, 128*lines)
	r := rand.New(rand.NewPCG(41, uint64(n)))
	for i := range lines {
		b := buf[i*128 : (i+1)*128]
		copy(b, "2026-11-01T11:20:00Z INFO service build worker compile completed task id=                                         cost=       ms")
		for j := 72; j < 112; j++ {
			b[j] = "0123456789abcdef"[r.IntN(16)]
		}
		if i%32 == 0 {
			copy(b[21:], "WARN Retryable")
		}
		if i == lines-1 && n%64 == 0 {
			copy(b[21:], "WARN RetryLater")
		}
		b[127] = '\n'
	}
	return string(buf)
}

func BenchmarkSearch(b *testing.B) {
	for _, mib := range []int{8, 64, 256} {
		b.Run(fmt.Sprintf("%dMiB", mib), func(b *testing.B) {
			const panes = 64
			lines := mib << 20 / 128 / panes
			x := &Index{}
			for i := range panes {
				x.addPane(Pane{Tab: i + 1, Session: "test", BlockID: fmt.Sprint(i)}, logScreen(i, lines), nil)
			}
			for _, tc := range []struct {
				name string
				q    Query
				want int
			}{
				{"rare", Query{Text: "retrylater", Words: true}, 1},
				{"common", Query{Text: "retry", Words: true}, panes*lines/32 + 1},
				{"words", Query{Text: `test "warn retry"`, Words: true}, panes*(lines/32+1) + 1},
				{"regex", Query{Text: `WARN Retry(able|Later)`, Regex: true, Sensitive: true}, panes*lines/32 + 1},
			} {
				b.Run(tc.name, func(b *testing.B) {
					b.SetBytes(int64(mib) << 20)
					for b.Loop() {
						hits, err := x.search(b.Context(), tc.q, 8)
						if err != nil {
							b.Fatal(err)
						}
						total := 0
						for _, r := range hits {
							total += r.Count
							if len(r.Hits) != min(8, r.Count) {
								b.Fatal("missing previews")
							}
						}
						if total != tc.want {
							b.Fatalf("got %d hits, expected %d", total, tc.want)
						}
					}
				})
			}
		})
	}
}

func BenchmarkQuery(b *testing.B) {
	x := &Index{}
	for i := range 52 {
		s := strings.Repeat(fmt.Sprintf("build %d completed at noon in /tmp/work/server with status ok\n", i), 2000)
		if i%4 == 0 {
			s += "needle"
		}
		x.addPane(Pane{Tab: i, BlockID: fmt.Sprint(i)}, s, nil)
	}
	for b.Loop() {
		r, err := x.search(b.Context(), Query{Text: "needle"}, 8)
		if err != nil || len(r) != 13 {
			b.Fatal(err)
		}
	}
}

// Each new capture decodes fresh strings. Distinct allocations here force
// the same byte comparisons while excluding transport and JSON decoding.
func BenchmarkIndex(b *testing.B) {
	const panes, total = 64, 256 << 20
	const lines = total / panes / 128
	var screens [panes]string
	var meta [panes]Pane
	previous := &Index{}
	for i := range panes {
		meta[i] = Pane{Tab: i + 1, BlockID: fmt.Sprint(i)}
		screens[i] = logScreen(i, lines)
		previous.addPane(meta[i], strings.Clone(screens[i]), nil)
	}
	for _, tc := range []struct {
		name   string
		old    *Index
		change bool
	}{
		{"initial", nil, false},
		{"same", previous, false},
		{"oneChanged", previous, true},
	} {
		b.Run(tc.name, func(b *testing.B) {
			in := screens
			if tc.change {
				in[0] = logScreen(panes, lines)
			}
			b.SetBytes(total)
			for b.Loop() {
				x := &Index{}
				old := tc.old.byBlock()
				for i, p := range meta {
					x.addPane(p, in[i], old[p.BlockID])
				}
				if (x.panes[0].screen == previous.panes[0].screen) != (tc.old != nil && !tc.change) {
					b.Fatal("wrong screen reused")
				}
			}
		})
	}
}
