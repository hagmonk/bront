// Package grep searches a disposable snapshot of open terminals.
package grep

import (
	"context"
	"fmt"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"unicode"
)

type Pane struct {
	SessionID    string `json:"session_id"`
	Session      string `json:"session"`
	WindowID     string `json:"window_id"`
	Window       string `json:"window"`
	Tab          int    `json:"tab"`
	Split        int    `json:"split,omitempty"`
	BlockID      string `json:"block_id"`
	Label        string `json:"label"`
	Title        string `json:"title"`
	ProgramTitle string `json:"program_title,omitempty"`
	Cwd          string `json:"cwd"`
}

func (p Pane) Header() string {
	title := p.Title
	if p.ProgramTitle != "" && p.ProgramTitle != title {
		title = strings.TrimSpace(p.ProgramTitle + " " + title)
	}
	return fmt.Sprintf("%s · %d %s · %s %s %s", p.Session, p.Tab, p.Window, p.Label, title, p.Cwd)
}

// A published snapshot is immutable. A refresh can share unchanged sources
// with an in-flight search, even when panes move or are reordered.
type Index struct {
	panes    []indexedPane
	problems []string
}

type indexedPane struct {
	Pane
	captureIndex                int
	header, screen, said, tools *source
	metadata                    []*source
}

type source struct {
	name        string
	raw, folded lines
	roles       []relevance
}

type lines struct {
	text string
	// Final sentinel accounts for the implicit newline after the last line.
	starts []int
}

func split(text string) lines {
	starts := make([]int, 1, strings.Count(text, "\n")+2)
	for pos := 0; ; {
		next := strings.IndexByte(text[pos:], '\n')
		if next < 0 {
			break
		}
		pos += next + 1
		starts = append(starts, pos)
	}
	return lines{text, append(starts, len(text)+1)}
}

func (l lines) span(first, last int) string {
	return l.text[l.starts[first] : l.starts[last+1]-1]
}

func prepare(name, body string, prev *source) *source {
	if body == "" {
		return nil
	}
	if prev != nil && prev.raw.text == body {
		return prev
	}
	raw := split(body)
	folded := raw
	// Unicode lowercasing can change byte lengths, even when the total
	// length stays the same. Keep original offsets for unmodified previews.
	if lower := strings.ToLower(body); lower != body {
		folded = split(lower)
	}
	return &source{name: name, raw: raw, folded: folded}
}

func (x *Index) addPane(p Pane, screen string, previous *indexedPane) {
	if previous == nil {
		previous = &indexedPane{}
	}
	x.panes = append(x.panes, indexedPane{
		captureIndex: len(x.panes),
		Pane:         p,
		header:       prepare("header", p.Header(), previous.header),
		metadata:     fields(p),
		screen:       prepareScreen(&p, screen, previous),
	})
}

type Query struct {
	Text, Scope                   string
	Words, Regex, Sensitive, Said bool
	Context                       int
}

type Hit struct {
	Source string `json:"source"`
	Line   int    `json:"line"`
	Text   string `json:"text"`
}

type Result struct {
	Pane
	rank   *ranking
	origin *indexedPane
	Count  int   `json:"count"`
	Hits   []Hit `json:"hits,omitempty"`
}

func terms(s string) []string {
	var words []string
	var buf strings.Builder
	var quote rune
	flush := func() {
		if buf.Len() > 0 {
			words = append(words, buf.String())
			buf.Reset()
		}
	}
	for _, c := range s {
		switch {
		case c == quote && quote != 0:
			quote = 0
		case quote != 0:
			buf.WriteRune(c)
		case c == '\'' || c == '"':
			quote = c
		case unicode.IsSpace(c):
			flush()
		default:
			buf.WriteRune(c)
		}
	}
	flush()
	return words
}

