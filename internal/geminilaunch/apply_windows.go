//go:build windows

package geminilaunch

import (
	"log/slog"
	"os"
	"path/filepath"
	"sync"

	"cursor-inner/internal/logx"
	"cursor-inner/internal/winproc"
)

const (
	exeName      = "Gemini.exe"
	launcherName = "GeminiAppLauncher.exe"
)

type process struct {
	ExecutablePath string
	CommandLine    string
}

var (
	applyMu   sync.Mutex
	lastState struct {
		set         bool
		running     bool
		wantProxy   bool
		needRestart bool
	}
)

var (
	listGemini  = running
	stopGemini  = stop
	startGemini = start
)

func logCheckState(running, wantProxy, needRestart bool) {
	if lastState.set && lastState.running == running && lastState.wantProxy == wantProxy && lastState.needRestart == needRestart {
		return
	}
	lastState.set = true
	lastState.running = running
	lastState.wantProxy = wantProxy
	lastState.needRestart = needRestart
	slog.Debug("gemini takeover check", "running", running, "want_proxy", wantProxy, "need_restart", needRestart)
}

// Apply 让正在运行的 Gemini 桌面端改走 proxyURL（无 --proxy-server，依靠进程环境块 HTTPS_PROXY + 禁 QUIC/WebRTC）；
// proxyURL 为空时去掉接管参数并重新打开。没在运行不动。
func Apply(proxyURL string) error {
	applyMu.Lock()
	defer applyMu.Unlock()
	procs, err := listGemini()
	if err != nil {
		return err
	}
	if len(procs) == 0 {
		logCheckState(false, proxyURL != "", false)
		return nil
	}
	exe := ""
	for _, p := range procs {
		if p.ExecutablePath != "" {
			exe = p.ExecutablePath
			break
		}
	}
	if exe == "" {
		return nil
	}
	if resolved := geminiExecutable(exe); resolved != "" {
		exe = resolved
	}
	needRestart := ShouldRestart(cmds(procs), proxyURL)
	logCheckState(true, proxyURL != "", needRestart)
	if !needRestart {
		return nil
	}
	if proxyURL == "" {
		if err := stopAll(); err != nil {
			return err
		}
		slog.Info("已去掉 Gemini 的代理参数并重新打开")
		return startGemini(exe, "")
	}
	if err := stopAll(); err != nil {
		return err
	}
	if err := startGemini(exe, proxyURL); err != nil {
		slog.Warn("没能重新打开 Gemini：" + err.Error())
		return err
	}
	slog.Info("Gemini 已改走配置的代理 " + proxyURL)
	return nil
}

func stopAll() error {
	err := stopGemini()
	if err == nil {
		return nil
	}
	left, lerr := listGemini()
	if lerr == nil && len(left) == 0 {
		slog.Warn("结束 Gemini 时报错，但进程已全部退出，继续重新打开：" + err.Error())
		return nil
	}
	slog.Warn("没能结束 Gemini，保持现状：" + err.Error())
	return err
}

func cmds(procs []process) []string {
	out := make([]string, 0, len(procs))
	for _, p := range procs {
		out = append(out, p.CommandLine)
	}
	return out
}

func running() ([]process, error) {
	procs, err := winproc.List(exeName)
	if err != nil {
		return nil, err
	}
	var out []process
	for _, p := range procs {
		if p.Exe == "" && p.CommandLine == "" {
			continue
		}
		out = append(out, process{ExecutablePath: p.Exe, CommandLine: p.CommandLine})
	}
	return out, nil
}

func stop() error {
	// 同时结束 GeminiAppLauncher.exe，使新拉起的 Gemini 主进程重新孵化继承最新代理环境的后台热键守护。
	procs, err := winproc.List(exeName, launcherName)
	if err != nil {
		return err
	}
	pids := make([]uint32, 0, len(procs))
	for _, p := range procs {
		if p.PID > 0 {
			pids = append(pids, p.PID)
		}
	}
	if len(pids) == 0 {
		return nil
	}
	return winproc.KillTree(pids...)
}

func start(exe, proxyURL string) error {
	if resolved := geminiExecutable(exe); resolved != "" {
		exe = resolved
	}
	cmd := winproc.GUI(exe, Args(proxyURL)...)
	cmd.Dir = filepath.Dir(exe)
	cmd.Env = Env(proxyURL, os.Environ())
	if err := cmd.Start(); err != nil {
		slog.Warn("启动 Gemini 进程失败", "exe", exe, "error", err.Error())
		return err
	}
	pid := 0
	if cmd.Process != nil {
		pid = cmd.Process.Pid
		_ = cmd.Process.Release()
	}
	slog.Info("已拉起 Gemini 进程", "exe", exe, "pid", pid, logx.FileOnly)
	return nil
}
