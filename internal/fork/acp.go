// Package fork branches an existing conversation through the agent's ACP
// server. It never loads the parent into another interactive terminal.
package fork

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var uuid = regexp.MustCompile("^[[:xdigit:]]{8}-[[:xdigit:]]{4}-[[:xdigit:]]{4}-[[:xdigit:]]{4}-[[:xdigit:]]{12}$")
var hermesID = regexp.MustCompile("^[a-zA-Z0-9][a-zA-Z0-9_-]{0,255}$")

func valid(agent, id string) bool {
	switch agent {
	case "agy":
		return uuid.MatchString(id)
	case "hermes":
		return hermesID.MatchString(id) && !strings.EqualFold(id, "latest")
	}
	return false
}

// Run returns only the new ID on stdout. The caller launches the interactive
// client after this process releases its ACP session.
func Run(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("fork", flag.ContinueOnError)
	agent := fs.String("agent", "", "agy or hermes")
	parent := fs.String("parent", "", "source conversation ID")
	cwd := fs.String("cwd", "", "absolute working directory")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 || !valid(*agent, *parent) || !filepath.IsAbs(*cwd) {
		return errors.New("fork requires a supported agent, exact parent ID and absolute working directory")
	}
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	argv := []string{"acp"}
	if *agent == "agy" {
		argv = append(argv, "--include-default-customizations=false")
	}
	cmd := exec.CommandContext(ctx, *agent, argv...)
	cmd.Dir = *cwd
	child, err := run(ctx, cmd, *agent, *parent, *cwd)
	if err != nil {
		return fmt.Errorf("%s fork: %w", *agent, err)
	}
	return json.NewEncoder(os.Stdout).Encode(map[string]string{"id": child})
}

func run(ctx context.Context, cmd *exec.Cmd, agent, parent, cwd string) (string, error) {
	in, err := cmd.StdinPipe()
	if err != nil {
		return "", err
	}
	defer in.Close()
	out, err := cmd.StdoutPipe()
	if err != nil {
		return "", err
	}
	defer out.Close()
	if err := cmd.Start(); err != nil {
		return "", err
	}

	stop := context.AfterFunc(ctx, func() { out.Close() })
	child, err := branch(in, out, agent, parent, cwd)
	in.Close()
	if err != nil {
		_ = cmd.Process.Kill()
	}
	// Drain final notifications until EOF before handing the child to the TUI.
	// Descendants may inherit the pipe, so unblock the read at the deadline.
	if err == nil {
		_, _ = io.Copy(io.Discard, out)
	}
	stop()
	waitErr := cmd.Wait()
	if err != nil && ctx.Err() != nil {
		return "", fmt.Errorf("fork status unknown, check agent history before trying again: %w", ctx.Err())
	}
	if err != nil {
		return "", err
	}
	if waitErr != nil {
		return "", fmt.Errorf("created child %s but ACP did not exit cleanly: %w", child, waitErr)
	}
	return child, nil
}

// ACP stdio is newline-delimited JSON-RPC. Accept notifications between
// responses but never answer permission requests or send a prompt.
func branch(in io.Writer, out io.Reader, agent, parent, cwd string) (string, error) {
	enc := json.NewEncoder(in)
	scan := bufio.NewScanner(out)
	scan.Buffer(make([]byte, 4096), 4<<20)
	call := func(id int, method string, params any, result any) error {
		if err := enc.Encode(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params}); err != nil {
			return err
		}
		for scan.Scan() {
			var msg struct {
				JSONRPC string
				ID      *int
				Method  string
				Error   *struct{ Code int }
				Result  json.RawMessage
			}
			if json.Unmarshal(scan.Bytes(), &msg) != nil || msg.JSONRPC != "2.0" {
				return fmt.Errorf("invalid ACP response to %s", method)
			}
			if msg.Method != "" && msg.ID == nil {
				continue
			}
			if msg.Method != "" || msg.ID == nil || *msg.ID != id {
				return fmt.Errorf("unexpected ACP message during %s", method)
			}
			if msg.Error != nil {
				return fmt.Errorf("%s failed (ACP %d). Check agent version, sign-in and source conversation", method, msg.Error.Code)
			}
			if err := json.Unmarshal(msg.Result, result); err != nil {
				return fmt.Errorf("invalid %s result: %w", method, err)
			}
			return nil
		}
		if err := scan.Err(); err != nil {
			return err
		}
		return fmt.Errorf("ACP exited before %s completed", method)
	}
	var hello struct {
		ProtocolVersion   int
		AgentCapabilities struct{ SessionCapabilities struct{ Fork *struct{} } }
	}
	if err := call(1, "initialize", map[string]any{"protocolVersion": 1, "clientCapabilities": struct{}{}, "clientInfo": map[string]string{"name": "bront", "version": "1"}}, &hello); err != nil {
		return "", err
	}
	if hello.ProtocolVersion != 1 || hello.AgentCapabilities.SessionCapabilities.Fork == nil {
		return "", errors.New("agent does not advertise ACP session/fork")
	}
	var response struct{ SessionID string }
	// A fork is not idempotent. Never retry after an ambiguous reply.
	if err := call(2, "session/fork", map[string]any{"sessionId": parent, "cwd": cwd, "mcpServers": []any{}}, &response); err != nil {
		return "", err
	}
	if !valid(agent, response.SessionID) || strings.EqualFold(parent, response.SessionID) {
		return "", errors.New("agent returned no distinct child conversation ID")
	}
	return response.SessionID, nil
}
