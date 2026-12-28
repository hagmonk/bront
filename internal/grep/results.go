package grep

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

func reason(h excerpt) string {
	switch h.tier {
	case projectName:
		return "Project"
	case request:
		return "Input"
	case thinking:
		return "Thinking"
	case output:
		return "Output"
	case toolTranscript:
		return "Tool output"
	case command:
		return "Command"
	default:
		return sourceLabel(h.src)
	}
}

func (p *picker) field(text, style, bg string, w int) string {
	if w < 1 || text == "" {
		return ""
	}
	base := bg + style
	return base + styledLine(text, p.matcher.fieldRanges(text), -1, w, base) + reset + bg
}

// A program can report its chat/task name independently of the shell title
// or the user's window name. Lead with the matched name when possible.
func mainName(r Result) string {
	if r.rank != nil {
		switch h := r.rank.hits[0]; h.src.name {
		case "program", "title", "window":
			return h.text()
		}
	}
	for _, s := range []string{r.ProgramTitle, r.Window, r.Title, r.Label, r.Session} {
		if strings.TrimSpace(s) != "" {
			return s
		}
	}
	return ""
}

func (p *picker) location(r Result, name, bg string, w int) string {
	end := reset + bg
	var parts []string
	if r.Window != "" && !strings.EqualFold(name, r.Window) {
		parts = append(parts, p.field(r.Window, secondary, bg, 20))
	}
	if r.Label != "" && !strings.EqualFold(r.Label, name) && !strings.EqualFold(r.Label, r.Window) {
		parts = append(parts, p.field(r.Label, secondary+italic, bg, 18))
	}
	loc := p.field(r.Session, secondary, bg, 18) + dim + " / " + end + p.field(fmt.Sprint(r.Tab), dim, bg, 6)
	if r.Split > 0 {
		loc += dim + fmt.Sprintf(".%d", r.Split) + end
	}
	parts = append(parts, loc)
	// Preserve the location before less useful repeated labels on tight rows.
	dot := dim + " · " + end
	for len(parts) > 1 && ansi.StringWidth(strings.Join(parts, dot)) > w {
		parts = parts[1:]
	}
	return strings.Join(parts, dot)
}

func (p *picker) identity(r Result, bg string, w int) string {
	name := mainName(r)
	detail := p.location(r, name, bg, w-ansi.StringWidth(plain(name))-2)
	if room := w - ansi.StringWidth(detail) - 2; room >= min(15, ansi.StringWidth(plain(name))) {
		return p.field(name, primary+bold, bg, room) + "  " + detail
	}
	return p.field(name, primary+bold, bg, w)
}

// Leave the project in the preview when the column would mostly repeat
// one value. A matching directory still gets its own list excerpt.
func (p *picker) projectWidth(w int) int {
	counts := make(map[string]int)
	width := 0
	for _, r := range p.results {
		name := project(r.Pane)
		counts[name]++
		if counts[name]*4 >= len(p.results)*3 {
			return 0
		}
		width = max(width, ansi.StringWidth(plain(name)))
	}
	return min(max(width, 7), w/4) + 2
}

// Always fit the complete set when an extra separator per row would fit.
// Compact mode remains an explicit choice so a long query never makes the
// excerpts disappear just because another result matched.
func (p *picker) stride(h int) int {
	if p.compact || h < 3 {
		return 1
	}
	if len(p.results)*3 <= h {
		return 3
	}
	return 2
}

func (p *picker) list(w, h int) []string {
	if h <= 0 || len(p.results) == 0 {
		return nil
	}
	stride := p.stride(h)
	size := max(1, (h-1)/stride)
	if stride == 3 {
		size = len(p.results)
	}
	p.top = max(0, min(p.top, p.pos, len(p.results)-size), p.pos-size+1)
	start := p.top
	p.frame.start, p.frame.stride = start, stride
	search := p.results[0].rank != nil
	criterion := "Relevance"
	switch p.opts.sort {
	case "lines":
		criterion = "Most lines"
	case "recent":
		criterion = "Recent input"
	case "oldest":
		criterion = "Oldest input"
	}
	if (p.opts.sort == "recent" || p.opts.sort == "oldest") && !p.opts.hasInput(p.results) {
		criterion = "Relevance"
	}
	if !search && (p.opts.sort != "recent" && p.opts.sort != "oldest" || !p.opts.hasInput(p.results)) {
		criterion = "Open panes"
	}
	countWidth, projectWidth := 0, 0
	if search && w >= 24 {
		countWidth = 7
	}
	if w >= 55 && stride > 1 {
		projectWidth = p.projectWidth(w)
	}
	field := max(1, w-3-countWidth-projectWidth)
	title := accent + underline + criterion + reset
	if search || p.opts.hasInput(p.results) {
		p.frame.controls = append(p.frame.controls, control{2, p.frame.body, len(criterion), "ctrl+t"})
	}
	if search {
		label := "Best match"
		switch p.opts.order {
		case "newest":
			label = "Newest first"
		case "oldest":
			label = "Oldest first"
		}
		if len(criterion)+len(label)+3 <= field {
			p.frame.controls = append(p.frame.controls, control{5 + len(criterion), p.frame.body, len(label), "ctrl+d"})
			title += "   " + accent + label + reset
		}
	}
	title += secondary + fmt.Sprintf("   Pane %d/%d", p.pos+1, len(p.results)) + reset
	title = "  " + pad(title, field)
	if projectWidth != 0 {
		title += secondary + "  " + pad("Project", projectWidth-2) + reset
	}
	if countWidth != 0 {
		title += secondary + "  Lines" + reset
		p.frame.controls = append(p.frame.controls, control{w - 6, p.frame.body, 5, "ctrl+t"})
	}
	out := []string{title}
	for i := start; i < min(len(p.results), start+size); i++ {
		r := p.results[i]
		if stride == 3 && i != start {
			out = append(out, "")
		}
		bg, prefix := "", "  "
		if i == p.pos {
			bg = selected
			prefix = accent + bold + "▌ " + reset + bg
		}
		end := reset + bg
		head := p.identity(r, bg, field)
		if stride == 1 && search && field >= 36 {
			n := field / 2
			head = p.identity(r, bg, n) + end + "  " + p.excerpt(r, field-n-2, bg)
		}
		row := bg + prefix + pad(head, field) + end
		if projectWidth > 0 {
			name := project(r.Pane)
			style := secondary
			if len(p.matcher.fieldRanges(name)) > 0 {
				style = primary + bold
			}
			row += "  " + pad(p.field(name, style, bg, projectWidth-2), projectWidth-2) + end
		}
		if countWidth > 0 {
			row += dim + fmt.Sprintf("%7d", r.rank.contentLines) + end
		}
		out = append(out, row+" "+reset)
		if stride != 1 {
			out = append(out, bg+prefix+"  "+pad(p.excerpt(r, w-5, bg), w-5)+" "+reset)
		}
	}
	p.frame.listHeight = min(h, len(out))
	return out[:min(h, len(out))]
}

