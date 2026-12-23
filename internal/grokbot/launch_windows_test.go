//go:build windows

package grokbot

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func makeFakeGrokExe(t *testing.T) string {
	t.Helper()
	exe := filepath.Join(t.TempDir(), exeName)
	if err := os.WriteFile(exe, nil, 0o644); err != nil {
		t.Fatalf("create fake exe: %v", err)
	}
	return exe
}

func stubLaunchHooks(t *testing.T) {
	t.Helper()
	oldList, oldStop, oldStart := listGrok, stopGrok, startGrok
	oldCands, oldLookups := grokCandidates, grokLookups
	t.Cleanup(func() {
		listGrok, stopGrok, startGrok = oldList, oldStop, oldStart
		grokCandidates, grokLookups = oldCands, oldLookups
	})
	grokCandidates = func() []string { return nil }
	grokLookups = nil
}

func TestLaunchColdStartsWhenNotRunning(t *testing.T) {
	stubLaunchHooks(t)
	exe := makeFakeGrokExe(t)
	const proxy = "http://127.0.0.1:1080"

	listGrok = func() ([]process, error) { return nil, nil }
	grokCandidates = func() []string { return []string{exe} }
	stopped := 0
	stopGrok = func() error { stopped++; return nil }
	var gotExe, gotProxy string
	started := 0
	startGrok = func(path, proxyURL string) error {
		started++
		gotExe, gotProxy = path, proxyURL
		return nil
	}

	if err := Launch(proxy); err != nil {
		t.Fatalf("Launch: %v", err)
	}
	if stopped != 0 {
		t.Fatalf("未运行时不应调用 stopGrok，实际=%d", stopped)
	}
	if started != 1 || gotExe != exe || gotProxy != proxy {
		t.Fatalf("期望启动 (%q, %q) 一次，实际 count=%d (%q, %q)", exe, proxy, started, gotExe, gotProxy)
	}
}

// 复现 Grok Bot 关闭主窗口后仍靠托盘/后台窗口驻留：旧实现见到已有进程直接 return nil，
// 点击「启动 Grok」无任何反应。现应不杀进程、再次调用 startGrok 触发 Electron second-instance 唤醒主窗口，
// 并优先沿用运行中进程的可执行文件路径。
func TestLaunchWakesRoutedInstanceWithoutRestart(t *testing.T) {
	stubLaunchHooks(t)
	exe := makeFakeGrokExe(t)
	const proxy = "http://127.0.0.1:1080"
	cmdline := `"` + exe + `" ` + strings.Join(ProxyArgs(proxy), " ")

	listGrok = func() ([]process, error) {
		return []process{{ExecutablePath: exe, CommandLine: cmdline}}, nil
	}
	stopped := 0
	stopGrok = func() error { stopped++; return nil }
	var gotExe, gotProxy string
	started := 0
	startGrok = func(path, proxyURL string) error {
		started++
		gotExe, gotProxy = path, proxyURL
		return nil
	}

	if err := Launch(proxy); err != nil {
		t.Fatalf("Launch: %v", err)
	}
	if stopped != 0 {
		t.Fatalf("代理已匹配时不应重启，实际 stopped=%d", stopped)
	}
	if started != 1 || gotExe != exe || gotProxy != proxy {
		t.Fatalf("期望唤醒 (%q, %q) 一次，实际 count=%d (%q, %q)", exe, proxy, started, gotExe, gotProxy)
	}
}

func TestLaunchRestartsMismatchedProxyInstance(t *testing.T) {
	stubLaunchHooks(t)
	exe := makeFakeGrokExe(t)
	const proxy = "http://127.0.0.1:1080"

	listGrok = func() ([]process, error) {
		return []process{{ExecutablePath: exe, CommandLine: `"` + exe + `"`}}, nil
	}
	var order []string
	stopGrok = func() error {
		order = append(order, "stop")
		return nil
	}
	startGrok = func(path, proxyURL string) error {
		order = append(order, "start:"+path+":"+proxyURL)
		return nil
	}

	if err := Launch(proxy); err != nil {
		t.Fatalf("Launch: %v", err)
	}
	want := "stop,start:" + exe + ":" + proxy
	if got := strings.Join(order, ","); got != want {
		t.Fatalf("期望先停后启 %q，实际 %q", want, got)
	}
}

func TestLaunchRestartsProxiedInstanceWhenTakeoverOff(t *testing.T) {
	stubLaunchHooks(t)
	exe := makeFakeGrokExe(t)
	cmdline := `"` + exe + `" ` + strings.Join(ProxyArgs("http://127.0.0.1:1080"), " ")

	listGrok = func() ([]process, error) {
		return []process{{ExecutablePath: exe, CommandLine: cmdline}}, nil
	}
	var order []string
	stopGrok = func() error {
		order = append(order, "stop")
		return nil
	}
	startGrok = func(path, proxyURL string) error {
		order = append(order, "start:"+proxyURL)
		return nil
	}

	if err := Launch(""); err != nil {
		t.Fatalf("Launch: %v", err)
	}
	if got := strings.Join(order, ","); got != "stop,start:" {
		t.Fatalf("关闭接管时应先停掉带代理实例再直连重启，实际 %q", got)
	}
}

func TestLaunchAbortsWhenMismatchedInstanceSurvivesStop(t *testing.T) {
	stubLaunchHooks(t)
	exe := makeFakeGrokExe(t)

	listGrok = func() ([]process, error) {
		return []process{{ExecutablePath: exe, CommandLine: `"` + exe + `"`}}, nil
	}
	stopGrok = func() error { return errors.New("Access is denied.") }
	started := false
	startGrok = func(string, string) error { started = true; return nil }

	if err := Launch("http://127.0.0.1:1080"); err == nil {
		t.Fatal("未接管进程无法结束时应返回错误")
	}
	if started {
		t.Fatal("未接管进程仍在运行时不应继续启动")
	}
}
