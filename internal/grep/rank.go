package grep

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Only the picker ranks results. The CLI keeps source order and exact output.
func (x *Index) ranked(ctx context.Context, q Query) ([]Result, *matcher, error) {
	m, err := compile(q)
	if err != nil {
		return nil, nil, err
	}
	m.ranked = true
	rows, err := x.run(ctx, m)
	if err == nil {
		for _, r := range rows {
			if r.rank != nil {
				r.rank.chooseSnippet()
			}
		}
		order(rows, false)
	}
	return rows, m, err
}

type excerpt struct {
	src         *source
	line, terms int
	whole       bool
}

func (h excerpt) text() string { return h.src.raw.span(h.line, h.line) }

func (h excerpt) priority() int {
	switch h.src.name {
	case "header":
		return 3
	case "said":
		return 2
	case "screen":
		return 1
	default:
		return 0
	}
}

// Prefer a direct match to tool output, then terms together, then source.
func strength(a, b excerpt) int {
	if (a.src.name == "context") != (b.src.name == "context") {
		return cmp.Compare(a.priority(), b.priority())
	}
	return cmp.Or(cmp.Compare(a.terms, b.terms), cmp.Compare(a.priority(), b.priority()))
}

type ranking struct {
	hits          []excerpt
	whole, direct int
}

// Scan from the bottom of each source. Stable insertion keeps later lines
// first on a tie without retaining every matching line from large logs.
const previewLimit = 24

func (r *ranking) add(h excerpt) {
	if h.src.name != "context" {
		r.direct++
		if h.whole {
			r.whole++
		}
	}
	i := len(r.hits)
	for i > 0 {
		prev := r.hits[i-1]
		c := strength(h, prev)
		if c < 0 || c == 0 && (!h.whole || prev.whole) {
			break
		}
		i--
	}
	if i == previewLimit {
		return
	}
	if len(r.hits) < previewLimit {
		r.hits = append(r.hits, h)
	}
	copy(r.hits[i+1:], r.hits[i:])
	r.hits[i] = h
}

// For equal hits, prefer a line of prose over an isolated URL or path.
func (r *ranking) chooseSnippet() {
	first := r.hits[0]
	for i, h := range r.hits {
		if strength(h, first) != 0 || h.whole != first.whole {
			break
		}
		text := strings.TrimSpace(h.text())
		if !strings.ContainsAny(text, " \t") && strings.ContainsAny(text, "/\\") {
			continue
		}
		copy(r.hits[1:i+1], r.hits[:i])
		r.hits[0] = h
		return
	}
}

func order(rows []Result, byCount bool) {
	if len(rows) == 0 || rows[0].rank == nil {
		return
	}
	slices.SortStableFunc(rows, func(a, b Result) int {
		if byCount && a.Count != b.Count {
			return cmp.Compare(b.Count, a.Count)
		}
		x, y := a.rank, b.rank
		return cmp.Or(strength(y.hits[0], x.hits[0]), cmp.Compare(y.whole, x.whole),
			cmp.Compare(y.direct, x.direct), cmp.Compare(b.Count, a.Count))
	})
}

func wordChar(c rune) bool { return c == '_' || unicode.IsLetter(c) || unicode.IsNumber(c) }

func wholeWord(line, w string, at int) bool {
	for {
		left, _ := utf8.DecodeLastRuneInString(line[:at])
		right, _ := utf8.DecodeRuneInString(line[at+len(w):])
		if !wordChar(left) && !wordChar(right) {
			return true
		}
		from := at + len(w)
		next := strings.Index(line[from:], w)
		if next < 0 {
			return false
		}
		at = from + next
	}
}
