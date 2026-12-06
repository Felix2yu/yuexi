package handler

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"yuexi/internal/db"

	"github.com/go-chi/chi/v5"
)

// JSON 写接口：给原生客户端用，避免依赖 HTML 表单 + 303。
// 权限沿用会话用户：所有对象都要校验归属，不能凭 id 越权。

func writeAPIJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeAPIError(w http.ResponseWriter, status int, message string) {
	writeAPIJSON(w, status, map[string]string{"error": message})
}

func pathID(r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		return 0, false
	}
	return id, true
}

func ownedPerson(personID, userID int64) (*db.Person, bool) {
	person, err := db.GetPerson(personID)
	if err != nil || person.UserID != userID {
		return nil, false
	}
	return person, true
}

func validateDay(raw string) bool {
	_, err := time.Parse("2006-01-02", raw)
	return err == nil
}

func normalizeEndDate(raw string) *string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	if !validateDay(raw) {
		return nil
	}
	return &raw
}

// PersonsAPI 新建记录人：POST /api/persons
func PersonCreateAPI(w http.ResponseWriter, r *http.Request) {
	userID := GetUserID(r)
	var body struct {
		Name         string `json:"name"`
		CycleLength  int    `json:"cycle_length"`
		PeriodLength int    `json:"period_length"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid request")
		return
	}
	name := strings.TrimSpace(body.Name)
	if name == "" {
		writeAPIError(w, http.StatusBadRequest, "name required")
		return
	}
	if body.CycleLength <= 0 {
		body.CycleLength = 28
	}
	if body.PeriodLength <= 0 {
		body.PeriodLength = 5
	}
	person, err := db.CreatePerson(userID, name, body.CycleLength, body.PeriodLength)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "写入失败: "+err.Error())
		return
	}
	writeAPIJSON(w, http.StatusOK, person)
}

// PersonAPI 编辑/删除记录人：PUT|DELETE /api/persons/{id}
func PersonWriteAPI(w http.ResponseWriter, r *http.Request) {
	userID := GetUserID(r)
	id, ok := pathID(r)
	if !ok {
		writeAPIError(w, http.StatusBadRequest, "invalid id")
		return
	}
	person, ok := ownedPerson(id, userID)
	if !ok {
		writeAPIError(w, http.StatusNotFound, "记录人不存在")
		return
	}
	switch r.Method {
	case http.MethodPut:
		var body struct {
			Name         string `json:"name"`
			CycleLength  int    `json:"cycle_length"`
			PeriodLength int    `json:"period_length"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeAPIError(w, http.StatusBadRequest, "invalid request")
			return
		}
		name := strings.TrimSpace(body.Name)
		if name == "" {
			writeAPIError(w, http.StatusBadRequest, "name required")
			return
		}
		if body.CycleLength <= 0 {
			body.CycleLength = 28
		}
		if body.PeriodLength <= 0 {
			body.PeriodLength = 5
		}
		if err := db.UpdatePerson(id, name, body.CycleLength, body.PeriodLength); err != nil {
			writeAPIError(w, http.StatusInternalServerError, "写入失败: "+err.Error())
			return
		}
		person.Name = name
		person.CycleLength = body.CycleLength
		person.PeriodLength = body.PeriodLength
		writeAPIJSON(w, http.StatusOK, person)
	case http.MethodDelete:
		if err := db.DeletePerson(id); err != nil {
			writeAPIError(w, http.StatusInternalServerError, "写入失败: "+err.Error())
			return
		}
		writeAPIJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	default:
		writeAPIError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

// RecordsAPI 新建经期记录：POST /api/records
func RecordCreateAPI(w http.ResponseWriter, r *http.Request) {
	userID := GetUserID(r)
	var body struct {
		PersonID  int64  `json:"person_id"`
		StartDate string `json:"start_date"`
		EndDate   string `json:"end_date"`
		Note      string `json:"note"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid request")
		return
	}
	if body.PersonID <= 0 || !validateDay(body.StartDate) {
		writeAPIError(w, http.StatusBadRequest, "person_id 与 start_date 必填")
		return
	}
	if end := strings.TrimSpace(body.EndDate); end != "" && !validateDay(end) {
		writeAPIError(w, http.StatusBadRequest, "end_date 格式应为 YYYY-MM-DD")
		return
	}
	if _, ok := ownedPerson(body.PersonID, userID); !ok {
		writeAPIError(w, http.StatusNotFound, "记录人不存在")
		return
	}
	record, err := db.CreateRecord(body.PersonID, body.StartDate, normalizeEndDate(body.EndDate), strings.TrimSpace(body.Note))
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "写入失败: "+err.Error())
		return
	}
	writeAPIJSON(w, http.StatusOK, record)
}

// RecordAPI 编辑/删除经期记录：PUT|DELETE /api/records/{id}
func RecordWriteAPI(w http.ResponseWriter, r *http.Request) {
	userID := GetUserID(r)
	id, ok := pathID(r)
	if !ok {
		writeAPIError(w, http.StatusBadRequest, "invalid id")
		return
	}
	record, err := db.GetRecord(id)
	if err != nil {
		writeAPIError(w, http.StatusNotFound, "记录不存在")
		return
	}
	if _, ok := ownedPerson(record.PersonID, userID); !ok {
		writeAPIError(w, http.StatusNotFound, "记录不存在")
		return
	}
	switch r.Method {
	case http.MethodPut:
		var body struct {
			StartDate string `json:"start_date"`
			EndDate   string `json:"end_date"`
			Note      string `json:"note"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeAPIError(w, http.StatusBadRequest, "invalid request")
			return
		}
		if !validateDay(body.StartDate) {
			writeAPIError(w, http.StatusBadRequest, "start_date 必填")
			return
		}
		if end := strings.TrimSpace(body.EndDate); end != "" && !validateDay(end) {
			writeAPIError(w, http.StatusBadRequest, "end_date 格式应为 YYYY-MM-DD")
			return
		}
		if err := db.UpdateRecord(id, body.StartDate, normalizeEndDate(body.EndDate), strings.TrimSpace(body.Note)); err != nil {
			writeAPIError(w, http.StatusInternalServerError, "写入失败: "+err.Error())
			return
		}
		record, _ = db.GetRecord(id)
		writeAPIJSON(w, http.StatusOK, record)
	case http.MethodDelete:
		if err := db.DeleteRecord(id); err != nil {
			writeAPIError(w, http.StatusInternalServerError, "写入失败: "+err.Error())
			return
		}
		writeAPIJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	default:
		writeAPIError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}
