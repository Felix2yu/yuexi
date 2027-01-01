package db

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
)

// ErrUserNotFound 表示按用户名找不到用户。
var ErrUserNotFound = errors.New("用户不存在")

// OpenForMaintenance 以读写方式打开一个已存在的数据库文件，供离线管理命令
// （reset-password 等）使用。与 Init 不同：不创建目录、不跑迁移、不做种子写入，
// 文件不存在时直接报错，避免管理命令顺手新建一个空库。
func OpenForMaintenance(dbPath string) (*sql.DB, error) {
	if _, err := os.Stat(dbPath); err != nil {
		return nil, fmt.Errorf("数据文件不可用: %w", err)
	}

	dsn := fmt.Sprintf("file:%s?_pragma=busy_timeout(5000)", dbPath)
	sqlDB, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("打开数据库失败: %w", err)
	}

	// 单连接即可满足离线管理命令，也避免多开多余的 -shm 句柄。
	sqlDB.SetMaxOpenConns(1)
	if err := sqlDB.Ping(); err != nil {
		sqlDB.Close()
		return nil, fmt.Errorf("连接数据库失败: %w", err)
	}
	return sqlDB, nil
}

// ListUsers 返回所有用户（按 ID 升序），不包含密码哈希。
func ListUsers(sqlDB *sql.DB) ([]User, error) {
	rows, err := sqlDB.Query("SELECT id, username, COALESCE(created_at, '') FROM users ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var users []User
	for rows.Next() {
		var u User
		if err := rows.Scan(&u.ID, &u.Username, &u.CreatedAt); err != nil {
			return nil, err
		}
		users = append(users, u)
	}
	return users, rows.Err()
}

// ResetUserPassword 更新指定用户名的新密码哈希，并在同一事务中清除该用户的
// 全部会话，返回该用户的 ID。用户不存在时返回 ErrUserNotFound。
func ResetUserPassword(sqlDB *sql.DB, username, passwordHash string) (int64, error) {
	tx, err := sqlDB.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	var userID int64
	err = tx.QueryRow("SELECT id FROM users WHERE username = ?", username).Scan(&userID)
	if err == sql.ErrNoRows {
		return 0, ErrUserNotFound
	}
	if err != nil {
		return 0, err
	}

	if _, err := tx.Exec("UPDATE users SET password_hash = ? WHERE id = ?", passwordHash, userID); err != nil {
		return 0, err
	}
	if _, err := tx.Exec("DELETE FROM sessions WHERE user_id = ?", userID); err != nil {
		return 0, err
	}

	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return userID, nil
}
