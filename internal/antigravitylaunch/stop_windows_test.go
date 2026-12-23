//go:build windows

package antigravitylaunch

import (
	"path/filepath"
	"testing"

	"cursor-inner/internal/winproc"
)

func TestIsAntigravityLanguageServer(t *testing.T) {
	base := t.TempDir()
	portableDir := filepath.Join(base, "Portable", "MyAgy")
	portableDirs := []string{portableDir}
	cases := []struct {
		exe  string
		dirs []string
		want bool
	}{
		{filepath.Join(base, "Programs", "Antigravity", "resources", "bin", "language_server.exe"), nil, true},
		{filepath.Join(base, "Programs", "antigravity", "resources", "bin", "language_server.exe"), nil, true},
		{filepath.Join(base, "Antigravity IDE", "resources", "bin", "language_server.exe"), nil, true},
		{filepath.Join(portableDir, "resources", "bin", "language_server.exe"), portableDirs, true},
		{filepath.Join(base, "OtherIDE", "resources", "app", "extensions", "ext", "bin", "language_server.exe"), portableDirs, false},
		{filepath.Join(base, "System32", "wsl.exe"), portableDirs, false},
		{"", portableDirs, false},
	}
	for _, tc := range cases {
		if got := isAntigravityLanguageServer(tc.exe, tc.dirs); got != tc.want {
			t.Errorf("isAntigravityLanguageServer(%q, %v) = %v, want %v", tc.exe, tc.dirs, got, tc.want)
		}
	}
}

func TestRunningAndStopAllIncludeNativeLanguageServer(t *testing.T) {
	origList := listAnti
	origListLS := listAntiLS
	origStop := stopAnti
	t.Cleanup(func() {
		listAnti = origList
		listAntiLS = origListLS
		stopAnti = origStop
	})

	base := t.TempDir()
	antiExe := filepath.Join(base, "Antigravity", "Antigravity.exe")
	lsExe := filepath.Join(base, "Antigravity", "resources", "bin", "language_server.exe")

	antiAlive := false
	lsAlive := true
	stopped := false

	listAnti = func() ([]process, error) {
		if !antiAlive {
			return nil, nil
		}
		return []process{{ExecutablePath: antiExe}}, nil
	}
	listAntiLS = func([]string) ([]winproc.Proc, error) {
		if !lsAlive {
			return nil, nil
		}
		return []winproc.Proc{{PID: 99999, Exe: lsExe}}, nil
	}
	stopAnti = func() error {
		stopped = true
		antiAlive = false
		lsAlive = false
		return nil
	}

	// 主进程已退、但 Windows 原生 language_server.exe 仍在时，Running 必须为 true 且 StopAll 必须清理。
	if !Running() {
		t.Fatal("Running() should report true while Antigravity language_server.exe is still alive")
	}
	if err := StopAll(); err != nil {
		t.Fatalf("StopAll() returned error: %v", err)
	}
	if !stopped {
		t.Fatal("StopAll() should invoke stopAnti when only language_server.exe remains")
	}
	if Running() {
		t.Fatal("Running() should be false after both Antigravity.exe and language_server.exe exit")
	}
}
