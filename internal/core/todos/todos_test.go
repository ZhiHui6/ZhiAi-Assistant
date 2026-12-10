package todos

import (
	"testing"
	"time"

	"zhi-ai-assistant/internal/core/model"
)

func newTestManager(t *testing.T) *Manager {
	t.Helper()
	t.Setenv("ZHIAI_ASSISTANT_DATA_DIR", t.TempDir())
	m, err := New()
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	return m
}

func strPtr(v string) *string { return &v }
func intPtr(v int) *int       { return &v }

func TestRecurringCreatesNextOccurrence(t *testing.T) {
	m := newTestManager(t)
	due := Today()
	created, err := m.Create(Input{
		Title:    "站会",
		Priority: 2,
		DueDate:  &due,
		Repeat:   "daily",
		Subtasks: []model.TodoSubtask{
			{Title: "同步进度", Done: true},
			{Title: "记录问题"},
		},
	})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if len(created.Subtasks) != 2 {
		t.Fatalf("subtasks = %d, want 2", len(created.Subtasks))
	}

	if _, err := m.Toggle(created.ID, true); err != nil {
		t.Fatalf("Toggle() error = %v", err)
	}

	all := m.List(Filter{Scope: "all"})
	if len(all) != 2 {
		t.Fatalf("items = %d, want 2 (original + follow-up)", len(all))
	}
	var follow *model.Todo
	for i := range all {
		if all[i].ID != created.ID {
			follow = &all[i]
		}
	}
	if follow == nil {
		t.Fatal("follow-up occurrence not created")
	}
	want := time.Now().AddDate(0, 0, 1).Format(dateLayout)
	if follow.DueDate == nil || *follow.DueDate != want {
		t.Fatalf("follow-up due = %v, want %s", follow.DueDate, want)
	}
	if follow.Done {
		t.Fatal("follow-up should be open")
	}
	if follow.Repeat != "daily" {
		t.Fatalf("follow-up repeat = %q, want daily", follow.Repeat)
	}
	for _, sub := range follow.Subtasks {
		if sub.Done {
			t.Fatalf("subtask %q should be reset", sub.Title)
		}
	}
}

func TestRecurringWeekdaySkipsWeekend(t *testing.T) {
	friday := time.Date(2026, 11, 27, 0, 0, 0, 0, time.Local)
	if got := nextDue(friday.Format(dateLayout), "weekday"); got != "2026-11-30" {
		t.Fatalf("nextDue(friday, weekday) = %q, want 2026-11-30", got)
	}
	if got := nextDue("2026-01-31", "monthly"); got != "2026-02-28" {
		t.Fatalf("nextDue(month end) = %q, want 2026-02-28", got)
	}
}

func TestReminderFiresOnce(t *testing.T) {
	m := newTestManager(t)
	due := "2026-11-26"
	created, err := m.Create(Input{
		Title:   "交周报",
		DueDate: &due,
		DueTime: strPtr("15:00"),
		Remind:  intPtr(30),
	})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	early := time.Date(2026, 11, 26, 14, 0, 0, 0, time.Local)
	if got := m.DueReminders(early); len(got) != 0 {
		t.Fatalf("reminders before window = %d, want 0", len(got))
	}

	at := time.Date(2026, 11, 26, 14, 40, 0, 0, time.Local)
	got := m.DueReminders(at)
	if len(got) != 1 || got[0].ID != created.ID {
		t.Fatalf("reminders = %+v, want created todo", got)
	}
	if again := m.DueReminders(at.Add(time.Minute)); len(again) != 0 {
		t.Fatalf("reminder fired twice: %d", len(again))
	}
}

func TestReminderResetsWhenDueChanges(t *testing.T) {
	m := newTestManager(t)
	due := "2026-11-26"
	created, _ := m.Create(Input{
		Title:   "续费",
		DueDate: &due,
		DueTime: strPtr("10:00"),
		Remind:  intPtr(0),
	})
	at := time.Date(2026, 11, 26, 10, 1, 0, 0, time.Local)
	if len(m.DueReminders(at)) != 1 {
		t.Fatal("reminder should fire")
	}
	next := "2026-11-27"
	if _, err := m.Update(created.ID, Patch{DueDate: &next}); err != nil {
		t.Fatalf("Update() error = %v", err)
	}
	later := time.Date(2026, 11, 27, 10, 0, 0, 0, time.Local)
	if len(m.DueReminders(later)) != 1 {
		t.Fatal("reminder should fire again after due date change")
	}
}

func TestCleanFields(t *testing.T) {
	if got := cleanRepeat("WEEKLY"); got != "weekly" {
		t.Fatalf("cleanRepeat(WEEKLY) = %q", got)
	}
	if got := cleanRepeat("yearly"); got != "" {
		t.Fatalf("cleanRepeat(yearly) = %q, want empty", got)
	}
	if got := cleanTime(strPtr("25:00")); got != nil {
		t.Fatalf("cleanTime(25:00) = %v, want nil", *got)
	}
	if got := cleanRemind(intPtr(99999)); got != nil {
		t.Fatalf("cleanRemind(out of range) = %v, want nil", *got)
	}
	subs := cleanSubtasks([]model.TodoSubtask{{Title: "  "}, {Title: " 有效 "}})
	if len(subs) != 1 || subs[0].Title != "有效" || subs[0].ID == "" {
		t.Fatalf("cleanSubtasks() = %+v", subs)
	}
}
