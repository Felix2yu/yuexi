package db

import (
	"database/sql"
	"strings"
	"sync"
	"time"
)

func normalizeDate(s string) string {
	if s == "" {
		return s
	}
	if idx := strings.Index(s, "T"); idx != -1 {
		return s[:idx]
	}
	return s
}

// User CRUD

func CreateUser(username, passwordHash string) (*User, error) {
	result, err := DB.Exec("INSERT INTO users (username, password_hash) VALUES (?, ?)", username, passwordHash)
	if err != nil {
		return nil, err
	}
	id, _ := result.LastInsertId()
	return GetUser(id)
}

func GetUser(id int64) (*User, error) {
	var u User
	err := DB.QueryRow("SELECT id, username, password_hash, COALESCE(created_at, '') FROM users WHERE id = ?", id).
		Scan(&u.ID, &u.Username, &u.PasswordHash, &u.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func GetUserByUsername(username string) (*User, error) {
	var u User
	err := DB.QueryRow("SELECT id, username, password_hash, COALESCE(created_at, '') FROM users WHERE username = ?", username).
		Scan(&u.ID, &u.Username, &u.PasswordHash, &u.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func UserCount() int {
	var cnt int
	DB.QueryRow("SELECT COUNT(*) FROM users").Scan(&cnt)
	return cnt
}

func UpdateUserPassword(userID int64, passwordHash string) error {
	_, err := DB.Exec("UPDATE users SET password_hash = ? WHERE id = ?", passwordHash, userID)
	return err
}

// Session CRUD

type SessionData struct {
	Token    string
	UserID   int64
	Username string
}

func CreateSession(token string, userID int64, username string, expiresAt string) error {
	// Drop any prior cache entry for this token (defensive; tokens are random).
	sessionCache.Delete(token)
	_, err := DB.Exec("INSERT INTO sessions (token, user_id, username, expires_at) VALUES (?, ?, ?, ?)",
		token, userID, username, expiresAt)
	return err
}

// sessionCache is an in-process cache of valid sessions keyed by token. It
// removes a database round-trip from every authenticated request. Entries are
// invalidated on login/logout/expiration/user-deletion. Safe for the
// single-instance (SQLite) deployment this app targets.
var sessionCache sync.Map // token -> cachedSession

type cachedSession struct {
	token     string
	userID    int64
	username  string
	expiresAt string
}

func GetSession(token string) (*SessionData, error) {
	if v, ok := sessionCache.Load(token); ok {
		cs := v.(cachedSession)
		if !sessionExpired(cs.expiresAt) {
			return &SessionData{Token: cs.token, UserID: cs.userID, Username: cs.username}, nil
		}
		sessionCache.Delete(token)
	}

	var s SessionData
	var expiresAt string
	err := DB.QueryRow("SELECT token, user_id, username, expires_at FROM sessions WHERE token = ?", token).
		Scan(&s.Token, &s.UserID, &s.Username, &expiresAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	// Check if expired. Compare as time values rather than raw strings, because
	// SQLite's DATETIME affinity may normalize the stored value (e.g. to RFC3339).
	if sessionExpired(expiresAt) {
		// 过期会话删不掉只会留下一条无用的行，不影响本次请求
		_, _ = DB.Exec("DELETE FROM sessions WHERE token = ?", token)
		sessionCache.Delete(token)
		return nil, nil
	}
	sessionCache.Store(token, cachedSession{token, s.UserID, s.Username, expiresAt})
	return &s, nil
}

// sessionExpired reports whether the given expiry timestamp is in the past.
func sessionExpired(expiresAt string) bool {
	layouts := []string{time.RFC3339, "2006-01-02 15:04:05", "2006-01-02T15:04:05"}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, expiresAt); err == nil {
			return t.Before(time.Now())
		}
	}
	return expiresAt < time.Now().Format("2006-01-02 15:04:05")
}

func DeleteSession(token string) error {
	sessionCache.Delete(token)
	_, err := DB.Exec("DELETE FROM sessions WHERE token = ?", token)
	return err
}

func DeleteExpiredSessions() error {
	// Compare against an RFC3339 value so it sorts consistently with the
	// normalized form SQLite stores for DATETIME columns.
	_, err := DB.Exec("DELETE FROM sessions WHERE expires_at < ?", time.Now().Format(time.RFC3339))
	// Cache may hold expired entries; clear it and let the next lookup refresh.
	sessionCache.Range(func(k, _ interface{}) bool {
		sessionCache.Delete(k)
		return true
	})
	return err
}

func DeleteUserSessions(userID int64) error {
	sessionCache.Range(func(k, v interface{}) bool {
		if v.(cachedSession).userID == userID {
			sessionCache.Delete(k)
		}
		return true
	})
	_, err := DB.Exec("DELETE FROM sessions WHERE user_id = ?", userID)
	return err
}

// Person CRUD

func GetPersonsByUser(userID int64) ([]Person, error) {
	rows, err := DB.Query("SELECT id, user_id, name, cycle_length, period_length, COALESCE(created_at, '') FROM persons WHERE user_id = ? ORDER BY id", userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var persons []Person
	for rows.Next() {
		var p Person
		if err := rows.Scan(&p.ID, &p.UserID, &p.Name, &p.CycleLength, &p.PeriodLength, &p.CreatedAt); err != nil {
			return nil, err
		}
		persons = append(persons, p)
	}
	return persons, nil
}

func GetAllPersons() ([]Person, error) {
	rows, err := DB.Query("SELECT id, name, cycle_length, period_length, COALESCE(created_at, '') FROM persons ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var persons []Person
	for rows.Next() {
		var p Person
		if err := rows.Scan(&p.ID, &p.Name, &p.CycleLength, &p.PeriodLength, &p.CreatedAt); err != nil {
			return nil, err
		}
		persons = append(persons, p)
	}
	return persons, nil
}

func GetPerson(id int64) (*Person, error) {
	var p Person
	err := DB.QueryRow("SELECT id, user_id, name, cycle_length, period_length, COALESCE(created_at, '') FROM persons WHERE id = ?", id).
		Scan(&p.ID, &p.UserID, &p.Name, &p.CycleLength, &p.PeriodLength, &p.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func CreatePerson(userID int64, name string, cycleLength, periodLength int) (*Person, error) {
	result, err := DB.Exec("INSERT INTO persons (user_id, name, cycle_length, period_length) VALUES (?, ?, ?, ?)",
		userID, name, cycleLength, periodLength)
	if err != nil {
		return nil, err
	}
	id, _ := result.LastInsertId()
	return GetPerson(id)
}

func UpdatePerson(id int64, name string, cycleLength, periodLength int) error {
	_, err := DB.Exec("UPDATE persons SET name = ?, cycle_length = ?, period_length = ? WHERE id = ?",
		name, cycleLength, periodLength, id)
	return err
}

func DeletePerson(id int64) error {
	_, err := DB.Exec("DELETE FROM records WHERE person_id = ?", id)
	if err != nil {
		return err
	}
	_, err = DB.Exec("DELETE FROM persons WHERE id = ?", id)
	return err
}

func GetAllRecords() ([]Record, error) {
	rows, err := DB.Query("SELECT id, person_id, start_date, end_date, COALESCE(note, ''), COALESCE(created_at, '') FROM records ORDER BY start_date DESC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	records := make([]Record, 0)
	for rows.Next() {
		var r Record
		var endDate sql.NullString
		if err := rows.Scan(&r.ID, &r.PersonID, &r.StartDate, &endDate, &r.Note, &r.CreatedAt); err != nil {
			return nil, err
		}
		r.StartDate = normalizeDate(r.StartDate)
		r.CreatedAt = normalizeDate(r.CreatedAt)
		if endDate.Valid {
			s := normalizeDate(endDate.String)
			r.EndDate = &s
		}
		records = append(records, r)
	}
	return records, nil
}

func GetRecordsByUser(userID int64) ([]Record, error) {
	rows, err := DB.Query(`SELECT r.id, r.person_id, r.start_date, r.end_date, COALESCE(r.note, ''), COALESCE(r.created_at, '')
		FROM records r
		JOIN persons p ON r.person_id = p.id
		WHERE p.user_id = ?
		ORDER BY r.start_date DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	records := make([]Record, 0)
	for rows.Next() {
		var r Record
		var endDate sql.NullString
		if err := rows.Scan(&r.ID, &r.PersonID, &r.StartDate, &endDate, &r.Note, &r.CreatedAt); err != nil {
			return nil, err
		}
		r.StartDate = normalizeDate(r.StartDate)
		r.CreatedAt = normalizeDate(r.CreatedAt)
		if endDate.Valid {
			s := normalizeDate(endDate.String)
			r.EndDate = &s
		}
		records = append(records, r)
	}
	return records, nil
}

// Record CRUD

func GetRecordsByPerson(personID int64) ([]Record, error) {
	rows, err := DB.Query("SELECT id, person_id, start_date, end_date, COALESCE(note, ''), COALESCE(created_at, '') FROM records WHERE person_id = ? ORDER BY start_date DESC", personID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	records := make([]Record, 0)
	for rows.Next() {
		var r Record
		var endDate sql.NullString
		if err := rows.Scan(&r.ID, &r.PersonID, &r.StartDate, &endDate, &r.Note, &r.CreatedAt); err != nil {
			return nil, err
		}
		r.StartDate = normalizeDate(r.StartDate)
		r.CreatedAt = normalizeDate(r.CreatedAt)
		if endDate.Valid {
			s := normalizeDate(endDate.String)
			r.EndDate = &s
		}
		records = append(records, r)
	}
	return records, nil
}

func GetRecordsByPersonAndMonth(personID int64, year, month int) ([]Record, error) {
	startDate := time.Date(year, time.Month(month), 1, 0, 0, 0, 0, time.Local).Format("2006-01-02")
	endDate := time.Date(year, time.Month(month+1), 0, 0, 0, 0, 0, time.Local).Format("2006-01-02")

	rows, err := DB.Query(`SELECT id, person_id, start_date, end_date, COALESCE(note, ''), COALESCE(created_at, '')
		FROM records WHERE person_id = ? AND start_date <= ? AND (end_date IS NULL OR end_date >= ?)
		ORDER BY start_date`, personID, endDate, startDate)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	records := make([]Record, 0)
	for rows.Next() {
		var r Record
		var endDate sql.NullString
		if err := rows.Scan(&r.ID, &r.PersonID, &r.StartDate, &endDate, &r.Note, &r.CreatedAt); err != nil {
			return nil, err
		}
		r.StartDate = normalizeDate(r.StartDate)
		r.CreatedAt = normalizeDate(r.CreatedAt)
		if endDate.Valid {
			s := normalizeDate(endDate.String)
			r.EndDate = &s
		}
		records = append(records, r)
	}
	return records, nil
}

func CreateRecord(personID int64, startDate string, endDate *string, note string) (*Record, error) {
	result, err := DB.Exec("INSERT INTO records (person_id, start_date, end_date, note) VALUES (?, ?, ?, ?)",
		personID, startDate, endDate, note)
	if err != nil {
		return nil, err
	}
	id, _ := result.LastInsertId()
	return getRecord(id)
}

func UpdateRecord(id int64, startDate string, endDate *string, note string) error {
	_, err := DB.Exec("UPDATE records SET start_date = ?, end_date = ?, note = ? WHERE id = ?",
		startDate, endDate, note, id)
	return err
}

func DeleteRecord(id int64) error {
	_, err := DB.Exec("DELETE FROM records WHERE id = ?", id)
	return err
}

// GetRecord 读取单条经期记录（供 JSON API 做归属校验与回读）。
func GetRecord(id int64) (*Record, error) {
	return getRecord(id)
}

func getRecord(id int64) (*Record, error) {
	var r Record
	var endDate sql.NullString
	err := DB.QueryRow("SELECT id, person_id, start_date, end_date, COALESCE(note, ''), COALESCE(created_at, '') FROM records WHERE id = ?", id).
		Scan(&r.ID, &r.PersonID, &r.StartDate, &endDate, &r.Note, &r.CreatedAt)
	if err != nil {
		return nil, err
	}
	r.StartDate = normalizeDate(r.StartDate)
	r.CreatedAt = normalizeDate(r.CreatedAt)
	if endDate.Valid {
		s := normalizeDate(endDate.String)
		r.EndDate = &s
	}
	return &r, nil
}

// Notification Config

type NotificationConfig struct {
	Enabled      bool   `json:"enabled"`
	NotifyURL    string `json:"notify_url"`
	DaysBefore   int    `json:"days_before"`
	LastNotified string `json:"last_notified"`
}

func GetNotificationConfig(userID int64) NotificationConfig {
	var cfg NotificationConfig
	var enabled int
	var daysBefore int
	err := DB.QueryRow("SELECT enabled, notify_url, days_before, COALESCE(last_notified, '') FROM notification_config WHERE user_id = ?", userID).
		Scan(&enabled, &cfg.NotifyURL, &daysBefore, &cfg.LastNotified)
	if err != nil {
		return NotificationConfig{DaysBefore: 3}
	}
	cfg.Enabled = enabled == 1
	cfg.DaysBefore = daysBefore
	return cfg
}

func SaveNotificationConfig(userID int64, cfg NotificationConfig) error {
	enabled := 0
	if cfg.Enabled {
		enabled = 1
	}
	_, err := DB.Exec(`INSERT INTO notification_config (user_id, enabled, notify_url, days_before, last_notified)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(user_id) DO UPDATE SET enabled=?, notify_url=?, days_before=?, last_notified=?`,
		userID, enabled, cfg.NotifyURL, cfg.DaysBefore, cfg.LastNotified,
		enabled, cfg.NotifyURL, cfg.DaysBefore, cfg.LastNotified)
	return err
}

func UpdateNotificationLastNotified(userID int64, date string) error {
	_, err := DB.Exec("UPDATE notification_config SET last_notified = ? WHERE user_id = ?", date, userID)
	return err
}

// DailyLog CRUD

func GetDailyLogsByPerson(personID int64) ([]DailyLog, error) {
	rows, err := DB.Query("SELECT id, person_id, date, flow_level, COALESCE(symptoms, ''), COALESCE(note, ''), weight, temperature, COALESCE(created_at, '') FROM daily_logs WHERE person_id = ? ORDER BY date DESC", personID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	logs := make([]DailyLog, 0)
	for rows.Next() {
		var l DailyLog
		var flowLevel sql.NullInt64
		var weight, temperature sql.NullFloat64
		if err := rows.Scan(&l.ID, &l.PersonID, &l.Date, &flowLevel, &l.Symptoms, &l.Note, &weight, &temperature, &l.CreatedAt); err != nil {
			return nil, err
		}
		if flowLevel.Valid {
			v := int(flowLevel.Int64)
			l.FlowLevel = &v
		}
		if weight.Valid {
			l.Weight = &weight.Float64
		}
		if temperature.Valid {
			l.Temperature = &temperature.Float64
		}
		l.Date = normalizeDate(l.Date)
		l.CreatedAt = normalizeDate(l.CreatedAt)
		logs = append(logs, l)
	}
	return logs, nil
}

func GetDailyLog(personID int64, date string) (*DailyLog, error) {
	var l DailyLog
	var flowLevel sql.NullInt64
	var weight, temperature sql.NullFloat64
	err := DB.QueryRow("SELECT id, person_id, date, flow_level, COALESCE(symptoms, ''), COALESCE(note, ''), weight, temperature, COALESCE(created_at, '') FROM daily_logs WHERE person_id = ? AND date = ?", personID, date).
		Scan(&l.ID, &l.PersonID, &l.Date, &flowLevel, &l.Symptoms, &l.Note, &weight, &temperature, &l.CreatedAt)
	if err != nil {
		return nil, err
	}
	if flowLevel.Valid {
		v := int(flowLevel.Int64)
		l.FlowLevel = &v
	}
	if weight.Valid {
		l.Weight = &weight.Float64
	}
	if temperature.Valid {
		l.Temperature = &temperature.Float64
	}
	l.Date = normalizeDate(l.Date)
	l.CreatedAt = normalizeDate(l.CreatedAt)
	return &l, nil
}

func UpsertDailyLog(personID int64, date string, flowLevel *int, symptoms, note string, weight, temperature *float64) error {
	_, err := DB.Exec(`INSERT INTO daily_logs (person_id, date, flow_level, symptoms, note, weight, temperature)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(person_id, date) DO UPDATE SET flow_level=?, symptoms=?, note=?, weight=?, temperature=?`,
		personID, date, flowLevel, symptoms, note, weight, temperature,
		flowLevel, symptoms, note, weight, temperature)
	return err
}

func DeleteDailyLog(personID int64, date string) error {
	_, err := DB.Exec("DELETE FROM daily_logs WHERE person_id = ? AND date = ?", personID, date)
	return err
}

func GetDailyLogsByUser(userID int64) ([]DailyLog, error) {
	rows, err := DB.Query(`SELECT dl.id, dl.person_id, dl.date, dl.flow_level, COALESCE(dl.symptoms, ''), COALESCE(dl.note, ''), dl.weight, dl.temperature, COALESCE(dl.created_at, '')
		FROM daily_logs dl
		JOIN persons p ON dl.person_id = p.id
		WHERE p.user_id = ?
		ORDER BY dl.date DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	logs := make([]DailyLog, 0)
	for rows.Next() {
		var l DailyLog
		var flowLevel sql.NullInt64
		var weight, temperature sql.NullFloat64
		if err := rows.Scan(&l.ID, &l.PersonID, &l.Date, &flowLevel, &l.Symptoms, &l.Note, &weight, &temperature, &l.CreatedAt); err != nil {
			return nil, err
		}
		if flowLevel.Valid {
			v := int(flowLevel.Int64)
			l.FlowLevel = &v
		}
		if weight.Valid {
			l.Weight = &weight.Float64
		}
		if temperature.Valid {
			l.Temperature = &temperature.Float64
		}
		l.Date = normalizeDate(l.Date)
		l.CreatedAt = normalizeDate(l.CreatedAt)
		logs = append(logs, l)
	}
	return logs, nil
}

func GetAllDailyLogs() ([]DailyLog, error) {
	rows, err := DB.Query("SELECT id, person_id, date, flow_level, COALESCE(symptoms, ''), COALESCE(note, ''), weight, temperature, COALESCE(created_at, '') FROM daily_logs ORDER BY date DESC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	logs := make([]DailyLog, 0)
	for rows.Next() {
		var l DailyLog
		var flowLevel sql.NullInt64
		var weight, temperature sql.NullFloat64
		if err := rows.Scan(&l.ID, &l.PersonID, &l.Date, &flowLevel, &l.Symptoms, &l.Note, &weight, &temperature, &l.CreatedAt); err != nil {
			return nil, err
		}
		if flowLevel.Valid {
			v := int(flowLevel.Int64)
			l.FlowLevel = &v
		}
		if weight.Valid {
			l.Weight = &weight.Float64
		}
		if temperature.Valid {
			l.Temperature = &temperature.Float64
		}
		l.Date = normalizeDate(l.Date)
		l.CreatedAt = normalizeDate(l.CreatedAt)
		logs = append(logs, l)
	}
	return logs, nil
}
