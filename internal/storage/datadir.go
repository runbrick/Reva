package storage

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// DataDirConfigFile stores a user-selected custom data directory inside the
// platform default config directory (<os.UserConfigDir>/Reva/data-dir.json).
// It always stays in the default config directory and is never migrated.
const DataDirConfigFile = "data-dir.json"

// HistoryResponsesDir contains the local response files referenced by history.json.
const HistoryResponsesDir = "history-responses"

// Validation errors returned by ValidateDataDirChange and MigrateData.
var (
	ErrEnvOverride  = errors.New("data directory is overridden by REVA_HOME")
	ErrEmptyPath    = errors.New("data directory path is empty")
	ErrNotAbsolute  = errors.New("data directory path must be absolute")
	ErrSameDir      = errors.New("target directory is the same as the current data directory")
	ErrNestedDir    = errors.New("target directory cannot be inside the current data directory")
	ErrParentDir    = errors.New("target directory cannot contain the current data directory")
	ErrNotDirectory = errors.New("target path exists and is not a directory")
)

type dataDirConfig struct {
	Version int    `json:"version"`
	DataDir string `json:"dataDir"`
}

// Known top-level Reva files and subdirectories inside a data directory.
// Only these entries are copied during migration or deleted on optional cleanup,
// so unrelated user files in a shared folder are never touched.
var (
	revaDataFiles = []string{
		"settings.json",
		"history.json",
		"globals.json",
		"globals.json.migrated",
		"certs.json",
		"cookies.json",
		"mock_servers.json",
		"performance_config.json",
		"runner-presets.json",
		"sync-config.json",
		"sync-baseline.revabak",
		"before-sync.revabak",
		"before-restore.revabak",
	}
	revaDataDirs = []string{
		"collections",
		"environments",
		"environments.migrated",
		HistoryResponsesDir,
		"scripts",
	}
)

// DirStatus summarizes what currently exists at a candidate data directory.
type DirStatus struct {
	Exists      bool
	IsDir       bool
	IsFile      bool
	HasRevaData bool
	Empty       bool
}

// DefaultDir returns the platform default data directory (<os.UserConfigDir>/Reva)
// without creating it.
func DefaultDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("locate config dir: %w", err)
	}
	return filepath.Join(base, "Reva"), nil
}

// IsEnvOverridden reports whether REVA_HOME currently overrides the data directory.
func IsEnvOverridden() bool {
	return os.Getenv(EnvHome) != ""
}

// CustomDir reads the user-configured custom data directory from the bootstrap
// config file in DefaultDir. It returns ("", nil) when no custom directory is set.
func CustomDir() (string, error) {
	defaultDir, err := DefaultDir()
	if err != nil {
		return "", err
	}
	var cfg dataDirConfig
	if err := ReadJSON(filepath.Join(defaultDir, DataDirConfigFile), &cfg); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", nil
		}
		return "", err
	}
	dir := strings.TrimSpace(cfg.DataDir)
	if dir == "" {
		return "", nil
	}
	return filepath.Clean(dir), nil
}

// ResolveDir resolves the active data directory without creating it:
// $REVA_HOME if set, otherwise the configured custom data directory,
// otherwise DefaultDir.
func ResolveDir() (string, error) {
	if dir := os.Getenv(EnvHome); dir != "" {
		return dir, nil
	}
	if custom, err := CustomDir(); err != nil {
		return "", err
	} else if custom != "" {
		return custom, nil
	}
	return DefaultDir()
}

