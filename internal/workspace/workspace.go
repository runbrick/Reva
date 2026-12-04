// Package workspace manages isolated local and Git-backed Reva data workspaces.
package workspace

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/runbrick/reva/internal/storage"
)

// WorkspaceType distinguishes a plain local directory from a Git-backed workspace.
type WorkspaceType string

const (
	TypeLocal WorkspaceType = "local"
	TypeGit   WorkspaceType = "git"
)

// AuthType selects how Git remote operations authenticate.
type AuthType string

const (
	AuthNone  AuthType = "none"
	AuthHTTPS AuthType = "https"
	AuthPAT   AuthType = "pat"
	AuthSSH   AuthType = "ssh"
)

const (
	registryFileName = "workspaces.json"
	DefaultID        = "default"
)

var (
	ErrNotFound      = errors.New("workspace not found")
	ErrDeleteDefault = errors.New("cannot delete default workspace")
	ErrInvalidName   = errors.New("workspace name must not be empty")
)

// Workspace describes one isolated Reva data directory.
type Workspace struct {
	ID         string        `json:"id"`
	Name       string        `json:"name"`
	Type       WorkspaceType `json:"type"`
	Path       string        `json:"path"`
	RemoteURL  string        `json:"remoteUrl,omitempty"`
	Branch     string        `json:"branch,omitempty"`
	AuthType   AuthType      `json:"authType,omitempty"`
	Username   string        `json:"username,omitempty"`
	SSHKeyPath string        `json:"sshKeyPath,omitempty"`
	Default    bool          `json:"default,omitempty"`
	CreatedAt  time.Time     `json:"createdAt,omitzero"`
}

type registryFile struct {
	Version    int         `json:"version"`
	ActiveID   string      `json:"activeId"`
	Workspaces []Workspace `json:"workspaces"`
}

// Registry persists the list of workspaces and the active selection in baseDir.
// Backward compatibility: the default workspace always points to baseDir (which
// defaults to storage.Dir(), honoring REVA_HOME).
type Registry struct {
	mu         sync.RWMutex
	baseDir    string
	activeID   string
	workspaces []Workspace
}

// OpenDefault opens the workspace registry in storage.Dir().
func OpenDefault() (*Registry, error) {
	dir, err := storage.Dir()
	if err != nil {
		return nil, err
	}
	return OpenRegistry(dir)
}

// OpenRegistry loads or initializes workspaces.json in baseDir.
func OpenRegistry(baseDir string) (*Registry, error) {
	if strings.TrimSpace(baseDir) == "" {
		return nil, errors.New("base directory is empty")
	}
	absBase, err := filepath.Abs(baseDir)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(absBase, 0o755); err != nil {
		return nil, err
	}
	r := &Registry{baseDir: absBase}
	var saved registryFile
	path := filepath.Join(absBase, registryFileName)
	if err := storage.ReadJSON(path, &saved); err == nil {
		r.activeID = saved.ActiveID
		r.workspaces = saved.Workspaces
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("read workspaces registry: %w", err)
	}
	r.ensureDefault()
	return r, nil
}

func (r *Registry) ensureDefault() {
	hasDefault := false
	for i := range r.workspaces {
		if r.workspaces[i].ID == DefaultID || r.workspaces[i].Default {
			r.workspaces[i].ID = DefaultID
			r.workspaces[i].Default = true
			if r.workspaces[i].Path == "" {
				r.workspaces[i].Path = r.baseDir
			}
			if r.workspaces[i].Type == "" {
				r.workspaces[i].Type = TypeLocal
			}
			hasDefault = true
			break
		}
	}
	if !hasDefault {
		def := Workspace{
			ID:        DefaultID,
			Name:      "Default",
			Type:      TypeLocal,
			Path:      r.baseDir,
			Default:   true,
			CreatedAt: time.Now().UTC(),
		}
		r.workspaces = append([]Workspace{def}, r.workspaces...)
	}
	if r.activeID == "" || !r.hasIDLocked(r.activeID) {
		r.activeID = DefaultID
	}
}

func (r *Registry) hasIDLocked(id string) bool {
	for _, w := range r.workspaces {
		if w.ID == id {
			return true
		}
	}
	return false
}

func (r *Registry) saveLocked() error {
	data := registryFile{
		Version:    1,
		ActiveID:   r.activeID,
		Workspaces: r.workspaces,
	}
	return storage.WriteJSON(filepath.Join(r.baseDir, registryFileName), data)
}

// BaseDir returns the root directory holding workspaces.json.
func (r *Registry) BaseDir() string {
	return r.baseDir
}

// List returns a copy of all registered workspaces.
func (r *Registry) List() []Workspace {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return slices.Clone(r.workspaces)
}

