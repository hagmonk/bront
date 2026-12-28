package grep

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// Only the selected pane needs an occurrence index. Keep source line offsets,
// not copies of excerpts. Consecutive equal lines form a single display row.
type spot struct {
	src                    *source
	line, repeats, through int
}

type reading struct {
	spots []spot
	pos   int // zero-based occurrence across all sources
}

func (m *matcher) read(r Result) reading {
	var d reading
	best := r.rank.hits[0]
	p := r.origin
	total := 0
	for _, src := range m.sources(p) {
		if src == nil || src == p.tools && m.Said {
			continue
		}
		for i := 0; i < len(src.raw.starts)-1; i++ {
			if !m.allows(src, i) {
				continue
			}
			n := 0
			if len(m.words) == 1 {
				l := src.raw
				if !m.Sensitive {
					l = src.folded
				}
				n = strings.Count(l.span(i, i), m.words[0])
			} else {
				n = len(m.ranges(excerpt{src: src, line: i}))
			}
			if n == 0 {
				continue
			}
			if src.name == best.src.name && i == best.line {
				d.pos = total
			}
			total += n
			if len(d.spots) > 0 {
				prev := &d.spots[len(d.spots)-1]
				if prev.src == src && prev.line+prev.repeats == i && src.raw.span(i, i) == src.raw.span(prev.line, prev.line) {
					prev.repeats++
					prev.through = total
					continue
				}
			}
			d.spots = append(d.spots, spot{src, i, 1, total})
		}
	}
	return d
}

func (d reading) count() int {
	if len(d.spots) == 0 {
		return 0
	}
	return d.spots[len(d.spots)-1].through
}

func (d *reading) step(delta int) {
	if n := d.count(); n > 0 {
		d.pos = (d.pos + n + delta) % n
	}
}

func (d reading) first(i int) int {
	if i == 0 {
		return 0
	}
	return d.spots[i-1].through
}

func (d reading) current() (index, line, within int) {
	index = sort.Search(len(d.spots), func(i int) bool { return d.spots[i].through > d.pos })
	s := d.spots[index]
	start := d.first(index)
	per := (s.through - start) / s.repeats
	return index, s.line + (d.pos-start)/per, (d.pos - start) % per
}

func sourceLabel(s *source) string {
	switch s.name {
	case "program":
		return "Program title"
	case "title":
		return "Terminal title"
	case "window":
		return "Window"
	case "label":
		return "Pane label"
	case "session":
		return "Session"
	case "tab":
		return "Tab number"
	case "cwd":
		return "Working directory"
	case "project":
		return "Project"
	case "said":
		return "Conversation"
	case "context":
		return "Tool output"
	default:
		return "Scrollback"
	}
}

func (s *source) content() bool {
	return s.name == "screen" || s.name == "context" || s.name == "said"
}

