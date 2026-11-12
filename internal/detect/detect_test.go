package detect

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Gaming-Configs-Overdrive/game-config-installer/internal/manifest"
)

func write(t *testing.T, p, s string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func testManifest() *manifest.Manifest {
	m := &manifest.Manifest{Detect: manifest.Detect{Exe: "bin/x64/Game.exe"}}
	m.Stores.Steam = &struct {
		AppID int `yaml:"appid"`
	}{AppID: 1091500}
	m.Stores.Epic = &struct {
		AppName       string `yaml:"appName"`
		CatalogItemID string `yaml:"catalogItemId"`
	}{AppName: "Ginger", CatalogItemID: "5beededaad9743df90e8f07d92df153f"}
	return m
}

func TestFindSteamSecondLibrary(t *testing.T) {
	tmp := t.TempDir()
	root := filepath.Join(tmp, "Steam")
	lib := filepath.Join(tmp, "Lib2")
	write(t, filepath.Join(root, "steamapps", "libraryfolders.vdf"),
		`"libraryfolders" { "0" { "path" "`+strings.ReplaceAll(root, `\`, `\\`)+`" } "1" { "path" "`+strings.ReplaceAll(lib, `\`, `\\`)+`" } }`)
	write(t, filepath.Join(lib, "steamapps", "appmanifest_1091500.acf"),
		`"AppState" { "appid" "1091500" "installdir" "Cyberpunk 2077" "buildid" "424242" }`)
	write(t, filepath.Join(lib, "steamapps", "common", "Cyberpunk 2077", "bin", "x64", "Game.exe"), "")
	write(t, filepath.Join(root, "userdata", "111", "config", "localconfig.vdf"), "")
	write(t, filepath.Join(root, "userdata", "222", "config", "localconfig.vdf"), "")
	old := time.Now().Add(-time.Hour)
	_ = os.Chtimes(filepath.Join(root, "userdata", "111", "config", "localconfig.vdf"), old, old)

	steamRoots = func() []string { return []string{root} }
	epicManifestDir = func() string { return "" }
	defer func() { steamRoots, epicManifestDir = platformSteamRoots, platformEpicManifestDir }()

	r, err := Find(testManifest(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if r.Store != "steam" || r.BuildID != "424242" || !strings.HasSuffix(r.GameDir, "Cyberpunk 2077") {
		t.Fatalf("%+v", r)
	}
	if filepath.Base(r.SteamUser) != "222" {
		t.Errorf("SteamUser = %q (%s)", r.SteamUser, r.SteamUserErr)
	}
	r, _ = Find(testManifest(), Options{SteamUser: "111"})
	if filepath.Base(r.SteamUser) != "111" {
		t.Errorf("--steam-user ignored: %q", r.SteamUser)
	}
}

func TestFindEpicAndMissingExe(t *testing.T) {
	tmp := t.TempDir()
	game := filepath.Join(tmp, "Cyberpunk 2077")
	write(t, filepath.Join(tmp, "m", "a.item"), `{"AppName":"Other","InstallLocation":"x"}`)
	write(t, filepath.Join(tmp, "m", "b.item"), `{"AppName":"ginger","InstallLocation":"`+strings.ReplaceAll(game, `\`, `\\`)+`"}`)
	steamRoots = func() []string { return nil }
	epicManifestDir = func() string { return filepath.Join(tmp, "m") }
	defer func() { steamRoots, epicManifestDir = platformSteamRoots, platformEpicManifestDir }()

	if _, err := Find(testManifest(), Options{}); err == nil {
		t.Fatal("exe missing: want error")
	}
	write(t, filepath.Join(game, "bin", "x64", "Game.exe"), "")
	r, err := Find(testManifest(), Options{})
	if err != nil || r.Store != "epic" || r.GameDir != game {
		t.Fatalf("%+v %v", r, err)
	}
	if _, err := Find(testManifest(), Options{GameDir: tmp}); err == nil {
		t.Error("--game-dir without exe: want error")
	}
}
