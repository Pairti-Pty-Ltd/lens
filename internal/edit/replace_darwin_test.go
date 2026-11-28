package edit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExchangeRetainsUnexpectedDiskRevision(t *testing.T) {
	path := filepath.Join(t.TempDir(), "note.md")
	if err := os.WriteFile(path, []byte("simultaneous agent edit"), 0600); err != nil {
		t.Fatal(err)
	}
	err := ReplaceChecked(path, "baseline", "local draft")
	if err == nil {
		t.Fatal("concurrent edit was silently overwritten")
	}
	recovery, errList := filepath.Glob(filepath.Join(filepath.Dir(path), ".lens-save-*", "note.md"))
	if errList != nil || len(recovery) != 1 || !strings.Contains(err.Error(), recovery[0]) {
		t.Fatalf("recovery %v, error %v", recovery, err)
	}
	for name, want := range map[string]string{path: "local draft", recovery[0]: "simultaneous agent edit"} {
		data, err := os.ReadFile(name)
		if err != nil || string(data) != want {
			t.Fatalf("%s: %q, %v", name, data, err)
		}
	}
}
