package syncing

import (
	"testing"
	"time"

	"github.com/runbrick/reva/internal/model"
)

func TestMergePreservesEnvironmentScopeAndEditedSubtree(t *testing.T) {
	baseCol := model.Collection{
		Version: model.SchemaVersion,
		ID:      "c1",
		Name:    "API",
		EnvironmentScope: &model.CollectionEnvironmentScope{
			ActiveID: "env-a",
		},
		Items: []model.Item{{
			ID:   "folder-1",
			Type: model.ItemFolder,
			Name: "Auth",
			Items: []model.Item{{
				ID:      "req-1",
				Type:    model.ItemRequest,
				Name:    "Login",
				Request: &model.Request{ID: "req-1", Name: "Login", Method: model.MethodPost, URL: "https://a.test/login"},
			}},
		}},
	}
	localCol := baseCol
	localCol.EnvironmentScope = &model.CollectionEnvironmentScope{ActiveID: "env-local"}
	editedReq := *baseCol.Items[0].Items[0].Request
	editedReq.URL = "https://a.test/v2/login"
	localCol.Items = []model.Item{{
		ID:   "folder-1",
		Type: model.ItemFolder,
		Name: "Auth",
		Items: []model.Item{{
			ID:      "req-1",
			Type:    model.ItemRequest,
			Name:    "Login",
			Request: &editedReq,
		}},
	}}
	remoteCol := baseCol
	remoteCol.Items = nil // remote deleted folder-1

	merged := Merge(
		Snapshot{Version: model.SchemaVersion, Collections: []model.Collection{baseCol}},
		Snapshot{Version: model.SchemaVersion, Collections: []model.Collection{localCol}},
		Snapshot{Version: model.SchemaVersion, Collections: []model.Collection{remoteCol}},
		time.Now(),
	)
	if len(merged.Collections) != 1 {
		t.Fatalf("merged collections = %d", len(merged.Collections))
	}
	col := merged.Collections[0]
	if col.EnvironmentScope == nil || col.EnvironmentScope.ActiveID != "env-local" {
		t.Fatalf("EnvironmentScope lost: %+v", col.EnvironmentScope)
	}
	if len(col.Items) != 1 || len(col.Items[0].Items) != 1 || col.Items[0].Items[0].Request.URL != "https://a.test/v2/login" {
		t.Fatalf("edited child inside remotely deleted folder was lost: %+v", col.Items)
	}
}

func TestMergeAppliesCollectionScriptChanges(t *testing.T) {
	base := model.Collection{Version: model.SchemaVersion, ID: "c1", Name: "API", PreScript: "old-pre", TestScript: "old-test"}
	local := base
	local.PreScript = "local-pre"
	merged := Merge(
		Snapshot{Version: model.SchemaVersion, Collections: []model.Collection{base}},
		Snapshot{Version: model.SchemaVersion, Collections: []model.Collection{local}},
		Snapshot{Version: model.SchemaVersion, Collections: []model.Collection{base}},
		time.Now(),
	)
	if len(merged.Collections) != 1 || merged.Collections[0].PreScript != "local-pre" || merged.Collections[0].TestScript != "old-test" {
		t.Fatalf("local collection script edit lost: %+v", merged.Collections)
	}
	remote := base
	remote.TestScript = "remote-test"
	merged = Merge(
		Snapshot{Version: model.SchemaVersion, Collections: []model.Collection{base}},
		Snapshot{Version: model.SchemaVersion, Collections: []model.Collection{base}},
		Snapshot{Version: model.SchemaVersion, Collections: []model.Collection{remote}},
		time.Now(),
	)
	if len(merged.Collections) != 1 || merged.Collections[0].TestScript != "remote-test" || merged.Collections[0].PreScript != "old-pre" {
		t.Fatalf("remote collection script edit lost: %+v", merged.Collections)
	}
}
