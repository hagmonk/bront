package grep

import (
	"context"
	"os"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/clipperhouse/uax29/v2/graphemes"
)

// Only the newest query can replace the displayed results. Enter is disabled
// until results correspond to the visible query.
type picker struct {
	ctx                 context.Context
	cancel              context.CancelFunc
	index               *Index
	q                   Query
	seq                 int
	opts                options
	scanMu              sync.Mutex
	waiting, loading    bool
	results             []Result
	matcher             *matcher
	elapsed             time.Duration
	top, tail           int
	frame               pointerFrame
	pin                 *scrollAnchor
	lastClick           paneClick
	helpTop             int
	cursor              int
	killed              string
	reader              reading
	help, compact, only bool
	watchErr            error
	selected            *Pane
	pos, width, height  int
	failure, loadErr    error
}

type captured struct {
	index *Index
	err   error
}

type matches struct {
	seq     int
	rows    []Result
	matcher *matcher
	elapsed time.Duration
	err     error
}

func (p *picker) reload() tea.Cmd {
	if p.loading {
		return nil
	}
	if p.cancel != nil {
		p.cancel()
	}
	p.seq++
	p.loading, p.waiting = true, true
	p.results, p.failure = nil, nil
	p.reader = reading{}
	p.pos, p.top = 0, 0
	ctx, o, previous := p.ctx, p.opts, p.index
	return func() tea.Msg {
		x, err := load(ctx, o, previous)
		return captured{x, err}
	}
}

func (p *picker) query() tea.Cmd {
	if p.loading {
		return nil
	}
	if p.cancel != nil {
		p.cancel()
	}
	ctx, cancel := context.WithCancel(p.ctx)
	p.cancel = cancel
	p.waiting = true
	p.seq++
	seq, q, index := p.seq, p.q, p.index
	return func() tea.Msg {
		// Even during rapid input, at most one worker pool runs at once.
		p.scanMu.Lock()
		defer p.scanMu.Unlock()
		start := time.Now()
		rows, m, err := index.ranked(ctx, q)
		return matches{seq, rows, m, time.Since(start), err}
	}
}

type focusEnded struct{ err error }

func (p *picker) Init() tea.Cmd {
	p.cursor = len(p.q.Text)
	if p.index != nil {
		return p.query()
	}
	load := p.reload()
	if !p.opts.dismiss {
		return load
	}
	ctx, session, block := p.ctx, p.opts.origin, os.Getenv("REX_BLOCK")
	return tea.Batch(load, func() tea.Msg { return focusEnded{watchFocus(ctx, session, block)} })
}

// Keep a byte offset on a grapheme boundary. This treats combining marks
// and emoji sequences as a single editable character.
func boundary(text string, at, direction int) int {
	it := graphemes.FromString(text)
	for it.Next() {
		if direction < 0 && it.End() >= at {
			return it.Start()
		}
		if direction > 0 && it.End() > at {
			return it.End()
		}
	}
	if direction < 0 {
		return 0
	}
	return len(text)
}

func (p *picker) replace(start, end int, insert string) tea.Cmd {
	insert = plain(insert)
	p.q.Text = p.q.Text[:start] + insert + p.q.Text[end:]
	p.cursor = start + len(insert)
	if p.cursor > 0 && p.cursor < len(p.q.Text) {
		p.cursor = boundary(p.q.Text, p.cursor-1, 1)
	}
	return p.query()
}

func (p *picker) selectRow(pos int) {
	p.pos = max(0, min(len(p.results)-1, pos))
	p.pin = nil
	p.tail = 0
	p.reader = reading{}
	if len(p.results) > 0 && p.results[p.pos].rank != nil {
		r := p.results[p.pos]
		p.reader = p.matcher.read(r)
		if h, ok := p.edge(r); ok {
			for i, spot := range p.reader.spots {
				if h.src == spot.src && h.line >= spot.line && h.line < spot.line+spot.repeats {
					p.reader.pos = p.reader.first(i)
					if p.opts.order == "newest" {
						p.reader.pos = spot.through - 1
					}
					break
				}
			}
		}
	}
}

