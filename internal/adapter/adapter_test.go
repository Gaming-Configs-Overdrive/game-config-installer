package adapter

import (
	"bytes"
	"testing"
)

func eq(t *testing.T, name, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("%s:\n--- got ---\n%s\n--- want ---\n%s", name, got, want)
	}
}

func TestMergeINI(t *testing.T) {
	orig := "; header\n[/Script/Engine.RendererSettings]\nr.MotionBlur=1\n; keep\nR.Fog = 1\n\n[Core.System]\n+Paths=../a\n"
	patch := "[/script/engine.renderersettings]\nr.fog=0\nr.New=5\n[Core.System]\n+Paths=../b\n+Paths=../a\n[New]\nx=1\n"
	got, err := MergeINI(orig, patch)
	if err != nil {
		t.Fatal(err)
	}
	want := "; header\n[/Script/Engine.RendererSettings]\nr.MotionBlur=1\n; keep\nR.Fog =0\nr.New=5\n\n[Core.System]\n+Paths=../a\n+Paths=../b\n\n[New]\nx=1\n"
	eq(t, "ini", got, want)
	again, _ := MergeINI(got, patch)
	eq(t, "ini idempotent", again, got)
}

func TestMergeJSON(t *testing.T) {
	orig := `{
    "version": 3,
    "data": [
        {
            "group_name": "/graphics/basic",
            "options": [
                { "name": "VSync", "type": "Bool", "value": true },
                { "name": "FPS", "type": "Int", "value": 60 }
            ]
        },
        { "group_name": "/audio", "options": [] }
    ],
    "list": [1, 2]
}
`
	patch := `{"data":[{"group_name":"/graphics/basic","options":[{"name":"VSync","value":false},{"name":"New","value":1}]}],"list":[3],"extra":{"a":"<b>"}}`
	got, err := MergeJSON(orig, patch)
	if err != nil {
		t.Fatal(err)
	}
	want := `{
    "version": 3,
    "data": [
        {
            "group_name": "/graphics/basic",
            "options": [
                {
                    "name": "VSync",
                    "type": "Bool",
                    "value": false
                },
                {
                    "name": "FPS",
                    "type": "Int",
                    "value": 60
                },
                {
                    "name": "New",
                    "value": 1
                }
            ]
        },
        {
            "group_name": "/audio",
            "options": []
        }
    ],
    "list": [
        3
    ],
    "extra": {
        "a": "<b>"
    }
}
`
	eq(t, "json", got, want)
	if _, err := MergeJSON("{bad", patch); err == nil {
		t.Error("want error for invalid target")
	}
}

func TestMergeKV(t *testing.T) {
	orig := "// apex\nfps_max 0\nMAT_QUEUE_MODE \"2\"\nseta r_x \"1\" // c\nbind \"F\" \"+use\"\nbind \"G\" \"+x\"\n"
	patch := "fps_max \"190\"\nmat_queue_mode 1\nseta r_x 0\nbind \"g\" \"+y\"\nnew_cvar \"a b\"\n"
	got, _ := MergeKV(orig, patch)
	want := "// apex\nfps_max 190\nMAT_QUEUE_MODE \"1\"\nseta r_x \"0\" // c\nbind \"F\" \"+use\"\nbind \"G\" \"+y\"\nnew_cvar \"a b\"\n"
	eq(t, "kv", got, want)

	braced := "\"VideoConfig\"\n{\n\t\"setting.a\"\t\t\"1\"\n}\n"
	got, _ = MergeKV(braced, "\"setting.a\" \"2\"\n\"setting.b\" \"3\"\n")
	eq(t, "kv braced", got, "\"VideoConfig\"\n{\n\t\"setting.a\"\t\t\"2\"\n\t\"setting.b\" \"3\"\n}\n")
}

func TestMergeXML(t *testing.T) {
	orig := `<?xml version="1.0" encoding="utf-16"?>
<!-- keep -->
<Settings>
  <Graphics Quality="High" VSync="1"/>
  <Audio Volume="5">text</Audio>
</Settings>
`
	patch := `<Settings><Graphics VSync="0" Fps="144"/><Missing a="1"/></Settings>`
	got, err := MergeXML(orig, patch)
	if err != nil {
		t.Fatal(err)
	}
	want := `<?xml version="1.0" encoding="utf-16"?>
<!-- keep -->
<Settings>
  <Graphics Quality="High" VSync="0" Fps="144" />
  <Audio Volume="5">text</Audio>
</Settings>
`
	eq(t, "xml", got, want)
}

func TestEncodingRoundTrip(t *testing.T) {
	for _, enc := range []string{"utf8", "utf8-bom", "utf16le-bom"} {
		for _, crlf := range []bool{false, true} {
			tx := Text{Encoding: enc, CRLF: crlf}
			b := Encode("[A]\nk=ä\n", tx)
			s, got, err := Decode(b)
			if err != nil || s != "[A]\nk=ä\n" || got.Encoding != enc || got.CRLF != crlf {
				t.Errorf("%s crlf=%v: %q %+v %v", enc, crlf, s, got, err)
			}
		}
	}
}

func TestApplyKeepsEncoding(t *testing.T) {
	orig := Encode("[A]\r\nk=1\r\n", Text{Encoding: "utf16le-bom", CRLF: true})
	out, err := Apply("ini", "merge", "auto", orig, []byte("[A]\nk=2\n"))
	if err != nil {
		t.Fatal(err)
	}
	if want := Encode("[A]\r\nk=2\r\n", Text{Encoding: "utf16le-bom", CRLF: true}); !bytes.Equal(out, want) {
		t.Errorf("got % x", out)
	}
	// create-if-missing leaves existing files alone
	out, _ = Apply("opaque", "create-if-missing", "", []byte("old"), []byte("new"))
	eq(t, "create-if-missing", string(out), "old")
	out, _ = Apply("opaque", "create-if-missing", "", nil, []byte("new"))
	eq(t, "create-if-missing new", string(out), "new")
	out, _ = Apply("ini", "replace", "utf8-bom", []byte("x"), []byte("a=1\n"))
	eq(t, "replace explicit encoding", string(out), "\xEF\xBB\xBFa=1\n")
}

func TestParseRegistryPatch(t *testing.T) {
	v, err := ParseRegistryPatch([]byte(`{"b":{"type":"string","value":"x"},"a":{"type":"dword","value":3}}`))
	if err != nil || len(v) != 2 || v[0].Name != "a" || v[0].Num != 3 || v[1].Str != "x" {
		t.Fatalf("%+v %v", v, err)
	}
	for _, bad := range []string{`{"a":{"type":"dword","value":4294967296}}`, `{"a":{"type":"sz","value":1}}`, `{"a":{"type":"dword","value":"1"}}`} {
		if _, err := ParseRegistryPatch([]byte(bad)); err == nil {
			t.Errorf("want error for %s", bad)
		}
	}
	if k, err := RegistryKey("HKCU/Software/A/B"); err != nil || k != `Software\A\B` {
		t.Errorf("RegistryKey = %q %v", k, err)
	}
	if _, err := RegistryKey("HKLM/Software/A"); err == nil {
		t.Error("HKLM must be rejected")
	}
}
