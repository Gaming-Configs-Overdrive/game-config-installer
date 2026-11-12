package manifest

import "testing"

func TestLoadTestdata(t *testing.T) {
	m, err := Load("../../testdata/game.yml")
	if err != nil {
		t.Fatal(err)
	}
	if m.Stores.Steam.AppID != 1091500 || m.Stores.Epic.AppName != "Ginger" || len(m.FilesFor("default")) != 5 || len(m.FilesFor("performance")) != 6 {
		t.Fatalf("unexpected manifest: %+v", m)
	}
	if _, err := m.SrcPath(m.Files[0], "default"); err != nil {
		t.Fatal(err)
	}
}

func TestValidateRules(t *testing.T) {
	base := func() *Manifest {
		return &Manifest{Schema: 1, ID: "x", Name: "X", Variants: []string{"a"}, Files: []File{{Src: "c/{variant}.ini", Target: "{GAME_DIR}/a.ini", Format: "ini", Strategy: "merge"}}}
	}
	if err := base().Validate(); err != nil {
		t.Fatal(err)
	}
	cases := map[string]func(m *Manifest){
		"schema":          func(m *Manifest) { m.Schema = 2 },
		"src abs":         func(m *Manifest) { m.Files[0].Src = "/etc/passwd" },
		"src dotdot":      func(m *Manifest) { m.Files[0].Src = "a/../../b" },
		"src var":         func(m *Manifest) { m.Files[0].Src = "{GAME_DIR}/x" },
		"target var":      func(m *Manifest) { m.Files[0].Target = "{HOME}/x" },
		"target abs":      func(m *Manifest) { m.Files[0].Target = "C:/x" },
		"target dotdot":   func(m *Manifest) { m.Files[0].Target = `{DOCUMENTS}\..\x` },
		"opaque merge":    func(m *Manifest) { m.Files[0].Format = "opaque" },
		"registry target": func(m *Manifest) { m.Files[0].Format, m.Files[0].Target = "registry", "HKLM/Software/x" },
		"ban online":      func(m *Manifest) { m.Online, m.Files[0].OnlineRisk = true, "ban-reported" },
		"variant":         func(m *Manifest) { m.Files[0].Variants = []string{"zzz"} },
	}
	for name, mut := range cases {
		m := base()
		mut(m)
		if err := m.Validate(); err == nil {
			t.Errorf("%s: want error", name)
		}
	}
	if !Within(`/a/b`, `/a/b/c`) || Within(`/a/b`, `/a/bc`) || Within(`/a/b`, `/a`) {
		t.Error("Within")
	}
}
