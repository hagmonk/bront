package install

import (
	"context"
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

type preference struct {
	group, name, hint string
	toggle            *bool
	text              *string
	choices           []string // No choices means a shortcut, entered as Rex key syntax.
}

type preferences struct {
	initial, draft           Settings
	save                     func(Settings) error
	items                    []preference
	pos, top, width, height  int
	editing, confirm, saving bool
	input, problem           string
	rows                     map[int]int
	buttons                  []button
	pending                  sync.WaitGroup
}

type button struct {
	start, end int
	key        string
}
type saved struct{ err error }

func newPreferences(initial Settings, save func(Settings) error) *preferences {
	p := &preferences{initial: initial, draft: initial, save: save}
	d := &p.draft
	p.items = []preference{
		{"Features", "Search all panes", "Find chats, commands and output", &d.Search, nil, nil},
		{"", "Launch and fork", "Open a new split or tab from this pane", &d.Launch, nil, nil},
		{"", "Back and forward", "Skip splits in the same tab", &d.Navigation, nil, nil},
		{"", "Reorder tabs", "Move the tab to the front on Enter", &d.Reorder, nil, nil},
		{"", "Session cleanup", "Review and close empty sessions", &d.Cleanup, nil, nil},
		{"", "Reveal command", "Inspect the foreground process", &d.Inspect, nil, nil},
		{"", "Recovery audit", "Check coverage without restoring", &d.Audit, nil, nil},
		{"", "Skip permissions", "Bypass checks for supported agents", &d.Yolo, nil, nil},
		{"Search defaults", "Sort panes by", "Input sorting requires Reorder tabs", nil, &d.Sort, []string{"relevance", "lines", "recent", "oldest"}},
		{"", "First occurrence", "Choose where the preview opens", nil, &d.Order, []string{"best", "newest", "oldest"}},
		{"Shortcuts", "Search", "", nil, &d.SearchKey, nil},
		{"", "Launch in split", "", nil, &d.SplitKey, nil},
		{"", "Launch in tab", "", nil, &d.TabKey, nil},
		{"", "Back", "", nil, &d.BackKey, nil},
		{"", "Forward", "", nil, &d.ForwardKey, nil},
		{"", "Toggle tab sorting", "", nil, &d.ReorderKey, nil},
	}
	return p
}

func edit(ctx context.Context, initial Settings, save func(Settings) error) error {
	p := newPreferences(initial, save)
	_, err := tea.NewProgram(p, tea.WithContext(ctx)).Run()
	// Bubble Tea can discard commands on interrupt. Finish any in-flight
	// config rollback and release its lock before returning to main.
	p.pending.Wait()
	return err
}

func (p *preferences) Init() tea.Cmd { return nil }

func (p *preferences) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch m := msg.(type) {
	case saved:
		p.saving = false
		if m.err == nil {
			return p, tea.Quit
		}
		p.problem = printable(m.err.Error())
	case tea.WindowSizeMsg:
		p.width, p.height = m.Width, m.Height
	case tea.KeyPressMsg:
		return p, p.key(m.String(), m.Text)
	case tea.PasteMsg:
		if p.editing {
			p.input += printable(m.Content)
		}
	case tea.MouseWheelMsg:
		if !p.editing {
			switch m.Button {
			case tea.MouseWheelUp:
				return p, p.key("up", "")
			case tea.MouseWheelDown:
				return p, p.key("down", "")
			}
		}
	case tea.MouseClickMsg:
		if m.Button != tea.MouseLeft || p.saving {
			break
		}
		if m.Y == p.height-1 {
			for _, b := range p.buttons {
				if m.X >= b.start && m.X < b.end {
					return p, p.key(b.key, "")
				}
			}
		} else if row, ok := p.rows[m.Y]; ok && !p.editing {
			p.pos = row
			return p, p.key("enter", "")
		}
	}
	return p, nil
}

func printable(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
}

