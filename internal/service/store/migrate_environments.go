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
		cols := make([]model.Collection, 0, len(s.collections))
		for _, col := range s.collections {
			cols = append(cols, col)
		}
		slices.SortFunc(cols, func(a, b model.Collection) int { return strings.Compare(a.ID, b.ID) })
		name := "已迁移的环境"
		if s.settings.Language == "en" {
			name = "Migrated environments"
		}
		for _, col := range model.MoveGlobalEnvironments(cols, envs, s.settings.ActiveEnvID, name) {
			if err := storage.WriteJSON(filepath.Join(s.dir, "collections", col.ID+".json"), col); err != nil {
				s.loadErrors = append(s.loadErrors, fmt.Errorf("migrate environments: %w", err))
				return nil
			}
			s.collections[col.ID] = col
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
