package script

import (
	"reflect"
	"testing"

	"github.com/runbrick/reva/internal/model"
	"github.com/runbrick/reva/internal/vars"
)

func TestPMGlobalsAliasesCollectionVariables(t *testing.T) {
	req := model.NewRequest("alias")
	scopes := &Scopes{Collection: []model.KV{{Key: "host", Value: "col"}}}
	out := RunPreWithOptions(`
		pm.expect(pm.globals.get("host")).to.equal("col");
		pm.globals.set("token", "t");
		pm.expect(pm.collectionVariables.get("token")).to.equal("t");
		pm.globals.clear();
		pm.expect(pm.collectionVariables.get("host")).to.equal("col");
		pm.expect(pm.globals.toObject().token).to.equal("t");
	`, &req, nil, 0, RunOptions{Scopes: scopes})
	if out.Err != nil {
		t.Fatal(out.Err)
	}
	if want := []VarMutation{{Key: "token", Value: "t"}}; !reflect.DeepEqual(out.CollectionMutations, want) || len(out.EnvMutations) != 0 {
		t.Fatalf("collection = %+v, environment = %+v", out.CollectionMutations, out.EnvMutations)
	}
	if got, _ := vars.Lookup(scopes.Collection, "token"); got != "t" || len(scopes.Environment) != 0 {
		t.Fatalf("scopes = %+v", scopes)
	}
}
