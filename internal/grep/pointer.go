package grep

import (
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/clipperhouse/uax29/v2/graphemes"
)

// All cell coordinates come from the layout that produced the visible frame.
// Only keep targets for visible rows, even for a very large scrollback.
type pointerFrame struct {
	body, room, listWidth, listHeight, start, stride int
	previewX, previewY, textY, page                  int
	promptX, hidden, maxTail                         int
	controls                                         []control
	anchor                                           *scrollAnchor
	targets                                          []matchCell
}

type control struct {
	x, y, width int
	key         string
}
type matchCell struct{ x, y, pos, width int }
type scrollAnchor struct{ spot, offset int }
type paneClick struct {
	x, y, row int
	seq       int
	at        time.Time
}

func (p *picker) edge(r Result) (excerpt, bool) {
	if r.rank != nil && r.rank.contentLines > 0 {
		switch p.opts.order {
		case "newest":
			return r.rank.newest, true
		case "oldest":
			return r.rank.oldest, true
		}
	}
	return excerpt{}, false
}

func (p *picker) advance(delta int) {
	p.pin = nil
	if p.opts.order == "newest" {
		delta = -delta
	}
	p.reader.step(delta)
}

func (p *picker) cycleSort() {
	switch p.opts.sort {
	case "lines":
		p.opts.sort = "relevance"
		if p.opts.hasInput(p.results) {
			p.opts.sort = "recent"
		}
	case "recent":
		p.opts.sort = "oldest"
	case "oldest":
		p.opts.sort = "relevance"
	default:
		if len(p.results) > 0 && p.results[0].rank == nil {
			if !p.opts.hasInput(p.results) {
				return
			}
			p.opts.sort = "recent"
		} else {
			p.opts.sort = "lines"
		}
	}
	if !p.waiting {
		p.opts.sortResults(p.results)
		p.top = 0
		p.selectRow(0)
	}
}

func (p *picker) cycleOrder() {
	switch p.opts.order {
	case "newest":
		p.opts.order = "oldest"
	case "oldest":
		p.opts.order = "best"
	default:
		p.opts.order = "newest"
	}
	if !p.waiting {
		p.selectRow(p.pos)
	}
}

func (p *picker) scrollHelp(delta int) {
	p.helpTop = max(0, min(p.helpTop+delta, len(p.info())-p.frame.room))
}

func (p *picker) scrollPreview(delta int) {
	if !p.waiting && len(p.results) > 0 && p.results[p.pos].rank == nil {
		p.tail = max(0, min(p.tail-delta, p.frame.maxTail))
		return
	}
	if p.frame.anchor == nil || p.waiting {
		return
	}
	a := *p.frame.anchor
	a.offset += delta
	p.pin = &a
}

func (p *picker) wheel(m tea.Mouse) {
	p.lastClick = paneClick{}
	dir := 1
	switch m.Button {
	case tea.MouseWheelUp:
		dir = -1
	case tea.MouseWheelDown:
	default:
		return
	}
	if p.help {
		p.scrollHelp(dir)
		return
	}
	f := p.frame
	if p.waiting || len(p.results) == 0 || m.Y < f.body || m.Y >= f.body+f.room {
		return
	}
	if m.X < f.listWidth && (f.previewX > 0 || m.Y < f.body+f.listHeight) {
		if next := p.pos + dir; next >= 0 && next < len(p.results) {
			p.selectRow(next)
		}
	} else if m.X >= f.previewX && m.Y >= f.previewY {
		p.scrollPreview(dir)
	}
}

func (p *picker) click(m tea.Mouse) tea.Cmd {
	last := p.lastClick
	p.lastClick = paneClick{}
	if m.Button != tea.MouseLeft {
		return nil
	}
	f := p.frame
	for _, c := range f.controls {
		if m.Y == c.y && m.X >= c.x && m.X < c.x+c.width {
			return p.keypress(c.key, "")
		}
	}
	if p.help {
		return nil
	}
	if m.Y == 0 {
		col := m.X - f.promptX + f.hidden
		it := graphemes.FromString(p.q.Text)
		p.cursor = 0
		for it.Next() {
			col -= ansi.StringWidth(it.Value())
			if col < 0 {
				break
			}
			p.cursor = it.End()
		}
		return nil
	}
	if p.waiting || len(p.results) == 0 || f.stride == 0 {
		return nil
	}
	if m.X < f.listWidth && m.Y > f.body && m.Y < f.body+f.listHeight {
		row := m.Y - f.body - 1
		i := f.start + row/f.stride
		if row%f.stride == 2 || i >= len(p.results) {
			return nil
		}
		if last.row == i && last.x == m.X && last.y == m.Y && last.seq == p.seq && time.Since(last.at) < 400*time.Millisecond {
			return p.keypress("enter", "")
		}
		if i != p.pos {
			p.selectRow(i)
		}
		p.lastClick = paneClick{m.X, m.Y, i, p.seq, time.Now()}
		return nil
	}
	if m.X >= f.previewX && m.Y >= f.previewY {
		pos, dist := -1, p.width+1
		for _, t := range f.targets {
			if t.y != m.Y {
				continue
			}
			dx := t.x - m.X
			if dx < 0 {
				dx = max(0, 1-dx-t.width)
			}
			if dx < dist {
				pos, dist = t.pos, dx
			}
		}
		if pos >= 0 && pos < p.reader.count() {
			p.reader.pos = pos
			p.pin = f.anchor
			if m.Y < f.textY {
				p.pin = nil
			}
		}
	}
	return nil
}

// Capture the columns of highlighted occurrences after wrapping, using
// display cells rather than byte offsets. Wrapped lines share the gutter.
func (f *pointerFrame) markCells(row string, y, pos int) int {
	x := f.previewX
	for {
		before, after, ok := strings.Cut(row, markPrefix)
		if !ok {
			return pos
		}
		x += ansi.StringWidth(before)
		_, row, _ = strings.Cut(after, "m")
		if len(row) > 0 && !strings.HasPrefix(row, reset) {
			chunk, _, _ := strings.Cut(row, reset)
			f.targets = append(f.targets, matchCell{x, y, pos, ansi.StringWidth(chunk)})
		}
		pos++
	}
}
