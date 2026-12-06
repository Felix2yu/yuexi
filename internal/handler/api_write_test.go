package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"yuexi/internal/db"

	"github.com/go-chi/chi/v5"
)

func writeAPIRouter() http.Handler {
	r := chi.NewRouter()
	r.Use(AuthMiddleware)
	r.Post("/api/persons", PersonCreateAPI)
	r.Put("/api/persons/{id}", PersonWriteAPI)
	r.Delete("/api/persons/{id}", PersonWriteAPI)
	r.Post("/api/records", RecordCreateAPI)
	r.Put("/api/records/{id}", RecordWriteAPI)
	r.Delete("/api/records/{id}", RecordWriteAPI)
	return r
}

func TestAPIWritePersonAndRecord(t *testing.T) {
	srv := writeAPIRouter()
	_, cookie := authedUser(t)

	// 新建记录人
	body := `{"name":"测试人","cycle_length":30,"period_length":6}`
	rr := httptest.NewRecorder()
	srv.ServeHTTP(rr, reqWithCookie(http.MethodPost, "/api/persons", strings.NewReader(body), cookie))
	if rr.Code != http.StatusOK {
		t.Fatalf("create person status=%d body=%s", rr.Code, rr.Body.String())
	}
	var person db.Person
	if err := json.Unmarshal(rr.Body.Bytes(), &person); err != nil || person.ID == 0 {
		t.Fatalf("person decode: %v %+v", err, person)
	}

	// 新建经期记录
	recBody := `{"person_id":` + strconv.FormatInt(person.ID, 10) + `,"start_date":"2026-12-01","end_date":"2026-12-05","note":"ok"}`
	rr = httptest.NewRecorder()
	srv.ServeHTTP(rr, reqWithCookie(http.MethodPost, "/api/records", strings.NewReader(recBody), cookie))
	if rr.Code != http.StatusOK {
		t.Fatalf("create record status=%d body=%s", rr.Code, rr.Body.String())
	}
	var record db.Record
	if err := json.Unmarshal(rr.Body.Bytes(), &record); err != nil || record.ID == 0 {
		t.Fatalf("record decode: %v %+v", err, record)
	}

	// 编辑记录
	rr = httptest.NewRecorder()
	srv.ServeHTTP(rr, reqWithCookie(http.MethodPut, "/api/records/"+strconv.FormatInt(record.ID, 10),
		strings.NewReader(`{"start_date":"2026-12-01","end_date":"","note":"改过"}`), cookie))
	if rr.Code != http.StatusOK {
		t.Fatalf("update record status=%d body=%s", rr.Code, rr.Body.String())
	}

	// 删除记录
	rr = httptest.NewRecorder()
	srv.ServeHTTP(rr, reqWithCookie(http.MethodDelete, "/api/records/"+strconv.FormatInt(record.ID, 10), nil, cookie))
	if rr.Code != http.StatusOK {
		t.Fatalf("delete record status=%d body=%s", rr.Code, rr.Body.String())
	}
}

func TestAPIWriteRejectsForeignPerson(t *testing.T) {
	srv := writeAPIRouter()
	_, owner := authedUser(t)
	_, other := authedUser(t)

	rr := httptest.NewRecorder()
	srv.ServeHTTP(rr, reqWithCookie(http.MethodPost, "/api/persons",
		strings.NewReader(`{"name":"owner"}`), owner))
	if rr.Code != http.StatusOK {
		t.Fatalf("create person: %d %s", rr.Code, rr.Body.String())
	}
	var person db.Person
	_ = json.Unmarshal(rr.Body.Bytes(), &person)

	// 另一个用户不能编辑或删除
	for _, method := range []string{http.MethodPut, http.MethodDelete} {
		rr = httptest.NewRecorder()
		srv.ServeHTTP(rr, reqWithCookie(method, "/api/persons/"+strconv.FormatInt(person.ID, 10),
			strings.NewReader(`{"name":"hacked"}`), other))
		if rr.Code != http.StatusNotFound {
			t.Errorf("%s 越权应 404，got %d", method, rr.Code)
		}
	}
}
