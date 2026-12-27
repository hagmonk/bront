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
				if hit := r.rank.hits[0]; hit.tier == request {
					r.rank.support = m.titleSupport(r.Pane, hit)
				}
			}
		}
		order(rows, false)
	}
	return rows, m, err
}

type excerpt struct {
	src         *source
	line, terms int
	tier        relevance
	whole       bool
}

func (h excerpt) text() string { return h.src.raw.span(h.line, h.line) }

// Compare term coverage first for multi-word queries. No frequency of
// output can outrank equal coverage in the title or current project.
func strength(a, b excerpt) int {
	if a.tier == toolOutput || b.tier == toolOutput {
		if a.tier != b.tier {
			return cmp.Compare(a.tier, b.tier)
		}
	}
	return cmp.Or(cmp.Compare(a.terms, b.terms), cmp.Compare(a.tier, b.tier))
}

type ranking struct {
	contentLines, repeats, support int
	oldest, newest                 excerpt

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
	text := strings.TrimSpace(h.text())
	// Ignore a leading ISO or clock timestamp when counting repeated logs.
	// Keep the entire original line for display and explicit count sorting.
	if first, rest, ok := strings.Cut(text, " "); ok && rest != "" {
		t := strings.Trim(first, "[]")
		if len(t) >= 8 && t[0] >= '0' && t[0] <= '9' && (t[2] == ':' && t[5] == ':' || len(t) >= 19 && t[4] == '-' && t[7] == '-' && t[10] == 'T') {
			text = strings.TrimSpace(rest)
		}
	}
	if _, ok := r.seen[text]; ok {
		r.repeats++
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
	if h.tier < metadata {
		// Sources are scanned bottom-up. Keep both ends of the first
		// matching source (screen before provider), outside the hit cap.
		if r.newest.src == nil {
			r.newest = h
		}
		if h.src == r.newest.src {
			r.oldest = h
		}
		r.contentLines++
		if h.tier >= output {
			r.count(h)
		}
	}
	i := len(r.hits)
	for i > 0 {
		prev := r.hits[i-1]
		c := strength(h, prev)
		// For equally good requests, prefer the earliest statement of intent.
		if c == 0 && h.whole == prev.whole && h.tier == request {
			c = cmp.Compare(prev.line, h.line)
		}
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
	// Keep the winning field first while also choosing a useful
	// supporting excerpt for panes that matched by name.
	hits := r.hits
	for len(hits) > 0 && hits[0].tier >= metadata {
		hits = hits[1:]
	}
	if len(hits) < 2 || hits[0].tier == request {
		return
	}
	first := hits[0]
	best := -1
	for i, h := range hits {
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
		h := hits[best]
		copy(hits[1:best+1], hits[:best])
		hits[0] = h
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

// When two prompts match, words from the conversation title near the
// match are stronger evidence of the topic than more lines of output.
func (m *matcher) titleSupport(p Pane, h excerpt) int {
	title := p.ProgramTitle
	if title == "" {
		title = p.Title
	}
	if title == "" {
		return 0
	}
	spans := m.ranges(h)
	if len(spans) == 0 {
		return 0
	}
	line := h.text()
	words := func(text string) []string {
		return strings.FieldsFunc(strings.ToLower(text), func(c rune) bool { return !unicode.IsLetter(c) && !unicode.IsDigit(c) })
	}
	lead, tail := words(line[:spans[0].start]), words(line[spans[0].end:])
	near := append(lead[max(0, len(lead)-6):], tail[:min(6, len(tail))]...)
	tokens := words(title)
	slices.Sort(tokens)
	n := 0
	for _, term := range slices.Compact(tokens) {
		if utf8.RuneCountInString(term) >= 4 && slices.Contains(near, term) {
			n++
		}
	}
	return n
}

func order(rows []Result, byCount bool) {
	if len(rows) == 0 || rows[0].rank == nil {
		return
	}
	slices.SortStableFunc(rows, func(a, b Result) int {
		x, y := a.rank, b.rank
		if byCount && x.contentLines != y.contentLines {
			return cmp.Compare(y.contentLines, x.contentLines)
		}
		return cmp.Or(strength(y.hits[0], x.hits[0]),
			cmp.Compare(y.support, x.support),
			cmp.Compare(y.distinctWhole, x.distinctWhole), cmp.Compare(y.distinctDirect, x.distinctDirect),
			cmp.Compare(x.repeats, y.repeats))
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
