package main

import (
	"fmt"
	"io"
	"text/tabwriter"

	"yuexi/internal/db"
)

// runListUsers 实现 `yuexi list-users`：列出数据库中的全部用户（不含密码哈希）。
func runListUsers(out io.Writer) error {
	sqlDB, err := db.OpenForMaintenance(dbPathFromEnv())
	if err != nil {
		return err
	}
	defer sqlDB.Close()

	users, err := db.ListUsers(sqlDB)
	if err != nil {
		return fmt.Errorf("查询用户失败: %w", err)
	}
	if len(users) == 0 {
		fmt.Fprintln(out, "暂无用户")
		return nil
	}

	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "ID\t用户名\t创建时间")
	for _, u := range users {
		fmt.Fprintf(w, "%d\t%s\t%s\n", u.ID, u.Username, u.CreatedAt)
	}
	return w.Flush()
}
