package web

import (
	"io"
	"net/http"
	"strconv"
	"strings"

	"http-anatomy/internal/inspector"
	"http-anatomy/internal/model"
	"http-anatomy/internal/store"
)

// maxFieldLen caps stored field lengths, in characters, to limit memory abuse.
const maxFieldLen = 200

// Error messages shown next to the control that failed: what happened, then
// what to do.
const (
	msgNameRequired = "名前が空です。文字を入れて、もう一度送ってください。"
	msgDuplicate    = "同じ名前のタスクがもうあります。別の名前にしてください。"
	msgFull         = "一覧がいっぱいです。どれかを削除してから、もう一度送ってください。"
	msgTodoGone     = "このタスクは、サーバーにもうありません。"
	msgUserGone     = "このユーザーは、サーバーにもういません。"
)

// toast returns an HX-Trigger header value that fires a client-side
// "showToast" event. kind is ASCII-only (created|replaced|deleted) so the
// header stays spec-compliant; the client maps it to display text.
func toast(kind string) string {
	return `{"showToast":{"kind":"` + kind + `"}}`
}

// clip trims whitespace and enforces maxFieldLen.
func clip(s string) string {
	s = strings.TrimSpace(s)
	n := 0
	for i := range s {
		if n == maxFieldLen {
			s = s[:i]
			break
		}
		n++
	}
	return strings.Clone(s) // a plain slice would keep the whole input alive
}

// origin returns the public base URL the page was requested on. Share images
// need absolute URLs, and the app does not know where it is deployed.
func origin(r *http.Request) string {
	if r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https" {
		return "https://" + r.Host
	}
	return "http://" + r.Host
}

// handleIndex renders the full two-pane page. A fresh visitor gets a session
// cookie here. A full load is not an HTMX request, so no exchange is recorded;
// the inspector shows the latest one, or stays empty when there is none.
func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	// A first-time visitor (no session cookie yet) gets one example each,
	// so the screen is never empty on arrival.
	_, hadSession := r.Cookie(sessionCookie)
	sid := sessionID(w, r)
	if hadSession != nil {
		s.store.SeedIfEmpty(sid)
	}
	view := PageView{
		Theme:     themeFrom(r),
		Origin:    origin(r),
		Todos:     buildTodosView(s.store.Todos(sid), "", "all"),
		Inspector: InspectorView{OOB: false, History: s.store.History(sid)},
		Waiting:   &model.Exchange{},
	}
	if len(view.Inspector.History) > 0 {
		view.Inspector.Current = &view.Inspector.History[0]
	}
	out, err := renderToString("page", view)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = io.WriteString(w, out)
}

