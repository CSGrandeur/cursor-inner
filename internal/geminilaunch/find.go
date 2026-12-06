package geminilaunch

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"cursor-inner/internal/i18n"
)

func findGemini(candidates []string, lookup func() (string, error)) (string, error) {
	for _, path := range candidates {
		if exe := geminiExecutable(path); exe != "" {
			return exe, nil
		}
	}
	if lookup != nil {
		if path, err := lookup(); err == nil {
			if exe := geminiExecutable(path); exe != "" {
				return exe, nil
			}
		}
	}
	return "", i18n.E("找不到 Gemini 桌面端。请先安装，或从开始菜单打开一次。", "Gemini desktop app was not found. Install it, or open it once from the Start menu.")
}

// geminiExecutable 把安装根目录、带 app-<ver> 的版本目录或卸载项图标解析成实际 Electron 主程序 Gemini.exe。
// Windows 官方安装包在 %LOCALAPPDATA%\Google\Gemini 下放 400KB 启动器桩，真正的 Electron 程序位于
// app-<ver>\Gemini.exe；优先落到最高版本的 app-<ver>\Gemini.exe，确保启动参数直达 Electron 主进程。
func geminiExecutable(path string) string {
	path = cleanInstallPath(path)
	if path == "" || !filepath.IsAbs(path) {
		return ""
	}
	info, err := os.Stat(path)
	if err != nil {
		return ""
	}
	if info.IsDir() {
		if best := latestVersionedAppExe(path); best != "" {
			return best
		}
		nested := filepath.Join(path, "Gemini.exe")
		if isFile(nested) {
			return nested
		}
		return ""
	}
	if !strings.EqualFold(filepath.Base(path), "gemini.exe") && !strings.EqualFold(filepath.Base(path), "gemini-desktop") {
		return ""
	}
	dir := filepath.Dir(path)
	baseDir := filepath.Base(dir)
	if strings.HasPrefix(strings.ToLower(baseDir), "app-") {
		parent := filepath.Dir(dir)
		if best := latestVersionedAppExe(parent); best != "" {
			return best
		}
		return path
	}
	if best := latestVersionedAppExe(dir); best != "" {
		return best
	}
	return path
}

func latestVersionedAppExe(root string) string {
	entries, err := os.ReadDir(root)
	if err != nil {
		return ""
	}
	bestVer := ""
	bestExe := ""
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		name := e.Name()
		if !strings.HasPrefix(strings.ToLower(name), "app-") {
			continue
		}
		ver := name[4:]
		if !isNumericVersion(ver) {
			continue
		}
		exe := filepath.Join(root, name, "Gemini.exe")
		asar := filepath.Join(root, name, "resources", "app.asar")
		if !isFile(exe) || !isFile(asar) {
			continue
		}
		if bestExe == "" || compareSemver(ver, bestVer) > 0 {
			bestVer = ver
			bestExe = exe
		}
	}
	return bestExe
}

func isNumericVersion(v string) bool {
	parts := strings.Split(v, ".")
	if len(parts) < 2 {
		return false
	}
	for _, p := range parts {
		if p == "" {
			return false
		}
		for i := 0; i < len(p); i++ {
			if p[i] < '0' || p[i] > '9' {
				return false
			}
		}
	}
	return true
}

func compareSemver(a, b string) int {
	pa := strings.Split(a, ".")
	pb := strings.Split(b, ".")
	n := len(pa)
	if len(pb) > n {
		n = len(pb)
	}
	for i := 0; i < n; i++ {
		va, vb := 0, 0
		if i < len(pa) {
			va, _ = strconv.Atoi(pa[i])
		}
		if i < len(pb) {
			vb, _ = strconv.Atoi(pb[i])
		}
		if va != vb {
			if va > vb {
				return 1
			}
			return -1
		}
	}
	return 0
}

func cleanInstallPath(path string) string {
	path = strings.TrimSpace(path)
	path = strings.Trim(path, `"`)
	if i := strings.LastIndex(path, ","); i > 1 {
		suffix := strings.TrimSpace(path[i+1:])
		if suffix == "0" || suffix == "-0" {
			path = strings.TrimSpace(path[:i])
			path = strings.Trim(path, `"`)
		}
	}
	return path
}

func exeFromUninstall(subKeyName, displayName, installLocation, displayIcon string) string {
	lowerName := strings.ToLower(strings.TrimSpace(displayName))
	lowerKey := strings.ToLower(strings.TrimSpace(subKeyName))
	isGemini := lowerName == "gemini" ||
		strings.Contains(lowerName, "google gemini") ||
		strings.Contains(lowerKey, "533dd80c-942a-4464-b6a9-2e59428d784e") ||
		strings.Contains(lowerKey, "com.google.gemini")
	if !isGemini {
		return ""
	}
	if exe := geminiExecutable(installLocation); exe != "" {
		return exe
	}
	return geminiExecutable(displayIcon)
}

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}