func (p *picker) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch m := msg.(type) {
	case tea.MouseClickMsg:
		return p, p.click(m.Mouse())
	case tea.MouseWheelMsg:
		p.wheel(m.Mouse())
		return p, nil
	case focusEnded:
		if m.err == nil {
			return p, tea.Quit
		}
		p.watchErr = m.err
	case tea.WindowSizeMsg:
		p.width, p.height = m.Width, m.Height
		p.pin, p.frame = nil, pointerFrame{}
	case captured:
		if m.err != nil {
			p.loadErr = m.err
			return p, tea.Quit
		}
		p.loading = false
		p.index = m.index
		return p, p.query()
	case matches:
		if m.seq == p.seq {
			p.waiting = false
			p.results, p.matcher, p.elapsed = m.rows, m.matcher, m.elapsed
			p.top = 0
			if p.opts.sort != "" && p.opts.sort != "relevance" {
				p.opts.sortResults(p.results)
			}
			p.failure = m.err
			p.selectRow(0)
		}
	case tea.PasteMsg:
		if !p.help {
			return p, p.replace(p.cursor, p.cursor, m.Content)
		}
	case tea.KeyPressMsg:
		p.lastClick = paneClick{}
		return p, p.keypress(m.String(), m.Text)
	}
	return p, nil
}

func (p *picker) keypress(key, text string) tea.Cmd {
	if key == "f1" || key == "ctrl+/" || p.help && key == "esc" {
		p.help = !p.help
		p.helpTop = 0
		return nil
	}
	if p.help && key != "ctrl+c" {
		switch key {
		case "up":
			p.scrollHelp(-1)
		case "down":
			p.scrollHelp(1)
		case "pgup":
			p.scrollHelp(-p.frame.room)
		case "pgdown":
			p.scrollHelp(p.frame.room)
		}
		return nil
	}
	switch key {
	case "esc", "ctrl+c":
		return tea.Quit
	case "enter":
		if !p.waiting && len(p.results) > 0 {
			p.selected = &p.results[p.pos].Pane
			return tea.Quit
		}
	case "up", "down":
		if !p.waiting {
			step := 1
			if key == "up" {
				step = -1
			}
			p.selectRow(p.pos + step)
		}
	case "tab", "shift+tab":
		return nil
	case "left", "ctrl+b":
		p.cursor = boundary(p.q.Text, p.cursor, -1)
	case "right", "ctrl+f":
		p.cursor = boundary(p.q.Text, p.cursor, 1)
	case "alt+b", "alt+left", "ctrl+left", "meta+b", "meta+left":
		p.cursor = wordBoundary(p.q.Text, p.cursor, -1, false)
	case "alt+f", "alt+right", "ctrl+right", "meta+f", "meta+right":
		p.cursor = wordBoundary(p.q.Text, p.cursor, 1, false)
	case "alt+backspace", "meta+backspace", "ctrl+backspace", "ctrl+alt+h", "ctrl+w":
		return p.kill(wordBoundary(p.q.Text, p.cursor, -1, key == "ctrl+w"), p.cursor)
	case "alt+d", "meta+d", "alt+delete", "meta+delete", "ctrl+delete":
		return p.kill(p.cursor, wordBoundary(p.q.Text, p.cursor, 1, false))
	case "ctrl+k":
		return p.kill(p.cursor, len(p.q.Text))
	case "ctrl+y":
		if p.killed != "" {
			return p.replace(p.cursor, p.cursor, p.killed)
		}
	case "home", "ctrl+a":
		p.cursor = 0
	case "end", "ctrl+e":
		p.cursor = len(p.q.Text)
	case "ctrl+n", "f3":
		if !p.waiting {
			p.advance(1)
		}
	case "ctrl+p", "shift+f3":
		if !p.waiting {
			p.advance(-1)
		}
	case "pgup":
		p.scrollPreview(-max(1, p.frame.page-1))
	case "pgdown":
		p.scrollPreview(max(1, p.frame.page-1))
	case "f2":
		p.q.cycleScope()
		return p.query()
	case "ctrl+o":
		p.pin = nil
		p.only = !p.only
	case "ctrl+l":
		p.compact = !p.compact
		p.pin = nil
	case "ctrl+t":
		p.cycleSort()
	case "ctrl+d":
		p.cycleOrder()
	case "ctrl+r":
		return p.reload()
	case "ctrl+s":
		if p.opts.provider == "" {
			return nil
		}
		p.q.Said = !p.q.Said
		return p.query()
	case "backspace", "ctrl+h":
		if p.cursor > 0 {
			return p.replace(boundary(p.q.Text, p.cursor, -1), p.cursor, "")
		}
	case "delete":
		if p.cursor < len(p.q.Text) {
			return p.replace(p.cursor, boundary(p.q.Text, p.cursor, 1), "")
		}
	case "ctrl+u":
		return p.kill(0, p.cursor)
	default:
		if text != "" {
			return p.replace(p.cursor, p.cursor, text)
		}
	}
	return nil
}

func pick(ctx context.Context, o options) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	p := &picker{ctx: ctx, opts: o, q: o.q, width: 80, height: 24}
	_, err := tea.NewProgram(p, tea.WithContext(ctx)).Run()
	if err != nil {
		return err
	}
	if p.selected == nil {
		return p.loadErr
	}
	return focus(ctx, *p.selected, o.client)
}
