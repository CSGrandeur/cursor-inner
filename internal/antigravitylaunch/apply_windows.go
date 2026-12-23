//go:build windows

package antigravitylaunch

import (
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"cursor-inner/internal/grokbot"
	"cursor-inner/internal/logx"
	"cursor-inner/internal/winproc"
)

const (
	exeName   = "Antigravity.exe"
	lsExeName = "language_server.exe"
)

type process struct {
	ExecutablePath string
	CommandLine    string
}

var (
	applyMu    sync.Mutex
	antiDirsMu sync.Mutex
	recentDirs []string
	lastState  struct {
		set         bool
		running     bool
		wantProxy   bool
		needRestart bool
	}
)

var (
	listAnti   = running
	listAntiLS = runningLanguageServers
	stopAnti   = stop
	startAnti  = start
)

func logCheckState(running, wantProxy, needRestart bool) {
	if lastState.set && lastState.running == running && lastState.wantProxy == wantProxy && lastState.needRestart == needRestart {
		return
	}
	lastState.set = true
	lastState.running = running
	lastState.wantProxy = wantProxy
	lastState.needRestart = needRestart
	slog.Debug("antigravity takeover check", "running", running, "want_proxy", wantProxy, "need_restart", needRestart)
}

// Apply 让正在运行的 Antigravity 改走 proxyURL（Chromium 参数 + 进程内 HTTPS_PROXY/NO_PROXY/WSLENV），
// 仅在 Antigravity.exe 进程环境块内无感覆盖 Electron、Go OAuth 与其拉起的 WSL language_server；
// proxyURL 为空时去掉我们加上的参数并重新打开。没在运行就不动。不改系统 hosts / PAC / 全局环境变量，也不改 WSL 内任何文件。
func Apply(proxyURL string) error {
	applyMu.Lock()
	defer applyMu.Unlock()
	procs, err := listAnti()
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
	// 无条件自愈：若磁盘仍残留早期版本的 language_server.exe 包装，不重启宿主直接还原。
	if rerr := RestoreLanguageServer(exe); rerr != nil {
		slog.Debug("restore antigravity language_server skipped", "error", rerr.Error())
	}
	needRestart := grokbot.ShouldRestart(cmds(procs), proxyURL)
	logCheckState(true, proxyURL != "", needRestart)
	if !needRestart {
		if proxyURL != "" {
			defaultWSLGuard.ObserveManaged()
		}
		return nil
	}
	if proxyURL == "" {
		if err := stopAll(); err != nil {
			return err
		}
		slog.Info("已去掉 Antigravity 的代理参数并重新打开")
		return startAnti(exe, "")
	}
	if err := stopAll(); err != nil {
		return err
	}
	if distro, ok := defaultWSLGuard.RestoreIfWiped(); ok {
		slog.Info("已恢复被未接管启动清空的 Antigravity WSL 状态", "distro", distro, logx.FileOnly)
	}
	if err := startAnti(exe, proxyURL); err != nil {
		slog.Warn("没能重新打开 Antigravity：" + err.Error())
		return err
	}
	slog.Info("Antigravity 已改走配置的代理 " + proxyURL)
	return nil
}

func stopAll() error {
	err := stopAnti()
	if err == nil {
		return nil
	}
	left, lerr := listAnti()
	leftLS, lsErr := listAntiLS(nil)
	if lerr == nil && len(left) == 0 && lsErr == nil && len(leftLS) == 0 {
		slog.Warn("结束 Antigravity 时报错，但进程已全部退出，继续重新打开：" + err.Error())
		return nil
	}
	slog.Warn("没能结束 Antigravity，保持现状：" + err.Error())
	return err
}

func cmds(procs []process) []string {
	out := make([]string, 0, len(procs))
	for _, p := range procs {
		out = append(out, p.CommandLine)
	}
	return out
}

