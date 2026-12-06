package handler

import (
	"net/http"
	"strconv"
	"yuexi/internal/db"
)

func PersonList(w http.ResponseWriter, r *http.Request) {
	userID := GetUserID(r)
	persons, _ := db.GetPersonsByUser(userID)

	data := injectUser(r, map[string]interface{}{
		"Persons": persons,
	})

	tmpl, err := parseTemplates("layout.html", "person.html")
	if err != nil {
		http.Error(w, "Template error: "+err.Error(), 500)
		return
	}

	tmpl.ExecuteTemplate(w, "layout", data)
}

// PersonEdit 只负责渲染编辑页；写入统一走 PUT /api/persons/{id}。
func PersonEdit(w http.ResponseWriter, r *http.Request) {
	idStr := r.URL.Query().Get("id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		http.Redirect(w, r, "/person", http.StatusSeeOther)
		return
	}

	person, err := db.GetPerson(id)
	if err != nil || person.UserID != GetUserID(r) {
		http.Redirect(w, r, "/person", http.StatusSeeOther)
		return
	}

	data := injectUser(r, map[string]interface{}{
		"Person": person,
	})

	tmpl, err := parseTemplates("layout.html", "person_edit.html")
	if err != nil {
		http.Error(w, "Template error: "+err.Error(), 500)
		return
	}

	tmpl.ExecuteTemplate(w, "layout", data)
}
