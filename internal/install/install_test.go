package install

import (
	"bufio"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Gaming-Configs-Overdrive/game-config-installer/internal/detect"
	"github.com/Gaming-Configs-Overdrive/game-config-installer/internal/manifest"
	"github.com/Gaming-Configs-Overdrive/game-config-installer/internal/paths"
)

// A failing write must roll back everything written before it.
func TestApplyRollsBackOnFailure(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv(paths.OverrideEnv, filepath.Join(tmp, "o"))
	m, err := manifest.Load("../../testdata/game.yml")
	if err != nil {
		t.Fatal(err)
	}
	game := filepath.Join(tmp, "game")
	ini := filepath.Join(game, "engine", "config", "platform", "pc", "user.ini")
	os.MkdirAll(filepath.Dir(ini), 0o755)
	os.WriteFile(ini, []byte("[Rendering]\nMotionBlur=1\n"), 0o644)

	r := &detect.Result{Store: "manual", GameDir: game}
	roots, _ := paths.Build(r)
	sd, _ := paths.StateDir(m.ID)
	s := &Session{M: m, R: r, Roots: roots, StateDir: sd, Yes: true, In: bufio.NewReader(strings.NewReader("")), Out: io.Discard}
	acts, err := s.Plan("default")
	if err != nil {
		t.Fatal(err)
	}
	// Sabotage the second target: a directory where the JSON file should go.
	if err := os.MkdirAll(acts[1].Target, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := s.Apply("default", acts); err == nil {
		t.Fatal("want error")
	}
	if b, _ := os.ReadFile(ini); string(b) != "[Rendering]\nMotionBlur=1\n" {
		t.Errorf("user.ini not rolled back: %q", b)
	}
	st, _ := s.LoadState()
	if len(st.Installs) != 0 {
		t.Errorf("state keeps %d install(s) after rollback", len(st.Installs))
	}
}

func TestInLayout(t *testing.T) {
	l := []string{"r6/", "bin/x64/plugins"}
	for rel, want := range map[string]bool{"r6/a.yaml": true, "R6/x/y": true, "r6x/a": false, "bin/x64/plugins/a.dll": true, "bin/x64/a.dll": false, "r6": true} {
		if got := inLayout(rel, l); got != want {
			t.Errorf("inLayout(%q) = %v", rel, got)
		}
	}
}
