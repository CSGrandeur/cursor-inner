package antiaccount

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func parseWSLStateDistro(raw []byte) string {
	var doc struct {
		Distro string `json:"distro"`
	}
	if json.Unmarshal(raw, &doc) != nil {
		return ""
	}
	d := strings.TrimSpace(doc.Distro)
	if d == "" || strings.ContainsAny(d, "/\\:\x00") || strings.Contains(d, "..") {
		return ""
	}
	return d
}

// resolveWSLHomeFromRoot 通过纯文件读写定位 WSL 发行版里的用户主目录（不拉起 wsl.exe）。
func resolveWSLHomeFromRoot(distroRoot string) string {
	defaultUser := parseWSLDefaultUser(filepath.Join(distroRoot, "etc", "wsl.conf"))
	if home := matchPasswdHome(distroRoot, filepath.Join(distroRoot, "etc", "passwd"), defaultUser); home != "" {
		return home
	}
	homeBase := filepath.Join(distroRoot, "home")
	entries, err := os.ReadDir(homeBase)
	if err != nil {
		return ""
	}
	var dirs []string
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		cand := filepath.Join(homeBase, e.Name())
		dirs = append(dirs, cand)
		for _, marker := range []string{".gemini", ".antigravity-server"} {
			p := filepath.Join(cand, marker)
			if info, err := os.Stat(p); err == nil && info.IsDir() {
				return cand
			}
			// Windows 通过 WSL 文件共享访问跨挂载点的 Linux 绝对软链目录时
			// Stat 会失败但 Lstat 仍能看到该条目存在。
			if _, lerr := os.Lstat(p); lerr == nil {
				return cand
			}
		}
	}
	if len(dirs) == 1 {
		return dirs[0]
	}
	return ""
}

func parseWSLDefaultUser(path string) string {
	raw, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	section := ""
	for _, line := range strings.Split(string(raw), "\n") {
		if idx := strings.IndexAny(line, "#;"); idx >= 0 {
			line = line[:idx]
		}
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = strings.ToLower(strings.TrimSpace(line[1 : len(line)-1]))
			continue
		}
		if section != "user" {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(k), "default") {
			return strings.Trim(strings.TrimSpace(v), `"'`)
		}
	}
	return ""
}

func matchPasswdHome(distroRoot, passwdPath, defaultUser string) string {
	raw, err := os.ReadFile(passwdPath)
	if err != nil {
		return ""
	}
	fallback := ""
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Split(line, ":")
		if len(fields) < 6 {
			continue
		}
		user := fields[0]
		uid, err := strconv.Atoi(fields[2])
		if err != nil {
			continue
		}
		homePosix := fields[5]
		if !strings.HasPrefix(homePosix, "/") || homePosix == "/" || strings.Contains(homePosix, "..") {
			continue
		}
		hostHome := filepath.Join(distroRoot, filepath.FromSlash(strings.TrimPrefix(homePosix, "/")))
		info, err := os.Stat(hostHome)
		if err != nil || !info.IsDir() {
			continue
		}
		if defaultUser != "" && user == defaultUser {
			return hostHome
		}
		if fallback == "" && uid >= 1000 && uid < 65534 {
			fallback = hostHome
		}
	}
	return fallback
}

// resolveWSLGeminiDir 解析 WSL 发行版内真实可读写的 .gemini 目录（零子进程）：
//   - 常规目录或可穿透软链直接返回 <home>/.gemini；
//   - 当 ~/.gemini 是指向发行版内其它挂载点的 Linux 绝对软链（如 /data/home/<user>/.gemini）时，
//     Windows 9P 会将其暴露为无法直接穿透的 ReparsePoint（Stat 失败而 Lstat 存在），
//     此时依次尝试 Readlink 映射与 /etc/fstab 挂载点（及常见数据卷）下的同名用户目录；
//   - 若软链存在却无法定位真实目录，返回空串让上层中止切换，绝不留下「Windows 新号 + WSL 旧号」分裂态。
func resolveWSLGeminiDir(distroRoot, home string) string {
	if distroRoot == "" || home == "" {
		return ""
	}
	direct := filepath.Join(home, ".gemini")
	if fi, err := os.Stat(direct); err == nil && fi.IsDir() {
		return direct
	}
	if _, lerr := os.Lstat(direct); errors.Is(lerr, os.ErrNotExist) {
		if hfi, herr := os.Stat(home); herr == nil && hfi.IsDir() {
			return direct
		}
	}
	if target, rerr := os.Readlink(direct); rerr == nil && strings.HasPrefix(target, "/") && !strings.Contains(target, "..") {
		mapped := filepath.Join(distroRoot, filepath.FromSlash(strings.TrimPrefix(target, "/")))
		if mfi, merr := os.Stat(mapped); merr == nil && mfi.IsDir() {
			return mapped
		}
		if pfi, perr := os.Stat(filepath.Dir(mapped)); perr == nil && pfi.IsDir() {
			return mapped
		}
	}

	user := filepath.Base(home)
	if user == "" || user == "." || user == ".." {
		return ""
	}
	mounts := parseWSLFstabMounts(filepath.Join(distroRoot, "etc", "fstab"))
	for _, def := range []string{"data", "opt", "srv"} {
		mounts = appendUniqueRel(mounts, def)
	}
	for _, rel := range mounts {
		base := filepath.Join(distroRoot, filepath.FromSlash(rel))
		for _, cand := range []string{
			filepath.Join(base, "home", user, ".gemini"),
			filepath.Join(base, user, ".gemini"),
		} {
			if fi, err := os.Stat(cand); err == nil && fi.IsDir() {
				return cand
			}
		}
		altHome := filepath.Join(base, "home", user)
		if fi, err := os.Stat(altHome); err == nil && fi.IsDir() {
			if sfi, serr := os.Stat(filepath.Join(altHome, ".antigravity-server")); serr == nil && sfi.IsDir() {
				return filepath.Join(altHome, ".gemini")
			}
		}
	}
	return ""
}

func parseWSLFstabMounts(fstabPath string) []string {
	raw, err := os.ReadFile(fstabPath)
	if err != nil {
		return nil
	}
	var out []string
	for _, line := range strings.Split(string(raw), "\n") {
		if idx := strings.IndexByte(line, '#'); idx >= 0 {
			line = line[:idx]
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		mp := strings.TrimSpace(fields[1])
		if !strings.HasPrefix(mp, "/") || mp == "/" || strings.Contains(mp, "..") {
			continue
		}
		rel := strings.TrimPrefix(mp, "/")
		top, _, _ := strings.Cut(rel, "/")
		switch top {
		case "", "proc", "sys", "dev", "run", "tmp", "boot", "mnt", "swap":
			continue
		}
		out = appendUniqueRel(out, rel)
	}
	return out
}

func appendUniqueRel(list []string, rel string) []string {
	for _, existing := range list {
		if existing == rel {
			return list
		}
	}
	return append(list, rel)
}
