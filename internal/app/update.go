package app

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"cursor-inner/internal/dialer"
	"cursor-inner/internal/grokbot"
	"cursor-inner/internal/logx"
	"cursor-inner/internal/selfupdate"
	"cursor-inner/internal/takeover"
)

// SetUpdater 挂上自更新。没挂时配置页不显示更新区。
func (a *App) SetUpdater(u *selfupdate.Updater) { a.upd = u }

// UpdateProxy 给更新器用：配置了出站代理时返回它的拨号函数（默认路径失败时才用）。
func (a *App) UpdateProxy() (selfupdate.DialFunc, bool) {
	cfg := a.store.Get()
	if _, on, err := dialer.EffectiveAddress(cfg.Proxy); err != nil || !on {
		return nil, false
	}
	d, err := dialer.FromProxy(cfg.Proxy)
	if err != nil || d == nil {
		return nil, false
	}
	return selfupdate.DialFunc(d), true
}

// Freeze 在交接开始时停掉会重新监听或改 Grok 参数的后台同步，避免和新进程抢端口。
func (a *App) Freeze(on bool) {
	a.frozen.Store(on)
	// 交出期间本进程的接管暂时不在运行，不是故障；回滚后重新计宽限。
	if on {
		a.tracker().SetPhase(takeover.PhaseHandover)
	} else {
		a.tracker().SetPhase(takeover.PhaseSettled)
	}
}

// ReleaseBridge / ReclaimBridge 交出、收回 Grok / Codex / Antigravity 代理桥的监听。
func (a *App) ReleaseBridge() error {
	bridges := []*grokbot.Bridge{&a.bridge, &a.codexBridge, &a.antiBridge, &a.geminiBridge}
	for i, br := range bridges {
		if err := br.Release(); err != nil {
			for j := i - 1; j >= 0; j-- {
				_ = bridges[j].Reclaim()
			}
			return err
		}
	}
	return nil
}

func (a *App) ReclaimBridge() error {
	var firstErr error
	for _, br := range []*grokbot.Bridge{&a.bridge, &a.codexBridge, &a.antiBridge, &a.geminiBridge} {
		if err := br.Reclaim(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

var errNoUpdater = errors.New("这个版本没有启用自动更新")

func (a *App) UpdateStatus() (selfupdate.Status, error) {
	if a.upd == nil {
		return selfupdate.Status{}, errNoUpdater
	}
	return a.upd.Status(), nil
}

// WatchUpdate 订阅更新进度（配置页的实时推送用，和控制台进度条是同一份数据）。
func (a *App) WatchUpdate() (*selfupdate.Watch, error) {
	if a.upd == nil {
		return nil, errNoUpdater
	}
	return a.upd.Watch(), nil
}

// CheckUpdate 检查一次。auto 为真是配置页打开时的启动检查，每个进程只跑一次。
func (a *App) CheckUpdate(auto bool) (selfupdate.Status, error) {
	if a.upd == nil {
		return selfupdate.Status{}, errNoUpdater
	}
	if auto && !a.proxyReady() {
		// 开机时代理软件还没起来：这次自动检查推迟到代理就绪后，不报“检查更新失败”。
		a.updPending.Store(true)
		slog.Info("代理还没就绪，自动检查更新推迟到代理就绪后", logx.FileOnly)
		return a.upd.Status(), nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	return a.upd.Check(ctx, auto), nil
}

// ApplyUpdate 在后台下载并交接，立即返回；进度看 UpdateStatus。
func (a *App) ApplyUpdate() error {
	if a.upd == nil {
		return errNoUpdater
	}
	if st := a.upd.Status(); st.State != selfupdate.StateAvailable {
		return errors.New("没有可用的更新，先检查更新")
	}
	go func() {
		// 等自定义模型回合结束最多 30 分钟，之后推迟。
		ctx, cancel := context.WithTimeout(context.Background(), 40*time.Minute)
		defer cancel()
		_ = a.upd.Apply(ctx)
	}()
	return nil
}
