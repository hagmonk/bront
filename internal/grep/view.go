package grep

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

const (
	reset    = "\x1b[0m"
	bold     = "\x1b[1m"
	accent   = "\x1b[1;36m"
	muted    = "\x1b[38;5;245m"
	selected = "\x1b[48;5;24;97m"
	mark     = "\x1b[1;30;48;5;222m"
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

func lineCount(n int) string {
	if n == 1 {
		return "1 line"
	}
	return fmt.Sprintf("%d lines", n)
}

func location(r Result) string {
	s := fmt.Sprintf("%s  /  %d  %s", r.Session, r.Tab, r.Window)
	if r.Label != "" && !strings.EqualFold(r.Label, r.Window) {
		s += "  ·  " + r.Label
	}
	return plain(s)
}

func (p *picker) status() string {
	if p.loading || p.index == nil {
		return "Reading panes…"
	}
	if p.waiting {
		return "Searching…"
	}
	if p.failure != nil {
		return "Invalid query"
	}
	total := 0
	for _, r := range p.results {
		total += r.Count
	}
	status := fmt.Sprintf("%d/%d panes", len(p.results), len(p.index.panes))
	if total > 0 {
		status += "   ·   " + lineCount(total)
	}
	if p.opts.provider != "" && p.q.Said {
		status += "   ·   tools hidden"
	}
	if p.elapsed > 0 {
		status += fmt.Sprintf("   ·   %.1f ms", float64(p.elapsed)/float64(time.Millisecond))
	}
	return status
}

func (p *picker) heading() string {
	if len(p.results) == 0 || p.results[0].rank == nil {
		return "Open panes"
	}
	if p.byCount {
		return "Most matching lines"
	}
	return "Best match"
}

func (p *picker) list(w, h int, wide bool) []string {
	stride := 2
	if wide && h >= 20 {
		stride = 3
	}
	if h < 4 || p.results[0].rank == nil && !wide {
		stride = 1
	}
	size := max(1, (h-1)/stride)
	start := max(0, min(p.pos-size/2, len(p.results)-size))
	title := apart(accent+p.heading()+reset, muted+fmt.Sprintf("%d / %d", p.pos+1, len(p.results))+reset, w-2)
	lines := []string{"  " + title}
	for i := start; i < min(len(p.results), start+size); i++ {
		r := p.results[i]
		bg, prefix := "", "  "
		if i == p.pos {
			bg, prefix = selected, "▌ "
		}
		right := lineCount(r.Count)
		if r.rank == nil {
			right = ""
		} else if !p.byCount && w >= 52 {
			h := r.rank.hits[0]
			switch {
			case h.src.name != "screen":
				right = sourceTitle(h) + " · " + right
			case len(p.matcher.words) > 1:
				right = fmt.Sprintf("%d/%d together · %s", h.terms, len(p.matcher.words), right)
			case p.matcher.pattern == nil:
				right = fmt.Sprintf("%d whole · %d total", r.rank.whole, r.Count)
			}
		}
		head := apart(bold+location(r)+"\x1b[22m", right, w-3)
		lines = append(lines, bg+prefix+pad(head, w-2)+reset)
		if stride > 1 {
			style := muted
			if bg != "" {
				style = bg
			}
			body := fit(plain(strings.TrimSpace(r.Title+"  "+r.Cwd)), w-4)
			if r.rank != nil {
				body = p.matcher.snippet(r.rank.hits[0], w-4, style)
			}
			lines = append(lines, bg+prefix+style+" "+pad(body, w-3)+reset)
		}
		if stride == 3 {
			lines = append(lines, "")
		}
	}
	return lines[:min(h, len(lines))]
}

func sourceTitle(h excerpt) string {
	switch h.src.name {
	case "header":
		return "Name or path"
	case "said":
		return "Conversation"
	case "context":
		return "Tool output"
	default:
		return "Screen"
	}
}

func (p *picker) evidence(r Result) string {
	best := r.rank.hits[0]
	parts := []string{sourceTitle(best)}
	if len(p.matcher.words) > 1 {
		parts = append(parts, fmt.Sprintf("%d/%d terms together", best.terms, len(p.matcher.words)))
	}
	if p.matcher.pattern == nil && r.rank.direct > 0 {
		parts = append(parts, strings.Replace(lineCount(r.rank.whole), " ", " whole-word ", 1))
	}
	parts = append(parts, lineCount(r.Count)+" total")
	return strings.Join(parts, "   ·   ")
}

func (p *picker) detail(w, h int) []string {
	r := p.results[p.pos]
	if r.rank == nil {
		out := []string{bold + location(r) + reset, plain(r.Title), muted + plain(r.Cwd) + reset, "", "Type to search names, paths and scrollback.", "Use quotes for a phrase."}
		if pane := p.index.panes[p.pos]; pane.screen != nil && h > 8 {
			out = append(out, "", accent+"End of scrollback"+reset)
			l := pane.screen.raw
			for i := max(0, len(l.starts)-1-(h-len(out))); i < len(l.starts)-1; i++ {
				out = append(out, fit(plain(l.span(i, i)), w))
			}
		}
		return out
	}
	hits := r.rank.hits
	position := fmt.Sprintf("Preview %d of %d", p.preview+1, len(hits))
	out := []string{apart(bold+location(r)+reset, muted+position+reset, w), accent + p.evidence(r) + reset}
	if h >= 12 && (r.Cwd != "" || r.Title != "") {
		out = append(out, muted+plain(strings.TrimSpace(r.Title+"  "+r.Cwd))+reset)
	}
	if h > 6 {
		out = append(out, "")
	}
	// Wrap excerpts at word boundaries. Reserve space for the matched text
	// before including neighboring lines.
	for i := p.preview; i < len(hits) && len(out) < h; i++ {
		hit := hits[i]
		label := fmt.Sprintf("%s %d", hit.src.name, hit.line+1)
		if hit.src.name == "header" {
			label = "header"
		}
		if hit.src.name == "said" {
			label = fmt.Sprintf("chat %d", hit.line+1)
		}
		space := w - 3
		if space < 4 {
			break
		}
		budget := max(1, min(4, h-len(out)-1))
		if h-len(out) == 1 && i > p.preview {
			break
		}
		text := p.matcher.snippet(hit, space*budget, "")
		wrapped := strings.Split(ansi.Wrap(text, space, ""), "\n")
		if len(out)+1+len(wrapped) > h && i > p.preview {
			break
		}
		if len(out)+1 < h {
			out = append(out, muted+label+reset)
		}
		before := hit.line - 1
		after := hit.line + 1
		if i == p.preview && h >= 9 && before >= 0 && len(out)+len(wrapped)+1 < h {
			out = append(out, "   "+muted+fit(plain(hit.src.raw.span(before, before)), space)+reset)
		}
		for j, line := range wrapped {
			prefix := "   "
			if j == 0 {
				prefix = accent + " › " + reset
			}
			out = append(out, prefix+line+reset)
		}
		if i == p.preview && h >= 9 && after < len(hit.src.raw.starts)-1 && len(out) < h {
			out = append(out, "   "+muted+fit(plain(hit.src.raw.span(after, after)), space)+reset)
		}
		out = append(out, "")
	}
	return out
}

func (p *picker) body(w, h int) []string {
	if p.loading || p.waiting || p.index == nil {
		return nil
	}
	if p.failure != nil {
		return []string{"  " + plain(p.failure.Error())}
	}
	if len(p.results) == 0 {
		return []string{"  " + bold + "No matching panes" + reset, "  Try fewer words or Ctrl+U to clear the query."}
	}
	if w < 105 {
		top := h
		if h >= 12 && p.results[0].rank != nil {
			top = max(4, (h-1)/2)
		}
		out := p.list(w, top, false)
		if top < h {
			out = append(out, muted+strings.Repeat("─", w)+reset)
			out = append(out, p.detail(w, h-len(out))...)
		}
		return out
	}
	left := min(86, w*44/100)
	right := w - left - 5
	a, b := p.list(left, h, true), p.detail(right, h)
	out := make([]string, h)
	for i := range out {
		x, y := "", ""
		if i < len(a) {
			x = a[i]
		}
		if i < len(b) {
			y = b[i]
		}
		out[i] = pad(x, left) + reset + muted + "  │  " + reset + fit(y, right)
	}
	return out
}

func (p *picker) View() tea.View {
	w, h := max(1, p.width-1), max(1, p.height)
	status := p.status()
	query := plain(p.q.Text)
	available := w - ansi.StringWidth(status) - 15
	if available < 12 {
		available = max(1, w-13)
		status = ""
	}
	if n := ansi.StringWidth(query); n > available {
		query = "…" + ansi.TruncateLeft(query, n-available+1, "")
	}
	prompt := "  " + accent + "Search  " + reset + bold + query + reset + accent + "▏" + reset
	lines := []string{apart(prompt, muted+status+reset, w)}
	rule := muted + strings.Repeat("─", w) + reset
	if h > 6 {
		lines = append(lines, rule)
	}
	if !p.loading && p.index != nil && len(p.index.problems) > 0 {
		lines = append(lines, "  Incomplete search · "+plain(p.index.problems[0]))
	}
	footer := "  ↑↓ Select   Enter Jump   Esc Close"
	if w >= 65 {
		footer += "   ←→ Preview   ^T Sort"
	}
	if w >= 85 {
		footer += "   ^R Refresh   ^U Clear"
	}
	if p.opts.provider != "" {
		footer += "   ^S Tools"
	}
	if w >= 116 {
		footer = strings.ReplaceAll(footer, "^", "Ctrl+")
	}
	bottom := []string{footer}
	if h >= 12 {
		criteria := []string{}
		if p.matcher != nil && len(p.matcher.words) > 1 {
			criteria = append(criteria, "terms together")
		}
		criteria = append(criteria, "names & paths")
		if p.opts.provider != "" {
			criteria = append(criteria, "chat", "screen", "tools")
		}
		if !p.q.Regex {
			criteria = append(criteria, "whole-word lines")
		}
		criteria = append(criteria, "line count")
		info := "Ranked by   " + strings.Join(criteria, "  →  ")
		if p.byCount {
			info = "Sorted by matching lines, highest first"
		}
		if p.q.Regex {
			info = "Regex   ·   " + info
		}
		if p.q.Text == "" {
			info = "Type to filter panes   ·   Use quotes for a phrase"
		}
		bottom = []string{rule, "  " + muted + info + reset, footer}
	}
	room := max(0, h-len(lines)-len(bottom))
	if room > 0 {
		body := p.body(w, room)
		lines = append(lines, body[:min(room, len(body))]...)
		for len(lines) < h-len(bottom) {
			lines = append(lines, "")
		}
	}
	lines = append(lines, bottom...)
	for i, s := range lines {
		lines[i] = fit(s, w) + reset
	}
	v := tea.NewView(strings.Join(lines[:min(len(lines), h)], "\n"))
	v.AltScreen = true
	return v
}
