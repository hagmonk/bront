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
	mark       = "\x1b[22;23;1;38;2;234;182;118m"
	activeMark = "\x1b[22;23;1;4;7;38;2;234;182;118;40m"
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
	if w-ansi.StringWidth(status) < 22 {
		status = ""
	}
	label := accent + bold + "  Search  " + reset
	if w < 14 {
		label = ""
	}
	width := max(1, w-ansi.StringWidth(label+status)-1)
	left := plain(p.q.Text[:p.cursor])
	if cells := ansi.StringWidth(left); cells > width {
		left = "…" + ansi.TruncateLeft(left, cells-width+1, "")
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
		return []string{"  " + bold + "No matching panes" + reset, "  Try fewer words or Ctrl+U to clear."}
	}
	if w < 104 {
		top := h
		if h >= 10 && p.results[0].rank != nil {
			top = max(3, (h-1)/2)
		}
		out := p.list(w, top)
		if top < h {
			out = append(out, "")
			out = append(out, p.detail(w, h-len(out))...)
		}
		return out
	}
	left := min(92, w*44/100)
	right := w - left - 5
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
	if p.help {
		return "  " + key("Esc", "Back to results")
	}
	labels := []string{key("↑↓", "Pane"), key("Enter", "Focus pane"), key("Esc", "Close"), key("F1", "Help")}
	if w >= 76 {
		labels = append(labels, key("Ctrl+N/P", "Matches"))
	}
	if w >= 105 {
		labels = append(labels, key("Ctrl+T", "Sort"))
	}
	if w >= 132 {
		view := "Matches only"
		if p.only {
			view = "Context"
		}
		labels = append(labels, key("Ctrl+O", view))
	}
	if w >= 155 {
		labels = append(labels, key("Ctrl+L", "Density"))
	}
	for len(labels) > 1 && ansi.StringWidth(strings.Join(labels, sep))+2 > w {
		labels = labels[:len(labels)-1]
	}
	return "  " + strings.Join(labels, sep)
}

func (p *picker) info() []string {
	lines := []string{
		bold + "Search help" + reset, "",
		key("← →  Home  End", "Edit query") + sep + key("Ctrl+U", "Clear"),
		key("↑ ↓", "Select pane") + sep + key("Enter", "Focus live pane at its existing scroll position"),
		key("Ctrl+N / Ctrl+P", "Next / previous occurrence in the snapshot (also F3 / Shift+F3)"),
		key("Ctrl+O", "Context or matches only") + sep + key("Ctrl+L", "Compact or two lines per result"),
		key("Ctrl+T", "Relevance or raw line count") + sep + key("Ctrl+R", "Refresh panes"),
	}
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
	prompt, x := p.prompt(w)
	lines := []string{prompt}
	if h > 6 {
		lines = append(lines, "")
	}
	room := max(0, h-len(lines)-1)
	if room > 0 {
		var body []string
		if p.help {
			body = p.info()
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
	if !p.help {
		v.Cursor = tea.NewCursor(x, 0)
		v.Cursor.Shape = tea.CursorBar
	}
	return v
}
