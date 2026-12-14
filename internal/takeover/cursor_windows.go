//go:build windows

package takeover

import (
	"strings"

	"cursor-inner/internal/winproc"
)

// 测试替换用。生产路径在进程内列出并结束 Cursor.exe（及独立的 agent-host-daemon node.exe），
// 不起 taskkill 子进程：关机、注销时桌面已在拆除，新起的控制台程序会以 0xc0000142（DLL 初始化失败）
// 退出，守护进程因此撤不掉接管（watch.log 里多次出现）。
var (
	cursorPIDs = func() ([]uint32, error) {
		procs, err := winproc.List("Cursor.exe")
		if err != nil {
			return nil, err
		}
		out := make([]uint32, 0, len(procs))
		for _, p := range procs {
			out = append(out, p.PID)
		}
		return out, nil
	}
	// Cursor 3.34+ 的 agent-host-daemon 默认带 --no-client-exit-after-ms 60000 独立驻留。
	// 只杀 Cursor.exe 时它会带着旧代理和旧连接池存活 60 秒并被新开的 Cursor 复用。
	// 严格按命令行匹配 daemon.cjs，并用单进程 Kill（不带子进程树，绝不碰 wsl.exe 或用户 shell）。
	cursorDaemonPIDs = func() ([]uint32, error) {
		procs, err := winproc.List("node.exe")
		if err != nil {
			return nil, err
		}
		var out []uint32
		for _, p := range procs {
			if isCursorDaemonProcess(p.CommandLine) {
				out = append(out, p.PID)
			}
		}
		return out, nil
	}
	// 只结束单个目标进程，不带子进程：Remote WSL 的 wsl.exe 是 Cursor 的子进程，
	// 连带结束会让 mirrored 模式下的 WSLService 返回 E_UNEXPECTED。
	killCursorPID = winproc.Kill
)

func isCursorDaemonProcess(cmdline string) bool {
	low := strings.ToLower(cmdline)
	return strings.Contains(low, "agent-host-daemon") && strings.Contains(low, "daemon.cjs")
}

// TerminateCursor 结束所有 Cursor.exe 及其 detached agent-host-daemon。没在运行不算错。
func terminateCursorPlatform() error {
	pids, err := cursorPIDs()
	if err != nil {
		return err
	}
	var first error
	for _, pid := range pids {
		if err := killCursorPID(pid); err != nil && first == nil {
			first = err
		}
	}
	if dpids, derr := cursorDaemonPIDs(); derr == nil {
		for _, pid := range dpids {
			if err := killCursorPID(pid); err != nil && first == nil {
				first = err
			}
		}
	}
	return first
}

// CursorRunning 报告 Cursor 是否在运行（退出确认框用）。
func CursorRunning() bool {
	pids, err := cursorPIDs()
	return err == nil && len(pids) > 0
}
