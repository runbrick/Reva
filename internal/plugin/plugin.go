// Package plugin defines Reva's Go-native extension registry and external
// JSON-RPC 2.0 process plugin runner, allowing single-file Go builds to support
// user-installed toolbox panels, script helpers, importers, and exporters.
package plugin

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/storage"
)

// ConfigFile is the persisted plugin manifest file in Reva's data directory.
const ConfigFile = "plugins.json"

// Capability identifies an extension point implemented by a plugin.
type Capability string

const (
	CapToolbox      Capability = "toolbox"
	CapScriptHelper Capability = "script-helper"
	CapImporter     Capability = "importer"
	CapExporter     Capability = "exporter"
)

// Manifest describes a registered or external plugin.
type Manifest struct {
	ID           string       `json:"id"`
	Name         string       `json:"name"`
	Version      string       `json:"version"`
	Description  string       `json:"description,omitempty"`
	Author       string       `json:"author,omitempty"`
	Capabilities []Capability `json:"capabilities"`
	Command      string       `json:"command,omitempty"` // executable for external JSON-RPC plugins
	Args         []string     `json:"args,omitempty"`
	Enabled      bool         `json:"enabled"`
	Builtin      bool         `json:"builtin,omitempty"`
}

// Validate checks required manifest fields.
func (m Manifest) Validate() error {
	if m.ID == "" {
		return errors.New("plugin id is required")
	}
	if m.Name == "" {
		return errors.New("plugin name is required")
	}
	if len(m.Capabilities) == 0 {
		return errors.New("plugin must declare at least one capability")
	}
	return nil
}

// HasCapability reports whether m declares cap.
func (m Manifest) HasCapability(cap Capability) bool {
	return slices.Contains(m.Capabilities, cap)
}

// Handler executes a named plugin action with a JSON-compatible payload and returns text output.
type Handler func(ctx context.Context, action string, input string) (string, error)

// ToolboxExtension registers a custom toolbox action in-process.
type ToolboxExtension struct {
	Manifest Manifest
	Run      Handler
}

// ScriptHelperExtension exposes a helper function callable from scripts.
type ScriptHelperExtension struct {
	Manifest Manifest
	FuncName string
	Call     func(args ...string) (string, error)
}

// ImporterExtension parses external text into a Reva collection.
type ImporterExtension struct {
	Manifest Manifest
	Format   string
	Import   func(raw string) (model.Collection, error)
}

// ExporterExtension formats a Reva collection into text.
type ExporterExtension struct {
	Manifest Manifest
	Format   string
	Export   func(col model.Collection) (string, error)
}

// Registry manages both in-process Go extensions and external JSON-RPC process plugins.
type Registry struct {
	mu            sync.RWMutex
	manifests     map[string]Manifest
	order         []string
	toolbox       map[string]ToolboxExtension
	scriptHelpers map[string]ScriptHelperExtension
	importers     map[string]ImporterExtension
	exporters     map[string]ExporterExtension
}

// NewRegistry returns an initialized plugin registry.
func NewRegistry() *Registry {
	return &Registry{
		manifests:     make(map[string]Manifest),
		toolbox:       make(map[string]ToolboxExtension),
		scriptHelpers: make(map[string]ScriptHelperExtension),
		importers:     make(map[string]ImporterExtension),
		exporters:     make(map[string]ExporterExtension),
	}
}

// RegisterManifest registers an external or declarative plugin manifest.
func (r *Registry) RegisterManifest(m Manifest) error {
	if err := m.Validate(); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.manifests[m.ID]; !exists {
		r.order = append(r.order, m.ID)
	}
	r.manifests[m.ID] = m
	return nil
}

