//go:build !windows && !darwin

package antiaccount

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"time"

	"cursor-inner/internal/i18n"
)

// Linux Secret Service：经 secret-tool 写 service=gemini username=antigravity（以及统一槽位 antigravity-unified）。
// GNOME 下 agy 从 login 集合读，secret-tool 默认写 default 集合：两个都写，
// login 失败不阻塞（default 成功即可用）。D-Bus 不可达时 10 秒超时退出。
const (
	credTarget      = "gemini"
	credUser        = "antigravity"
	credUnifiedUser = "antigravity-unified"
)

func secretToolStoreUser(collection, user string, payload []byte) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	args := []string{"store"}
	if collection != "" {
		args = append(args, "--collection="+collection, "--label=Password for '"+user+"' on 'gemini'")
	} else {
		args = append(args, "--label=gemini")
	}
	args = append(args, "service", credTarget, "username", user)
	cmd := exec.CommandContext(ctx, "secret-tool", args...)
	cmd.Stdin = bytes.NewReader(payload)
	out, err := cmd.CombinedOutput()
	if err != nil {
		if _, lookErr := exec.LookPath("secret-tool"); lookErr != nil {
			return i18n.E("没有 secret-tool（安装 libsecret-tools / libsecret 后可写入系统凭据库）", "secret-tool is missing (install libsecret-tools / libsecret to use the system credential store)")
		}
		return i18n.Wrap("写入系统凭据库失败："+string(out)+" ", "Writing the system credential store failed: "+string(out)+" ", err)
	}
	return nil
}

func keyringWrite(a Account) error {
	return keyringWriteRaw(keyringPayload(a))
}

func keyringWriteRaw(payload []byte) error {
	return keyringWriteRawUser(credUser, payload)
}

func keyringWriteRawUser(user string, payload []byte) error {
	loginErr := secretToolStoreUser("/org/freedesktop/secrets/collection/login", user, payload)
	defaultErr := secretToolStoreUser("", user, payload)
	if loginErr != nil && defaultErr != nil {
		return loginErr
	}
	return nil
}

func keyringRead() ([]byte, error) {
	return keyringReadUser(credUser)
}

func keyringReadUser(user string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, "secret-tool", "lookup", "service", credTarget, "username", user).Output()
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
	if _, lookErr := exec.LookPath("secret-tool"); lookErr != nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "secret-tool", "clear", "service", credTarget, "username", credUnifiedUser).CombinedOutput()
	if err != nil {
		return i18n.Wrap("清理 Linux 统一登录凭据失败："+string(out)+" ", "Clearing the Linux unified credential failed: "+string(out)+" ", err)
	}
	return nil
}
