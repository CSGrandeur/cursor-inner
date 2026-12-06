package geminilaunch

import (
	"os"
	"path/filepath"
	"testing"
)

func TestGeminiExecutablePrefersLatestAppSubdir(t *testing.T) {
	root := t.TempDir()
	stub := filepath.Join(root, "Gemini.exe")
	if err := os.WriteFile(stub, []byte("stub"), 0o755); err != nil {
		t.Fatal(err)
	}
	mkApp := func(ver string, withAsar bool) string {
		dir := filepath.Join(root, "app-"+ver)
		if err := os.MkdirAll(filepath.Join(dir, "resources"), 0o755); err != nil {
			t.Fatal(err)
		}
		exe := filepath.Join(dir, "Gemini.exe")
		if err := os.WriteFile(exe, []byte("electron"), 0o755); err != nil {
			t.Fatal(err)
		}
		if withAsar {
			if err := os.WriteFile(filepath.Join(dir, "resources", "app.asar"), []byte("asar"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return exe
	}

	_ = mkApp("1.9.0", true)
	want := mkApp("1.24.1", true)
	_ = mkApp("1.25.0", false) // 未完整落盘（缺 app.asar）不应被选中

	if got := geminiExecutable(root); got != want {
		t.Fatalf("from root dir: got %q, want %q", got, want)
	}
	if got := geminiExecutable(stub); got != want {
		t.Fatalf("from stub exe: got %q, want %q", got, want)
	}
	if got := exeFromUninstall("{533DD80C-942A-4464-B6A9-2E59428D784E}", "Gemini", root, `"`+stub+`",0`); got != want {
		t.Fatalf("from uninstall entry: got %q, want %q", got, want)
	}
}