// SetCustomDir persists a custom data directory in <DefaultDir>/data-dir.json.
// Passing an empty string or the default directory clears the custom override.
func SetCustomDir(dir string) error {
	defaultDir, err := DefaultDir()
	if err != nil {
		return err
	}
	cfgPath := filepath.Join(defaultDir, DataDirConfigFile)
	trimmed := strings.TrimSpace(dir)
	if trimmed == "" {
		if err := os.Remove(cfgPath); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	if !filepath.IsAbs(trimmed) {
		return ErrNotAbsolute
	}
	cleaned := filepath.Clean(trimmed)
	if SamePath(cleaned, defaultDir) {
		if err := os.Remove(cfgPath); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	return WriteJSON(cfgPath, dataDirConfig{
		Version: 1,
		DataDir: cleaned,
	})
}

// SamePath reports whether two filesystem paths refer to the same location.
func SamePath(a, b string) bool {
	if strings.TrimSpace(a) == "" || strings.TrimSpace(b) == "" {
		return false
	}
	ca := canonicalPath(a)
	cb := canonicalPath(b)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(ca, cb)
	}
	return ca == cb
}

// InspectDir checks whether dir exists, is a directory, and already contains
// recognizable Reva data files.
func InspectDir(dir string) DirStatus {
	trimmed := strings.TrimSpace(dir)
	if trimmed == "" {
		return DirStatus{}
	}
	info, err := os.Stat(trimmed)
	if err != nil {
		return DirStatus{}
	}
	if !info.IsDir() {
		return DirStatus{Exists: true, IsFile: true}
	}
	status := DirStatus{Exists: true, IsDir: true, Empty: true}
	entries, err := os.ReadDir(trimmed)
	if err != nil {
		return status
	}
	for _, entry := range entries {
		if entry.Name() == DataDirConfigFile {
			continue
		}
		status.Empty = false
		break
	}
	for _, name := range revaDataFiles {
		if fi, err := os.Stat(filepath.Join(trimmed, name)); err == nil && !fi.IsDir() {
			status.HasRevaData = true
			return status
		}
	}
	for _, name := range revaDataDirs {
		if subEntries, err := os.ReadDir(filepath.Join(trimmed, name)); err == nil && len(subEntries) > 0 {
			status.HasRevaData = true
			return status
		}
	}
	return status
}

// ValidateDataDirChange checks whether switching or migrating from srcDir to
// dstDir is valid and returns the cleaned absolute destination path.
func ValidateDataDirChange(srcDir, dstDir string) (string, error) {
	if IsEnvOverridden() {
		return "", ErrEnvOverride
	}
	trimmed := strings.TrimSpace(dstDir)
	if trimmed == "" {
		return "", ErrEmptyPath
	}
	if !filepath.IsAbs(trimmed) {
		return "", ErrNotAbsolute
	}
	cleaned := filepath.Clean(trimmed)
	if strings.TrimSpace(srcDir) != "" {
		if SamePath(srcDir, cleaned) {
			return "", ErrSameDir
		}
		if isSubPath(srcDir, cleaned) {
			return "", ErrNestedDir
		}
		if isSubPath(cleaned, srcDir) {
			return "", ErrParentDir
		}
	}
	if info, err := os.Stat(cleaned); err == nil && !info.IsDir() {
		return "", ErrNotDirectory
	}
	return cleaned, nil
}

// EnsureWritableDir creates dir if missing and verifies that files can be
// created and removed inside it.
func EnsureWritableDir(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	probe, err := os.CreateTemp(dir, ".reva-write-test.*.tmp")
	if err != nil {
		return err
	}
	name := probe.Name()
	closeErr := probe.Close()
	removeErr := os.Remove(name)
	return errors.Join(closeErr, removeErr)
}

// MigrateData copies Reva's data files and subdirectories from srcDir into
// dstDir using atomic writes. The bootstrap config file (data-dir.json),
// temporary files, and unrelated user files are never copied.
func MigrateData(srcDir, dstDir string) error {
	if strings.TrimSpace(srcDir) == "" || strings.TrimSpace(dstDir) == "" {
		return ErrEmptyPath
	}
	if SamePath(srcDir, dstDir) {
		return ErrSameDir
	}
	if isSubPath(srcDir, dstDir) {
		return ErrNestedDir
	}
	if isSubPath(dstDir, srcDir) {
		return ErrParentDir
	}
	if info, err := os.Stat(dstDir); err == nil && !info.IsDir() {
		return ErrNotDirectory
	}
	if err := EnsureWritableDir(dstDir); err != nil {
		return err
	}
	for _, name := range revaDataFiles {
		srcPath := filepath.Join(srcDir, name)
		info, err := os.Lstat(srcPath)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return err
		}
		if !info.Mode().IsRegular() {
			continue
		}
		if err := copyFileAtomic(srcPath, filepath.Join(dstDir, name)); err != nil {
			return err
		}
	}
	for _, dirName := range revaDataDirs {
		srcSub := filepath.Join(srcDir, dirName)
		info, err := os.Lstat(srcSub)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return err
		}
		if !info.IsDir() {
			continue
		}
		dstSub := filepath.Join(dstDir, dirName)
		if err := copyDirTree(srcSub, dstSub); err != nil {
			return err
		}
	}
	return nil
}

// RemoveOldData deletes only Reva's known data files and subdirectories from
// srcDir. It never deletes data-dir.json, unrelated files, or srcDir itself.
func RemoveOldData(srcDir string) error {
	if strings.TrimSpace(srcDir) == "" {
		return nil
	}
	var errs []error
	for _, name := range revaDataFiles {
		if err := os.Remove(filepath.Join(srcDir, name)); err != nil && !errors.Is(err, os.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	for _, dirName := range revaDataDirs {
		if err := os.RemoveAll(filepath.Join(srcDir, dirName)); err != nil && !errors.Is(err, os.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func copyDirTree(srcRoot, dstRoot string) error {
	if err := os.MkdirAll(dstRoot, 0o755); err != nil {
		return err
	}
	return filepath.WalkDir(srcRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(srcRoot, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		name := d.Name()
		if name == DataDirConfigFile || (strings.HasPrefix(name, ".") && strings.HasSuffix(name, ".tmp")) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		dstPath := filepath.Join(dstRoot, rel)
		if d.IsDir() {
			return os.MkdirAll(dstPath, 0o755)
		}
		if !d.Type().IsRegular() {
			return nil
		}
		return copyFileAtomic(path, dstPath)
	})
}

func copyFileAtomic(srcPath, dstPath string) error {
	data, err := os.ReadFile(srcPath)
	if err != nil {
		return err
	}
	return WriteFileAtomic(dstPath, data)
}

func canonicalPath(p string) string {
	abs, err := filepath.Abs(strings.TrimSpace(p))
	if err != nil {
		abs = filepath.Clean(strings.TrimSpace(p))
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		return filepath.Clean(resolved)
	}
	// Resolve symlinks on the nearest existing ancestor when the leaf does not exist yet.
	cur := abs
	var tail []string
	for {
		parent := filepath.Dir(cur)
		if parent == cur {
			return filepath.Clean(abs)
		}
		tail = append(tail, filepath.Base(cur))
		cur = parent
		if resolved, err := filepath.EvalSymlinks(cur); err == nil {
			parts := make([]string, 0, len(tail)+1)
			parts = append(parts, resolved)
			for i := len(tail) - 1; i >= 0; i-- {
				parts = append(parts, tail[i])
			}
			return filepath.Clean(filepath.Join(parts...))
		}
	}
}

func isSubPath(parent, child string) bool {
	cp := canonicalPath(parent)
	cc := canonicalPath(child)
	if runtime.GOOS == "windows" {
		cp = strings.ToLower(cp)
		cc = strings.ToLower(cc)
	}
	rel, err := filepath.Rel(cp, cc)
	if err != nil || rel == "." || rel == ".." {
		return false
	}
	return !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
