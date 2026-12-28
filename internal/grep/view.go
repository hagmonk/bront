package grep

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// Attributes carry the hierarchy even when the terminal strips color.
// Every style change restores the underlying row background explicitly.
const (
	reset      = "\x1b[0m"
	primary    = "\x1b[38;2;238;238;238m"
	normal     = "\x1b[38;2;184;184;184m"
	secondary  = "\x1b[38;2;146;146;146m"
	dim        = "\x1b[2;38;2;112;112;112m"
	divider    = "\x1b[2;38;2;53;53;53m"
	accent     = "\x1b[38;2;102;217;207m"
	bold       = "\x1b[1m"
	italic     = "\x1b[3m"
	underline  = "\x1b[4m"
	selected   = "\x1b[48;2;19;56;57m"
	markPrefix = "\x1b[22;23;1;"
	mark       = markPrefix + "38;2;234;182;118m"
	activeMark = markPrefix + "4;7;38;2;234;182;118;40m"
	sep        = dim + "  ·  " + reset
)

func fit(s string, w int) string {
	if w < 1 {
		return ""
	}
	return ansi.Truncate(s, w, "…")
}

func pad(s string, w int) string {
	s = fit(s, w)
	return s + strings.Repeat(" ", max(0, w-ansi.StringWidth(s)))
}

func apart(left, right string, w int) string {
	n := ansi.StringWidth(right)
	if w-n < 12 {
		return fit(left, w)
	}
	return pad(left, w-n-1) + " " + right
}

func (p *picker) status() string {
	switch {
	case p.loading || p.index == nil:
		return "Reading panes…"
	case p.waiting:
		return "Searching…"
	case p.failure != nil:
		return "Invalid query"
	}
	status := fmt.Sprintf("%d/%d panes", len(p.results), len(p.index.panes))
	if p.q.Said && p.opts.provider != "" {
		status += " · tools hidden"
	}
	if len(p.index.problems) > 0 || p.watchErr != nil {
		status += " · F1 details"
	}
	return status
}

func (p *picker) prompt(w int) (string, int) {
	status := "  " + dim + p.status() + reset
	scope := "F2 " + p.q.scopeLabel()
	if w-ansi.StringWidth(status)-len(scope) < 24 {
		status = ""
	}
	if !p.help && w >= len(scope)+16 {
		x := w - ansi.StringWidth(status) - len(scope)
		p.frame.controls = append(p.frame.controls, control{x, 0, len(scope), "f2"})
		status = "  " + secondary + "F2 " + accent + p.q.scopeLabel() + reset + status
	}
	label := accent + bold + "  Search  " + reset
	if w < 14 {
		label = ""
	}
	p.frame.promptX = ansi.StringWidth(label)
	width := max(1, w-ansi.StringWidth(label+status)-1)
	left := plain(p.q.Text[:p.cursor])
	if cells := ansi.StringWidth(left); cells > width {
		left = "…" + ansi.TruncateLeft(left, cells-width+1, "")
		p.frame.hidden = cells - ansi.StringWidth(left)
	}
	x := ansi.StringWidth(label + left)
	body := label + left + fit(plain(p.q.Text[p.cursor:]), width-ansi.StringWidth(left))
	return pad(body, w-ansi.StringWidth(status)) + status, min(x, w-1)
}

func (p *picker) body(w, h int) []string {
	if p.loading || p.index == nil {
		return nil
	}
	if p.failure != nil {
		return []string{"  " + plain(p.failure.Error())}
	}
	if len(p.results) == 0 {
		if p.waiting {
			return nil
		}
		if p.q.Scope != "" {
			return []string{"  " + bold + "No matches in " + p.q.scopeLabel() + reset, "  F2 changes the search scope."}
		}
		return []string{"  " + bold + "No matching panes" + reset, "  Try fewer words or Ctrl+E then Ctrl+U to clear."}
	}
	if w < 104 {
		top := h
		if h >= 10 && p.results[0].rank != nil {
			top = max(3, (h-1)/2)
		}
		p.frame.listWidth = w
		out := p.list(w, top)
		if top < h {
			out = append(out, "")
			p.frame.previewY = p.frame.body + len(out)
			out = append(out, p.detail(w, h-len(out))...)
		}
		return out
	}
	left := min(92, w*44/100)
	right := w - left - 5
	p.frame.listWidth = left
	p.frame.previewX, p.frame.previewY = left+5, p.frame.body
	a, b := p.list(left, h), p.detail(right, h)
	out := make([]string, h)
	for i := range out {
		x, y := "", ""
		if i < len(a) {
			x = a[i]
		}
		if i < len(b) {
			y = b[i]
		}
		out[i] = pad(x, left) + reset + divider + "  │  " + reset + fit(y, right)
	}
	return out
}

func key(k, desc string) string { return primary + bold + k + reset + normal + " " + desc + reset }

