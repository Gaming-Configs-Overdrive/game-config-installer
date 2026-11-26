package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Gaming-Configs-Overdrive/game-config-installer/internal/paths"
)

func put(t *testing.T, p, s string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(p, mode); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func gco(t *testing.T, want int, args ...string) string {
	t.Helper()
	var out, errOut bytes.Buffer
	if code := run(args, strings.NewReader(""), &out, &errOut); code != want {
		t.Fatalf("gco-install %v: exit %d, want %d\nstdout:\n%s\nstderr:\n%s", args, code, want, out.String(), errOut.String())
	}
	return out.String() + errOut.String()
}

func TestEndToEnd(t *testing.T) {
	tmp := t.TempDir()
	override := filepath.Join(tmp, "roots")
	t.Setenv(paths.OverrideEnv, override)
	game := filepath.Join(tmp, "game")
	manifest, _ := filepath.Abs("../../testdata/game.yml")
	base := []string{"--manifest", manifest, "--game-dir", game, "--store", "epic"}

	put(t, filepath.Join(game, "bin", "x64", "Cyberpunk2077.exe"), "", 0o644)
	userIni := filepath.Join(game, "engine", "config", "platform", "pc", "user.ini")
	iniOrig := "; mine\r\n[Rendering]\r\nMotionBlur=1\r\nKeep=1\r\n"
	put(t, userIni, iniOrig, 0o644)
	settings := filepath.Join(override, "LOCALAPPDATA", "CD Projekt Red", "Cyberpunk 2077", "UserSettings.json")
	jsonOrig := "{\n  \"version\": 3,\n  \"data\": [\n    {\n      \"group_name\": \"/graphics/basic\",\n      \"options\": [\n        {\n          \"name\": \"VSync\",\n          \"value\": true\n        },\n        {\n          \"name\": \"FPS\",\n          \"value\": 60\n        }\n      ]\n    }\n  ]\n}\n"
	put(t, settings, jsonOrig, 0o444) // read-only before install
	xmlPath := filepath.Join(override, "SAVED_GAMES", "Example Game", "settings.xml")
	xmlOrig := "<Settings>\n  <Graphics VSync=\"1\" Quality=\"High\"/>\n</Settings>\n"
	put(t, xmlPath, xmlOrig, 0o644)
	autoexec := filepath.Join(override, "DOCUMENTS", "Example Game", "autoexec.cfg")
	readme := filepath.Join(game, "GCO-README.txt")
	modFile := filepath.Join(game, "r6", "tweaks", "gco.yaml")

	// detect + dry run change nothing
	if out := gco(t, 0, append([]string{"detect"}, base...)...); !strings.Contains(out, "{DOCUMENTS} = "+filepath.Join(override, "DOCUMENTS")) {
		t.Errorf("detect output:\n%s", out)
	}
	out := gco(t, 0, append([]string{"install", "--dry-run", "--variant", "default"}, base...)...)
	for _, want := range []string{"[modify     ] ini", "[new        ] kv", "cloud-synced", "Cyber Engine Tweaks", "--launcher-skip", "Dry run"} {
		if !strings.Contains(out, want) {
			t.Errorf("dry-run output lacks %q:\n%s", want, out)
		}
	}
	if _, err := os.Stat(autoexec); err == nil {
		t.Fatal("dry run wrote files")
	}
	// without --yes and no input: aborted
	gco(t, exitAborted, append([]string{"install", "--variant", "default"}, base...)...)

	gco(t, 0, append([]string{"install", "--yes", "--variant", "default"}, base...)...)
	if got := read(t, userIni); got != "; mine\r\n[Rendering]\r\nMotionBlur=0\r\nKeep=1\r\n\r\n[Engine]\r\n+Paths=gco\r\n" {
		t.Errorf("user.ini = %q", got)
	}
	if got := read(t, settings); !strings.Contains(got, "\"value\": false") || !strings.Contains(got, "\"FPS\"") {
		t.Errorf("UserSettings.json = %s", got)
	}
	if fi, _ := os.Stat(settings); fi.Mode().Perm()&0o200 != 0 {
		t.Error("UserSettings.json should be read-only")
	}
	if got := read(t, xmlPath); got != "<Settings>\n  <Graphics VSync=\"0\" Quality=\"High\" />\n</Settings>\n" {
		t.Errorf("settings.xml = %q", got)
	}
	if got := read(t, autoexec); got != "fps_max 144\nseta r_motionblur 0\n" {
		t.Errorf("autoexec = %q", got)
	}
	read(t, readme)
	read(t, modFile)

	if out := gco(t, 0, append([]string{"install", "--yes", "--variant", "default"}, base...)...); !strings.Contains(out, "Nothing to do") {
		t.Errorf("second install not idempotent:\n%s", out)
	}
	out = gco(t, 0, append([]string{"status"}, base...)...)
	if !strings.Contains(out, `variant "default"`) || strings.Contains(out, "changed since install") {
		t.Errorf("status:\n%s", out)
	}
	put(t, xmlPath, "<Settings/>\n", 0o644)
	if out := gco(t, 0, append([]string{"status"}, base...)...); !strings.Contains(out, "[changed since install] "+xmlPath) {
		t.Errorf("status after edit:\n%s", out)
	}

	gco(t, 0, append([]string{"restore", "--yes"}, base...)...)
	if got := read(t, userIni); got != iniOrig {
		t.Errorf("restored user.ini = %q", got)
	}
	if got := read(t, settings); got != jsonOrig {
		t.Errorf("restored json = %q", got)
	}
	if fi, _ := os.Stat(settings); fi.Mode().Perm()&0o200 != 0 {
		t.Error("UserSettings.json read-only flag not restored")
	}
	if got := read(t, xmlPath); got != xmlOrig {
		t.Errorf("restored xml = %q", got)
	}
	for _, p := range []string{autoexec, filepath.Dir(autoexec), readme, modFile, filepath.Join(game, "r6")} {
		if _, err := os.Stat(p); err == nil {
			t.Errorf("%s should be removed by restore", p)
		}
	}
	gco(t, exitError, append([]string{"restore", "--yes"}, base...)...)
	_ = os.Chmod(settings, 0o644) // let TempDir cleanup succeed
}

func TestRejectsTraversalAndUsage(t *testing.T) {
	tmp := t.TempDir()
	m := filepath.Join(tmp, "game.yml")
	put(t, m, "schema: 1\nid: x\nname: X\nonline: false\nfiles:\n  - { src: a.ini, target: \"{GAME_DIR}/../evil.ini\", format: ini, strategy: merge }\n", 0o644)
	if out := gco(t, exitError, "detect", "--manifest", m); !strings.Contains(out, "..") {
		t.Errorf("traversal output: %s", out)
	}
	put(t, m, "schema: 1\nid: x\nname: X\nonline: false\nfiles:\n  - { src: ../a.ini, target: \"{GAME_DIR}/a.ini\", format: ini, strategy: merge }\n", 0o644)
	gco(t, exitError, "detect", "--manifest", m)
	put(t, m, "schema: 1\nid: x\nname: X\nonline: false\nfiles: []\nunknown: 1\n", 0o644)
	gco(t, exitError, "detect", "--manifest", m)
	gco(t, exitUsage, "bogus")
	gco(t, exitUsage, "--store", "origin")
	put(t, m, "schema: 1\nid: x\nname: X\nonline: false\nstores: { steam: { appid: 1 } }\nfiles: []\n", 0o644)
	t.Setenv(paths.OverrideEnv, filepath.Join(tmp, "o"))
	gco(t, exitNotFound, "install", "--manifest", m, "--store", "gog", "--yes")
}

func TestInstallStagedMods(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv(paths.OverrideEnv, filepath.Join(tmp, "roots"))
	game := filepath.Join(tmp, "game")
	put(t, filepath.Join(game, "game.exe"), "", 0o644)
	manifest := filepath.Join(tmp, "game.yml")
	put(t, manifest, `schema: 1
id: staged-game
name: Staged Game
online: false
detect: {exe: game.exe}
files: []
mods:
  layout: [mods]
  items:
    - id: core
      name: Core
      source: {type: url, url: "https://example.com/core"}
      license: upstream
      distribute: link
    - id: addon
      name: Addon
      source: {type: url, url: "https://example.com/addon"}
      license: upstream
      distribute: link
      optional: true
`, 0o644)
	payloads := filepath.Join(tmp, "payloads")
	base := []string{"--game-dir", game, "--manifest", manifest}
	staged := append(append([]string{}, base...), "--mod-payloads", payloads)
	target := filepath.Join(game, "mods", "core.dll")
	put(t, target, "original", 0o644)
	put(t, filepath.Join(payloads, "core", "mods", "core.dll"), "replacement", 0o644)

	out := gco(t, exitOK, append([]string{"install", "--dry-run"}, base...)...)
	if !strings.Contains(out, "https://example.com/core") {
		t.Fatalf("missing upstream link:\n%s", out)
	}
	out = gco(t, exitOK, append([]string{"install", "--dry-run"}, staged...)...)
	if !strings.Contains(out, target) || strings.Contains(out, "https://example.com/core") {
		t.Fatalf("staged mod should appear in the plan only as files:\n%s", out)
	}
	if got := read(t, target); got != "original" {
		t.Fatalf("dry run replaced target: %q", got)
	}
	gco(t, exitOK, append([]string{"install", "--yes"}, staged...)...)
	if got := read(t, target); got != "replacement" {
		t.Fatalf("installed contents = %q", got)
	}
	gco(t, exitOK, append([]string{"restore", "--yes"}, base...)...)
	if got := read(t, target); got != "original" {
		t.Fatalf("restored contents = %q", got)
	}

	bad := filepath.Join(payloads, "addon", "outside.txt")
	put(t, bad, "outside", 0o644)
	out = gco(t, exitError, append([]string{"install", "--yes"}, staged...)...)
	if !strings.Contains(out, "outside mods.layout") || read(t, target) != "original" {
		t.Fatalf("out-of-layout payload was not rejected safely:\n%s", out)
	}
	if err := os.Remove(bad); err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(payloads, "addon", "mods", "core.dll"), "duplicate", 0o644)
	out = gco(t, exitError, append([]string{"install", "--yes"}, staged...)...)
	if !strings.Contains(out, "duplicate mod target") || read(t, target) != "original" {
		t.Fatalf("colliding payload was not rejected safely:\n%s", out)
	}
	if err := os.Remove(filepath.Join(payloads, "core", "mods", "core.dll")); err != nil {
		t.Fatal(err)
	}
	out = gco(t, exitError, append([]string{"install", "--dry-run"}, staged...)...)
	if !strings.Contains(out, "core") || !strings.Contains(out, "no files") {
		t.Fatalf("empty required package was not rejected:\n%s", out)
	}
}
