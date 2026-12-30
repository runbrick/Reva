package gui

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/runbrick/reva/internal/model"
)

// Issue #172: pm.collectionVariables.set in a script must be written back to the
// collection, like pm.environment.set and pm.globals.set already are.
func TestPreScriptCollectionVariablesSetIsWrittenBack(t *testing.T) {
	t.Setenv("REVA_HOME", t.TempDir())
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()

	h := newHarness(t)
	col, err := h.Svc.Collections.Create("集合变量")
	if err != nil {
		t.Fatal(err)
	}
	col.Variables = []model.KV{{Key: "existing", Value: "old"}}
	if err := h.Svc.Collections.Save(col); err != nil {
		t.Fatal(err)
	}

	req := model.NewRequest("")
	req.Name = "set collection vars"
	req.URL = srv.URL + "/ping"
	req.PreScript = `pm.collectionVariables.set("token", "abc"); pm.collectionVariables.set("existing", "new");`
	req, err = h.Svc.Collections.SaveRequest(col.ID, "", req)
	if err != nil {
		t.Fatal(err)
	}
	h.App.OpenRequest(req, col.ID)
	tab := h.App.Active()
	h.pump()
	h.click(h.App.S.Request.Send)
	h.waitFor("send with collection variable write-back", func() bool { return !tab.Sending && tab.Response != nil })

	updated, _ := h.Svc.Collections.Get(col.ID)
	got := map[string]string{}
	for _, kv := range updated.Variables {
		got[kv.Key] = kv.Value
	}
	if got["token"] != "abc" || got["existing"] != "new" {
		t.Fatalf("collection variables after pm.collectionVariables.set = %+v, want token=abc existing=new", updated.Variables)
	}
}
