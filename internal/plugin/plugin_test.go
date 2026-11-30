package plugin

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/runbrick/reva/internal/model"
)

func TestRegistryExtensionsAndPersistence(t *testing.T) {
	reg := NewRegistry()

	if err := reg.RegisterToolbox(ToolboxExtension{
		Manifest: Manifest{
			ID:           "upper",
			Name:         "Uppercase",
			Version:      "1.0.0",
			Capabilities: []Capability{CapToolbox},
			Enabled:      true,
			Builtin:      true,
		},
		Run: func(_ context.Context, _ string, input string) (string, error) {
			return strings.ToUpper(input), nil
		},
	}); err != nil {
		t.Fatalf("RegisterToolbox: %v", err)
	}

	out, err := reg.Invoke(context.Background(), "upper", "run", "hello")
	if err != nil || out != "HELLO" {
		t.Fatalf("Invoke = %q, %v; want HELLO", out, err)
	}

	if err := reg.SetEnabled("upper", false); err != nil {
		t.Fatalf("SetEnabled: %v", err)
	}
	if _, err := reg.Invoke(context.Background(), "upper", "run", "hello"); err == nil {
		t.Fatalf("expected disabled plugin to fail")
	}

	if err := reg.RegisterScriptHelper(ScriptHelperExtension{
		Manifest: Manifest{
			ID:           "reverse-helper",
			Name:         "Reverse Helper",
			Version:      "1.0.0",
			Capabilities: []Capability{CapScriptHelper},
			Enabled:      true,
		},
		FuncName: "reverse",
		Call: func(args ...string) (string, error) {
			if len(args) == 0 {
				return "", nil
			}
			r := []rune(args[0])
			for i, j := 0, len(r)-1; i < j; i, j = i+1, j-1 {
				r[i], r[j] = r[j], r[i]
			}
			return string(r), nil
		},
	}); err != nil {
		t.Fatalf("RegisterScriptHelper: %v", err)
	}
	rev, err := reg.CallScriptHelper("reverse", "reva")
	if err != nil || rev != "aver" {
		t.Fatalf("CallScriptHelper = %q, %v; want aver", rev, err)
	}

	if err := reg.RegisterExporter(ExporterExtension{
		Manifest: Manifest{
			ID:           "md-exp",
			Name:         "Markdown Exporter",
			Version:      "1.0.0",
			Capabilities: []Capability{CapExporter},
			Enabled:      true,
		},
		Format: "markdown",
		Export: func(col model.Collection) (string, error) {
			return "# " + col.Name, nil
		},
	}); err != nil {
		t.Fatalf("RegisterExporter: %v", err)
	}
	exported, err := reg.ExportWith("markdown", model.Collection{Name: "Demo"})
	if err != nil || exported != "# Demo" {
		t.Fatalf("ExportWith = %q, %v", exported, err)
	}

	dir := t.TempDir()
	if err := SaveManifests(dir, reg.List()); err != nil {
		t.Fatalf("SaveManifests: %v", err)
	}
	loaded, err := LoadManifests(dir)
	if err != nil {
		t.Fatalf("LoadManifests: %v", err)
	}
	// Builtin plugin should not be persisted, non-builtin plugins should be.
	if len(loaded) != 2 {
		t.Fatalf("loaded manifests = %d, want 2", len(loaded))
	}
}

// TestHelperProcess acts as a cross-platform JSON-RPC plugin subprocess for testing.
func TestHelperProcess(t *testing.T) {
	if os.Getenv("REVA_PLUGIN_HELPER") != "1" {
		return
	}
	raw, _ := io.ReadAll(os.Stdin)
	var req RPCRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		os.Exit(2)
	}
	input, _ := req.Params["input"].(string)
	resp := RPCResponse{
		JSONRPC: "2.0",
		ID:      req.ID,
		Result:  fmt.Sprintf("rpc:%s:%s", req.Method, strings.ToUpper(input)),
	}
	b, _ := json.Marshal(resp)
	_, _ = os.Stdout.Write(b)
	os.Exit(0)
}

func TestExternalProcessPluginJSONRPC(t *testing.T) {
	t.Setenv("REVA_PLUGIN_HELPER", "1")
	reg := NewRegistry()
	err := reg.RegisterManifest(Manifest{
		ID:           "ext-echo",
		Name:         "External Echo",
		Version:      "0.1.0",
		Capabilities: []Capability{CapToolbox},
		Command:      os.Args[0],
		Args:         []string{"-test.run=TestHelperProcess"},
		Enabled:      true,
	})
	if err != nil {
		t.Fatalf("RegisterManifest: %v", err)
	}

	got, err := reg.Invoke(context.Background(), "ext-echo", "transform", "hello")
	if err != nil {
		t.Fatalf("Invoke external plugin: %v", err)
	}
	if got != "rpc:transform:HELLO" {
		t.Fatalf("got %q, want rpc:transform:HELLO", got)
	}
}
