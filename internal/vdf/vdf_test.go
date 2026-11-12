package vdf

import "testing"

func TestParseLibraryFolders(t *testing.T) {
	src := `"libraryfolders"
{
	"0"
	{
		"path"		"C:\\Program Files (x86)\\Steam"
		"apps" { "1091500" "123" }
	}
	// comment
	"1" { "path" "D:\\SteamLibrary" }
}`
	n, err := Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	if got := n.String("libraryfolders", "0", "path"); got != `C:\Program Files (x86)\Steam` {
		t.Fatalf("path = %q", got)
	}
	if got := n.String("LibraryFolders", "1", "PATH"); got != `D:\SteamLibrary` {
		t.Fatalf("path1 = %q", got)
	}
	if n.Get("libraryfolders", "0", "apps", "1091500") == nil {
		t.Fatal("apps missing")
	}
	if keys := n.Get("libraryfolders").Keys; len(keys) != 2 || keys[1] != "1" {
		t.Fatalf("keys = %v", keys)
	}
}

func TestParseErrors(t *testing.T) {
	for _, s := range []string{`"a" {`, `"a"`, `}`, `"a" "b`} {
		if _, err := Parse(s); err == nil {
			t.Errorf("Parse(%q) want error", s)
		}
	}
}
