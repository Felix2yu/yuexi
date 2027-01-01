package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"golang.org/x/crypto/bcrypt"
	"golang.org/x/term"

	"yuexi/internal/db"
)

const resetPasswordUsage = "用法: yuexi reset-password <用户名>"

// runResetPassword 实现 `yuexi reset-password <用户名>`：管理员离线重置密码。
// 新密码从标准输入读取：终端下隐藏回显并二次确认；管道输入时读取第一行。
// 成功后清除该用户的全部服务端会话。
func runResetPassword(args []string, in *os.File, out io.Writer) error {
	if len(args) != 1 || strings.TrimSpace(args[0]) == "" {
		return errors.New(resetPasswordUsage)
	}
	username := strings.TrimSpace(args[0])

	newPassword, err := readNewPassword(in, out)
	if err != nil {
		return err
	}
	if len(newPassword) < 8 {
		return errors.New("新密码至少8个字符")
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("生成密码哈希失败: %w", err)
	}

	sqlDB, err := db.OpenForMaintenance(dbPathFromEnv())
	if err != nil {
		return err
	}
	defer sqlDB.Close()

	if _, err := db.ResetUserPassword(sqlDB, username, string(hash)); err != nil {
		if errors.Is(err, db.ErrUserNotFound) {
			return fmt.Errorf("用户 %s 不存在", username)
		}
		return fmt.Errorf("重置密码失败: %w", err)
	}

	fmt.Fprintf(out, "已重置用户 %s 的密码；若服务正在运行，请重启以立即失效已缓存的旧登录状态\n", username)
	return nil
}

func readNewPassword(in *os.File, out io.Writer) (string, error) {
	if term.IsTerminal(int(in.Fd())) {
		fmt.Fprint(out, "请输入新密码: ")
		first, err := term.ReadPassword(int(in.Fd()))
		fmt.Fprintln(out)
		if err != nil {
			return "", fmt.Errorf("读取密码失败: %w", err)
		}

		fmt.Fprint(out, "请再次输入新密码: ")
		second, err := term.ReadPassword(int(in.Fd()))
		fmt.Fprintln(out)
		if err != nil {
			return "", fmt.Errorf("读取密码失败: %w", err)
		}

		if string(first) != string(second) {
			return "", errors.New("两次密码不一致")
		}
		return string(first), nil
	}

	// 非交互（管道 / docker exec -i）：第一行即新密码。
	reader := bufio.NewReader(in)
	line, err := reader.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", fmt.Errorf("读取密码失败: %w", err)
	}
	password := strings.TrimRight(line, "\r\n")
	if password == "" {
		return "", errors.New("未从标准输入读取到新密码")
	}
	return password, nil
}
