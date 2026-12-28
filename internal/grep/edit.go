package grep

import (
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/clipperhouse/uax29/v2/graphemes"
)

// Meta uses word boundaries. Ctrl+W treats a path as one shell argument.
// Move only between graphemes, including when a word ends in a combining mark.
func wordBoundary(text string, cursor, direction int, whitespace bool) int {
	it := graphemes.FromString(text)
	start, end := 0, 0
	for it.Next() {
		r, _ := utf8.DecodeRuneInString(it.Value())
		word := wordChar(r)
		if whitespace {
			word = !unicode.IsSpace(r)
		}
		if direction < 0 {
			if it.End() > cursor {
				break
			}
			if word {
				if it.Start() != end {
					start = it.Start()
				}
				end = it.End()
			}
		} else if it.End() > cursor {
			if word {
				end = it.End()
			} else if end > cursor {
				return end
			}
		}
	}
	if direction < 0 {
		return start
	}
	if end > cursor {
		return end
	}
	return len(text)
}

func (p *picker) kill(start, end int) tea.Cmd {
	if start == end {
		return nil
	}
	p.killed = p.q.Text[start:end]
	return p.replace(start, end, "")
}
