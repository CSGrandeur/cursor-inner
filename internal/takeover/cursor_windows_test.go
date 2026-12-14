//go:build windows

package takeover

import (
	"testing"

	"cursor-inner/internal/winproc/winproctest"
)

// 复现 watch.log 的“撤掉接管失败：exit status 0xc0000142”：关机时起 taskkill 子进程会失败。
// 现在在进程内结束，不起任何子进程；且只结束 Cursor.exe 本身（不带子进程树）。
func TestTerminateCursorKillsInProcessWithoutChildren(t *testing.T) {
	oldList, oldDaemon, oldKill := cursorPIDs, cursorDaemonPIDs, killCursorPID
	t.Cleanup(func() { cursorPIDs, cursorDaemonPIDs, killCursorPID = oldList, oldDaemon, oldKill })
	cursorPIDs = func() ([]uint32, error) { return []uint32{11, 22}, nil }
	cursorDaemonPIDs = func() ([]uint32, error) { return []uint32{33}, nil }
	var killed []uint32
	killCursorPID = func(pid uint32) error { killed = append(killed, pid); return nil }
	winproctest.NoChildren(t, func() {
		if err := TerminateCursor(); err != nil {
			t.Fatal(err)
		}
		// NoChildren 在子测试进程里跑 fn，断言也要放在里面。
		if len(killed) != 3 || killed[0] != 11 || killed[1] != 22 || killed[2] != 33 {
			t.Fatalf("killed %v", killed)
		}
	})
}

func TestTerminateCursorNothingRunningIsFine(t *testing.T) {
	oldList, oldDaemon, oldKill := cursorPIDs, cursorDaemonPIDs, killCursorPID
	t.Cleanup(func() { cursorPIDs, cursorDaemonPIDs, killCursorPID = oldList, oldDaemon, oldKill })
	cursorPIDs = func() ([]uint32, error) { return nil, nil }
	cursorDaemonPIDs = func() ([]uint32, error) { return nil, nil }
	killCursorPID = func(uint32) error { t.Fatal("no kill expected"); return nil }
	if err := TerminateCursor(); err != nil || CursorRunning() {
		t.Fatalf("err=%v running=%v", err, CursorRunning())
	}
}

func TestIsCursorDaemonProcessMatchesOnlyDaemon(t *testing.T) {
	want := `C:\Program Files\cursor\resources\app\resources\helpers\node.exe --disable-sigusr1 C:\Program Files\cursor\resources\app\extensions\cursor-agent-host\dist\agent-host-daemon\dist\bin\daemon.cjs --listen unix://\\.\pipe\test`
	if !isCursorDaemonProcess(want) {
		t.Fatalf("expected daemon cmdline to match")
	}
	for _, other := range []string{
		`node.exe server.js`,
		`node.exe C:\app\daemon.cjs`,
		`node.exe --title agent-host-daemon`,
		``,
	} {
		if isCursorDaemonProcess(other) {
			t.Fatalf("unexpected match for %q", other)
		}
	}
}
