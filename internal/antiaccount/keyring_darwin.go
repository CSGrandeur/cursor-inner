//go:build darwin

package antiaccount

import (
	"encoding/base64"
	"errors"
	"os"
	"os/exec"
	"strings"

	"cursor-inner/internal/i18n"
)

// macOS Keychain：服务 gemini，传统账号 antigravity、统一登录账号 antigravity-unified。
// go-keyring 写的是 "go-keyring-base64:" 前缀 + base64(JSON)，读侧按同一约定解。
const (
	credTarget      = "gemini"
	credUser        = "antigravity"
	credUnifiedUser = "antigravity-unified"
)

func keyringWrite(a Account) error {
	return keyringWriteRaw(keyringPayload(a))
}

func keyringWriteRaw(payload []byte) error {
	return keyringWriteRawUser(credUser, payload)
}

func keyringWriteRawUser(user string, payload []byte) error {
	value := "go-keyring-base64:" + base64.StdEncoding.EncodeToString(payload)
	// add-generic-password -U 覆盖已有条目；-A 允许本机应用免弹窗读取。
	out, err := exec.Command("security", "add-generic-password", "-U", "-s", credTarget, "-a", user, "-w", value, "-A").CombinedOutput()
	if err != nil {
		return i18n.Wrap("写入 macOS 钥匙串失败："+strings.TrimSpace(string(out))+" ", "Writing the macOS Keychain failed: "+strings.TrimSpace(string(out))+" ", err)
	}
	return nil
}

func keyringRead() ([]byte, error) {
	return keyringReadUser(credUser)
}

func keyringReadUser(user string) ([]byte, error) {
	out, err := exec.Command("security", "find-generic-password", "-s", credTarget, "-a", user, "-w").Output()
	if err != nil {
		return nil, err
	}
	value := strings.TrimSpace(string(out))
	if raw, ok := strings.CutPrefix(value, "go-keyring-base64:"); ok {
		return base64.StdEncoding.DecodeString(raw)
	}
	return []byte(value), nil
}

func keyringReadInProcess() ([]byte, error) {
	return nil, os.ErrNotExist
}

func keyringReadUnified() ([]byte, error) {
	return keyringReadUser(credUnifiedUser)
}

func keyringReadUnifiedInProcess() ([]byte, error) {
	return nil, os.ErrNotExist
}

func keyringWriteUnifiedRaw(payload []byte) error {
	return keyringWriteRawUser(credUnifiedUser, payload)
}

func keyringDeleteUnified() error {
	out, err := exec.Command("security", "delete-generic-password", "-s", credTarget, "-a", credUnifiedUser).CombinedOutput()
	if err == nil {
		return nil
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) && exitErr.ExitCode() == 44 {
		return nil
	}
	if strings.Contains(strings.ToLower(string(out)), "could not be found") {
		return nil
	}
	return i18n.Wrap("清理 macOS 统一登录凭据失败："+strings.TrimSpace(string(out))+" ", "Clearing the macOS unified credential failed: "+strings.TrimSpace(string(out))+" ", err)
}
