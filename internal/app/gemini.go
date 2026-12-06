package app

import (
	"log/slog"

	"cursor-inner/internal/config"
	"cursor-inner/internal/dialer"
	"cursor-inner/internal/geminilaunch"
	"cursor-inner/internal/grokbot"
	"cursor-inner/internal/i18n"
)

// geminiApply 方便测试替换。生产路径就是 geminilaunch.Apply。
var geminiApply = geminilaunch.Apply

// geminiProxy 算出给 Gemini 桌面端的本机代理桥地址。
// Gemini 用独立桥（key 前缀 gemini 加换行），日志里 bridge=gemini，与 grok / codex / antigravity 隔离。
func (a *App) geminiProxy(cfg config.File) (proxyURL string, keep bool) {
	spec, on, err := dialer.EffectiveAddress(cfg.Proxy)
	if err != nil {
		return "", true
	}
	if !on {
		a.geminiBridge.Close()
		return "", false
	}
	if !a.proxyReady() {
		return "", true
	}
	spec = dialer.Resolve(spec)
	if cfg.Proxy.OfficialOnly() || grokbot.NeedsBridge(spec) {
		d, err := dialer.Scoped(cfg.Proxy)
		if err != nil {
			slog.Warn("Gemini 代理桥没法用当前代理：" + err.Error())
			return "", true
		}
		pref := a.preferredBridgePort("gemini.managed", geminilaunch.ManagedRunning)
		u, busy, err := a.geminiBridge.EnsureAt("gemini\n"+spec, pref, grokbot.DialFunc(d))
		if err != nil {
			slog.Warn("Gemini 代理桥没能监听：" + err.Error())
			return "", true
		}
		if busy {
			return "", true
		}
		return u, false
	}
	a.geminiBridge.Close()
	u, ok := grokbot.HTTPProxyURL(spec)
	if !ok {
		return "", true
	}
	return u, false
}

// SyncGemini 按“接管 Gemini”开关处理正在运行的 Gemini 桌面端。没在运行不拉起。
func (a *App) SyncGemini() {
	if a.frozen.Load() {
		return
	}
	cfg := a.store.Get()
	if a.isolated.Load() {
		if cfg.TakeoverGemini {
			if proxyURL, keep := a.geminiProxy(cfg); !keep {
				slog.Info("调试实例：不改动 Gemini", "gemini_proxy", proxyHostOnly(proxyURL), "scope", cfg.Proxy.ScopeName())
			}
		}
		return
	}
	if !cfg.TakeoverGemini {
		if !a.ownsMark("gemini.managed") {
			return
		}
		if geminiApply("") == nil {
			a.dropMark("gemini.managed")
		}
		return
	}
	proxyURL, keep := a.geminiProxy(cfg)
	if keep {
		return
	}
	if geminiApply(proxyURL) == nil {
		a.keepMark("gemini.managed", proxyURL)
	}
}

// OpenGemini 冷启动 Gemini 桌面端。接管开着却给不出可靠代理时报错，绝不以直连方式启动。
func (a *App) OpenGemini() error {
	cfg := a.store.Get()
	var err error
	if !cfg.TakeoverGemini {
		slog.Info("启动 Gemini", "takeover", false)
		err = geminilaunch.Launch("")
	} else {
		proxyURL, keep := a.geminiProxy(cfg)
		if keep && !a.proxyReady() {
			return i18n.E("代理软件还没启动，等它启动后再打开 Gemini（不会以直连方式启动）", "Your proxy software is not running yet. Start it, then open Gemini (it is never started without the proxy)")
		}
		if keep {
			slog.Warn("没有启动 Gemini：拿不到可靠代理，不会改成直连")
			return i18n.E("代理地址无效或代理桥起不来，没有启动 Gemini（不会以直连方式启动）", "The proxy address is invalid or the proxy bridge could not start, so Gemini was not started (it is never started without the proxy)")
		}
		slog.Info("启动 Gemini", "takeover", true, "proxy", proxyHostOnly(proxyURL))
		err = geminilaunch.Launch(proxyURL)
		if err == nil && !a.isolated.Load() {
			a.keepMark("gemini.managed", proxyURL)
		}
	}
	if err != nil {
		slog.Warn("启动 Gemini 失败", "error", err.Error())
		return err
	}
	return nil
}
