package grep

import (
	"context"
	"sync"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
)

// Only the newest query can replace the displayed results. Enter is disabled
// until results correspond to the visible query.
type picker struct {
	ctx                context.Context
	cancel             context.CancelFunc
	index              *Index
	q                  Query
	seq                int
	opts               options
	scanMu             sync.Mutex
	waiting, loading   bool
	results            []Result
	matcher            *matcher
	elapsed            time.Duration
	byCount            bool
	preview            int
	selected           *Pane
	pos, width, height int
	failure, loadErr   error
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
	p.pos = 0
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

func (p *picker) Init() tea.Cmd {
	if p.index == nil {
		return p.reload()
	}
	return p.query()
}

func (p *picker) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch m := msg.(type) {
	case tea.WindowSizeMsg:
		p.width, p.height = m.Width, m.Height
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
			if p.byCount {
				order(p.results, true)
			}
			p.preview = 0
			p.failure = m.err
			p.pos = 0
		}
	case tea.PasteMsg:
		p.q.Text += plain(m.Content)
		return p, p.query()
	case tea.KeyPressMsg:
		switch m.String() {
		case "esc", "ctrl+c":
			return p, tea.Quit
		case "enter":
			if !p.waiting && len(p.results) > 0 {
				p.selected = &p.results[p.pos].Pane
				return p, tea.Quit
			}
		case "up", "ctrl+p":
			p.pos = max(0, p.pos-1)
			p.preview = 0
		case "down", "ctrl+n":
			p.pos = max(0, min(len(p.results)-1, p.pos+1))
			p.preview = 0
		case "tab", "right", "shift+tab", "left":
			if !p.waiting && len(p.results) > 0 && p.results[p.pos].rank != nil {
				n := len(p.results[p.pos].rank.hits)
				step := 1
				if m.String() == "left" || m.String() == "shift+tab" {
					step = -1
				}
				p.preview = (p.preview + n + step) % n
			}
		case "ctrl+t":
			p.byCount = !p.byCount
			order(p.results, p.byCount)
			p.pos, p.preview = 0, 0
		case "ctrl+r":
			return p, p.reload()
		case "ctrl+s":
			if p.opts.provider == "" {
				return p, nil
			}
			p.q.Said = !p.q.Said
			return p, p.query()
		case "backspace", "ctrl+h":
			_, n := utf8.DecodeLastRuneInString(p.q.Text)
			p.q.Text = p.q.Text[:len(p.q.Text)-n]
			return p, p.query()
		case "ctrl+u":
			p.q.Text = ""
			return p, p.query()
		default:
			if m.Text != "" {
				p.q.Text += plain(m.Text)
				return p, p.query()
			}
		}
	}
	return p, nil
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