func (p *preferences) key(key, text string) tea.Cmd {
	if p.saving {
		return nil
	}
	if key == "ctrl+c" {
		return tea.Quit
	}
	if p.problem != "" {
		if key == "esc" || key == "enter" {
			p.problem = ""
		}
		return nil
	}
	if p.confirm {
		switch key {
		case "y":
			if p.width < 32 || p.height < 8 {
				return nil
			}
			p.draft.Yolo = true
			p.confirm = false
		case "esc", "n", "enter":
			p.confirm = false
		}
		return nil
	}
	item := p.items[p.pos]
	if p.editing {
		switch key {
		case "esc":
			p.editing = false
		case "ctrl+u":
			p.input = ""
		case "backspace":
			_, n := utf8.DecodeLastRuneInString(p.input)
			p.input = p.input[:len(p.input)-n]
		case "enter":
			*item.text = strings.TrimSpace(p.input)
			p.editing = false
		default:
			p.input += printable(text)
		}
		return nil
	}
	switch key {
	case "esc":
		return tea.Quit
	case "ctrl+s":
		if p.draft == p.initial {
			return tea.Quit
		}
		p.saving = true
		draft := p.draft
		result := make(chan saved, 1)
		p.pending.Go(func() { result <- saved{p.save(draft)} })
		return func() tea.Msg { return <-result }
	case "up", "shift+tab":
		p.pos = max(0, p.pos-1)
	case "down", "tab":
		p.pos = min(len(p.items)-1, p.pos+1)
	case "home":
		p.pos = 0
	case "end":
		p.pos = len(p.items) - 1
	case "left", "right", "enter", "space":
		switch {
		case item.toggle != nil:
			if item.toggle == &p.draft.Reorder && p.draft.ReorderPaused {
				p.draft.ReorderPaused = false
			} else if item.toggle == &p.draft.Yolo && !*item.toggle {
				p.confirm = true
			} else {
				*item.toggle = !*item.toggle
			}
		case len(item.choices) > 0:
			n := len(item.choices)
			step := 1
			if key == "left" {
				step = -1
			}
			*item.text = item.choices[(slices.Index(item.choices, *item.text)+n+step)%n]
		default:
			p.input = *item.text
			p.editing = true
		}
	}
	return nil
}

const (
	reset    = "\x1b[0m"
	strong   = "\x1b[1;38;2;238;238;238m"
	normal   = "\x1b[38;2;184;184;184m"
	muted    = "\x1b[38;2;146;146;146m"
	accent   = "\x1b[38;2;102;217;207m"
	warning  = "\x1b[1;38;2;234;182;118m"
	selected = "\x1b[48;2;19;56;57m"
)

func field(s string, w int) string {
	s = ansi.Truncate(s, max(1, w), "…")
	return s + strings.Repeat(" ", max(0, w-ansi.StringWidth(s)))
}

func (p *preferences) row(i, w int) string {
	r := p.items[i]
	name := min(20, max(8, w/2))
	lhs := "   " + normal
	bg := ""
	if i == p.pos {
		bg = selected
		lhs = bg + accent + "▌  " + strong
	}
	lhs += field(r.name, name) + reset + bg
	color, value := accent, "On"
	switch {
	case r.toggle != nil:
		if !*r.toggle {
			color, value = muted, "Off"
		} else if r.toggle == &p.draft.Reorder && p.draft.ReorderPaused {
			color, value = muted, "Paused"
		} else if r.toggle == &p.draft.Yolo {
			color = warning
		}
	case len(r.choices) > 0:
		value = map[string]string{"relevance": "Relevance", "lines": "Matching lines", "recent": "Recent input", "oldest": "Oldest input", "best": "Best match", "newest": "Newest first"}[*r.text]
		if r.text == &p.draft.Order && *r.text == "oldest" {
			value = "Oldest first"
		}
	case i == p.pos && p.editing:
		n := max(0, ansi.StringWidth(p.input)-(w-name-5))
		return lhs + strong + ansi.TruncateLeft(p.input, n, "") + "\x1b[7m " + reset
	default:
		color, value = strong, printable(*r.text)
		if value == "" {
			color, value = muted, "—"
		}
	}
	if r.hint != "" && w >= 78 {
		return lhs + color + field(value, 17) + reset + bg + muted + r.hint + reset
	}
	return lhs + color + value + reset
}

