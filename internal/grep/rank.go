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
				r.rank.seen = nil
				r.rank.chooseSnippet(m)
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
	hits                          []excerpt
	whole, direct                 int
	distinctWhole, distinctDirect int
	seen                          map[string]struct{}
}

// Repeated lines contribute to the raw counts, but only the first copy
// counts toward diversity. Bound each ranking signal independently so a
// large run of partial matches cannot hide distinct whole-word matches.
const distinctLimit = 256

func (r *ranking) count(h excerpt) {
	r.direct++
	if h.whole {
		r.whole++
	}
	if r.distinctDirect == distinctLimit && (!h.whole || r.distinctWhole == distinctLimit) {
		return
	}
	if r.seen == nil {
		r.seen = make(map[string]struct{})
	}
	text := h.text()
	if _, ok := r.seen[text]; ok {
		return
	}
	r.seen[text] = struct{}{}
	if r.distinctDirect < distinctLimit {
		r.distinctDirect++
	}
	if h.whole {
		r.distinctWhole++
	}
}

// Scan from the bottom of each source. Stable insertion keeps later lines
// first on a tie without retaining every matching line from large logs.
const previewLimit = 24

func (r *ranking) add(h excerpt) {
	if h.src.name != "context" {
		r.count(h)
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

// A matching project path often distinguishes otherwise identical shells.
// Prefer it among equally strong hits, then prose over an isolated URL.
func (r *ranking) chooseSnippet(m *matcher) {
	first := r.hits[0]
	best := -1
	for i, h := range r.hits {
		if strength(h, first) != 0 || h.whole != first.whole {
			break
		}
		text := strings.TrimSpace(h.text())
		if strings.ContainsAny(text, "/\\") {
			if m.matchingPath(h) {
				best = i
				break
			}
			if !strings.ContainsAny(text, " \t") {
				continue
			}
		}
		if best < 0 {
			best = i
		}
	}
	if best > 0 {
		h := r.hits[best]
		copy(r.hits[1:best+1], r.hits[:best])
		r.hits[0] = h
	}
}

func (m *matcher) matchingPath(h excerpt) bool {
	if m.pattern != nil {
		return false
	}
	text := h.text()
	if !m.Sensitive {
		text = h.src.folded.span(h.line, h.line)
	}
	for token := range strings.FieldsSeq(text) {
		if strings.Contains(token, "://") || strings.Count(token, "/")+strings.Count(token, "\\") < 2 {
			continue
		}
		for _, word := range m.words {
			if strings.Contains(token, word) {
				return true
			}
		}
	}
	return false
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
		return cmp.Or(strength(y.hits[0], x.hits[0]),
			cmp.Compare(y.distinctWhole, x.distinctWhole), cmp.Compare(y.distinctDirect, x.distinctDirect),
			cmp.Compare(y.whole, x.whole),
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
