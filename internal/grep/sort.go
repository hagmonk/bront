package grep

import (
	"cmp"
	"errors"
	"slices"
	"strings"
)

func (o options) validateSort() error {
	switch o.sort {
	case "relevance", "lines", "recent", "oldest":
	default:
		return errors.New("grep --sort must be relevance, lines, recent or oldest")
	}
	switch o.order {
	case "best", "newest", "oldest":
	default:
		return errors.New("grep --order must be best, newest or oldest")
	}
	if !o.pick && (o.sort != "relevance" || o.order != "best" || len(o.input) > 0) {
		return errors.New("grep sorting options require --pick")
	}
	return nil
}

// Block IDs are stable across tab moves. Only the order matters, not key
// payloads, wall clocks or the number of times a key was pressed.
func (o *options) parseInput(snapshot string) error {
	if len(snapshot) > 12288 {
		return errors.New("Rex input order exceeds 12 KiB")
	}
	o.input = make(map[string]int)
	for id := range strings.SplitSeq(snapshot, ",") {
		if id != "" && o.input[id] == 0 {
			o.input[id] = len(o.input) + 1
		}
	}
	return nil
}

func (o options) hasInput(rows []Result) bool {
	for _, row := range rows {
		if o.input[row.BlockID] != 0 {
			return true
		}
	}
	return false
}

func (o options) sortResults(rows []Result) {
	// Restore capture order before a stable re-sort, including an empty
	// query. Otherwise input order leaks into ties after switching back.
	slices.SortFunc(rows, func(a, b Result) int { return cmp.Compare(a.origin.captureIndex, b.origin.captureIndex) })
	order(rows, o.sort == "lines")
	if (o.sort != "recent" && o.sort != "oldest") || !o.hasInput(rows) {
		return
	}
	// Unknown panes stay last in relevance order in either direction.
	slices.SortStableFunc(rows, func(a, b Result) int {
		x, y := o.input[a.BlockID], o.input[b.BlockID]
		if x == 0 || y == 0 || o.sort == "oldest" {
			return cmp.Compare(y, x)
		}
		return cmp.Compare(x, y)
	})
}