// writeWithInspector emits the primary fragment plus the inspector as a
// single response: the inspector carries hx-swap-oob so one request updates
// two regions. The primary string is captured into the exchange first, so
// the inspector never renders its own OOB block.
func (s *Server) writeWithInspector(w http.ResponseWriter, r *http.Request, sid, primary string, status int, changes ...model.Change) {
	ex := inspector.BuildExchange(r, primary, status, w.Header())
	ex.Changes = changes
	s.store.AppendHistory(sid, ex)
	insp, err := renderToString("inspector", InspectorView{
		OOB:     true,
		Current: &ex,
		History: s.store.History(sid),
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, primary+insp)
}

// respondError sends an error fragment as the primary swap, still updating
// the inspector so the failed exchange is visible too. The HX-Re* headers put
// the message inside the row or form that asked, instead of replacing it.
func (s *Server) respondError(w http.ResponseWriter, r *http.Request, sid string, code int, msg string) {
	primary, err := renderToString("error", ErrorView{Code: code, Message: msg})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("HX-Retarget", "closest .slot")
	w.Header().Set("HX-Reswap", "beforeend")
	s.writeWithInspector(w, r, sid, primary, code)
}

// change compares a stored field before and after an update.
func change(r *http.Request, name, before, after string) model.Change {
	_, sent := r.PostForm[name]
	return model.Change{Name: name, Before: before, After: after, Sent: sent}
}

func todoChanges(r *http.Request, before, after model.Todo) []model.Change {
	return []model.Change{
		change(r, "title", before.Title, after.Title),
		change(r, "done", strconv.FormatBool(before.Done), strconv.FormatBool(after.Done)),
	}
}

// respondTodo sends the changed row (nil after a delete, so the row's
// outerHTML is replaced with nothing) and the counter above the list.
func (s *Server) respondTodo(w http.ResponseWriter, r *http.Request, sid string, row *model.Todo, status int, changes ...model.Change) {
	primary, err := renderToString("todo-change", TodoChange{
		Row:   row,
		Count: buildTodosView(s.store.Todos(sid), "", "all"),
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.writeWithInspector(w, r, sid, primary, status, changes...)
}

func (s *Server) handleTodosFragment(w http.ResponseWriter, r *http.Request) {
	sid := sessionID(w, r)
	view := buildTodosView(s.store.Todos(sid), r.URL.Query().Get("q"), r.URL.Query().Get("filter"))
	primary, err := renderToString("todos", view)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.writeWithInspector(w, r, sid, primary, http.StatusOK)
}

func (s *Server) handleUsersFragment(w http.ResponseWriter, r *http.Request) {
	sid := sessionID(w, r)
	primary, err := renderToString("users", s.store.Users(sid))
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.writeWithInspector(w, r, sid, primary, http.StatusOK)
}

func (s *Server) handleCreateTodo(w http.ResponseWriter, r *http.Request) {
	sid := sessionID(w, r)
	title := clip(r.FormValue("title"))
	if title == "" {
		s.respondError(w, r, sid, http.StatusUnprocessableEntity, msgNameRequired)
		return
	}
	t, err := s.store.AddTodoUnique(sid, title)
	if err != nil {
		msg := msgDuplicate
		if err == store.ErrFull {
			msg = msgFull
		}
		s.respondError(w, r, sid, http.StatusConflict, msg)
		return
	}
	w.Header().Set("HX-Trigger", toast("created"))
	s.respondTodo(w, r, sid, &t, http.StatusCreated)
}

// handlePutTodo fully replaces a todo (PUT, idempotent): both title and done
// come from the form. Contrast with PATCH, which updates a single field.
func (s *Server) handlePutTodo(w http.ResponseWriter, r *http.Request) {
	sid := sessionID(w, r)
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		s.respondError(w, r, sid, http.StatusNotFound, msgTodoGone)
		return
	}
	title := clip(r.FormValue("title"))
	if title == "" {
		s.respondError(w, r, sid, http.StatusUnprocessableEntity, msgNameRequired)
		return
	}
	done := r.FormValue("done") == "true" || r.FormValue("done") == "on"
	before, t, found := s.store.ReplaceTodo(sid, id, title, done)
	if !found {
		s.respondError(w, r, sid, http.StatusNotFound, msgTodoGone)
		return
	}
	w.Header().Set("HX-Trigger", toast("replaced"))
	s.respondTodo(w, r, sid, &t, http.StatusOK, todoChanges(r, before, t)...)
}

func (s *Server) handlePatchTodo(w http.ResponseWriter, r *http.Request) {
	sid := sessionID(w, r)
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		s.respondError(w, r, sid, http.StatusNotFound, msgTodoGone)
		return
	}
	_ = r.ParseForm()
	// A title field (edit form) means rename; its absence (toggle button)
	// means flip Done.
	if _, isEdit := r.PostForm["title"]; isEdit {
		title := clip(r.PostForm.Get("title"))
		if title == "" {
			s.respondError(w, r, sid, http.StatusUnprocessableEntity, msgNameRequired)
			return
		}
		before, t, found := s.store.UpdateTodo(sid, id, title)
		if !found {
			s.respondError(w, r, sid, http.StatusNotFound, msgTodoGone)
			return
		}
		s.respondTodo(w, r, sid, &t, http.StatusOK, todoChanges(r, before, t)...)
		return
	}
	before, t, found := s.store.ToggleTodo(sid, id)
	if !found {
		s.respondError(w, r, sid, http.StatusNotFound, msgTodoGone)
		return
	}
	s.respondTodo(w, r, sid, &t, http.StatusOK, todoChanges(r, before, t)...)
}

func (s *Server) handleDeleteTodo(w http.ResponseWriter, r *http.Request) {
	sid := sessionID(w, r)
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || !s.store.DeleteTodo(sid, id) {
		s.respondError(w, r, sid, http.StatusNotFound, msgTodoGone)
		return
	}
	w.Header().Set("HX-Trigger", toast("deleted"))
	s.respondTodo(w, r, sid, nil, http.StatusOK)
}

func (s *Server) handleCreateUser(w http.ResponseWriter, r *http.Request) {
	sid := sessionID(w, r)
	name := clip(r.FormValue("name"))
	if name == "" {
		s.respondError(w, r, sid, http.StatusUnprocessableEntity, msgNameRequired)
		return
	}
	email := clip(r.FormValue("email"))
	u, err := s.store.AddUser(sid, name, email)
	if err != nil {
		s.respondError(w, r, sid, http.StatusConflict, msgFull)
		return
	}
	primary, err := renderToString("user-item", u)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("HX-Trigger", toast("created"))
	s.writeWithInspector(w, r, sid, primary, http.StatusCreated)
}

func (s *Server) handlePatchUser(w http.ResponseWriter, r *http.Request) {
	sid := sessionID(w, r)
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		s.respondError(w, r, sid, http.StatusNotFound, msgUserGone)
		return
	}
	name := clip(r.FormValue("name"))
	if name == "" {
		s.respondError(w, r, sid, http.StatusUnprocessableEntity, msgNameRequired)
		return
	}
	email := clip(r.FormValue("email"))
	before, u, found := s.store.UpdateUser(sid, id, name, email)
	if !found {
		s.respondError(w, r, sid, http.StatusNotFound, msgUserGone)
		return
	}
	primary, err := renderToString("user-item", u)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.writeWithInspector(w, r, sid, primary, http.StatusOK,
		change(r, "name", before.Name, u.Name), change(r, "email", before.Email, u.Email))
}

func (s *Server) handleDeleteUser(w http.ResponseWriter, r *http.Request) {
	sid := sessionID(w, r)
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || !s.store.DeleteUser(sid, id) {
		s.respondError(w, r, sid, http.StatusNotFound, msgUserGone)
		return
	}
	w.Header().Set("HX-Trigger", toast("deleted"))
	s.writeWithInspector(w, r, sid, "", http.StatusOK)
}
