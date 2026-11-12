package adapter

import (
	"testing"

	"golang.org/x/sys/windows/registry"
)

func TestRegistryApplyRestore(t *testing.T) {
	key := `Software\gaming-configs-overdrive-test`
	_ = registry.DeleteKey(registry.CURRENT_USER, key)
	k, _, err := registry.CreateKey(registry.CURRENT_USER, key, registry.ALL_ACCESS)
	if err != nil {
		t.Skip("cannot create test key:", err)
	}
	_ = k.SetStringValue("Keep", "old")
	k.Close()
	defer registry.DeleteKey(registry.CURRENT_USER, key)

	vals := []RegValue{{Name: "Keep", Type: "string", Str: "new"}, {Name: "Fps", Type: "dword", Num: 144}}
	bk, err := ApplyRegistry(key, vals)
	if err != nil {
		t.Fatal(err)
	}
	if ok, _ := RegistryMatches(key, vals); !ok {
		t.Fatal("values not applied")
	}
	if err := RestoreRegistry(bk); err != nil {
		t.Fatal(err)
	}
	k, _ = registry.OpenKey(registry.CURRENT_USER, key, registry.QUERY_VALUE)
	defer k.Close()
	if s, _, _ := k.GetStringValue("Keep"); s != "old" {
		t.Errorf("Keep = %q", s)
	}
	if _, _, err := k.GetIntegerValue("Fps"); err == nil {
		t.Error("Fps should be deleted")
	}
}
