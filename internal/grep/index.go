// Package grep searches a disposable snapshot of open terminals.
package grep

import (
	"context"
	"database/sql"
	"fmt"
	"regexp"
	"strings"
	"unicode"

	_ "modernc.org/sqlite"
)

type Pane struct {
	SessionID string `json:"session_id"`
	Session   string `json:"session"`
	WindowID  string `json:"window_id"`
	Window    string `json:"window"`
	Tab       int    `json:"tab"`
	BlockID   string `json:"block_id"`
	Label     string `json:"label"`
	Title     string `json:"title"`
	Cwd       string `json:"cwd"`
}

func (p Pane) Header() string {
	return fmt.Sprintf("%s · %d %s · %s %s %s", p.Session, p.Tab, p.Window, p.Label, p.Title, p.Cwd)
}

type Index struct {
	db       *sql.DB
	panes    []Pane
	problems []string
}

func openIndex(ctx context.Context) (*Index, error) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err = db.ExecContext(ctx, `PRAGMA temp_store=MEMORY;
 CREATE TABLE parts (pane INTEGER, source TEXT, body TEXT, folded TEXT)`); err != nil {
		db.Close()
		return nil, err
	}
	return &Index{db: db}, nil
}
func (x *Index) add(ctx context.Context, n int, source, body string) error {
	if body == "" {
		return nil
	}
	_, err := x.db.ExecContext(ctx, "INSERT INTO parts VALUES(?,?,?,?)", n, source, body, strings.ToLower(body))
	return err
}
func (x *Index) addPane(ctx context.Context, p Pane, screen string) error {
	n := len(x.panes)
	x.panes = append(x.panes, p)
	if err := x.add(ctx, n, "header", p.Header()); err != nil {
		return err
	}
	return x.add(ctx, n, "screen", screen)
}

type Query struct {
	Text                          string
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
	Count int   `json:"count"`
	Hits  []Hit `json:"hits,omitempty"`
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

// A term can occur in the title and another in scrollback or the live
// conversation. SQL discards unrelated sources before line matching.
func (x *Index) search(ctx context.Context, q Query, limit int) ([]Result, error) {
	words := []string{q.Text}
	if q.Words {
		words = terms(q.Text)
	}
	if q.Text == "" || len(words) == 0 {
		results := make([]Result, len(x.panes))
		for i, p := range x.panes {
			results[i].Pane = p
		}
		return results, nil
	}
	var pattern *regexp.Regexp
	var err error
	if q.Regex {
		re := q.Text
		if !q.Sensitive {
			re = "(?i)" + re
		}
		pattern, err = regexp.Compile(re)
		if err != nil {
			return nil, err
		}
	}
	stmt := "SELECT pane,source,body FROM parts WHERE 1=1"
	if q.Said {
		stmt += " AND source <> 'context'"
	}
	var args []any
	if pattern == nil {
		var filters []string
		for i, w := range words {
			col := "body"
			if !q.Sensitive {
				col = "folded"
				words[i] = strings.ToLower(w)
			}
			filters = append(filters, "instr("+col+",?)>0")
			args = append(args, words[i])
		}
		stmt += " AND (" + strings.Join(filters, " OR ") + ")"
	}
	rows, err := x.db.QueryContext(ctx, stmt+" ORDER BY rowid", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	results := make([]Result, len(x.panes))
	seen := make([][]bool, len(results))
	for rows.Next() {
		var n int
		var src, body string
		if err := rows.Scan(&n, &src, &body); err != nil {
			return nil, err
		}
		r := &results[n]
		if seen[n] == nil {
			seen[n] = make([]bool, len(words))
			r.Pane = x.panes[n]
		}
		lines := strings.Split(body, "\n")
		for i, line := range lines {
			if i%256 == 0 && ctx.Err() != nil {
				return nil, ctx.Err()
			}
			match := false
			if pattern != nil {
				match = pattern.MatchString(line)
				if match {
					seen[n][0] = true
				}
			} else {
				candidate := line
				if !q.Sensitive {
					candidate = strings.ToLower(line)
				}
				for j, w := range words {
					if strings.Contains(candidate, w) {
						seen[n][j] = true
						match = true
					}
				}
			}
			if !match {
				continue
			}
			r.Count++
			if limit > 0 && len(r.Hits) >= limit {
				continue
			}
			before, after := min(q.Context, i), min(q.Context, len(lines)-i-1)
			r.Hits = append(r.Hits, Hit{src, i + 1, strings.Join(lines[i-before:i+after+1], "\n")})
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := []Result{}
	for i, r := range results {
		all := r.Count > 0
		for _, ok := range seen[i] {
			all = all && ok
		}
		if all {
			out = append(out, r)
		}
	}
	return out, nil
}
