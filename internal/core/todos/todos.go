package todos

import (
	"errors"
	"sort"
	"strings"
	"time"

	"zhi-ai-assistant/internal/core/id"
	"zhi-ai-assistant/internal/core/model"
	"zhi-ai-assistant/internal/core/store"
	"zhi-ai-assistant/internal/i18n"
)

const dateLayout = "2006-01-02"
const timeLayout = "15:04"

var repeatKinds = map[string]bool{"daily": true, "weekly": true, "monthly": true, "weekday": true}

func cleanTime(s *string) *string {
	if s == nil {
		return nil
	}
	v := strings.TrimSpace(*s)
	if len(v) > 5 {
		v = v[:5]
	}
	if _, err := time.Parse(timeLayout, v); err != nil {
		return nil
	}
	return &v
}

func cleanRepeat(v string) string {
	v = strings.ToLower(strings.TrimSpace(v))
	if repeatKinds[v] {
		return v
	}
	return ""
}

func cleanRemind(v *int) *int {
	if v == nil {
		return nil
	}
	n := *v
	if n < 0 || n > 10080 {
		return nil
	}
	return &n
}

func cleanSubtasks(items []model.TodoSubtask) []model.TodoSubtask {
	out := make([]model.TodoSubtask, 0, len(items))
	for _, item := range items {
		title := strings.TrimSpace(item.Title)
		if title == "" {
			continue
		}
		item.Title = title
		if item.ID == "" {
			item.ID = id.New()
		}
		out = append(out, item)
	}
	return out
}

func nextDue(date, repeat string) string {
	base, err := time.ParseInLocation(dateLayout, date, time.Local)
	if err != nil {
		return ""
	}
	switch repeat {
	case "daily":
		base = base.AddDate(0, 0, 1)
	case "weekly":
		base = base.AddDate(0, 0, 7)
	case "monthly":
		year, month, day := base.Date()
		nextMonth := month + 1
		if nextMonth > 12 {
			nextMonth = 1
			year++
		}
		if last := time.Date(year, nextMonth+1, 0, 0, 0, 0, 0, time.Local).Day(); day > last {
			day = last
		}
		base = time.Date(year, nextMonth, day, 0, 0, 0, 0, time.Local)
	case "weekday":
		base = base.AddDate(0, 0, 1)
		for base.Weekday() == time.Saturday || base.Weekday() == time.Sunday {
			base = base.AddDate(0, 0, 1)
		}
	default:
		return ""
	}
	return dayString(base)
}

func dueAt(t model.Todo) (time.Time, bool) {
	if t.DueDate == nil {
		return time.Time{}, false
	}
	clock := "09:00"
	if t.DueTime != nil {
		clock = *t.DueTime
	}
	at, err := time.ParseInLocation(dateLayout+" "+timeLayout, *t.DueDate+" "+clock, time.Local)
	if err != nil {
		return time.Time{}, false
	}
	return at, true
}

type Filter struct {
	Scope string `json:"scope"`
	Date  string `json:"date,omitempty"`
	Limit int    `json:"limit,omitempty"`
}

type Input struct {
	Title    string              `json:"title"`
	Note     string              `json:"note,omitempty"`
	Priority int                 `json:"priority"`
	DueDate  *string             `json:"dueDate,omitempty"`
	DueTime  *string             `json:"dueTime,omitempty"`
	Repeat   string              `json:"repeat,omitempty"`
	Remind   *int                `json:"remind,omitempty"`
	Subtasks []model.TodoSubtask `json:"subtasks,omitempty"`
}

type Patch struct {
	Title        *string              `json:"title,omitempty"`
	Note         *string              `json:"note,omitempty"`
	Priority     *int                 `json:"priority,omitempty"`
	DueDate      *string              `json:"dueDate,omitempty"`
	ClearDue     bool                 `json:"clearDue,omitempty"`
	DueTime      *string              `json:"dueTime,omitempty"`
	ClearDueTime bool                 `json:"clearDueTime,omitempty"`
	Repeat       *string              `json:"repeat,omitempty"`
	Remind       *int                 `json:"remind,omitempty"`
	ClearRemind  bool                 `json:"clearRemind,omitempty"`
	Subtasks     *[]model.TodoSubtask `json:"subtasks,omitempty"`
	Done         *bool                `json:"done,omitempty"`
}

