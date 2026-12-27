package fork

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

const (
	parentID     = "12345678-abcd-1234-9876-0123456789ab"
	childID      = "fedcba98-0123-4567-8901-123456789abc"
	ready        = `{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":1,"agentCapabilities":{"sessionCapabilities":{"fork":{}}}}}` + "\n"
	notification = `{"jsonrpc":"2.0","method":"session/update","params":{}}` + "\n"
)

func response(id string) string {
	return fmt.Sprintf(`{"jsonrpc":"2.0","id":2,"result":{"sessionId":%q}}`, id) + "\n"
}

func TestForkProtocol(t *testing.T) {
	for _, test := range []struct{ agent, parent, child string }{
		{"agy", parentID, childID}, {"hermes", "20261227_180000_example", "local-" + strings.Repeat("a", 64)},
	} {
		dir := t.TempDir()
		var sends bytes.Buffer
		got, err := branch(&sends, strings.NewReader(notification+ready+notification+response(test.child)), test.agent, test.parent, dir)
		if err != nil || got != test.child {
			t.Fatal(got, err)
		}
		var messages []map[string]any
		dec := json.NewDecoder(&sends)
		for dec.More() {
			var m map[string]any
			if err := dec.Decode(&m); err != nil {
				t.Fatal(err)
			}
			messages = append(messages, m)
		}
		if len(messages) != 2 || messages[0]["method"] != "initialize" || messages[1]["method"] != "session/fork" {
			t.Fatal(messages)
		}
		p := messages[1]["params"].(map[string]any)
		if p["sessionId"] != test.parent || p["cwd"] != dir || len(p["mcpServers"].([]any)) != 0 {
			t.Fatal(p)
		}
	}
}

func TestNoForkFallback(t *testing.T) {
	for _, reply := range []string{
		"", `{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":1}}`,
		ready, ready + "invalid", ready + response(parentID), ready + response(strings.ToUpper(parentID)),
		ready + response(""), ready + response("--continue"), ready + response("invalid\ncommand"),
		ready + `{"jsonrpc":"2.0","id":2,"method":"session/request_permission"}`,
		ready + `{"jsonrpc":"2.0","id":2,"error":{"code":-32601,"message":"private"}}`,
		ready + strings.Replace(response(childID), `"id":2`, `"id":3`, 1),
	} {
		var sends bytes.Buffer
		got, err := branch(&sends, strings.NewReader(reply), "agy", parentID, t.TempDir())
		if err == nil || got != "" || strings.Contains(err.Error(), "private") {
			t.Fatal(got, err)
		}
		want := 1
		if strings.HasPrefix(reply, ready) {
			want = 2
		}
		if strings.Count(sends.String(), "\n") != want {
			t.Fatal(sends.String())
		}
	}
	for _, id := range []string{"", "latest", "LATEST", "--help", "../other", "not a session"} {
		if valid("hermes", id) {
			t.Fatal(id)
		}
	}
	if valid("arbitrary", parentID) {
		t.Fatal("unexpected executable")
	}
}

func TestChildProcess(t *testing.T) {
	if os.Getenv("BRONT_TEST_ACP") == "1" {
		dec := json.NewDecoder(os.Stdin)
		for _, reply := range []string{ready, response(childID)} {
			var msg map[string]any
			if err := dec.Decode(&msg); err != nil {
				os.Exit(1)
			}
			fmt.Print(reply)
		}
		if dec.More() {
			os.Exit(2)
		}
		os.Exit(0)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestChildProcess$")
	cmd.Env = append(os.Environ(), "BRONT_TEST_ACP=1")
	child, err := run(ctx, cmd, "agy", parentID, t.TempDir())
	if err != nil || child != childID || !cmd.ProcessState.Success() {
		t.Fatal(child, err)
	}
}
