package geminilaunch

import (
	"strings"

	"cursor-inner/internal/grokbot"
)

// EnvProxyURLPrefix 在 Gemini 命令行里记录当前接管桥地址，供 Routed / OwnedBy / 泄漏检查精确比对。
// Gemini 桌面端（1.24+）在主进程入口拦截 --proxy-server 与 --proxy-pac-url 并直接 exit(1)，
// 因此命令行只传未被拦截的 QUIC 禁用、WebRTC 防漏与环境代理标记，主进程与原生组件由 HTTPS_PROXY 驱动。
const EnvProxyURLPrefix = "--env-proxy-url="

// Args 返回接管 Gemini 桌面端时的启动参数；proxyURL 为空时返回 nil。
// 绝不传 --proxy-server 或 --proxy-pac-url（会被客户端启动守卫拦截退出）。
func Args(proxyURL string) []string {
	proxyURL = strings.TrimSpace(proxyURL)
	if proxyURL == "" {
		return nil
	}
	return []string{
		"--disable-quic",
		grokbot.EnvProxyMark,
		EnvProxyURLPrefix + proxyURL,
		grokbot.WebRTCPolicy,
		"--force-renderer-accessibility",
	}
}

// Env 为 Gemini Electron 主进程（Node undici Clearcut 日志上报）及原生扩展 gemini_native.node
// （libcurl OAuth 换票与会话交换）注入 HTTP/HTTPS/ALL/GRPC 代理与回环/私网 NO_PROXY。
func Env(proxyURL string, base []string) []string {
	return grokbot.ProxyEnv(proxyURL, base)
}

func proxyConflict(cmdline string) bool {
	lower := strings.ToLower(cmdline)
	for _, bad := range []string{
		"--no-proxy-server",
		"--proxy-auto-detect",
		"--proxy-server=",
		"--proxy-pac-url=",
		"--proxy-bypass-list=",
	} {
		if strings.Contains(lower, bad) {
			return true
		}
	}
	for _, bare := range []string{
		"--proxy-server",
		"--proxy-pac-url",
		"--proxy-bypass-list",
	} {
		if hasArg(lower, bare) {
			return true
		}
	}
	return false
}

func hasArg(cmdline, arg string) bool {
	if arg == "" {
		return false
	}
	for idx := 0; idx <= len(cmdline); {
		i := strings.Index(cmdline[idx:], arg)
		if i < 0 {
			return false
		}
		i += idx
		end := i + len(arg)
		if i > 0 {
			switch cmdline[i-1] {
			case ' ', '\t', '"', '\'':
			default:
				idx = i + 1
				continue
			}
		}
		if end < len(cmdline) {
			switch cmdline[end] {
			case ' ', '\t', '"', '\'':
			default:
				idx = i + 1
				continue
			}
		}
		return true
	}
	return false
}

// Routed 报告命令行是否已带上当前 proxyURL 对应的全部接管参数且无冲突开关。
func Routed(cmdline, proxyURL string) bool {
	proxyURL = strings.TrimSpace(proxyURL)
	if proxyURL == "" || proxyConflict(cmdline) {
		return false
	}
	for _, arg := range Args(proxyURL) {
		if !hasArg(cmdline, arg) {
			return false
		}
	}
	return true
}

// ShouldRestart 判断正在运行的 Gemini 是否需要重开以套用（或移除）接管代理。
func ShouldRestart(cmds []string, proxyURL string) bool {
	proxyURL = strings.TrimSpace(proxyURL)
	if proxyURL == "" {
		for _, cmd := range cmds {
			if strings.Contains(cmd, grokbot.EnvProxyMark) || strings.Contains(cmd, EnvProxyURLPrefix) {
				return true
			}
		}
		return false
	}
	unrouted := false
	for _, cmd := range cmds {
		if cmd == "" || strings.Contains(cmd, "--type=") {
			continue
		}
		if Routed(cmd, proxyURL) {
			return false
		}
		unrouted = true
	}
	return unrouted
}

// OwnedBy 报告这组进程是否带着本程序注入的接管标记（expected 非空时精确核对桥地址）。
func OwnedBy(cmds []string, expected string) bool {
	expected = strings.TrimSpace(expected)
	for _, cmd := range cmds {
		if cmd == "" || strings.Contains(cmd, "--type=") {
			continue
		}
		if expected != "" {
			if Routed(cmd, expected) {
				return true
			}
			continue
		}
		if strings.Contains(cmd, EnvProxyURLPrefix) || strings.Contains(cmd, grokbot.EnvProxyMark) {
			return true
		}
	}
	return false
}
