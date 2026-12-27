package grep

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"strings"
)

// A click outside the floating terminal belongs to Rex. Check its actual
// focus on layout events, including an initial snapshot for a click during
// startup. An application switch or a resize alone should keep search open.
//
//go:embed dismiss.lua
var focusScript string

// Only a confirmed focus change dismisses the calling picker. Never close
// a layer via RPC: it may contain additional splits owned by the user.
func watchFocus(ctx context.Context, session, block string) error {
	if session == "" || block == "" {
		return errors.New("missing Rex picker identity")
	}
	args, err := json.Marshal(map[string]string{"session": session, "block": block})
	if err != nil {
		return err
	}
	cmd := rex(ctx, "do", "-s", session, "-b", block, "--fail-fast", "-", "--args", string(args))
	cmd.Stdin = strings.NewReader(focusScript)
	out, err := cmd.Output()
	if err != nil {
		return err
	}
	if string(out) != "dismiss" {
		return errors.New("Rex stopped reporting picker focus")
	}
	return nil
}
