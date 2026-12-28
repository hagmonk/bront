package grep

import (
	"fmt"
	"strings"
)

// Only visible terminal lines have enough structure to estimate a role.
// The optional provider combines user and assistant text into one field.
func (q Query) scopeLabel() string {
	switch q.Scope {
	case "input":
		return "Input"
	case "output":
		return "Output"
	case "thinking":
		return "Thinking"
	}
	return "All text"
}

func (q *Query) cycleScope() {
	switch q.Scope {
	case "input":
		q.Scope = "output"
	case "output":
		q.Scope = "thinking"
	case "thinking":
		q.Scope = ""
	default:
		q.Scope = "input"
	}
}

func (q Query) allows(s *source, line int) bool {
	switch q.Scope {
	case "input":
		return s.roles[line] == request || s.roles[line] == command
	case "output":
		return s.roles[line] == output || s.roles[line] == toolTranscript
	case "thinking":
		return s.roles[line] == thinking
	}
	return true
}

func (q *Query) setScope(scope string) error {
	switch scope {
	case "all":
		q.Scope = ""
	case "input", "output", "thinking":
		q.Scope = scope
	default:
		return fmt.Errorf("grep --scope must be all, input, output or thinking")
	}
	return nil
}

// Recognize explicit, visible status rows. Never infer thought content from
// elapsed time, color, or unrelated paragraphs following a status.
func thinkingLine(text string) bool {
	for _, prefix := range []string{"○ ", "◯ ", "◦ ", "▸ ", "▹ ", "⏺ ", "∴ ", "• ", "✻ "} {
		if rest, ok := strings.CutPrefix(text, prefix); ok {
			return strings.HasPrefix(rest, "Thought for ") || strings.HasPrefix(rest, "Thinking…") ||
				strings.HasPrefix(rest, "Thinking...") || strings.HasPrefix(rest, "Thinking for ")
		}
	}
	return false
}

func classify(p *Pane, h excerpt) relevance {
	text := h.text()
	// Only indentation, prompt glyphs or numbered diffs can change the
	// classification. Most log and prose lines need no further parsing.
	if text == "" || text[0] >= 'A' && text[0] <= 'Z' || text[0] >= 'a' && text[0] <= 'z' {
		return output
	}
	if text[0] >= 0x80 && thinkingLine(text) {
		return thinking
	}
	if requestLine(p, h) {
		return request
	}
	if toolTranscriptLine(h, text) {
		return toolTranscript
	}
	if strings.HasPrefix(text, "$ ") || strings.HasPrefix(text, "% ") || strings.HasPrefix(text, "➜ ") {
		return command
	}
	return output
}

// A byte per line, shared by every query, occurrence count and preview.
// An updated title or label can change how an ambiguous "> " is interpreted.
func prepareScreen(p *Pane, body string, prev *indexedPane) *source {
	s := prepare("screen", body, prev.screen)
	if s == nil {
		return nil
	}
	if s == prev.screen {
		if p.Label == prev.Label && (p.ProgramTitle == "") == (prev.ProgramTitle == "") {
			return s
		}
		clone := *s
		s = &clone
	}
	s.roles = make([]relevance, len(s.raw.starts)-1)
	for i := range s.roles {
		s.roles[i] = classify(p, excerpt{src: s, line: i})
	}
	return s
}