func (p *picker) excerpt(r Result, w int, bg string) string {
	if w < 1 {
		return ""
	}
	if r.rank == nil {
		if r.Title != "" && r.Title != mainName(r) {
			return p.field(r.Title, normal, bg, w)
		}
		return p.field(r.Cwd, normal, bg, w)
	}
	best := r.rank.hits[0]
	// A strong name is already visible in the heading. Spend the second
	// line on supporting content unless it would hide the matching field.
	if edge, ok := p.edge(r); ok {
		// The preview still starts at the chosen chronological edge. Don't
		// replace a multi-term request in the list with a partial log hit.
		if best.tier != request || best.terms <= edge.terms {
			best = edge
		}
	} else if best.tier >= titleFragment && best.tier != projectName {
		if r.rank.contentLines == 0 {
			label := reason(best) + " match"
			return secondary + italic + label + reset + bg + "  " + p.field(r.Cwd, normal, bg, w-len(label)-2)
		}
		for _, h := range r.rank.hits {
			if h.tier < metadata {
				best = h
				break
			}
		}
	}
	prefix := ""
	if best.tier >= metadata || best.tier == command || p.q.Scope == "" && (best.tier == request || best.tier == thinking) {
		label := reason(best)
		if best.src.name == "cwd" {
			label = "Directory"
		}
		if w > len(label)+15 {
			prefix = secondary + italic + label + reset + bg + "  "
			w -= len(label) + 2
		}
	}
	return prefix + normal + p.matcher.listExcerpt(best, w, bg+normal) + reset + bg
}

func (p *picker) detail(w, h int) []string {
	if h < 1 || w < 8 {
		return nil
	}
	r := p.results[p.pos]
	var out []string
	if r.rank == nil {
		out = append(out, p.identity(r, "", w), p.field(r.Cwd, secondary, "", w))
		if src := r.origin.screen; src != nil && h > 3 {
			l := src.raw
			p.frame.maxTail = max(0, len(l.starts)-1-(h-3))
			p.tail = min(p.tail, p.frame.maxTail)
			label := "End of scrollback"
			if p.tail > 0 {
				label = fmt.Sprintf("%d lines above end", p.tail)
			}
			out = append(out, secondary+italic+label+reset)
			end := len(l.starts) - 1 - p.tail
			for i := max(0, end-(h-len(out))); i < end; i++ {
				out = append(out, p.field(l.span(i, i), normal, "", w))
			}
		}
		return out
	}
	d := p.reader
	if d.count() == 0 {
		return nil
	}
	idx, line, within := d.current()
	src := d.spots[idx].src
	name := mainName(r)
	titleHit := src.name == "program" || src.name == "title" || src.name == "window"
	if titleHit {
		name = src.raw.text
	}
	position := fmt.Sprintf("Occurrence %d/%d", d.pos+1, d.count())
	if src.roles != nil && p.q.Scope == "" && w >= 56 {
		position = reason(excerpt{src: src, tier: src.roles[line]}) + " · " + position
	}
	if p.only && w >= 55 {
		position = "Matches only · " + position
	}
	room := w
	if space := w - ansi.StringWidth(position) - 1; space >= 12 {
		room = space
	}
	active := func(width int) string {
		hit := excerpt{src: src, line: line}
		style := primary + bold
		return accent + bold + "› " + reset + style + styledLine(hit.text(), p.matcher.ranges(hit), within, width-2, style) + reset
	}
	heading := p.field(name, primary+bold, "", room)
	if titleHit {
		heading = active(room)
	}
	for i, spot := range d.spots {
		if spot.src.content() {
			break
		}
		if spot.src.raw.text == name {
			p.frame.markCells(heading, p.frame.previewY, d.first(i))
			break
		}
	}
	out = append(out, apart(heading, accent+position+reset, w))
	if !titleHit && !src.content() {
		label := sourceLabel(src)
		if w > len(label)+16 {
			out = append(out, secondary+italic+label+reset+"  "+active(w-len(label)-2))
		} else {
			out = append(out, active(w))
		}
	}
	if h >= 13 {
		location := p.location(r, name, "", w)
		if r.Cwd != "" && src.name != "cwd" {
			dir := p.field(r.Cwd, secondary, "", w)
			if ansi.StringWidth(location+sep+dir) <= w {
				location += sep + dir
			} else {
				out = append(out, location)
				location = dir
			}
		}
		out = append(out, location, "")
	}
	p.frame.textY = p.frame.previewY + len(out)
	return append(out, p.passages(w, h-len(out))...)
}