type Stats struct {
	Today     int `json:"today"`
	TodayDone int `json:"todayDone"`
	Week      int `json:"week"`
	Month     int `json:"month"`
	Overdue   int `json:"overdue"`
	Open      int `json:"open"`
	Done      int `json:"done"`
	Total     int `json:"total"`
}

type DaySummary struct {
	Date    string `json:"date"`
	Open    int    `json:"open"`
	Done    int    `json:"done"`
	Overdue int    `json:"overdue"`
}

type Manager struct {
	doc *store.Doc[model.TodosData]
}

func New() (*Manager, error) {
	doc, err := store.Open("todos.json", 1, model.TodosData{Items: []model.Todo{}})
	if err != nil {
		return nil, err
	}
	return &Manager{doc: doc}, nil
}

func (m *Manager) Flush() error { return m.doc.Flush() }

func Today() string { return time.Now().Format(dateLayout) }

func dayString(t time.Time) string { return t.Format(dateLayout) }

func weekRange(now time.Time) (string, string) {
	offset := (int(now.Weekday()) + 6) % 7
	start := now.AddDate(0, 0, -offset)
	return dayString(start), dayString(start.AddDate(0, 0, 6))
}

func (m *Manager) List(f Filter) []model.Todo {
	today := Today()
	weekStart, weekEnd := weekRange(time.Now())
	var out []model.Todo
	m.doc.Read(func(d *model.TodosData) {
		for _, t := range d.Items {
			if keep(t, f, today, weekStart, weekEnd) {
				out = append(out, t)
			}
		}
	})
	if f.Scope == "done" {
		sort.SliceStable(out, func(i, j int) bool {
			ci, cj := out[i].CompletedAt, out[j].CompletedAt
			if ci == nil || cj == nil {
				return cj == nil && ci != nil
			}
			return ci.After(*cj)
		})
	} else {
		sort.SliceStable(out, func(i, j int) bool {
			if out[i].Done != out[j].Done {
				return !out[i].Done
			}
			if out[i].Priority != out[j].Priority {
				return out[i].Priority > out[j].Priority
			}
			di, dj := out[i].DueDate, out[j].DueDate
			if di != nil && dj != nil && *di != *dj {
				return *di < *dj
			}
			if (di == nil) != (dj == nil) {
				return di != nil
			}
			return out[i].Order < out[j].Order
		})
	}
	if f.Limit > 0 && len(out) > f.Limit {
		out = out[:f.Limit]
	}
	if out == nil {
		out = []model.Todo{}
	}
	return out
}

func keep(t model.Todo, f Filter, today, weekStart, weekEnd string) bool {
	switch f.Scope {
	case "today":
		return t.DueDate != nil && *t.DueDate == today
	case "week":
		if t.Done {
			return false
		}
		return t.DueDate != nil && *t.DueDate >= weekStart && *t.DueDate <= weekEnd
	case "month":
		if t.Done {
			return false
		}
		return t.DueDate != nil && strings.HasPrefix(*t.DueDate, today[:7])
	case "overdue":
		return !t.Done && t.DueDate != nil && *t.DueDate < today
	case "open":
		return !t.Done
	case "done":
		return t.Done
	case "all":
		return true
	case "date":
		return t.DueDate != nil && *t.DueDate == f.Date
	default:
		return !t.Done
	}
}

func (m *Manager) Create(in Input) (model.Todo, error) {
	title := strings.TrimSpace(in.Title)
	if title == "" {
		return model.Todo{}, errors.New(i18n.T("标题不能为空"))
	}
	if in.Priority < 0 || in.Priority > 2 {
		in.Priority = 1
	}
	t := model.Todo{
		ID:        id.New(),
		Title:     title,
		Note:      in.Note,
		Priority:  in.Priority,
		DueDate:   cleanDate(in.DueDate),
		DueTime:   cleanTime(in.DueTime),
		Repeat:    cleanRepeat(in.Repeat),
		Remind:    cleanRemind(in.Remind),
		Subtasks:  cleanSubtasks(in.Subtasks),
		CreatedAt: time.Now(),
	}
	m.doc.Update(func(d *model.TodosData) {
		min := 0
		for _, x := range d.Items {
			if x.Order < min {
				min = x.Order
			}
		}
		t.Order = min - 1
		d.Items = append(d.Items, t)
	})
	return t, nil
}

