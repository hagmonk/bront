package grep

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/hagmonk/bront/internal/recovery"
)

//go:embed capture.lua
var capture string

func rex(ctx context.Context, args ...string) *exec.Cmd {
	return exec.CommandContext(ctx, "rex", append([]string{"--autostart=false"}, args...)...)
}

// Decode incrementally so that large scrollbacks need not coexist in Go memory.
func stream(cmd *exec.Cmd, read func(*json.Decoder) error) error {
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	r, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	err = read(json.NewDecoder(r))
	if err != nil {
		r.Close()
		_ = cmd.Process.Kill()
	}
	wait := cmd.Wait()
	if err != nil {
		return err
	}
	if wait != nil {
		return fmt.Errorf("%s: %w %s", cmd.Path, wait, strings.TrimSpace(stderr.String()))
	}
	return nil
}

func load(parent context.Context, opts options) (*Index, error) {
	ctx, cancel := context.WithTimeout(parent, 60*time.Second)
	defer cancel()
	x, err := openIndex(ctx)
	if err != nil {
		return nil, err
	}
	filter := map[string]string{}
	if opts.session != "" {
		filter["session"] = opts.session
	}
	if opts.pick {
		filter["skip"] = os.Getenv("REX_BLOCK")
	}
	args, _ := json.Marshal(filter)
	cmd := rex(ctx, "do", "-", "--args", string(args))
	cmd.Stdin = strings.NewReader(capture)
	err = stream(cmd, func(d *json.Decoder) error {
		for {
			var p struct {
				Pane
				Screen, Error string
			}
			if err := d.Decode(&p); errors.Is(err, io.EOF) {
				return nil
			} else if err != nil {
				return err
			}
			if p.Error != "" {
				x.problems = append(x.problems, p.SessionID+" "+p.BlockID+" "+p.Error)
			}
			if p.BlockID != "" {
				if err := x.addPane(ctx, p.Pane, p.Screen); err != nil {
					return err
				}
			}
		}
	})
	if err != nil {
		x.db.Close()
		return nil, fmt.Errorf("capture terminals: %w", err)
	}
	if opts.provider != "" {
		ids, err := recovery.IdentifyAll(ctx)
		if err != nil {
			x.problems = append(x.problems, "conversation identification: "+err.Error())
		}
		if err := x.enrich(ctx, opts.provider, ids); err != nil {
			x.problems = append(x.problems, "conversation provider: "+err.Error())
		}
	}
	return x, nil
}

type ref struct {
	Block string `json:"block_id"`
	Agent string `json:"agent"`
	ID    string `json:"id"`
}

// An optional local provider owns transcript decoding. Reject data that does
// not match a requested live conversation. No provider receives terminal text.
func (x *Index) enrich(ctx context.Context, binary string, ids map[string]recovery.Identity) error {
	var request bytes.Buffer
	byRef := map[ref]int{}
	for i, p := range x.panes {
		a, ok := ids[p.BlockID]
		if !ok || a.ID == "" || a.Agent == "" || a.Reason != "" {
			continue
		}
		k := ref{p.BlockID, a.Agent, a.ID}
		byRef[k] = i
		if err := json.NewEncoder(&request).Encode(k); err != nil {
			return err
		}
	}
	if len(byRef) == 0 {
		return nil
	}
	cmd := exec.CommandContext(ctx, binary)
	cmd.Stdin = &request
	tx, err := x.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	err = stream(cmd, func(d *json.Decoder) error {
		for {
			var item struct {
				ref
				Said, Context string
			}
			if err := d.Decode(&item); errors.Is(err, io.EOF) {
				return nil
			} else if err != nil {
				return err
			}
			n, ok := byRef[item.ref]
			if !ok {
				return errors.New("unexpected pane or conversation")
			}
			delete(byRef, item.ref)
			for _, part := range []struct{ name, text string }{{"said", item.Said}, {"context", item.Context}} {
				if part.text != "" {
					if _, err := tx.ExecContext(ctx, "INSERT INTO parts VALUES(?,?,?,?)", n, part.name, part.text, strings.ToLower(part.text)); err != nil {
						return err
					}
				}
			}
		}
	})
	if err != nil {
		return err
	}
	if len(byRef) > 0 {
		return fmt.Errorf("missing %d conversations", len(byRef))
	}
	return tx.Commit()
}

func focus(ctx context.Context, p Pane, client string) error {
	// Resolve the full IDs again. If a tab moved or closed, do not select a
	// different pane with a similar name.
	if p.SessionID == "" || p.WindowID == "" || p.BlockID == "" {
		return errors.New("incomplete target")
	}
	scope, _ := json.Marshal(map[string]string{"session_id": p.SessionID, "window_id": p.WindowID, "block_id": p.BlockID})
	check := `local a=rex.args
 local r=assert(rex.call("target.resolve",{kinds={"block"},queries={a.block_id},scope={session=a.session_id}}))
 local t=assert(r.results[1].target,"pane disappeared")
 assert(t.block_id==a.block_id and t.session_id==a.session_id and t.window_id==a.window_id,"pane moved")
 assert(rex.call("session.focus_block",{session_id=a.session_id,block_id=a.block_id}))`
	if out, err := rex(ctx, "do", "-s", p.SessionID, "-b", p.BlockID, "-e", check, "--args", string(scope)).CombinedOutput(); err != nil {
		return fmt.Errorf("focus: %w %s", err, out)
	}
	if client != "" {
		if out, err := rex(ctx, "-C", client, "do", "session.select", "session_id="+p.SessionID, "window_id="+p.WindowID).CombinedOutput(); err != nil {
			return fmt.Errorf("select: %w %s", err, out)
		}
	}
	return nil
}
