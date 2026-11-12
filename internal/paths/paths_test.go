package paths

import (
	"path/filepath"
	"testing"

	"github.com/Gaming-Configs-Overdrive/game-config-installer/internal/detect"
)

func TestResolve(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv(OverrideEnv, filepath.Join(tmp, "o"))
	rt, err := Build(&detect.Result{Store: "xbox", GameDir: filepath.Join(tmp, "game")})
	if err != nil {
		t.Fatal(err)
	}
	p, err := rt.Resolve("{LOCALAPPDATA}/X/Saved/Config/{UE_PLATFORM}/Engine.ini")
	if err != nil || p != filepath.Join(tmp, "o", "LOCALAPPDATA", "X", "Saved", "Config", "WinGDK", "Engine.ini") {
		t.Fatalf("%q %v", p, err)
	}
	for _, bad := range []string{
		"{GAME_DIR}/../evil.ini",
		"{GAME_DIR}/a/../../evil.ini",
		"{GAME_DIR}",
		"C:/x/{GAME_DIR}",
		"{UE_PLATFORM}/x",
		"{NOPE}/x",
	} {
		if p, err := rt.Resolve(bad); err == nil {
			t.Errorf("Resolve(%q) = %q, want error", bad, p)
		}
	}
}

func TestProtonMapping(t *testing.T) {
	t.Setenv(OverrideEnv, "")
	if _, err := knownFolders(); err == nil {
		t.Skip("Windows uses known folders")
	}
	rt, _ := Build(&detect.Result{Store: "steam", GameDir: "/g", CompatPfx: "/lib/steamapps/compatdata/1/pfx"})
	p, err := rt.Resolve("{SAVED_GAMES}/CD Projekt Red/x.json")
	if err != nil || p != "/lib/steamapps/compatdata/1/pfx/drive_c/users/steamuser/Saved Games/CD Projekt Red/x.json" {
		t.Fatalf("%q %v", p, err)
	}
}
