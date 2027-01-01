package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"yuexi/internal/db"
)

// openPasswordInput 把内容写入临时文件当作 stdin：非终端，走管道分支。
func openPasswordInput(t *testing.T, content string) *os.File {
	t.Helper()
	f, err := os.CreateTemp(t.TempDir(), "stdin-*")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(content); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Seek(0, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	return f
}

// swapTestDB 把全局 db.DB 指向一个临时库，并在测试结束后还原。
func swapTestDB(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "yuexi.db")
	prev := db.DB
	t.Cleanup(func() {
		if db.DB != prev {
			db.DB.Close()
			db.DB = prev
		}
	})
	db.Init(path)
	return path
}

func TestRunResetPassword(t *testing.T) {
	path := swapTestDB(t)
	user, err := db.CreateUser("alice", "oldhash")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.CreateSession("token-1", user.ID, "alice", time.Now().Add(time.Hour).Format("2006-01-02 15:04:05")); err != nil {
		t.Fatal(err)
	}

	t.Setenv("YUEXI_DB_PATH", path)
	var out bytes.Buffer
	in := openPasswordInput(t, "newpassword123\n")
	if err := runResetPassword([]string{"alice"}, in, &out); err != nil {
		t.Fatalf("runResetPassword: %v", err)
	}

	got, err := db.GetUserByUsername("alice")
	if err != nil {
		t.Fatal(err)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(got.PasswordHash), []byte("newpassword123")); err != nil {
		t.Errorf("新密码校验失败: %v", err)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(got.PasswordHash), []byte("oldhash")); err == nil {
		t.Error("旧密码不应仍然有效")
	}

	var sessions int
	if err := db.DB.QueryRow("SELECT COUNT(*) FROM sessions WHERE user_id = ?", user.ID).Scan(&sessions); err != nil {
		t.Fatal(err)
	}
	if sessions != 0 {
		t.Errorf("会话未清除，剩余 %d 条", sessions)
	}
	if !strings.Contains(out.String(), "alice") {
		t.Errorf("输出未包含用户名: %q", out.String())
	}
}

func TestRunResetPasswordUnknownUser(t *testing.T) {
	path := swapTestDB(t)
	t.Setenv("YUEXI_DB_PATH", path)

	err := runResetPassword([]string{"nobody"}, openPasswordInput(t, "newpassword123\n"), &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "不存在") {
		t.Fatalf("期望用户不存在错误, got %v", err)
	}
}

func TestRunResetPasswordShortPassword(t *testing.T) {
	path := swapTestDB(t)
	user, _ := db.CreateUser("bob", "oldhash")
	t.Setenv("YUEXI_DB_PATH", path)

	err := runResetPassword([]string{"bob"}, openPasswordInput(t, "short\n"), &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "至少8个字符") {
		t.Fatalf("期望密码长度错误, got %v", err)
	}

	got, _ := db.GetUser(user.ID)
	if got.PasswordHash != "oldhash" {
		t.Errorf("校验失败时不应修改密码, hash = %q", got.PasswordHash)
	}
}

func TestRunResetPasswordUsage(t *testing.T) {
	if err := runResetPassword(nil, openPasswordInput(t, "newpassword123\n"), &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "用法") {
		t.Fatalf("期望用法提示, got %v", err)
	}
}

func TestRunResetPasswordMissingDB(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing.db")
	t.Setenv("YUEXI_DB_PATH", path)

	err := runResetPassword([]string{"alice"}, openPasswordInput(t, "newpassword123\n"), &bytes.Buffer{})
	if err == nil {
		t.Fatal("数据库不存在时应报错")
	}
	if _, statErr := os.Stat(path); !os.IsNotExist(statErr) {
		t.Fatalf("不应创建缺失的数据库文件, stat err = %v", statErr)
	}
}