func rememberAntiDirs(procs []process) []string {
	antiDirsMu.Lock()
	defer antiDirsMu.Unlock()
	for _, p := range procs {
		if strings.TrimSpace(p.ExecutablePath) == "" {
			continue
		}
		dir := filepath.Clean(filepath.Dir(p.ExecutablePath))
		found := false
		for _, prev := range recentDirs {
			if strings.EqualFold(prev, dir) {
				found = true
				break
			}
		}
		if !found {
			recentDirs = append(recentDirs, dir)
		}
	}
	return append([]string(nil), recentDirs...)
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
	if len(out) > 0 {
		rememberAntiDirs(out)
	}
	return out, nil
}

func runningLanguageServers(antiDirs []string) ([]winproc.Proc, error) {
	procs, err := winproc.List(lsExeName)
	if err != nil {
		return nil, err
	}
	dirs := append([]string(nil), antiDirs...)
	dirs = append(dirs, rememberAntiDirs(nil)...)
	var out []winproc.Proc
	for _, p := range procs {
		if isAntigravityLanguageServer(p.Exe, dirs) {
			out = append(out, p)
		}
	}
	return out, nil
}

// isAntigravityLanguageServer 严格判定一个 language_server.exe 是否属于 Antigravity 安装目录，
// 避免误伤其它 IDE 的同名语言服务进程。
func isAntigravityLanguageServer(exe string, antiDirs []string) bool {
	norm := strings.ToLower(strings.ReplaceAll(filepath.Clean(strings.TrimSpace(exe)), "/", `\`))
	if norm == "" || !strings.HasSuffix(norm, `\`+lsExeName) {
		return false
	}
	for _, dir := range antiDirs {
		d := strings.ToLower(strings.ReplaceAll(filepath.Clean(strings.TrimSpace(dir)), "/", `\`))
		if d == "" {
			continue
		}
		if norm == d+`\resources\bin\`+lsExeName || strings.HasPrefix(norm, d+`\resources\`) {
			return true
		}
	}
	return strings.HasSuffix(norm, `\antigravity\resources\bin\`+lsExeName) ||
		strings.HasSuffix(norm, `\antigravity ide\resources\bin\`+lsExeName)
}

func stop() error {
	procs, err := winproc.List(exeName)
	if err != nil {
		return err
	}
	var antiDirs []string
	seenDir := make(map[string]bool)
	for _, p := range procs {
		if p.Exe == "" {
			continue
		}
		dir := filepath.Dir(p.Exe)
		key := strings.ToLower(dir)
		if !seenDir[key] {
			seenDir[key] = true
			antiDirs = append(antiDirs, dir)
		}
	}
	lsProcs, lsErr := listAntiLS(antiDirs)
	// 只逐个结束 Antigravity.exe 与其 Windows 原生 language_server.exe，
	// 严禁 KillTree：WSL 模式下会误杀 wsl.exe 并拖挂 WSLService。
	// Windows 原生模式下 Antigravity 不带 --exit_on_stdin_close，TerminateProcess 后
	// language_server.exe 会滞留后台并可能回写旧账号凭据，因此按路径精确结束。
	var firstErr error
	for _, p := range procs {
		if err := winproc.Kill(p.PID); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	if lsErr == nil {
		for _, p := range lsProcs {
			if err := winproc.Kill(p.PID); err != nil && firstErr == nil {
				firstErr = err
			}
		}
	}
	return firstErr
}

func start(exe, proxyURL string) error {
	_ = RestoreLanguageServer(exe)
	cmd := winproc.GUI(exe, Args(proxyURL)...)
	cmd.Dir = filepath.Dir(exe)
	cmd.Env = Env(proxyURL, os.Environ())
	if err := cmd.Start(); err != nil {
		slog.Warn("启动 Antigravity 进程失败", "exe", exe, "error", err.Error())
		return err
	}
	pid := 0
	if cmd.Process != nil {
		pid = cmd.Process.Pid
		_ = cmd.Process.Release()
	}
	slog.Info("已拉起 Antigravity 进程", "exe", exe, "pid", pid, logx.FileOnly)
	return nil
}
