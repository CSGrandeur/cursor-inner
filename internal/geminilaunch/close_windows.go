//go:build windows

package geminilaunch

import "log/slog"

// Close 结束带着本程序代理参数的 Gemini 桌面端（cursor-inner 退出时用），不重新打开。
func Close(proxyURL string) (closed bool, err error) {
	applyMu.Lock()
	defer applyMu.Unlock()
	procs, err := listGemini()
	if err != nil {
		return false, err
	}
	if len(procs) == 0 || !OwnedBy(cmds(procs), proxyURL) {
		return false, nil
	}
	if err := stopAll(); err != nil {
		return false, err
	}
	slog.Info("cursor-inner 退出，已关闭接管的 Gemini")
	return true, nil
}

// ManagedRunning 报告是否有带本程序代理参数的 Gemini 在运行。
func ManagedRunning(proxyURL string) bool {
	procs, err := listGemini()
	return err == nil && len(procs) > 0 && OwnedBy(cmds(procs), proxyURL)
}