// Build just enough chronological context either side of the active line.
// Each source has its own numbering. Touching ranges share their context.
func (p *picker) passages(w, h int) []string {
	d := p.reader
	if h <= 0 || w < 6 || d.count() == 0 {
		return nil
	}
	active, line, within := d.current()
	radius := max(2, p.q.Context)
	if p.only {
		radius = 0
	}
	spots := d.spots
	focus := active
	if p.pin != nil {
		focus = p.pin.spot
	}
	from, to := max(0, focus-2*h-2), min(len(spots), focus+2*h+3)
	for from < to && !spots[from].src.content() {
		from++
	}
	if from >= to {
		return nil
	}
	p.frame.page = h
	var anchors []scrollAnchor
	cellsMap := pointerFrame{previewX: p.frame.previewX}
	digits := 3
	for _, s := range spots[from:to] {
		digits = max(digits, len(strconv.Itoa(s.line+s.repeats+min(radius, h))))
	}
	width := max(1, w-digits-4)
	var rows []string
	center := 0
	var prev *source
	next := 0
	for i := from; i < to; i++ {
		s := spots[i]
		lo, hi := max(0, s.line-min(radius, h)), min(len(s.src.raw.starts)-1, s.line+s.repeats+min(radius, h))
		if prev != s.src {
			if prev != nil || i != active && s.src != spots[active].src {
				rows = append(rows, dim+italic+"  "+sourceLabel(s.src)+reset)
			}
			next = lo
		} else if lo > next && !p.only {
			rows = append(rows, dim+fmt.Sprintf("%*s", digits+2, "⋯")+reset)
		}
		// Leave the next matching line to its own iteration.
		if i+1 < len(spots) && spots[i+1].src == s.src {
			hi = min(hi, spots[i+1].line)
		}
		for j := max(lo, next); j < hi; j++ {
			if j == s.line {
				anchors = append(anchors, scrollAnchor{i, len(rows)})
			}
			pos := d.first(i)
			n := j
			selected := -1
			var spans []interval
			suffix := ""
			if j == s.line {
				if i == active {
					n = line
					selected = within
				}
				spans = p.matcher.ranges(excerpt{src: s.src, line: n})
				if s.repeats > 1 {
					suffix = fmt.Sprintf("  ×%d", s.repeats)
					j += s.repeats - 1
				}
			}
			raw := s.src.raw.span(n, n)
			cells := max(1, width-ansi.StringWidth(suffix))
			style := normal
			if s.src.roles != nil {
				switch s.src.roles[n] {
				case request, command:
					style = primary + bold
				case thinking:
					style = secondary + italic
				}
			}
			text := styledLine(raw, spans, selected, cells*min(4, max(1, h/2)), style)
			if selected >= 0 {
				// The left clip can discard complete occurrences. Recover the
				// first rendered ordinal from the active span that survived it.
				if before, _, ok := strings.Cut(text, activeMark); ok {
					pos = d.pos - strings.Count(before, mark)
				}
			}
			wrapped := strings.Split(ansi.Wrap(text, cells, ""), "\n")
			// Each row is drawn independently. Carry styles across a soft
			// wrap, including a match split by a narrow viewport.
			carry := style
			for k, v := range wrapped {
				gutter := strings.Repeat(" ", digits+4)
				if k == 0 {
					pointer := "  "
					if selected >= 0 {
						pointer = accent + bold + "› " + reset
					}
					gutter = pointer + dim + fmt.Sprintf("%*d", digits, n+1) + reset + "  "
				}
				if selected >= 0 && (k == 0 || strings.Contains(v, activeMark)) {
					center = len(rows)
				}
				if k == len(wrapped)-1 {
					v += dim + suffix + reset
				}
				if len(spans) > 0 {
					pos = cellsMap.markCells(gutter+v, len(rows), pos)
				}
				rows = append(rows, gutter+carry+v+reset)
				if j := strings.LastIndex(v, "\x1b["); j >= 0 {
					if end := strings.IndexByte(v[j:], 'm'); end >= 0 {
						carry = v[j : j+end+1]
					}
				}
			}
		}
		next = hi
		prev = s.src
	}
	// Keep the current hit near the middle even near the end of a long log.
	start := center - h/2
	if p.pin != nil {
		for _, a := range anchors {
			if a.spot == focus {
				start = a.offset + p.pin.offset
				break
			}
		}
	}
	start = max(0, min(start, len(rows)-h))
	end := min(start+h, len(rows))
	// Rebase the next scroll on a nearby match. Scroll cost stays bounded
	// by the viewport even thousands of rows from the active occurrence.
	for _, a := range anchors {
		p.frame.anchor = &scrollAnchor{a.spot, start - a.offset}
		if a.offset >= start {
			break
		}
	}
	for _, t := range cellsMap.targets {
		if t.y >= start && t.y < end {
			t.y += p.frame.textY - start
			p.frame.targets = append(p.frame.targets, t)
		}
	}
	return rows[start:end]
}
