package main

import (
	"bytes"
	"strings"
	"testing"

	"yuexi/internal/db"
)

func TestRunListUsers(t *testing.T) {
	path := swapTestDB(t)
	if _, err := db.CreateUser("alice", "hash1"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.CreateUser("bob", "hash2"); err != nil {
		t.Fatal(err)
	}
	t.Setenv("YUEXI_DB_PATH", path)

	var out bytes.Buffer
	if err := runListUsers(&out); err != nil {
		t.Fatalf("runListUsers: %v", err)
	}
	got := out.String()
	for _, want := range []string{"alice", "bob"} {
		if !strings.Contains(got, want) {
			t.Errorf("输出缺少用户 %s: %q", want, got)
		}
	}
	if strings.Contains(got, "hash") {
		t.Errorf("输出不应包含密码哈希: %q", got)
	}
}

func TestRunListUsersEmpty(t *testing.T) {
	path := swapTestDB(t)
	t.Setenv("YUEXI_DB_PATH", path)

	var out bytes.Buffer
	if err := runListUsers(&out); err != nil {
		t.Fatalf("runListUsers: %v", err)
	}
	if !strings.Contains(out.String(), "暂无用户") {
		t.Errorf("空库应提示暂无用户, got %q", out.String())
	}
}

func TestRunListUsersMissingDB(t *testing.T) {
	t.Setenv("YUEXI_DB_PATH", t.TempDir()+"/missing.db")
	if err := runListUsers(&bytes.Buffer{}); err == nil {
		t.Fatal("数据库不存在时应报错")
	}
}
