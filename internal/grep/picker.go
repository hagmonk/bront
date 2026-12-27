package grep

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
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
	selected           *Pane
	pos, width, height int
	failure, loadErr   error
}

type captured struct {
	index *Index
	err   error
}

type matches struct {
	seq  int
	rows []Result
	err  error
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
		rows, err := index.search(ctx, q, 8)
		return matches{seq, rows, err}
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
			p.results = m.rows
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
		case "down", "ctrl+n":
			p.pos = max(0, min(len(p.results)-1, p.pos+1))
		case "ctrl+r":
			return p, p.reload()
		case "ctrl+s":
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

func (p *picker) View() tea.View {
	width := max(1, p.width-1)
	clip := func(s string) string { return ansi.Truncate(plain(s), width, "…") }
	status := "Reading panes…"
	if !p.loading && p.index != nil {
		status = fmt.Sprintf("%d/%d panes", len(p.results), len(p.index.panes))
		if p.waiting {
			status = "Searching…"
		}
	}
	if p.q.Said {
		status += " · tool context hidden"
	}
	if !p.loading && p.index != nil && len(p.index.problems) > 0 {
		status += " · incomplete: " + p.index.problems[0]
	}
	if p.failure != nil {
		status = p.failure.Error()
	}
	lines := []string{"\x1b[1;36m" + clip("Search › "+p.q.Text) + "\x1b[0m", clip(status)}
	size := max(1, (p.height-5)/2)
	start := max(0, min(p.pos-size/2, len(p.results)-size))
	for i := start; i < min(len(p.results), start+size); i++ {
		r := p.results[i]
		row := clip(fmt.Sprintf("  %3d   %s", r.Count, r.Header()))
		if i == p.pos {
			row = "\x1b[7m" + row + "\x1b[0m"
		}
		lines = append(lines, row)
	}
	if len(p.results) > 0 && !p.waiting {
		r := p.results[p.pos]
		lines = append(lines, "", clip(r.Header()))
		for _, h := range r.Hits {
			if len(lines) >= p.height-1 {
				break
			}
			lines = append(lines, clip(fmt.Sprintf("%s %d  %s", h.Source, h.Line, h.Text)))
		}
	}
	lines = append(lines, clip("↑↓ select   Enter jump   Ctrl+S context   Ctrl+R refresh   Esc cancel"))
	v := tea.NewView(strings.Join(lines[:min(len(lines), max(1, p.height))], "\n"))
	v.AltScreen = true
	return v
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
