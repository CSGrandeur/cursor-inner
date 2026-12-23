//go:build windows

package grokbot

import (
	"log/slog"

	"cursor-inner/internal/logx"
)

// 测试替换用。生产路径就是下面的 windowsCandidates / whereGrok / registryGrok。
var (
	grokCandidates = windowsCandidates
	grokLookups    = []func() (string, error){whereGrok, registryGrok}
)

// Launch 打开已安装的 Grok Bot；已有进程在跑时也会激活主窗口或按需重启接管，不会静默吞掉。
// proxyURL 非空时带上与 Apply 相同的代理参数和环境变量。
func Launch(proxyURL string) error {
	applyMu.Lock()
	defer applyMu.Unlock()
	procs, err := listGrok()
	if err != nil {
		return err
	}
	candidates := make([]string, 0, len(procs)+4)
	for _, p := range procs {
		if p.ExecutablePath != "" {
			candidates = append(candidates, p.ExecutablePath)
		}
	}
	candidates = append(candidates, grokCandidates()...)
	path, err := findGrok(candidates, grokLookups)
	if err != nil {
		return err
	}
	if len(procs) > 0 && ShouldRestart(cmds(procs), proxyURL) {
		if proxyURL == "" {
			slog.Info("已有带代理的 Grok Bot，先结束再直接重启", "exe", path, "running", len(procs), logx.FileOnly)
		} else {
			slog.Info("已有未接管的 Grok Bot，先结束再以代理重启", "exe", path, "running", len(procs), logx.FileOnly)
		}
		if err := stopAll(); err != nil {
			return err
		}
	} else if len(procs) > 0 {
		slog.Info("准备唤醒已运行的 Grok Bot", "exe", path, "running", len(procs), logx.FileOnly)
	} else {
		slog.Info("准备启动 Grok Bot", "exe", path, "running", 0, logx.FileOnly)
	}
	return startGrok(path, proxyURL)
}
