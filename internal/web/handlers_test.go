package web

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"http-anatomy/internal/store"
)

func newTestServer() http.Handler {
	return NewServer(store.New())
}

// do sends a request and returns the recorder. If cookie is non-empty it is
// sent as the session cookie.
func do(t *testing.T, h http.Handler, method, path, cookie string, form url.Values) *httptest.ResponseRecorder {
	t.Helper()
	var body *strings.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	} else {
		body = strings.NewReader("")
	}
	r := httptest.NewRequest(method, path, body)
	if form != nil {
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	r.Header.Set("HX-Request", "true")
	if cookie != "" {
		r.Header.Set("Cookie", sessionCookie+"="+cookie)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func sessionFrom(w *httptest.ResponseRecorder) string {
	for _, c := range w.Result().Cookies() {
		if c.Name == sessionCookie {
			return c.Value
		}
	}
	return ""
}

func TestIndexSetsCookie(t *testing.T) {
	h := newTestServer()
	w := do(t, h, "GET", "/", "", nil)
	if w.Code != 200 {
		t.Fatalf("want 200 got %d", w.Code)
	}
	if sessionFrom(w) == "" {
		t.Fatal("GET / should issue a session cookie")
	}
	if !strings.Contains(w.Body.String(), "http-inspector") {
		t.Fatal("page should contain inspector")
	}
}

func TestCreateTodoReturnsPrimaryPlusOOB(t *testing.T) {
	h := newTestServer()
	w := do(t, h, "POST", "/api/todos", "sess-1", url.Values{"title": {"buy milk"}})
	if w.Code != 201 {
		t.Fatalf("want 201 got %d", w.Code)
	}
	body := w.Body.String()
	if !strings.Contains(body, "buy milk") {
		t.Fatal("primary fragment missing todo title")
	}
	if !strings.Contains(body, `id="todo-1"`) {
		t.Fatal("primary fragment missing todo id")
	}
	if !strings.Contains(body, `hx-swap-oob="true"`) {
		t.Fatal("response missing OOB inspector")
	}
	if !strings.Contains(body, ">POST<") || !strings.Contains(body, "/api/todos") {
		t.Fatal("inspector should show the request line")
	}
}

func TestCreateTodoRequiresTitle(t *testing.T) {
	h := newTestServer()
	w := do(t, h, "POST", "/api/todos", "sess-1", url.Values{"title": {"  "}})
	if w.Code != 422 {
		t.Fatalf("want 422 got %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), msgNameRequired) {
		t.Fatal("missing validation message")
	}
}

func TestToggleVsEditTodo(t *testing.T) {
	h := newTestServer()
	do(t, h, "POST", "/api/todos", "s", url.Values{"title": {"task"}})

	// No title field -> toggle Done.
	w := do(t, h, "PATCH", "/api/todos/1", "s", url.Values{})
	if w.Code != 200 || !strings.Contains(w.Body.String(), "done") {
		t.Fatalf("toggle should mark done: %d %s", w.Code, w.Body.String())
	}
	// Title field -> rename.
	w = do(t, h, "PATCH", "/api/todos/1", "s", url.Values{"title": {"renamed"}})
	if !strings.Contains(w.Body.String(), "renamed") {
		t.Fatal("edit should rename todo")
	}
}

func TestNewVisitorGetsSeedExamples(t *testing.T) {
	h := newTestServer()
	w := do(t, h, "GET", "/", "", nil) // no cookie -> first-time visitor
	if !strings.Contains(w.Body.String(), "例）HTMX を解剖してみる") {
		t.Fatal("first visit should seed an example todo")
	}
	sid := sessionFrom(w)
	wu := do(t, h, "GET", "/fragments/users", sid, nil)
	if !strings.Contains(wu.Body.String(), "例）Ada Lovelace") {
		t.Fatal("first visit should seed an example user")
	}
	// Returning visitor (cookie present) is not re-seeded after clearing.
	do(t, h, "DELETE", "/api/todos/1", sid, nil)
	w2 := do(t, h, "GET", "/", sid, nil)
	if strings.Contains(w2.Body.String(), "例）HTMX を解剖してみる") {
		t.Fatal("returning visitor should not be re-seeded")
	}
}

func TestThemeToggle(t *testing.T) {
	h := newTestServer()
	if w := do(t, h, "GET", "/", "", nil); !strings.Contains(w.Body.String(), "theme-dark") {
		t.Fatal("default theme should be dark")
	}
	w := do(t, h, "GET", "/theme/toggle", "", nil)
	if w.Header().Get("HX-Redirect") != "/" {
		t.Fatalf("toggle should set HX-Redirect: %q", w.Header().Get("HX-Redirect"))
	}
	var theme string
	for _, c := range w.Result().Cookies() {
		if c.Name == "ha_theme" {
			theme = c.Value
		}
	}
	if theme != "light" {
		t.Fatalf("toggle should set ha_theme=light, got %q", theme)
	}
	r := httptest.NewRequest("GET", "/", nil)
	r.Header.Set("Cookie", "ha_theme=light")
	rw := httptest.NewRecorder()
	h.ServeHTTP(rw, r)
	if !strings.Contains(rw.Body.String(), "theme-light") {
		t.Fatal("light cookie should render theme-light")
	}
}

// The toggle reloads the page, so its exchange has to survive the reload.
func TestThemeToggleShowsUpAfterReload(t *testing.T) {
	h := newTestServer()
	do(t, h, "GET", "/theme/toggle", "s", nil)
	body := do(t, h, "GET", "/", "s", nil).Body.String()
	if !strings.Contains(body, "/theme/toggle") || !strings.Contains(body, "HX-Redirect: /") {
		t.Fatal("reloaded page should show the theme toggle exchange")
	}
}

func TestShareLinksUseRequestOrigin(t *testing.T) {
	h := newTestServer()
	r := httptest.NewRequest("GET", "/", nil)
	r.Host = "demo.example"
	r.Header.Set("X-Forwarded-Proto", "https")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if !strings.Contains(w.Body.String(), `content="https://demo.example/og.jpg"`) {
		t.Fatal("og:image should be an absolute URL on the requested host")
	}
	if w := do(t, h, "GET", "/icon.svg", "", nil); w.Code != 200 || w.Header().Get("Content-Type") != "image/svg+xml" {
		t.Fatalf("icon not served: %d %q", w.Code, w.Header().Get("Content-Type"))
	}
}

func TestCreateTodoSetsToastTrigger(t *testing.T) {
	h := newTestServer()
	w := do(t, h, "POST", "/api/todos", "s", url.Values{"title": {"task"}})
	trig := w.Header().Get("HX-Trigger")
	if !strings.Contains(trig, "showToast") || !strings.Contains(trig, "created") {
		t.Fatalf("HX-Trigger should fire showToast(created): %q", trig)
	}
	// The same header is surfaced in the inspector response-headers section.
	if !strings.Contains(w.Body.String(), "HX-Trigger") {
		t.Fatal("inspector should display the HX-Trigger response header")
	}
}

func TestDuplicateTodoReturns409(t *testing.T) {
	h := newTestServer()
	do(t, h, "POST", "/api/todos", "s", url.Values{"title": {"task"}})
	w := do(t, h, "POST", "/api/todos", "s", url.Values{"title": {"TASK"}})
	if w.Code != 409 {
		t.Fatalf("want 409 got %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), msgDuplicate) {
		t.Fatal("missing conflict message")
	}
}

func TestPutTodoFullReplace(t *testing.T) {
	h := newTestServer()
	do(t, h, "POST", "/api/todos", "s", url.Values{"title": {"old"}})
	w := do(t, h, "PUT", "/api/todos/1", "s", url.Values{"title": {"new"}, "done": {"true"}})
	if w.Code != 200 {
		t.Fatalf("want 200 got %d", w.Code)
	}
	body := w.Body.String()
	if !strings.Contains(body, "new") || !strings.Contains(body, "done") {
		t.Fatalf("PUT should replace title and set done: %s", body)
	}
	if !strings.Contains(body, ">PUT<") || !strings.Contains(body, "/api/todos/1") {
		t.Fatal("inspector should record the PUT")
	}
	w = do(t, h, "PUT", "/api/todos/999", "s", url.Values{"title": {"x"}})
	if w.Code != 404 {
		t.Fatalf("PUT missing id want 404 got %d", w.Code)
	}
}

// What was sent and what it changed is where PUT and PATCH differ.
func TestInspectorTellsPutFromPatch(t *testing.T) {
	h := newTestServer()
	do(t, h, "POST", "/api/todos", "s", url.Values{"title": {"old"}})
	do(t, h, "POST", "/api/users", "s", url.Values{"name": {"Ada"}, "email": {""}})
	steps := []struct {
		name, method, path string
		form               url.Values
		want               []string
	}{
		{"PUT sends every field", "PUT", "/api/todos/1", url.Values{"title": {"new"}, "done": {"false"}},
			[]string{"title=new\n&amp;done=false", "old → <b>new</b>", "そのまま（同じ値を送った）"}},
		{"the same PUT again changes nothing", "PUT", "/api/todos/1", url.Values{"title": {"new"}, "done": {"false"}},
			[]string{"title=new", "そのまま（同じ値を送った）"}},
		{"a bodyless PATCH flips done and leaves the title", "PATCH", "/api/todos/1", nil,
			[]string{"（空。本文は送っていません）", "そのまま（送っていない）", "false → <b>true</b>", "変わった（サーバーが反対に切り替えた）"}},
		{"PATCH with a title leaves done", "PATCH", "/api/todos/1", url.Values{"title": {"<b>"}},
			[]string{"title=&lt;b&gt;", "new → <b>&lt;b&gt;</b>", "そのまま（送っていない）"}},
		{"users", "PATCH", "/api/users/1", url.Values{"name": {"Ada"}, "email": {"a@x.dev"}},
			[]string{"name=Ada\n&amp;email=a@x.dev", "（空） → <b>a@x.dev</b>", "そのまま（同じ値を送った）"}},
	}
	for _, st := range steps {
		body := do(t, h, st.method, st.path, "s", st.form).Body.String()
		for _, want := range st.want {
			if !strings.Contains(body, want) {
				t.Errorf("%s: missing %q in %s", st.name, want, body)
			}
		}
		if st.name == "the same PUT again changes nothing" && strings.Contains(body, "変わった<") {
			t.Errorf("%s: something is marked as changed: %s", st.name, body)
		}
	}
	// A GET has no body, and a failed update has changed nothing.
	if body := do(t, h, "GET", "/fragments/todos", "s", nil).Body.String(); strings.Contains(body, "Request body") {
		t.Error("a GET should not show a request body")
	}
	if body := do(t, h, "PUT", "/api/todos/1", "s", url.Values{"title": {""}}).Body.String(); strings.Contains(body, "変わったもの") || !strings.Contains(body, "Request body") {
		t.Errorf("a refused PUT should show what was sent and no changes: %s", body)
	}
}

func TestDeleteTodoEmptyPrimary(t *testing.T) {
	h := newTestServer()
	do(t, h, "POST", "/api/todos", "s", url.Values{"title": {"task"}})
	w := do(t, h, "DELETE", "/api/todos/1", "s", nil)
	if w.Code != 200 {
		t.Fatalf("want 200 got %d", w.Code)
	}
	body := w.Body.String()
	if strings.Contains(body, `id="todo-1"`) {
		t.Fatal("deleted row should not be in primary fragment")
	}
	if !strings.Contains(body, ">DELETE<") || !strings.Contains(body, "/api/todos/1") {
		t.Fatal("inspector should record the delete")
	}
}

func TestMissingTodoReturns404(t *testing.T) {
	h := newTestServer()
	w := do(t, h, "DELETE", "/api/todos/999", "s", nil)
	if w.Code != 404 {
		t.Fatalf("want 404 got %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), msgTodoGone) {
		t.Fatal("missing 404 message")
	}
}

// An error must land next to the control that failed, not replace its row.
func TestErrorsKeepTheRow(t *testing.T) {
	h := newTestServer()
	do(t, h, "POST", "/api/todos", "s", url.Values{"title": {"task"}})
	w := do(t, h, "PUT", "/api/todos/1", "s", url.Values{"title": {""}})
	if w.Code != 422 {
		t.Fatalf("want 422 got %d", w.Code)
	}
	if got := w.Header().Get("HX-Retarget"); got != "closest .slot" {
		t.Fatalf("error should be retargeted next to the control: %q", got)
	}
	if got := w.Header().Get("HX-Reswap"); got != "beforeend" {
		t.Fatalf("error should be appended, not swapped over the row: %q", got)
	}
	// Both places an error can come from carry the slot class.
	page := do(t, h, "GET", "/fragments/todos", "s", nil).Body.String()
	if !strings.Contains(page, `class="add slot"`) || !strings.Contains(page, `class="row slot"`) {
		t.Fatal("form and row should both be error slots")
	}
}

// Every todo change refreshes the counter above the list in the same response.
func TestTodoChangesRefreshCount(t *testing.T) {
	h := newTestServer()
	steps := []struct {
		method, path string
		form         url.Values
		want         string
	}{
		{"POST", "/api/todos", url.Values{"title": {"a"}}, "1 件中 0 完了"},
		{"PATCH", "/api/todos/1", url.Values{}, "1 件中 1 完了"},
		{"PUT", "/api/todos/1", url.Values{"title": {"b"}, "done": {"false"}}, "1 件中 0 完了"},
		{"DELETE", "/api/todos/1", nil, "0 件中 0 完了"},
	}
	for _, st := range steps {
		body := do(t, h, st.method, st.path, "s", st.form).Body.String()
		if want := `<span id="todo-count" hx-swap-oob="true">` + st.want + `</span>`; !strings.Contains(body, want) {
			t.Fatalf("%s %s should refresh the count to %q: %s", st.method, st.path, st.want, body)
		}
	}
}

// Long Japanese names are cut by characters, never in the middle of one.
func TestLongNameKeepsWholeCharacters(t *testing.T) {
	if in := strings.Repeat("あ", maxFieldLen); clip(in) != in {
		t.Fatal("a name of exactly maxFieldLen characters should be kept")
	}
	if got, want := clip(strings.Repeat("あ", maxFieldLen+1)), strings.Repeat("あ", maxFieldLen); got != want {
		t.Fatalf("want %d characters, got %d bytes", maxFieldLen, len(got))
	}
}

// A short name inside a long run of blanks must not keep the blanks in memory.
func TestClipLetsGoOfThePadding(t *testing.T) {
	kept := make([]string, 100)
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	for i := range kept {
		kept[i] = clip(strings.Repeat(" ", 100_000) + "x")
	}
	runtime.GC()
	runtime.ReadMemStats(&after)
	if grew := int64(after.HeapAlloc) - int64(before.HeapAlloc); grew > 1_000_000 {
		t.Fatalf("100 one-letter names keep %d bytes", grew)
	}
	runtime.KeepAlive(kept)
}

func TestFormFromAnotherSiteKeepsTheSession(t *testing.T) {
	r := httptest.NewRequest("POST", "/api/todos", strings.NewReader("title=x"))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("Sec-Fetch-Site", "cross-site")
	w := httptest.NewRecorder()
	newTestServer().ServeHTTP(w, r)
	if w.Code != http.StatusForbidden || sessionFrom(w) != "" {
		t.Fatalf("want 403 and no new session, got %d %q", w.Code, w.Header().Get("Set-Cookie"))
	}
}

func TestSessionStatePersistsAcrossRequests(t *testing.T) {
	h := newTestServer()
	do(t, h, "POST", "/api/todos", "keep", url.Values{"title": {"a"}})
	do(t, h, "POST", "/api/todos", "keep", url.Values{"title": {"b"}})
	w := do(t, h, "GET", "/fragments/todos", "keep", nil)
	body := w.Body.String()
	if !strings.Contains(body, ">a<") && !strings.Contains(body, "value=\"a\"") {
		t.Fatalf("first todo missing after reload: %s", body)
	}
	if !strings.Contains(body, "value=\"b\"") {
		t.Fatalf("second todo missing after reload: %s", body)
	}
}

func TestSearchAndFilterTodos(t *testing.T) {
	h := newTestServer()
	do(t, h, "POST", "/api/todos", "s", url.Values{"title": {"buy milk"}})
	do(t, h, "POST", "/api/todos", "s", url.Values{"title": {"write code"}})
	do(t, h, "PATCH", "/api/todos/1", "s", url.Values{}) // mark "buy milk" done

	// Search narrows by title.
	w := do(t, h, "GET", "/fragments/todos?q=milk", "s", nil)
	body := w.Body.String()
	if !strings.Contains(body, "buy milk") || strings.Contains(body, "write code") {
		t.Fatalf("search q=milk should show only milk: %s", body)
	}
	// Summary counts are pre-filter (2 total, 1 done).
	if !strings.Contains(body, "2 件中 1 完了") {
		t.Fatalf("summary wrong: %s", body)
	}
	// filter=active hides the done one.
	w = do(t, h, "GET", "/fragments/todos?filter=active", "s", nil)
	body = w.Body.String()
	if strings.Contains(body, "buy milk") || !strings.Contains(body, "write code") {
		t.Fatalf("filter=active should hide done todo: %s", body)
	}
	// The inspector shows the query string that was sent.
	if !strings.Contains(body, "/fragments/todos?filter=active") {
		t.Fatalf("inspector should show the query string: %s", body)
	}
}

func TestSessionIsolationAcrossCookies(t *testing.T) {
	h := newTestServer()
	do(t, h, "POST", "/api/todos", "alice", url.Values{"title": {"alice-task"}})
	w := do(t, h, "GET", "/fragments/todos", "bob", nil)
	if strings.Contains(w.Body.String(), "alice-task") {
		t.Fatal("bob must not see alice's todos")
	}
}

func TestFullListAsksToDeleteFirst(t *testing.T) {
	h := newTestServer()
	for path, field := range map[string]string{"/api/todos": "title", "/api/users": "name"} {
		var w *httptest.ResponseRecorder
		for i := range 100 {
			if w = do(t, h, "POST", path, "s", url.Values{field: {strconv.Itoa(i)}}); w.Code != 201 {
				break
			}
		}
		if w.Code != 409 || !strings.Contains(w.Body.String(), msgFull) {
			t.Fatalf("%s: want 409 with a hint, got %d", path, w.Code)
		}
	}
}

// Requests are counted per address. The proxy sets X-Real-IP; what a client
// writes into X-Forwarded-For must not start a new count.
func TestTooManyRequests(t *testing.T) {
	h := newTestServer()
	get := func(ip, session string, n int) int {
		r := httptest.NewRequest("GET", "/fragments/todos", nil)
		r.Header.Set("X-Real-IP", ip)
		r.Header.Set("X-Forwarded-For", strconv.Itoa(n))
		r.Header.Set("Cookie", sessionCookie+"="+session)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	// One visitor keeps clicking.
	for i := range maxPerMinute - newSessionCost + 1 {
		if code := get("192.0.2.1", "s", i); code != 200 {
			t.Fatalf("request %d: got %d", i, code)
		}
	}
	if code := get("192.0.2.1", "s", -1); code != 429 {
		t.Fatalf("want 429 got %d", code)
	}
	// Another address opens session after session, and runs out sooner.
	for i := range maxPerMinute / newSessionCost {
		if code := get("192.0.2.2", strconv.Itoa(i), i); code != 200 {
			t.Fatalf("session %d: got %d", i, code)
		}
	}
	if code := get("192.0.2.2", "one more", -1); code != 429 {
		t.Fatalf("want 429 got %d", code)
	}
}

func TestUserCRUDFlow(t *testing.T) {
	h := newTestServer()
	w := do(t, h, "POST", "/api/users", "s", url.Values{"name": {"Ada"}, "email": {"ada@x.dev"}})
	if w.Code != 201 || !strings.Contains(w.Body.String(), "Ada") {
		t.Fatalf("create user failed: %d %s", w.Code, w.Body.String())
	}
	// With two text fields, Enter only submits when the form has a submit button.
	if !strings.Contains(w.Body.String(), `<button class="btn save"`) {
		t.Fatal("user edit form needs a submit button")
	}
	w = do(t, h, "PATCH", "/api/users/1", "s", url.Values{"name": {"Ada L."}, "email": {"ada.l@x.dev"}})
	if !strings.Contains(w.Body.String(), "Ada L.") {
		t.Fatal("update user failed")
	}
	w = do(t, h, "DELETE", "/api/users/1", "s", nil)
	if w.Code != 200 {
		t.Fatalf("delete user failed: %d", w.Code)
	}
}
