//go:build !windows

package geminilaunch

import (
	"os"
	"os/exec"
	"runtime"
)

// Launch 在非 Windows 上冷启动 Gemini 桌面端（不触发命令行 gemini CLI）。
func Launch(proxyURL string) error {
	if runtime.GOOS == "darwin" {
		cmdArgs := []string{"-a", "Gemini"}
		if args := Args(proxyURL); len(args) > 0 {
			cmdArgs = append(cmdArgs, "--args")
			cmdArgs = append(cmdArgs, args...)
		}
		cmd := exec.Command("open", cmdArgs...)
		cmd.Env = Env(proxyURL, os.Environ())
		if err := cmd.Start(); err != nil {
			return err
		}
		go func() { _ = cmd.Wait() }()
		return nil
	}
	candidates := []string{
		"/opt/google/gemini/gemini-desktop",
		"/opt/Gemini/gemini-desktop",
		"/usr/bin/gemini-desktop",
	}
	path, err := findGemini(candidates, func() (string, error) { return exec.LookPath("gemini-desktop") })
	if err != nil {
		return err
	}
	cmd := exec.Command(path, Args(proxyURL)...)
	cmd.Env = Env(proxyURL, os.Environ())
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}
