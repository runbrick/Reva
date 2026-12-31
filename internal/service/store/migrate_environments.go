package store

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/storage"
)

const (
	legacyEnvironmentsDir   = "environments"
	migratedEnvironmentsDir = "environments.migrated"
)

// migrateEnvironments moves global environments into the collections that used
// them. The original files are kept by renaming their directory. A failed write
// leaves the directory in place, so the next Open retries.
func (s *Store) migrateEnvironments() error {
	dir := filepath.Join(s.dir, legacyEnvironmentsDir)
	if _, err := os.Stat(dir); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	var envs []model.Environment
	if err := s.loadObjects(legacyEnvironmentsDir, func(path string) error {
		var env model.Environment
		if err := storage.ReadJSON(path, &env); err != nil {
			return err
		}
		if err := validateID(env.ID); err != nil {
			return err
		}
		if err := validateName(env.Name); err != nil {
			return err
		}
		if filepath.Base(path) != env.ID+".json" {
			return errors.New("environment ID does not match filename")
		}
		envs = append(envs, env)
		return nil
	}); err != nil {
		return err
	}
	if len(envs) > 0 {
		if !s.writeMigrated(model.MoveGlobalEnvironments(s.collectionsByID(), envs, s.settings.ActiveEnvID, s.migratedName())) {
			return nil
		}
	}
	target := filepath.Join(s.dir, migratedEnvironmentsDir)
	if _, err := os.Stat(target); err == nil {
		target += "-" + storage.NewID()
	}
	if err := os.Rename(dir, target); err != nil {
		s.loadErrors = append(s.loadErrors, fmt.Errorf("migrate environments: %w", err))
	}
	return nil
}

const (
	legacyGlobalsFile   = "globals.json"
	migratedGlobalsFile = "globals.json.migrated"
)

// migrateGlobalVariables moves global variables into every collection, keeping
// the original file under a new name. A failed write leaves it for a retry.
func (s *Store) migrateGlobalVariables() {
	path := filepath.Join(s.dir, legacyGlobalsFile)
	var data struct {
		Variables []model.KV `json:"variables"`
	}
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) || !s.read(legacyGlobalsFile, &data) {
		return
	}
	if len(data.Variables) > 0 && !s.writeMigrated(model.MoveGlobalVariables(s.collectionsByID(), data.Variables, s.migratedName())) {
		return
	}
	target := filepath.Join(s.dir, migratedGlobalsFile)
	if _, err := os.Stat(target); err == nil {
		target += "-" + storage.NewID()
	}
	if err := os.Rename(path, target); err != nil {
		s.loadErrors = append(s.loadErrors, fmt.Errorf("migrate global variables: %w", err))
	}
}

func (s *Store) collectionsByID() []model.Collection {
	cols := make([]model.Collection, 0, len(s.collections))
	for _, col := range s.collections {
		cols = append(cols, col)
	}
	slices.SortFunc(cols, func(a, b model.Collection) int { return strings.Compare(a.ID, b.ID) })
	return cols
}

func (s *Store) migratedName() string {
	if s.settings.Language == "en" {
		return "Migrated environments"
	}
	return "已迁移的环境"
}

func (s *Store) writeMigrated(cols []model.Collection) bool {
	for _, col := range cols {
		if err := storage.WriteJSON(filepath.Join(s.dir, "collections", col.ID+".json"), col); err != nil {
			s.loadErrors = append(s.loadErrors, fmt.Errorf("migrate to collection: %w", err))
			return false
		}
		s.collections[col.ID] = col
	}
	return true
}
