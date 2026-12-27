package grep

import (
	"strings"
	"unicode"

	"github.com/charmbracelet/x/ansi"
)

// Normalize only the list copy. Carry offsets from the original match through
// whitespace folding, including for anchored regexes and quoted phrases.
func listText(raw string, spans []interval) string {
	var b strings.Builder
	row := strings.TrimSpace(raw)
	table := strings.HasPrefix(row, "|") && strings.Count(row, "|") > 1
	markdown := strings.Count(raw, "**") >= 2
	space := false
	write := func(text string, matched bool) {
		if !matched && markdown {
			text = strings.ReplaceAll(text, "**", "")
		}
		if !matched && b.Len() == 0 {
			text = strings.TrimLeftFunc(text, unicode.IsSpace)
			if strings.HasPrefix(text, "- ") || strings.HasPrefix(text, "* ") {
				text = text[2:]
			}
		}
		for _, c := range text {
			if unicode.IsSpace(c) || unicode.IsControl(c) || !matched && (strings.ContainsRune("│┃┊┆┋║", c) || table && c == '|') {
				space = b.Len() > 0
				continue
			}
			if !matched && b.Len() == 0 && strings.ContainsRune("•●◦▪▸▶‣╰├─└|", c) {
				continue
			}
			if space {
				b.WriteByte(' ')
				space = false
			}
			b.WriteRune(c)
		}
	}
	pos := 0
	for i, s := range spans {
		write(raw[pos:s.start], false)
		start := b.Len()
		if space {
			start++
		}
		write(raw[s.start:s.end], true)
		spans[i] = interval{min(start, b.Len()), b.Len()}
		pos = s.end
	}
	write(raw[pos:], false)
	return b.String()
}

// Keep the matched path component and basename together when a deep path
// would otherwise push the filename outside the list column.
func shortPath(text string, spans []interval, width int, base string) string {
	hit := spans[0]
	start := strings.LastIndexAny(text[:hit.start], " /\\") + 1
	end := len(text)
	if n := strings.IndexByte(text[hit.end:], ' '); n >= 0 {
		end = hit.end + n
	}
	path := text[start:end]
	first := strings.IndexAny(path[hit.end-start:], "/\\")
	last := strings.LastIndexAny(path, "/\\")
	if first < 0 || last <= first+hit.end-start || ansi.StringWidth(path)+1 <= width {
		return ""
	}
	prefix := path[:hit.end-start+first+1]
	suffix := path[last:]
	lead := ""
	if start > 0 {
		lead = "…" + path[last:last+1]
	}
	short := lead + prefix + "…" + suffix
	if ansi.StringWidth(short) > width {
		return ""
	}
	var kept []interval
	for _, s := range spans {
		switch {
		case s.start >= start && s.end <= start+len(prefix):
			kept = append(kept, interval{s.start - start + len(lead), s.end - start + len(lead)})
		case s.start >= start+last && s.end <= end:
			kept = append(kept, interval{s.start - end + len(short), s.end - end + len(short)})
		}
	}
	return styledLine(short, kept, -1, width, base)
}

func (m *matcher) listExcerpt(h excerpt, width int, base string) string {
	if width < 1 {
		return ""
	}
	spans := m.ranges(h)
	raw := h.text()
	if h.tier == request && len(spans) > 0 {
		for _, marker := range []string{"> ", "› ", "❯ "} {
			if strings.HasPrefix(raw, marker) && spans[0].start >= len(marker) {
				raw = raw[len(marker):]
				for i := range spans {
					spans[i].start -= len(marker)
					spans[i].end -= len(marker)
				}
				break
			}
		}
	}
	text := listText(raw, spans)
	if len(spans) == 0 || ansi.StringWidth(text) <= width {
		return styledLine(text, spans, -1, width, base)
	}
	if path := shortPath(text, spans, width, base); path != "" {
		return path
	}
	first := spans[0]
	before, after := text[:first.start], text[first.end:]
	room := max(0, width-ansi.StringWidth(text[first.start:first.end])-2)
	left := max(room/2, room-ansi.StringWidth(after))
	if tail, _, _ := strings.Cut(after, " "); strings.ContainsAny(tail, "/\\") {
		left = min(left, max(0, room-ansi.StringWidth(tail)))
	}
	if n := ansi.StringWidth(before); n > left {
		tail := ansi.TruncateLeft(before, n-left, "")
		if i := strings.IndexAny(tail, " /\\"); i >= 0 {
			tail = tail[i:]
		}
		shift := len(before) - len(tail) - len("…")
		text = "…" + tail + text[first.start:]
		for i := range spans {
			spans[i].start -= shift
			spans[i].end -= shift
		}
	}
	if ansi.StringWidth(text) > width {
		short := ansi.Truncate(text, width-1, "")
		if i := strings.LastIndexByte(short, ' '); i >= spans[0].end {
			short = short[:i]
			if strings.HasSuffix(short, " |") || strings.HasSuffix(short, " &") {
				short = short[:len(short)-2]
			}
		}
		if len(short) >= spans[0].end {
			for len(spans) > 0 && spans[len(spans)-1].start >= len(short) {
				spans = spans[:len(spans)-1]
			}
			if n := len(spans); n > 0 {
				spans[n-1].end = min(spans[n-1].end, len(short))
			}
			text = short + "…"
		}
	}
	return styledLine(text, spans, -1, width, base)
}
