//go:build windows

package geminilaunch

import (
	"log/slog"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows/registry"

	"cursor-inner/internal/logx"
	"cursor-inner/internal/winproc"
)

// Launch 打开已安装的 Gemini 桌面端；已有进程在跑时会激活主窗口或按需以代理重启。
func Launch(proxyURL string) error {
	applyMu.Lock()
	defer applyMu.Unlock()
	procs, err := running()
	if err != nil {
		return err
	}
	candidates := make([]string, 0, len(procs)+8)
	for _, p := range procs {
		if p.ExecutablePath != "" {
			candidates = append(candidates, p.ExecutablePath)
		}
	}
	candidates = append(candidates, windowsCandidates()...)
	path, err := findGemini(candidates, lookupGemini)
	if err != nil {
		return err
	}
	if len(procs) > 0 && ShouldRestart(cmds(procs), proxyURL) {
		slog.Info("已有未接管的 Gemini，先结束再以代理重启", "exe", path, "running", len(procs), logx.FileOnly)
		if err := stopAll(); err != nil {
			return err
		}
	} else {
		slog.Info("准备启动 Gemini", "exe", path, "running", len(procs), logx.FileOnly)
	}
	return start(path, proxyURL)
}

func windowsCandidates() []string {
	var out []string
	if local := os.Getenv("LOCALAPPDATA"); local != "" {
		out = append(out,
			filepath.Join(local, "Google", "Gemini"),
			filepath.Join(local, "Programs", "Gemini"),
			filepath.Join(local, "Programs", "google-gemini"),
		)
	}
	if home := os.Getenv("USERPROFILE"); home != "" {
		out = append(out,
			filepath.Join(home, "AppData", "Local", "Google", "Gemini"),
			filepath.Join(home, "AppData", "Local", "Programs", "Gemini"),
		)
	}
	for _, pf := range []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)")} {
		if pf == "" {
			continue
		}
		out = append(out,
			filepath.Join(pf, "Google", "Gemini"),
			filepath.Join(pf, "Gemini"),
		)
	}
	return out
}

func lookupGemini() (string, error) {
	if exe, err := whereGemini(); err == nil {
		return exe, nil
	}
	return registryGemini()
}

func whereGemini() (string, error) {
	// 只匹配桌面端可执行文件 Gemini.exe，不匹配 PATH 里的 Node 命令行脚本 gemini/gemini.cmd。
	for _, line := range winproc.Where("Gemini.exe") {
		if exe := geminiExecutable(line); exe != "" {
			return exe, nil
		}
	}
	return "", os.ErrNotExist
}

func registryGemini() (string, error) {
	for _, root := range []registry.Key{registry.CURRENT_USER, registry.LOCAL_MACHINE} {
		if exe := appPathGemini(root); exe != "" {
			return exe, nil
		}
	}
	type hive struct {
		root   registry.Key
		access uint32
	}
	for _, item := range []hive{
		{registry.CURRENT_USER, registry.QUERY_VALUE | registry.ENUMERATE_SUB_KEYS},
		{registry.LOCAL_MACHINE, registry.QUERY_VALUE | registry.ENUMERATE_SUB_KEYS},
		{registry.LOCAL_MACHINE, registry.QUERY_VALUE | registry.ENUMERATE_SUB_KEYS | registry.WOW64_32KEY},
	} {
		if exe := uninstallGemini(item.root, item.access); exe != "" {
			return exe, nil
		}
	}
	return "", os.ErrNotExist
}

func appPathGemini(root registry.Key) string {
	k, err := registry.OpenKey(root, `Software\Microsoft\Windows\CurrentVersion\App Paths\Gemini.exe`, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer k.Close()
	value, _, err := k.GetStringValue("")
	if err != nil {
		return ""
	}
	return geminiExecutable(os.ExpandEnv(value))
}

func uninstallGemini(root registry.Key, access uint32) string {
	k, err := registry.OpenKey(root, `Software\Microsoft\Windows\CurrentVersion\Uninstall`, access)
	if err != nil {
		return ""
	}
	defer k.Close()
	names, err := k.ReadSubKeyNames(-1)
	if err != nil {
		return ""
	}
	for _, name := range names {
		sub, err := registry.OpenKey(k, name, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		display, _, _ := sub.GetStringValue("DisplayName")
		location, _, _ := sub.GetStringValue("InstallLocation")
		icon, _, _ := sub.GetStringValue("DisplayIcon")
		sub.Close()
		if exe := exeFromUninstall(name, display, os.ExpandEnv(location), os.ExpandEnv(icon)); exe != "" {
			return exe
		}
	}
	return ""
}