// Active returns the currently selected workspace.
func (r *Registry) Active() Workspace {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, w := range r.workspaces {
		if w.ID == r.activeID {
			return w
		}
	}
	return r.workspaces[0]
}

// Get returns a workspace by ID.
func (r *Registry) Get(id string) (Workspace, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, w := range r.workspaces {
		if w.ID == id {
			return w, true
		}
	}
	return Workspace{}, false
}

// CreateLocal creates a new isolated local workspace directory and registers it.
// When customPath is empty, the directory is placed under <baseDir>/workspaces/<id>.
func (r *Registry) CreateLocal(name, customPath string) (Workspace, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return Workspace{}, ErrInvalidName
	}
	id := storage.NewID()
	dir := strings.TrimSpace(customPath)
	if dir == "" {
		dir = filepath.Join(r.baseDir, "workspaces", id)
	}
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return Workspace{}, err
	}
	if err := os.MkdirAll(absDir, 0o755); err != nil {
		return Workspace{}, err
	}
	ws := Workspace{
		ID:        id,
		Name:      name,
		Type:      TypeLocal,
		Path:      absDir,
		CreatedAt: time.Now().UTC(),
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	prev := slices.Clone(r.workspaces)
	r.workspaces = append(r.workspaces, ws)
	if err := r.saveLocked(); err != nil {
		r.workspaces = prev
		return Workspace{}, err
	}
	return ws, nil
}

// RegisterGit registers a Git-backed workspace (after clone or init).
func (r *Registry) RegisterGit(ws Workspace) (Workspace, error) {
	ws.Name = strings.TrimSpace(ws.Name)
	if ws.Name == "" {
		return Workspace{}, ErrInvalidName
	}
	if ws.ID == "" {
		ws.ID = storage.NewID()
	} else if ws.ID == DefaultID {
		return Workspace{}, ErrDeleteDefault
	}
	ws.Type = TypeGit
	if ws.AuthType == "" {
		ws.AuthType = AuthNone
	}
	if strings.TrimSpace(ws.Path) == "" {
		ws.Path = filepath.Join(r.baseDir, "workspaces", ws.ID)
	}
	absDir, err := filepath.Abs(ws.Path)
	if err != nil {
		return Workspace{}, err
	}
	ws.Path = absDir
	if ws.CreatedAt.IsZero() {
		ws.CreatedAt = time.Now().UTC()
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	prev := slices.Clone(r.workspaces)
	updated := false
	for i := range r.workspaces {
		if r.workspaces[i].ID == ws.ID {
			if r.workspaces[i].Default {
				return Workspace{}, ErrDeleteDefault
			}
			r.workspaces[i] = ws
			updated = true
			break
		}
	}
	if !updated {
		r.workspaces = append(r.workspaces, ws)
	}
	if err := r.saveLocked(); err != nil {
		r.workspaces = prev
		return Workspace{}, err
	}
	return ws, nil
}

// Switch selects workspace id as active and persists the choice.
func (r *Registry) Switch(id string) (Workspace, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, w := range r.workspaces {
		if w.ID == id {
			prevActive := r.activeID
			r.activeID = id
			if err := r.saveLocked(); err != nil {
				r.activeID = prevActive
				return Workspace{}, err
			}
			return w, nil
		}
	}
	return Workspace{}, ErrNotFound
}

// Delete removes workspace id from the registry. The default workspace cannot be
// deleted. If removeFiles is true, the workspace directory is removed from disk.
func (r *Registry) Delete(id string, removeFiles bool) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	idx := -1
	for i, w := range r.workspaces {
		if w.ID == id {
			if w.Default || w.ID == DefaultID {
				return ErrDeleteDefault
			}
			idx = i
			break
		}
	}
	if idx < 0 {
		return ErrNotFound
	}
	prevList := slices.Clone(r.workspaces)
	prevActive := r.activeID
	targetPath := r.workspaces[idx].Path
	r.workspaces = append(r.workspaces[:idx], r.workspaces[idx+1:]...)
	if r.activeID == id {
		r.activeID = DefaultID
	}
	if err := r.saveLocked(); err != nil {
		r.workspaces = prevList
		r.activeID = prevActive
		return err
	}
	if removeFiles && targetPath != "" && targetPath != r.baseDir {
		_ = os.RemoveAll(targetPath)
	}
	return nil
}

// ResolveDir resolves a workspace ID to its data directory. An empty id returns
// the active workspace's directory.
func (r *Registry) ResolveDir(id string) (string, error) {
	if strings.TrimSpace(id) == "" {
		return r.Active().Path, nil
	}
	ws, ok := r.Get(id)
	if !ok {
		return "", ErrNotFound
	}
	return ws.Path, nil
}