func (p *preferences) footer() string {
	s := "  "
	p.buttons = nil
	add := func(key, label, desc string) {
		if len(p.buttons) > 0 {
			s += muted + "   ·   " + reset
		}
		start := ansi.StringWidth(s)
		s += strong + label + reset + normal + " " + desc + reset
		p.buttons = append(p.buttons, button{start, ansi.StringWidth(s), key})
	}
	switch {
	case p.saving:
		return s + accent + "Saving…"
	case p.problem != "":
		add("enter", "Enter", "Back")
	case p.confirm:
		add("esc", "Esc", "Cancel")
		if p.width >= 32 && p.height >= 8 {
			add("y", "Y", "Enable")
		}
	case p.editing:
		add("enter", "Enter", "Set")
		add("esc", "Esc", "Cancel")
		add("ctrl+u", "Ctrl+U", "Clear")
	default:
		add("ctrl+s", "Ctrl+S", "Save")
		add("esc", "Esc", "Cancel")
		add("enter", "Enter", "Change")
		add("up", "↑", "Up")
		add("down", "↓", "Down")
	}
	return s
}

func (p *preferences) View() tea.View {
	w, h := max(1, p.width-1), max(1, p.height)
	title := "  " + accent + "Bront" + muted + "  /  " + strong + "Preferences" + reset
	if p.draft != p.initial {
		title += warning + "   • Unsaved changes" + reset
	}
	lines := []string{title}
	p.rows = make(map[int]int)
	if p.confirm || p.problem != "" {
		header, body := "Could not save", p.problem
		if p.confirm {
			header = "Skip permission checks?"
			body = "Agents can run commands without approval. Codex also disables its sandbox."
			if p.width < 32 || p.height < 8 {
				header = "Enlarge to confirm"
			}
		}
		if h >= 10 {
			lines = append(lines, "")
		}
		lines = append(lines, "  "+warning+header+reset)
		for _, line := range strings.Split(ansi.Wrap(body, max(1, w-4), ""), "\n") {
			lines = append(lines, "  "+normal+line+reset)
		}
	} else {
		if h >= 24 {
			lines = append(lines, "")
		}
		showHints := w < 78 || p.editing
		room := max(1, h-len(lines)-1)
		if showHints && room > 2 {
			room--
		}
		grouped := room >= len(p.items)+3
		spaced := room >= len(p.items)+5
		p.top = max(0, min(p.top, p.pos, len(p.items)-room), p.pos-room+1)
		for i := p.top; i < min(len(p.items), p.top+room); i++ {
			r := p.items[i]
			if grouped && r.group != "" {
				if spaced && i > 0 {
					lines = append(lines, "")
				}
				heading := "  " + accent + "\x1b[1m" + r.group + reset
				if r.group == "Shortcuts" {
					heading += muted + "            —  Palette only" + reset
				}
				lines = append(lines, heading)
			}
			p.rows[len(lines)] = i
			row := p.row(i, w)
			if i == p.pos {
				row = selected + field(strings.TrimSuffix(row, reset), w) + reset
			}
			lines = append(lines, row)
		}
		if showHints {
			hint := p.items[p.pos].hint
			if hint == "" {
				hint = "Rex key sequence, e.g. ctrl+b>/. Leave blank for palette only."
			}
			lines = append(lines, "  "+muted+hint+reset)
		}
	}
	for len(lines) < h-1 {
		lines = append(lines, "")
	}
	lines = append(lines[:h-1], p.footer())
	for i, line := range lines {
		lines[i] = ansi.Truncate(line, w, "…") + reset
	}
	v := tea.NewView(strings.Join(lines, "\n"))
	v.AltScreen = true
	v.MouseMode = tea.MouseModeCellMotion
	return v
}
