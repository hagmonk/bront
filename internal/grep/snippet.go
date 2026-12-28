package grep

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
)

type interval struct{ start, end int }

func (m *matcher) ranges(h excerpt) []interval {
	raw := h.text()
	text := raw
	if !m.Sensitive && m.pattern == nil {
		text = h.src.folded.span(h.line, h.line)
	}
	return m.findRanges(raw, text)
}

// Headers and list text use exactly the same matching and UTF-8 offsets
// as the scrollback. Never search a string after adding ANSI styling.
func (m *matcher) fieldRanges(raw string) []interval {
	if m == nil || raw == "" || m.Scope != "" {
		return nil
	}
	text := raw
	if !m.Sensitive && m.pattern == nil {
		text = strings.ToLower(raw)
	}
	return m.findRanges(raw, text)
}

func (m *matcher) findRanges(raw, text string) []interval {
	var spans []interval
	if m.pattern != nil {
		for _, pair := range m.pattern.FindAllStringIndex(raw, -1) {
			spans = append(spans, interval{pair[0], pair[1]})
		}
		return spans
	}
	for _, w := range m.words {
		offset := 0
		for {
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

// A repository is only inferred from a recognizable checkout or remote URL.
// Keep path punctuation in place, including Windows separators.
var repoPath = regexp.MustCompile("(?i)(?:github\\.com|gitlab\\.com|bitbucket\\.org|codeberg\\.org)[/\\\\:][^/\\\\\\s]+[/\\\\]([\\pL\\pN_.-]+)")
var paths = regexp.MustCompile("(?:(?:[\\pL\\pN_~.+@%-]+)?[/\\\\])+[\\pL\\pN_~.+@%-]+")

func repository(s string) string {
	if m := repoPath.FindStringSubmatch(s); len(m) > 1 {
		return strings.TrimSuffix(strings.TrimRight(m[1], "."), ".git")
	}
	return ""
}

type run struct {
	interval
	style string
}

func pathStyles(s string) []run {
	if !strings.ContainsAny(s, "/\\") {
		return nil
	}
	var runs []run
	for _, loc := range paths.FindAllStringIndex(s, -1) {
		path := s[loc[0]:loc[1]]
		last := loc[0] + strings.LastIndexAny(path, "/\\") + 1
		if last == loc[0]+1 && !strings.Contains(path, ".") {
			continue
		}
		start := loc[0]
		if repo := repoPath.FindStringSubmatchIndex(path); repo != nil && loc[0]+repo[2] < last {
			runs = append(runs, run{interval{start, loc[0] + repo[2]}, dim})
			start = loc[0] + repo[3]
		}
		runs = append(runs, run{interval{start, last}, dim}, run{interval{last, loc[1]}, bold})
	}
	return runs
}

// Apply styles only to sanitized substrings. Search ranges take precedence
// over path styles. The original bytes remain the source of all offsets.
func styledLine(raw string, spans []interval, active, width int, base string) string {
	if width <= 0 {
		return ""
	}
	anchor := 0
	if len(spans) > 0 {
		anchor = spans[max(0, active)].start
	}
	lo := max(0, anchor-4*width)
	hi := min(len(raw), anchor+4*width)
	for lo < anchor && !utf8.RuneStart(raw[lo]) {
		lo++
	}
	for hi < len(raw) && !utf8.RuneStart(raw[hi]) {
		hi++
	}
	text := raw[lo:hi]
	styles := pathStyles(text)
	var out strings.Builder
	pos := 0
	write := func(style, s string) {
		if len(s) == 0 {
			return
		}
		if style != "" {
			out.WriteString(style)
		}
		out.WriteString(plain(s))
		if style != "" {
			out.WriteString(reset + base)
		}
	}
	until := func(end int) {
		for len(styles) > 0 && styles[0].start < end {
			item := styles[0]
			if item.start > pos {
				write("", text[pos:item.start])
				pos = item.start
			}
			if pos < item.end {
				n := min(end, item.end)
				write(item.style, text[pos:n])
				pos = n
			}
			if item.end > end {
				break
			}
			styles = styles[1:]
		}
		if pos < end {
			write("", text[pos:end])
			pos = end
		}
	}
	for i, s := range spans {
		if s.start < lo {
			continue
		}
		if s.start > hi {
			break
		}
		until(s.start - lo)
		style := mark
		if i == active {
			style = activeMark
		}
		end := min(s.end, hi) - lo
		if s.start == s.end {
			write(style, "│")
		} else {
			write(style, text[pos:end])
		}
		pos = end
	}
	until(len(text))
	if hi < len(raw) {
		out.WriteString("…")
	}
	line := out.String()
	if lo > 0 || ansi.StringWidth(line) > width {
		left := ansi.StringWidth(plain(raw[lo:anchor]))
		keep := width / 3
		if len(spans) > 0 {
			s := spans[max(0, active)]
			keep = min(keep, max(0, width-ansi.StringWidth(plain(raw[anchor:min(s.end, hi)]))-2))
		}
		if left > keep || lo > 0 {
			line = "…" + ansi.TruncateLeft(line, max(0, left-keep), "")
		}
	}
	return fit(line, width)
}

func (m *matcher) snippet(h excerpt, width int, base string) string {
	return styledLine(h.text(), m.ranges(h), -1, width, base)
}