func (p *picker) footer(w int) string {
	var labels []string
	x := 2
	button := func(k, desc, action string) {
		label := key(k, desc)
		n := ansi.StringWidth(label)
		if x+n > w && len(labels) > 0 {
			return
		}
		labels = append(labels, label)
		switch k {
		case "↑↓":
			p.frame.controls = append(p.frame.controls, control{x, p.height - 1, 1, "up"})
			x++
			n--
		case "Ctrl+N/P":
			p.frame.controls = append(p.frame.controls, control{x + 7, p.height - 1, 1, "ctrl+p"})
		}
		p.frame.controls = append(p.frame.controls, control{x, p.height - 1, n, action})
		x += n + ansi.StringWidth(sep)
	}
	if p.help {
		button("Esc", "Back to results", "esc")
	} else {
		button("↑↓", "Pane", "down")
		button("Enter", "Focus pane", "enter")
		button("Esc", "Close", "esc")
		button("F1", "Help", "f1")
		button("Ctrl+N/P", "Matches", "ctrl+n")
		button("Ctrl+D", "Order", "ctrl+d")
		button("Ctrl+T", "Sort", "ctrl+t")
		view := "Matches only"
		if p.only {
			view = "Context"
		}
		button("Ctrl+O", view, "ctrl+o")
		button("Ctrl+L", "Density", "ctrl+l")
	}
	return "  " + strings.Join(labels, sep)
}

func (p *picker) info() []string {
	lines := []string{
		bold + "Search help" + reset, "",
		key("F2", "All text → Input → Output → Thinking · estimated from visible markers"),
		key("← →  Ctrl+B/F", "Character") + sep + key("Alt+B/F", "Word") + sep + key("Ctrl+A/E", "Start / end"),
		key("Option+Delete", "Delete word") + sep + key("Ctrl+W", "To space") + sep + key("Alt+D", "Delete next word"),
		key("Ctrl+U/K", "Cut to start / end") + sep + key("Ctrl+Y", "Paste last cut"),
		key("↑ ↓", "Select pane") + sep + key("Enter", "Focus live pane at its existing scroll position"),
		key("Ctrl+N / Ctrl+P", "Next / previous occurrence in the snapshot (also F3 / Shift+F3)"),
		key("Ctrl+O", "Context or matches only") + sep + key("Ctrl+L", "Compact or two lines per result"),
		key("Ctrl+T", "Pane sort · relevance, lines, observed input") + sep + key("Ctrl+R", "Refresh panes"),
	}
	lines = append(lines, key("Ctrl+D", "Best match, newest first or oldest first"),
		key("Click", "Select a pane or match. Double-click a pane to focus."),
		key("Wheel", "Select panes on the left, scroll text on the right"),
		key("PgUp / PgDn", "Scroll preview"))
	if p.opts.provider != "" {
		lines = append(lines, key("Ctrl+S", "Toggle tool output"))
	}
	lines = append(lines, "", bold+"Relevance"+reset,
		"At equal term coverage, exact titles come first, then title words and prefixes.",
		"Next come projects, names and paths, requests, commands and ordinary output.",
		"Title words near a request match help break ties. Diffs and tool output rank last.",
		"Repeated output loses weight. The Lines column counts matching content lines.",
		"Occurrences include individual matches in names, paths and content.")
	if len(p.results) > 0 && p.results[p.pos].rank != nil {
		r := p.results[p.pos]
		b := r.rank.hits[0]
		why := reason(b)
		if b.tier == request && r.rank.support > 0 {
			why += fmt.Sprintf(" · nearby title words %d", r.rank.support)
		}
		lines = append(lines, "", p.identity(r, "", p.width-4), why,
			fmt.Sprintf("%d distinct direct lines (up to %d) · %d content lines", r.rank.distinctDirect, distinctLimit, r.rank.contentLines))
	}
	lines = append(lines, dim+fmt.Sprintf("Query and ranking  %.2f ms", float64(p.elapsed)/float64(time.Millisecond))+reset)
	if p.watchErr != nil {
		lines = append(lines, "Outside dismissal unavailable · "+plain(p.watchErr.Error()))
	}
	if p.index != nil {
		for _, s := range p.index.problems {
			lines = append(lines, "Incomplete capture · "+plain(s))
		}
	}
	for i, s := range lines {
		lines[i] = "  " + s
	}
	return lines
}

func (p *picker) View() tea.View {
	w, h := max(1, p.width-1), max(1, p.height)
	p.frame = pointerFrame{}
	prompt, x := p.prompt(w)
	lines := []string{prompt}
	if h > 6 {
		lines = append(lines, "")
	}
	room := max(0, h-len(lines)-1)
	p.frame.body, p.frame.room = len(lines), room
	if room > 0 {
		var body []string
		if p.help {
			body = p.info()
			p.helpTop = max(0, min(len(body)-room, p.helpTop))
			body = body[p.helpTop:]
		} else {
			body = p.body(w, room)
		}
		lines = append(lines, body[:min(room, len(body))]...)
	}
	for len(lines) < h-1 {
		lines = append(lines, "")
	}
	lines = append(lines, p.footer(w))
	for i, s := range lines {
		lines[i] = fit(s, w) + reset
	}
	v := tea.NewView(strings.Join(lines[:min(len(lines), h)], "\n"))
	v.AltScreen = true
	v.MouseMode = tea.MouseModeCellMotion
	if !p.help {
		v.Cursor = tea.NewCursor(x, 0)
		v.Cursor.Shape = tea.CursorBar
	}
	return v
}
