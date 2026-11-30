package plugin

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"time"
)

// DefaultProcessTimeout bounds external JSON-RPC plugin calls.
const DefaultProcessTimeout = 10 * time.Second

// RPCRequest is the JSON-RPC 2.0 request envelope sent to external plugin stdin.
type RPCRequest struct {
	JSONRPC string         `json:"jsonrpc"`
	ID      int            `json:"id"`
	Method  string         `json:"method"`
	Params  map[string]any `json:"params,omitempty"`
}

// RPCResponse is the JSON-RPC 2.0 response envelope read from external plugin stdout.
type RPCResponse struct {
	JSONRPC string    `json:"jsonrpc"`
	ID      int       `json:"id"`
	Result  string    `json:"result,omitempty"`
	Error   *RPCError `json:"error,omitempty"`
}

// RPCError carries a JSON-RPC 2.0 error object.
type RPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// InvokeProcess executes an external plugin binary using JSON-RPC 2.0 over stdin/stdout.
func InvokeProcess(ctx context.Context, m Manifest, action, input string) (string, error) {
	if m.Command == "" {
		return "", errors.New("external plugin command is empty")
	}
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, DefaultProcessTimeout)
		defer cancel()
	}

	req := RPCRequest{
		JSONRPC: "2.0",
		ID:      1,
		Method:  action,
		Params:  map[string]any{"input": input, "pluginId": m.ID},
	}
	payload, err := json.Marshal(req)
	if err != nil {
		return "", err
	}
	payload = append(payload, '\n')

	cmd := exec.CommandContext(ctx, m.Command, m.Args...)
	cmd.Stdin = bytes.NewReader(payload)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		if msg := bytes.TrimSpace(stderr.Bytes()); len(msg) > 0 {
			return "", fmt.Errorf("plugin process failed: %s", string(msg))
		}
		return "", fmt.Errorf("plugin process failed: %w", err)
	}

	var resp RPCResponse
	if err := json.Unmarshal(bytes.TrimSpace(stdout.Bytes()), &resp); err != nil {
		return "", fmt.Errorf("invalid plugin JSON-RPC response: %w", err)
	}
	if resp.Error != nil {
		return "", fmt.Errorf("plugin error (%d): %s", resp.Error.Code, resp.Error.Message)
	}
	return resp.Result, nil
}
