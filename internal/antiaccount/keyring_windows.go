//go:build windows

package antiaccount

import (
	"errors"
	"syscall"

	"cursor-inner/internal/i18n"
	"cursor-inner/internal/winproc"
)

// 系统凭据库：传统槽位目标 gemini:antigravity，统一登录槽位目标 gemini:antigravity-unified，
// 均存原始 UTF-8 JSON。进程内直调 Win32（winproc.Cred*），不起 cmdkey / powershell 子进程。
const (
	credTarget        = "gemini:antigravity"
	credUser          = "antigravity"
	credUnifiedTarget = "gemini:antigravity-unified"
	credUnifiedUser   = "antigravity-unified"
)

func keyringWrite(a Account) error {
	return keyringWriteRaw(keyringPayload(a))
}

func keyringWriteRaw(payload []byte) error {
	if err := winproc.CredWrite(credTarget, credUser, payload); err != nil {
		return i18n.Wrap("写入 Windows 凭据库失败：", "Writing the Windows credential store failed: ", err)
	}
	return nil
}

func keyringRead() ([]byte, error) {
	return winproc.CredRead(credTarget)
}

func keyringReadInProcess() ([]byte, error) {
	return winproc.CredRead(credTarget)
}

func keyringReadUnified() ([]byte, error) {
	return winproc.CredRead(credUnifiedTarget)
}

func keyringReadUnifiedInProcess() ([]byte, error) {
	return winproc.CredRead(credUnifiedTarget)
}

func keyringWriteUnifiedRaw(payload []byte) error {
	if err := winproc.CredWrite(credUnifiedTarget, credUnifiedUser, payload); err != nil {
		return i18n.Wrap("恢复 Windows 统一登录凭据失败：", "Restoring the Windows unified credential failed: ", err)
	}
	return nil
}

func keyringDeleteUnified() error {
	err := winproc.CredDelete(credUnifiedTarget)
	if err == nil || errors.Is(err, syscall.ERROR_NOT_FOUND) {
		return nil
	}
	return i18n.Wrap("清理 Windows 统一登录凭据失败：", "Clearing the Windows unified credential failed: ", err)
}
