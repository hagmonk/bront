package grep

import (
	"strconv"
	"strings"
)

// The checkout comes only from the foreground working directory. A repository
// name printed by a build or mentioned in chat belongs to that excerpt.
func project(p Pane) string {
	if name := repository(p.Cwd); name != "" {
		return name
	}
	path := strings.TrimRight(p.Cwd, "/\\")
	return path[strings.LastIndexAny(path, "/\\")+1:]
}

func fields(p Pane) []*source {
	var result []*source
	add := func(name, value string) {
		value = strings.TrimSpace(plain(value))
		if value == "" {
			return
		}
		for _, s := range result {
			if value == s.raw.text {
				return
			}
		}
		result = append(result, prepare(name, value, nil))
	}
	add("program", p.ProgramTitle)
	add("title", p.Title)
	add("window", p.Window)
	add("cwd", p.Cwd)
	add("session", p.Session)
	add("label", p.Label)
	if p.Tab > 0 {
		add("tab", strconv.Itoa(p.Tab))
	}
	return result
}

// Keep the CLI's original aggregate header. The picker uses the same field
// boundaries for searching, ranking, and navigating matching occurrences.
func (m *matcher) sources(p *indexedPane) []*source {
	if !m.ranked {
		return []*source{p.header, p.screen, p.said, p.tools}
	}
	out := make([]*source, 0, len(p.metadata)+4)
	out = append(out, p.metadata...)
	// Literal project matches are already present in the directory. An
	// anchored regex can match just the project, e.g. ^bront$.
	if m.pattern != nil {
		name := project(p.Pane)
		if name != "" && m.pattern.MatchString(name) && !m.pattern.MatchString(p.Cwd) {
			out = append(out, prepare("project", name, nil))
		}
	}
	return append(out, p.screen, p.said, p.tools)
}

type relevance int

const (
	toolOutput relevance = iota
	output
	conversation
	command
	metadata
	titleFragment
	projectName
	titleWord
	exactTitle
)

// A prompt is evidence only. Rex's plain text capture carries no provenance
// for input. Do not treat commands mentioned mid-line as user input.
func prompted(text string) bool {
	text = strings.TrimSpace(text)
	for _, prefix := range []string{"$ ", "% ", "❯ ", "› ", "➜ "} {
		if strings.HasPrefix(text, prefix) {
			return true
		}
	}
	return false
}

func (m *matcher) tier(h excerpt, line string) relevance {
	switch h.src.name {
	case "context":
		return toolOutput
	case "screen":
		if prompted(line) {
			return command
		}
		return output
	case "said":
		return conversation
	case "program", "title", "window":
		if m.pattern != nil {
			pair := m.pattern.FindStringIndex(line)
			if pair != nil && pair[0] == 0 && pair[1] == len(line) {
				return exactTitle
			}
			return titleWord
		}
		if line == strings.Join(m.words, " ") {
			return exactTitle
		}
		if h.whole {
			return titleWord
		}
		for _, word := range m.words {
			if strings.HasPrefix(line, word) {
				return titleWord
			}
		}
		return titleFragment
	case "project":
		return projectName
	case "cwd":
		name := project(Pane{Cwd: line})
		if m.pattern != nil {
			if name != "" && m.pattern.MatchString(name) {
				return projectName
			}
		} else {
			for _, word := range m.words {
				if strings.Contains(name, word) {
					return projectName
				}
			}
		}
	}
	return metadata
}
