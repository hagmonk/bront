package grep

import (
	"cmp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
)

type interval struct{ start, end int }

// Calculate color ranges only for lines actually being displayed. Match the
// indexed lowercase text, then translate offsets back to the original UTF-8.
func (m *matcher) ranges(h excerpt) []interval {
	raw := h.text()
	var spans []interval
	if m.pattern != nil {
		for _, pair := range m.pattern.FindAllStringIndex(raw, 64) {
			spans = append(spans, interval{pair[0], pair[1]})
		}
		return spans
	}
	text := raw
	if !m.Sensitive {
		text = h.src.folded.span(h.line, h.line)
	}
	for _, w := range m.words {
		offset := 0
		for range 64 {
			i := strings.Index(text[offset:], w)
			if i < 0 {
				break
			}
			start := offset + i
			offset = start + len(w)
			spans = append(spans, interval{start, offset})
		}
	}
	slices.SortFunc(spans, func(a, b interval) int { return cmp.Compare(a.start, b.start) })
	merged := spans[:0]
	for _, s := range spans {
		if n := len(merged); n > 0 && s.start < merged[n-1].end {
			merged[n-1].end = max(merged[n-1].end, s.end)
		} else {
			merged = append(merged, s)
		}
	}
	if !m.Sensitive && text != raw {
		fold, orig := 0, 0
		translate := func(target int) int {
			for fold < target {
				_, n := utf8.DecodeRuneInString(text[fold:])
				_, k := utf8.DecodeRuneInString(raw[orig:])
				fold += n
				orig += k
			}
			return orig
		}
		for i, s := range merged {
			merged[i] = interval{translate(s.start), translate(s.end)}
		}
	}
	return merged
}

// Reserve space around the first match before clipping. No user text is
// interpreted as terminal styling, including in headers or regex results.
func (m *matcher) snippet(h excerpt, width int, base string) string {
	if width < 1 {
		return ""
	}
	raw, spans := h.text(), m.ranges(h)
	if len(spans) == 0 {
		return fit(plain(raw), width)
	}
	first := spans[0]
	at := max(0, first.start-4*width)
	for at < first.start && !utf8.RuneStart(raw[at]) {
		at++
	}
	left := strings.TrimLeft(plain(raw[at:first.start]), " \t")
	keep := min(width/3, max(0, width-ansi.StringWidth(plain(raw[first.start:min(first.end, first.start+4*width)]))-2))
	// Keep complete short lines, even when the match is near the end.
	if at == 0 && len(raw) <= 4*width && ansi.StringWidth(plain(raw)) <= width {
		keep = width
	}
	if cells := ansi.StringWidth(left); cells > keep || at > 0 {
		left = ansi.TruncateLeft(left, max(0, cells-keep), "")
		if i := strings.IndexByte(left, ' '); i >= 0 && i < len(left)/2 {
			left = left[i+1:]
		}
		left = "…" + left
	}
	var b strings.Builder
	b.WriteString(left)
	at = first.start
	stop := min(len(raw), at+4*width)
	for stop < len(raw) && !utf8.RuneStart(raw[stop]) {
		stop++
	}
	for _, s := range spans {
		if s.start > stop || s.start == stop && s.start != s.end {
			break
		}
		b.WriteString(plain(raw[at:s.start]))
		b.WriteString(mark)
		if s.start == s.end {
			b.WriteString("│")
		} else {
			b.WriteString(plain(raw[s.start:min(s.end, stop)]))
		}
		b.WriteString(reset + base)
		at = min(s.end, stop)
	}
	b.WriteString(plain(raw[at:stop]))
	if stop < len(raw) {
		b.WriteString("…")
	}
	return fit(b.String(), width)
}