// RegisterToolbox registers an in-process toolbox extension.
func (r *Registry) RegisterToolbox(ext ToolboxExtension) error {
	if err := ext.Manifest.Validate(); err != nil {
		return err
	}
	if ext.Run == nil {
		return errors.New("toolbox extension Run handler is nil")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.manifests[ext.Manifest.ID]; !exists {
		r.order = append(r.order, ext.Manifest.ID)
	}
	r.manifests[ext.Manifest.ID] = ext.Manifest
	r.toolbox[ext.Manifest.ID] = ext
	return nil
}

// RegisterScriptHelper registers an in-process script helper extension.
func (r *Registry) RegisterScriptHelper(ext ScriptHelperExtension) error {
	if err := ext.Manifest.Validate(); err != nil {
		return err
	}
	if ext.FuncName == "" || ext.Call == nil {
		return errors.New("script helper requires FuncName and Call")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.manifests[ext.Manifest.ID]; !exists {
		r.order = append(r.order, ext.Manifest.ID)
	}
	r.manifests[ext.Manifest.ID] = ext.Manifest
	r.scriptHelpers[ext.FuncName] = ext
	return nil
}

// RegisterImporter registers an in-process importer extension.
func (r *Registry) RegisterImporter(ext ImporterExtension) error {
	if err := ext.Manifest.Validate(); err != nil {
		return err
	}
	if ext.Format == "" || ext.Import == nil {
		return errors.New("importer requires Format and Import")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.manifests[ext.Manifest.ID]; !exists {
		r.order = append(r.order, ext.Manifest.ID)
	}
	r.manifests[ext.Manifest.ID] = ext.Manifest
	r.importers[ext.Format] = ext
	return nil
}

// RegisterExporter registers an in-process exporter extension.
func (r *Registry) RegisterExporter(ext ExporterExtension) error {
	if err := ext.Manifest.Validate(); err != nil {
		return err
	}
	if ext.Format == "" || ext.Export == nil {
		return errors.New("exporter requires Format and Export")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.manifests[ext.Manifest.ID]; !exists {
		r.order = append(r.order, ext.Manifest.ID)
	}
	r.manifests[ext.Manifest.ID] = ext.Manifest
	r.exporters[ext.Format] = ext
	return nil
}

// List returns all registered manifests in registration order.
func (r *Registry) List() []Manifest {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]Manifest, 0, len(r.order))
	for _, id := range r.order {
		if m, ok := r.manifests[id]; ok {
			out = append(out, m)
		}
	}
	return out
}

// SetEnabled enables or disables a plugin by ID.
func (r *Registry) SetEnabled(id string, enabled bool) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	m, ok := r.manifests[id]
	if !ok {
		return fmt.Errorf("plugin %q not found", id)
	}
	m.Enabled = enabled
	r.manifests[id] = m
	return nil
}

// Remove unregisters a non-builtin plugin by ID.
func (r *Registry) Remove(id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	m, ok := r.manifests[id]
	if !ok {
		return fmt.Errorf("plugin %q not found", id)
	}
	if m.Builtin {
		return errors.New("cannot remove builtin plugin")
	}
	delete(r.manifests, id)
	delete(r.toolbox, id)
	for name, ext := range r.scriptHelpers {
		if ext.Manifest.ID == id {
			delete(r.scriptHelpers, name)
		}
	}
	for name, ext := range r.importers {
		if ext.Manifest.ID == id {
			delete(r.importers, name)
		}
	}
	for name, ext := range r.exporters {
		if ext.Manifest.ID == id {
			delete(r.exporters, name)
		}
	}
	r.order = slices.DeleteFunc(r.order, func(s string) bool { return s == id })
	return nil
}

// Invoke runs a plugin action, dispatching to either an in-process handler or
// an external JSON-RPC 2.0 process plugin.
func (r *Registry) Invoke(ctx context.Context, id, action, input string) (string, error) {
	r.mu.RLock()
	m, ok := r.manifests[id]
	tb, hasTB := r.toolbox[id]
	r.mu.RUnlock()

	if !ok {
		return "", fmt.Errorf("plugin %q not found", id)
	}
	if !m.Enabled {
		return "", fmt.Errorf("plugin %q is disabled", id)
	}
	if hasTB {
		return tb.Run(ctx, action, input)
	}
	if m.Command != "" {
		return InvokeProcess(ctx, m, action, input)
	}
	return "", fmt.Errorf("plugin %q has no executable handler", id)
}

// CallScriptHelper invokes a registered script helper by function name.
func (r *Registry) CallScriptHelper(name string, args ...string) (string, error) {
	r.mu.RLock()
	ext, ok := r.scriptHelpers[name]
	m := r.manifests[ext.Manifest.ID]
	r.mu.RUnlock()
	if !ok {
		return "", fmt.Errorf("script helper %q not found", name)
	}
	if !m.Enabled {
		return "", fmt.Errorf("plugin %q is disabled", m.ID)
	}
	return ext.Call(args...)
}

// ImportWith invokes a registered importer by format name.
func (r *Registry) ImportWith(format, raw string) (model.Collection, error) {
	r.mu.RLock()
	ext, ok := r.importers[format]
	m := r.manifests[ext.Manifest.ID]
	r.mu.RUnlock()
	if !ok {
		return model.Collection{}, fmt.Errorf("importer %q not found", format)
	}
	if !m.Enabled {
		return model.Collection{}, fmt.Errorf("plugin %q is disabled", m.ID)
	}
	return ext.Import(raw)
}

// ExportWith invokes a registered exporter by format name.
func (r *Registry) ExportWith(format string, col model.Collection) (string, error) {
	r.mu.RLock()
	ext, ok := r.exporters[format]
	m := r.manifests[ext.Manifest.ID]
	r.mu.RUnlock()
	if !ok {
		return "", fmt.Errorf("exporter %q not found", format)
	}
	if !m.Enabled {
		return "", fmt.Errorf("plugin %q is disabled", m.ID)
	}
	return ext.Export(col)
}

type configDocument struct {
	SchemaVersion int        `json:"schemaVersion"`
	Plugins       []Manifest `json:"plugins"`
}

// LoadManifests reads persisted plugin manifests from dir/plugins.json.
func LoadManifests(dir string) ([]Manifest, error) {
	if dir == "" {
		var err error
		dir, err = storage.Dir()
		if err != nil {
			return nil, err
		}
	}
	var doc configDocument
	if err := storage.ReadJSON(filepath.Join(dir, ConfigFile), &doc); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	return doc.Plugins, nil
}

// SaveManifests writes non-builtin manifests atomically to dir/plugins.json.
func SaveManifests(dir string, manifests []Manifest) error {
	if dir == "" {
		var err error
		dir, err = storage.Dir()
		if err != nil {
			return err
		}
	}
	var persist []Manifest
	for _, m := range manifests {
		if !m.Builtin {
			persist = append(persist, m)
		}
	}
	return storage.WriteJSON(filepath.Join(dir, ConfigFile), configDocument{
		SchemaVersion: model.SchemaVersion,
		Plugins:       persist,
	})
}
