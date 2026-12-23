package runner

import "testing"

func TestReplayCommand(t *testing.T) {
	minimal := ReplayOptions{CollectionID: "orders"}
	if got := minimal.Command(false); got != "reva-run --collection orders" {
		t.Fatalf("unexpected default command: %q", got)
	}
	custom := ReplayOptions{
		CollectionID: "orders", FolderID: "folder's $scope", EnvironmentID: "测试环境",
		CustomDataDir: true, HasDataFile: true, StopOnFailure: true, UseCookieSession: true,
	}
	for _, tc := range []struct {
		powerShell bool
		folder     string
	}{
		{false, `'folder'"'"'s $scope'`},
		{true, `'folder''s $scope'`},
	} {
		want := "reva-run --collection orders --folder " + tc.folder + " --environment '测试环境'" +
			" --data-dir '<DATA_DIR>' --data-file '<DATA_FILE>' --stop-on-failure --cookie-session"
		if got := custom.Command(tc.powerShell); got != want {
			t.Fatalf("command = %q, want %q", got, want)
		}
	}
	for _, id := range []string{"../private", `C:\private`, "line\nbreak", "CON.log", "hidden\u202Etext"} {
		if got := (ReplayOptions{CollectionID: "orders", FolderID: id}).Command(false); got != "" {
			t.Fatalf("invalid selection produced a command: %q", got)
		}
	}
}