func cleanDate(s *string) *string {
	if s == nil {
		return nil
	}
	v := strings.TrimSpace(*s)
	if v == "" {
		return nil
	}
	if len(v) > 10 {
		v = v[:10]
	}
	if _, err := time.Parse(dateLayout, v); err != nil {
		return nil
	}
	return &v
}

func (m *Manager) Update(todoID string, p Patch) (model.Todo, error) {
	var res model.Todo
	found := false
	m.doc.Update(func(d *model.TodosData) {
		for i := range d.Items {
			item := &d.Items[i]
			if item.ID != todoID {
				continue
			}
			if p.Title != nil {
				if v := strings.TrimSpace(*p.Title); v != "" {
					item.Title = v
				}
			}
			if p.Note != nil {
				item.Note = *p.Note
			}
			if p.Priority != nil {
				item.Priority = *p.Priority
			}
			dueChanged := false
			if p.ClearDue {
				if item.DueDate != nil {
					dueChanged = true
				}
				item.DueDate = nil
			} else if p.DueDate != nil {
				next := cleanDate(p.DueDate)
				if !sameDate(item.DueDate, next) {
					dueChanged = true
				}
				item.DueDate = next
			}
			if p.ClearDueTime {
				if item.DueTime != nil {
					dueChanged = true
				}
				item.DueTime = nil
			} else if p.DueTime != nil {
				next := cleanTime(p.DueTime)
				if !sameTime(item.DueTime, next) {
					dueChanged = true
				}
				item.DueTime = next
			}
		if dueChanged {
			item.RemindedAt = nil
		}
		if p.Repeat != nil {
				item.Repeat = cleanRepeat(*p.Repeat)
			}
			if p.ClearRemind {
				item.Remind = nil
			} else if p.Remind != nil {
				item.Remind = cleanRemind(p.Remind)
			}
			if p.Subtasks != nil {
				item.Subtasks = cleanSubtasks(*p.Subtasks)
			}
			wasDone := item.Done
			if p.Done != nil {
				item.Done = *p.Done
				if *p.Done {
					now := time.Now()
					item.CompletedAt = &now
				} else {
					item.CompletedAt = nil
				}
			}
			res = *item
			if p.Done != nil && *p.Done && !wasDone && item.Repeat != "" && item.DueDate != nil {
				if next := nextDue(*item.DueDate, item.Repeat); next != "" {
					follow := *item
					follow.ID = id.New()
					follow.Done = false
					follow.CompletedAt = nil
					follow.RemindedAt = nil
					follow.DueDate = &next
					follow.CreatedAt = time.Now()
					follow.Order = minOrder(d) - 1
					subs := make([]model.TodoSubtask, 0, len(item.Subtasks))
					for _, sub := range item.Subtasks {
						sub.Done = false
						subs = append(subs, sub)
					}
					follow.Subtasks = subs
					d.Items = append(d.Items, follow)
				}
			}
			found = true
			return
		}
	})
	if !found {
		return model.Todo{}, errors.New(i18n.T("待办不存在"))
	}
	return res, nil
}

func minOrder(d *model.TodosData) int {
	min := 0
	for _, x := range d.Items {
		if x.Order < min {
			min = x.Order
		}
	}
	return min
}

func sameDate(a, b *string) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func sameTime(a, b *string) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func (m *Manager) Toggle(id string, done bool) (model.Todo, error) {
	return m.Update(id, Patch{Done: &done})
}

func (m *Manager) Delete(id string) error {
	found := false
	m.doc.Update(func(d *model.TodosData) {
		for i := range d.Items {
			if d.Items[i].ID == id {
				d.Items = append(d.Items[:i], d.Items[i+1:]...)
				found = true
				return
			}
		}
	})
	if !found {
		return errors.New(i18n.T("待办不存在"))
	}
	return nil
}

