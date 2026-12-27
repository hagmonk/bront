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
	bold       = "\x1b[1m"
	dim        = "\x1b[2m"
	italic     = "\x1b[3m"
	underline  = "\x1b[4m"
	selected   = "\x1b[48;2;19;63;64;97m"
	mark       = "\x1b[1;38;5;222m"
	activeMark = "\x1b[1;4;7;38;5;222;40m"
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

func identity(r Result, base string) string {
	end := reset + base
	name := plain(r.Session) + dim + fmt.Sprintf(" / %d ", r.Tab) + end + bold + plain(r.Window) + end
	if r.Split > 0 {
		name += dim + fmt.Sprintf(" · split %d", r.Split) + end
	}
	if r.Label != "" && !strings.EqualFold(r.Label, r.Window) {
		name += "  " + italic + plain(r.Label) + end
	}
	return name
}

func project(r Result) string {
	if r.rank != nil {
		if name := repository(r.rank.hits[0].text()); name != "" {
			return name
		}
	}
	if name := repository(r.Cwd); name != "" {
		return name
	}
	path := strings.TrimRight(r.Cwd, "/\\")
	return plain(path[strings.LastIndexAny(path, "/\\")+1:])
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
	label := bold + "  Search  " + reset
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

func (p *picker) list(w, h int) []string {
	if h <= 0 {
		return nil
	}
	stride := 2
	if p.compact || h < 3 {
		stride = 1
	}
	size := max(1, (h-1)/stride)
	start := max(0, min(p.pos-size/2, len(p.results)-size))
	criterion := "Relevance"
	if p.byCount {
		criterion = "Most lines"
	}
	search := p.results[0].rank != nil
	if !search {
		criterion = "Open panes"
	}
	title := "  " + underline + criterion + reset + dim + fmt.Sprintf("   Pane %d/%d", p.pos+1, len(p.results)) + reset
	if search {
		title = apart(title, dim+"Lines"+reset, w-1)
	}
	out := []string{title}
	for i := start; i < min(len(p.results), start+size); i++ {
		r := p.results[i]
		bg, prefix := "", "  "
		if i == p.pos {
			bg = selected
			prefix = bold + "▌ " + reset + bg
		}
		end := reset + bg
		field := w - 3
		count := ""
		if search && field >= 14 {
			count = dim + fmt.Sprintf("%6d", r.Count) + end
			field -= ansi.StringWidth(count)
		}
		name := identity(r, bg)
		projectName := project(r)
		if projectName != "" && !strings.EqualFold(r.Window, projectName) && field >= 30 {
			style := bold
			if r.rank != nil && repository(r.rank.hits[0].text()) == "" {
				style = italic
			}
			id := style + fit(projectName, min(32, field/2)) + end
			if stride == 1 {
				name = id + "  " + name
			} else {
				name = fit(name, field-ansi.StringWidth(id)-2) + "  " + id
			}
		}
		if stride == 1 && search && field >= 44 {
			n := min(field*3/5, ansi.StringWidth(name))
			name = fit(name, n) + end + "  " + p.matcher.snippet(r.rank.hits[0], field-n-2, bg)
		}
		out = append(out, bg+prefix+pad(name, field)+count+" "+reset)
		if stride == 2 {
			var body string
			if search {
				body = p.matcher.snippet(r.rank.hits[0], w-5, bg)
			} else {
				body = italic + plain(r.Title) + end + " " + styledLine(r.Cwd, nil, -1, w-5, bg)
			}
			out = append(out, bg+prefix+"  "+pad(body, w-5)+" "+reset)
		}
	}
	return out[:min(h, len(out))]
}

func (p *picker) detail(w, h int) []string {
	if h < 1 || w < 8 {
		return nil
	}
	r := p.results[p.pos]
	out := []string{}
	if r.rank == nil {
		out = append(out, identity(r, ""), styledLine(r.Cwd, nil, -1, w, ""))
		if src := r.origin.screen; src != nil && h > 3 {
			l := src.raw
			out = append(out, dim+italic+"End of scrollback"+reset)
			for i := max(0, len(l.starts)-1-(h-len(out))); i < len(l.starts)-1; i++ {
				out = append(out, styledLine(l.span(i, i), nil, -1, w, ""))
			}
		}
		return out
	}
	d := p.reader
	if d.count() == 0 {
		return nil
	}
	idx, _, _ := d.current()
	label := sourceLabel(d.spots[idx].src)
	if p.only {
		label += " · matches only"
	}
	position := fmt.Sprintf("Match %d/%d", d.pos+1, d.count())
	out = append(out, apart(italic+label+reset, dim+position+reset, w))
	if h >= 13 {
		heading := identity(r, "")
		if r.Title != "" && !strings.EqualFold(r.Title, r.Label) {
			heading += "  " + italic + plain(r.Title) + reset
		}
		out = append(out, heading)
		if r.Cwd != "" {
			out = append(out, styledLine(r.Cwd, nil, -1, w, ""))
		}
		out = append(out, "")
	}
	return append(out, p.passages(w, h-len(out))...)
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
		out[i] = pad(x, left) + reset + dim + "  │  " + reset + fit(y, right)
	}
	return out
}

func key(k, desc string) string { return bold + k + reset + " " + desc }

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
		"Direct matches come first. Terms together beat terms on separate lines.",
		"Source priority is name or path, conversation, screen, then tool output.",
		"Distinct whole-word lines and distinct lines count before raw totals.",
		"Repeated identical lines share one preview row. Each match remains navigable.")
	if len(p.results) > 0 && p.results[p.pos].rank != nil {
		r := p.results[p.pos]
		b := r.rank.hits[0]
		lines = append(lines, "", identity(r, ""), fmt.Sprintf("%s · %d terms together · %d distinct direct lines (up to %d) · %d lines total", sourceLabel(b.src), b.terms, r.rank.distinctDirect, distinctLimit, r.Count))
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
