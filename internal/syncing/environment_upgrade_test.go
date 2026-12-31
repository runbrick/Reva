package syncing

import (
	"testing"

	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/service"
	"github.com/runbrick/reva/internal/service/fake"
)

// oldSnapshot is a backup written while environments were global.
func oldSnapshot() Snapshot {
	settings := model.DefaultSettings()
	settings.ActiveEnvID = "prod"
	return Snapshot{
		Version:  1,
		Settings: settings,
		Collections: []model.Collection{
			{Version: model.SchemaVersion, ID: "plain", Name: "Plain"},
			{Version: model.SchemaVersion, ID: "limited", Name: "Limited", EnvironmentScope: &model.CollectionEnvironmentScope{VisibleIDs: []string{"dev"}}},
		},
		Environments: []model.Environment{
			{Version: model.SchemaVersion, ID: "dev", Name: "Dev"},
			{Version: model.SchemaVersion, ID: "prod", Name: "Prod"},
		},
	}
}

func checkUpgraded(t *testing.T, cols []model.Collection) {
	t.Helper()
	byID := map[string]*model.CollectionEnvironmentScope{}
	for _, col := range cols {
		byID[col.ID] = col.EnvironmentScope
	}
	if plain := byID["plain"]; plain == nil || len(plain.Local) != 2 || plain.ActiveID != "prod" {
		t.Fatalf("plain collection = %+v", plain)
	}
	if limited := byID["limited"]; limited == nil || len(limited.Local) != 1 || limited.Local[0].ID != "dev" || limited.ActiveID != "" {
		t.Fatalf("limited collection = %+v", limited)
	}
}

func TestOpenUpgradesBackupWithGlobalEnvironments(t *testing.T) {
	data, err := Seal(oldSnapshot(), "password123")
	if err != nil {
		t.Fatal(err)
	}
	got, err := Open(data, "password123")
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Environments) != 0 {
		t.Fatalf("global environments remain: %+v", got.Environments)
	}
	checkUpgraded(t, got.Collections)
}

func TestApplyUpgradesGlobalEnvironments(t *testing.T) {
	var svc service.Services = fake.New()
	old := oldSnapshot()
	if err := Apply(svc, old); err != nil {
		t.Fatal(err)
	}
	checkUpgraded(t, svc.Collections.List())
	if old.Collections[0].EnvironmentScope != nil {
		t.Fatal("Apply mutated the caller's collections")
	}
}