func (m *Manager) Restore(t model.Todo) (model.Todo, error) {
	t.Title = strings.TrimSpace(t.Title)
	if t.Title == "" {
		return model.Todo{}, errors.New(i18n.T("标题不能为空"))
	}
	if t.Priority < 0 || t.Priority > 2 {
		t.Priority = 1
	}
	t.DueDate = cleanDate(t.DueDate)
	t.DueTime = cleanTime(t.DueTime)
	t.Repeat = cleanRepeat(t.Repeat)
	t.Remind = cleanRemind(t.Remind)
	t.Subtasks = cleanSubtasks(t.Subtasks)
	if t.ID != "" {
		exists := false
		m.doc.Read(func(d *model.TodosData) {
			for _, x := range d.Items {
				if x.ID == t.ID {
					exists = true
					return
				}
			}
		})
		if exists {
			t.ID = ""
		}
	}
	if t.ID == "" {
		t.ID = id.New()
	}
	if t.CreatedAt.IsZero() {
		t.CreatedAt = time.Now()
	}
	m.doc.Update(func(d *model.TodosData) {
		d.Items = append(d.Items, t)
	})
	return t, nil
}

func (m *Manager) Reorder(orderedIDs []string) error {
	idx := make(map[string]int, len(orderedIDs))
	for i, v := range orderedIDs {
		idx[v] = i
	}
	m.doc.Update(func(d *model.TodosData) {
		for i := range d.Items {
			if pos, ok := idx[d.Items[i].ID]; ok {
				d.Items[i].Order = pos
			}
		}
	})
	return nil
}

func shouldRemind(t model.Todo, now time.Time) bool {
	if t.Done || t.Remind == nil || t.RemindedAt != nil {
		return false
	}
	at, ok := dueAt(t)
	if !ok {
		return false
	}
	fireAt := at.Add(-time.Duration(*t.Remind) * time.Minute)
	return !now.Before(fireAt) && !now.After(at.Add(12*time.Hour))
}

func (m *Manager) DueReminders(now time.Time) []model.Todo {
	var ids []string
	m.doc.Read(func(d *model.TodosData) {
		for _, item := range d.Items {
			if shouldRemind(item, now) {
				ids = append(ids, item.ID)
			}
		}
	})
	if len(ids) == 0 {
		return nil
	}
	pending := make(map[string]bool, len(ids))
	for _, v := range ids {
		pending[v] = true
	}
	var out []model.Todo
	m.doc.Update(func(d *model.TodosData) {
		for i := range d.Items {
			item := &d.Items[i]
			if !pending[item.ID] {
				continue
			}
			stamp := now
			item.RemindedAt = &stamp
			out = append(out, *item)
		}
	})
	return out
}

func (m *Manager) Stats() Stats {
	today := Today()
	weekStart, weekEnd := weekRange(time.Now())
	var s Stats
	m.doc.Read(func(d *model.TodosData) {
		for _, t := range d.Items {
			s.Total++
			if !t.Done {
				s.Open++
				if t.DueDate != nil {
					switch {
					case *t.DueDate < today:
						s.Overdue++
					case *t.DueDate == today:
						s.Today++
					}
					if *t.DueDate >= weekStart && *t.DueDate <= weekEnd {
						s.Week++
					}
					if strings.HasPrefix(*t.DueDate, today[:7]) {
						s.Month++
					}
				}
				continue
			}
			s.Done++
			if t.DueDate != nil && *t.DueDate == today {
				s.TodayDone++
			}
		}
	})
	return s
}

func (m *Manager) MonthSummary(year, month int) []DaySummary {
	today := time.Now()
	todayStr := dayString(today)
	first := time.Date(year, time.Month(month), 1, 0, 0, 0, 0, time.Local)
	last := first.AddDate(0, 1, -1)
	byDate := map[string]*DaySummary{}
	m.doc.Read(func(d *model.TodosData) {
		for _, t := range d.Items {
			if t.DueDate == nil {
				continue
			}
			due, err := time.ParseInLocation(dateLayout, *t.DueDate, time.Local)
			if err != nil || due.Before(first) || due.After(last) {
				continue
			}
			s, ok := byDate[*t.DueDate]
			if !ok {
				s = &DaySummary{Date: *t.DueDate}
				byDate[*t.DueDate] = s
			}
			if t.Done {
				s.Done++
			} else {
				s.Open++
				if *t.DueDate < todayStr {
					s.Overdue++
				}
			}
		}
	})
	out := make([]DaySummary, 0, len(byDate))
	for _, v := range byDate {
		out = append(out, *v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Date < out[j].Date })
	return out
}

func (m *Manager) ForDate(date string) []model.Todo {
	return m.List(Filter{Scope: "date", Date: date})
}
