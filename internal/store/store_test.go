package store

import (
	"reflect"
	"strconv"
	"testing"

	"http-anatomy/internal/model"
)

func TestAddTodoMonotonicIDs(t *testing.T) {
	s := New()
	a := s.AddTodo("sess", "first")
	b := s.AddTodo("sess", "second")
	if a.ID != 1 || b.ID != 2 {
		t.Fatalf("want ids 1,2 got %d,%d", a.ID, b.ID)
	}
}

func TestToggleAndUpdateTodo(t *testing.T) {
	s := New()
	tdo := s.AddTodo("sess", "task")
	before, got, ok := s.ToggleTodo("sess", tdo.ID)
	if !ok || before.Done || !got.Done {
		t.Fatalf("toggle failed: ok=%v done=%v -> %v", ok, before.Done, got.Done)
	}
	before, got, ok = s.UpdateTodo("sess", tdo.ID, "renamed")
	if !ok || before.Title != "task" || got.Title != "renamed" {
		t.Fatalf("update failed: ok=%v title=%q -> %q", ok, before.Title, got.Title)
	}
	if _, _, ok := s.ToggleTodo("sess", 999); ok {
		t.Fatal("toggle on missing id should fail")
	}
}

func TestDeleteTodo(t *testing.T) {
	s := New()
	tdo := s.AddTodo("sess", "task")
	if !s.DeleteTodo("sess", tdo.ID) {
		t.Fatal("delete should succeed")
	}
	if s.DeleteTodo("sess", tdo.ID) {
		t.Fatal("second delete should fail")
	}
	if len(s.Todos("sess")) != 0 {
		t.Fatal("todos should be empty after delete")
	}
}

func TestAddTodoUniqueRejectsDuplicate(t *testing.T) {
	s := New()
	if _, err := s.AddTodoUnique("s", "task"); err != nil {
		t.Fatal("first add should succeed")
	}
	if _, err := s.AddTodoUnique("s", "TASK"); err != ErrDuplicate {
		t.Fatal("case-insensitive duplicate should be rejected")
	}
	if len(s.Todos("s")) != 1 {
		t.Fatalf("want 1 todo, got %d", len(s.Todos("s")))
	}
}

func TestReplaceTodo(t *testing.T) {
	s := New()
	tdo := s.AddTodo("s", "old")
	before, got, ok := s.ReplaceTodo("s", tdo.ID, "new", true)
	if !ok || before != tdo || got.Title != "new" || !got.Done {
		t.Fatalf("replace failed: %+v -> %+v ok=%v", before, got, ok)
	}
	// Idempotent: replacing again with the same values yields the same state.
	_, again, _ := s.ReplaceTodo("s", tdo.ID, "new", true)
	if again != got {
		t.Fatalf("replace should be idempotent: %+v vs %+v", again, got)
	}
	if _, _, ok := s.ReplaceTodo("s", 999, "x", false); ok {
		t.Fatal("replace on missing id should fail")
	}
}

func TestSessionIsolation(t *testing.T) {
	s := New()
	s.AddTodo("alice", "a-task")
	s.AddUser("bob", "Bob", "bob@example.com")
	if len(s.Todos("bob")) != 0 {
		t.Fatal("bob should have no todos")
	}
	if len(s.Users("alice")) != 0 {
		t.Fatal("alice should have no users")
	}
	// IDs are per-session, so each starts at 1.
	if first := s.AddTodo("carol", "x"); first.ID != 1 {
		t.Fatalf("new session should start id at 1, got %d", first.ID)
	}
}

func TestUserCRUD(t *testing.T) {
	s := New()
	u, err := s.AddUser("sess", "Ada", "ada@example.com")
	if err != nil || u.ID != 1 {
		t.Fatalf("want id 1 got %d (%v)", u.ID, err)
	}
	before, got, ok := s.UpdateUser("sess", u.ID, "Ada L.", "ada.l@example.com")
	if !ok || before != u || got.Name != "Ada L." || got.Email != "ada.l@example.com" {
		t.Fatalf("update user failed: %+v -> %+v ok=%v", before, got, ok)
	}
	if !s.DeleteUser("sess", u.ID) {
		t.Fatal("delete user should succeed")
	}
}

// Anyone can open sessions, so the number kept is capped: the one unused for
// the longest goes first, and one that is still in use stays.
func TestSessionsAreCapped(t *testing.T) {
	s := New()
	s.AddTodo("active", "keep me")
	s.AddTodo("idle", "drop me")
	for i := range maxSessions - 1 {
		s.Todos("active")
		s.Todos("visitor-" + strconv.Itoa(i))
	}
	if len(s.sessions) != maxSessions {
		t.Fatalf("want %d sessions, got %d", maxSessions, len(s.sessions))
	}
	if s.Has("idle") || len(s.Todos("active")) != 1 {
		t.Fatal("the idle session should go first, the active one should stay")
	}
}

func TestListsAreCapped(t *testing.T) {
	s := New()
	for i := range maxItems {
		if _, err := s.AddTodoUnique("s", strconv.Itoa(i)); err != nil {
			t.Fatal(err)
		}
		if _, err := s.AddUser("s", "u", ""); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.AddTodoUnique("s", "one more"); err != ErrFull {
		t.Fatalf("want ErrFull, got %v", err)
	}
	if _, err := s.AddUser("s", "one more", ""); err != ErrFull {
		t.Fatalf("want ErrFull, got %v", err)
	}
	s.DeleteTodo("s", 1)
	if _, err := s.AddTodoUnique("s", "one more"); err != nil {
		t.Fatalf("a deleted row should make room: %v", err)
	}
}

// Only the newest exchange is shown in full; the older ones are one line each.
func TestOlderHistoryKeepsOneLine(t *testing.T) {
	s := New()
	full := model.Exchange{Method: "PUT", Path: "/x", Status: 200, Body: "<ul>", ReqBody: "title=x", Changes: []model.Change{{Name: "title"}}, ReqHeaders: []model.Header{{Name: "Host", Value: "h"}}, RespHeaders: []model.Header{{Name: "HX-Trigger", Value: "t"}}}
	s.AppendHistory("s", full)
	s.AppendHistory("s", full)
	h := s.History("s")
	if h[0].Body == "" || h[0].ReqBody == "" || h[0].Changes == nil {
		t.Fatalf("the newest should be kept in full: %+v", h[0])
	}
	if line := (model.Exchange{Method: "PUT", Path: "/x", Status: 200}); !reflect.DeepEqual(h[1], line) {
		t.Fatalf("the older one should keep only its line: %+v", h[1])
	}
}

func TestHistoryOrderAndTrim(t *testing.T) {
	s := New()
	for i := 1; i <= 12; i++ {
		s.AppendHistory("sess", model.Exchange{Status: i})
	}
	h := s.History("sess")
	if len(h) != maxHistory {
		t.Fatalf("history should be trimmed to %d, got %d", maxHistory, len(h))
	}
	// Newest first: last appended (status 12) is at index 0.
	if h[0].Status != 12 {
		t.Fatalf("newest should be first, got status %d", h[0].Status)
	}
	if h[len(h)-1].Status != 3 {
		t.Fatalf("oldest kept should be status 3, got %d", h[len(h)-1].Status)
	}
}
