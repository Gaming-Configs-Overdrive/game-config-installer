package procs

import (
	"os"
	"testing"
)

func TestRunningFindsSelf(t *testing.T) {
	self, _ := os.Executable()
	got, err := Running([]string{self, "definitely-not-running-gco.exe"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0] != self {
		t.Fatalf("got %v", got)
	}
}