// Query state shared by workers is read-only. Each pane tracks its own
// word matches across sources and contributes at most one result.
type matcher struct {
	Query
	words   []string
	pattern *regexp.Regexp
	ranked  bool
	limit   int // zero returns all hits, negative counts only
}

func (x *Index) search(ctx context.Context, q Query, limit int) ([]Result, error) {
	m, err := compile(q)
	if err != nil {
		return nil, err
	}
	m.limit = limit
	return x.run(ctx, m)
}

func compile(q Query) (*matcher, error) {
	m := &matcher{Query: q}
	switch {
	case q.Text == "":
	case q.Regex:
		re := q.Text
		if !q.Sensitive {
			re = "(?i)" + re
		}
		var err error
		m.pattern, err = regexp.Compile(re)
		if err != nil {
			return nil, err
		}
	case q.Words:
		m.words = terms(q.Text)
	default:
		m.words = []string{q.Text}
	}
	if !q.Sensitive {
		for i, w := range m.words {
			m.words[i] = strings.ToLower(w)
		}
	}
	return m, nil
}

func (x *Index) run(ctx context.Context, m *matcher) ([]Result, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	results := make([]Result, len(x.panes))
	if len(m.words) == 0 && m.pattern == nil {
		for i, p := range x.panes {
			results[i].Pane = p.Pane
			results[i].origin = &x.panes[i]
		}
		return results, ctx.Err()
	}

	// Store by capture position, independent of worker completion order.
	scan(ctx, len(x.panes), func(i int) {
		results[i] = m.match(ctx, &x.panes[i])
	})
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	out := results[:0]
	for _, r := range results {
		if r.Count > 0 {
			out = append(out, r)
		}
	}
	clear(results[len(out):])
	return out, nil
}

// Claim one pane at a time so a single large pane does not stall work
// already assigned to the same worker.
func scan(ctx context.Context, n int, visit func(int)) {
	var next atomic.Int64
	var wg sync.WaitGroup
	for range min(4, runtime.GOMAXPROCS(0), n) {
		wg.Go(func() {
			for ctx.Err() == nil {
				i := int(next.Add(1)) - 1
				if i >= n {
					return
				}
				visit(i)
			}
		})
	}
	wg.Wait()
}

func (m *matcher) match(ctx context.Context, p *indexedPane) Result {
	r := Result{Pane: p.Pane, origin: p}
	seen := make([]bool, len(m.words))
	for _, s := range m.sources(p) {
		if s == nil || m.Said && s == p.tools {
			continue
		}
		l := s.raw
		if !m.Sensitive && m.pattern == nil {
			l = s.folded
		}
		last := len(l.starts) - 2
		for step := 0; step <= last; step++ {
			if step%128 == 0 && ctx.Err() != nil {
				return Result{}
			}
			i := step
			if m.ranked {
				i = last - step
			}
			if !m.allows(s, i) {
				continue
			}
			line := l.span(i, i)
			matched, whole := 0, true
			if m.pattern != nil {
				if m.pattern.MatchString(line) {
					matched = 1
				}
			} else {
				for j, w := range m.words {
					if at := strings.Index(line, w); at >= 0 {
						seen[j] = true
						matched++
						if m.ranked && whole {
							whole = wholeWord(line, w, at)
						}
					}
				}
			}
			if matched == 0 {
				continue
			}
			r.Count++
			if m.ranked {
				if r.rank == nil {
					r.rank = &ranking{}
				}
				h := excerpt{src: s, line: i, terms: matched, whole: whole}
				h.tier = m.tier(h, line)
				r.rank.add(h)
				continue
			}
			if m.limit < 0 || m.limit > 0 && len(r.Hits) >= m.limit {
				continue
			}
			first, end := i-min(m.Context, i), i+min(m.Context, last-i)
			r.Hits = append(r.Hits, Hit{s.name, i + 1, s.raw.span(first, end)})
		}
	}
	for _, ok := range seen {
		if !ok {
			return Result{}
		}
	}
	return r
}
