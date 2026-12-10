package service

import (
	"testing"

	"zhi-ai-assistant/internal/core/todos"
)

func TestTodoBatchOperations(t *testing.T) {
	t.Setenv("ZHIAI_ASSISTANT_DATA_DIR", t.TempDir())
	mgr, err := todos.New()
	if err != nil {
		t.Fatalf("todos.New() error = %v", err)
	}
	svc := NewTodos(mgr)

	first, err := svc.Create(todos.Input{Title: "写周报", Priority: 1})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	second, err := svc.Create(todos.Input{Title: "订会议室", Priority: 1})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	ids := []string{first.ID, second.ID}

	if n, err := svc.BatchDue(ids, "2026-12-01"); err != nil || n != 2 {
		t.Fatalf("BatchDue() = %d, %v", n, err)
	}
	for _, item := range svc.List(todos.Filter{Scope: "all"}) {
		if item.DueDate == nil || *item.DueDate != "2026-12-01" {
			t.Fatalf("due date not applied: %+v", item.DueDate)
		}
	}

	if n, err := svc.BatchDone(ids, true); err != nil || n != 2 {
		t.Fatalf("BatchDone() = %d, %v", n, err)
	}
	if got := svc.Stats().Done; got != 2 {
		t.Fatalf("stats done = %d, want 2", got)
	}

	if n, err := svc.BatchDelete(ids); err != nil || n != 2 {
		t.Fatalf("BatchDelete() = %d, %v", n, err)
	}
	if items := svc.List(todos.Filter{Scope: "all"}); len(items) != 0 {
		t.Fatalf("items after delete = %d, want 0", len(items))
	}
}

func TestTodoBatchSkipsUnknownIDs(t *testing.T) {
	t.Setenv("ZHIAI_ASSISTANT_DATA_DIR", t.TempDir())
	mgr, err := todos.New()
	if err != nil {
		t.Fatalf("todos.New() error = %v", err)
	}
	svc := NewTodos(mgr)
	created, _ := svc.Create(todos.Input{Title: "存在的待办"})
	if n, err := svc.BatchDone([]string{created.ID, "missing"}, true); err != nil || n != 1 {
		t.Fatalf("BatchDone() = %d, %v; want 1", n, err)
	}
}
