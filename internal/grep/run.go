package grep

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"unicode"
)

type options struct {
	q                         Query
	session, client, provider string
	pick, json, panes         bool
	dismiss                   bool
	origin                    string
	sort, order               string
	input                     map[string]int
}

var ErrNoMatches = errors.New("no matches")

func plain(s string) string {
	return strings.Map(func(c rune) rune {
		if unicode.IsControl(c) {
			return ' '
		}
		return c
	}, s)
}

func Run(ctx context.Context, args []string) error {
	var o options
	f := flag.NewFlagSet("bront grep", flag.ContinueOnError)
	f.BoolVar(&o.pick, "pick", false, "open the interactive picker")
	f.Func("scope", "match all text or estimated screen roles: input, output, thinking", o.q.setScope)
	f.StringVar(&o.sort, "sort", "relevance", "picker pane sort: relevance, lines, recent or oldest observed input")
	f.StringVar(&o.order, "order", "best", "picker match order: best, newest or oldest")
	f.Func("input-order", "Rex launcher input snapshot (internal)", o.parseInput)
	f.BoolVar(&o.dismiss, "dismiss-on-blur", false, "close a floating picker when its pane loses focus")
	f.StringVar(&o.origin, "origin-session", "", "session of the floating picker")
	f.BoolVar(&o.json, "json", false, "print matches as JSON")
	f.BoolVar(&o.panes, "panes-only", false, "print only pane headers and counts")
	f.BoolVar(&o.q.Said, "said", false, "exclude provider tool context")
	f.BoolVar(&o.q.Words, "words", false, "require every word or quoted phrase somewhere in a pane")
	f.BoolVar(&o.q.Regex, "regex", false, "match a regular expression per line")
	f.BoolVar(&o.q.Sensitive, "case-sensitive", false, "match exact case")
	f.IntVar(&o.q.Context, "context", 0, "surrounding lines to show")
	f.StringVar(&o.session, "session", "", "restrict to a session ID or label")
	f.StringVar(&o.client, "client", os.Getenv("REX_CLIENT"), "client ID to select the destination in")
	f.StringVar(&o.provider, "provider", "", "optional local conversation provider executable")
	if err := f.Parse(args); err != nil {
		return err
	}
	if err := o.validateSort(); err != nil {
		return err
	}
	o.q.Text = strings.Join(f.Args(), " ")
	if o.q.Text == "" && !o.pick {
		return errors.New("usage: bront grep [options] QUERY")
	}
	if o.q.Context < 0 || o.q.Regex && o.q.Words || o.pick && (o.json || o.panes) {
		return errors.New("incompatible grep options")
	}
	if o.pick {
		o.q.Words = !o.q.Regex
		return pick(ctx, o)
	}
	x, err := load(ctx, o, nil)
	if err != nil {
		return err
	}
	limit := 0
	if o.panes {
		limit = -1
	}
	results, err := x.search(ctx, o.q, limit)
	if err != nil {
		return err
	}

	if o.json {
		if err := json.NewEncoder(os.Stdout).Encode(results); err != nil {
			return err
		}
	} else {
		for _, r := range results {
			fmt.Printf("%s  [%d]  %s\n", plain(r.Header()), r.Count, plain(r.BlockID))
			for _, h := range r.Hits {
				lines := strings.Split(h.Text, "\n")
				for i, line := range lines {
					lines[i] = plain(line)
				}
				fmt.Printf("  %s:%d  %s\n", h.Source, h.Line, strings.Join(lines, "\n    "))
			}
		}
	}
	if len(x.problems) > 0 {
		return fmt.Errorf("incomplete search: %s", plain(strings.Join(x.problems, ", ")))
	}
	if len(results) == 0 {
		return ErrNoMatches
	}
	return nil
}
