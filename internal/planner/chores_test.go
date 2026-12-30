package planner_test

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jameynakama/whatnow/internal/domain"
	"github.com/jameynakama/whatnow/internal/llm"
	"github.com/jameynakama/whatnow/internal/planner"
	"github.com/jameynakama/whatnow/internal/service"
	"github.com/jameynakama/whatnow/internal/settings"
	"github.com/jameynakama/whatnow/internal/store"
	"github.com/jameynakama/whatnow/internal/stream"
)

// house is a planner on a clock that moves, with one chore due and no provider unless model is set.
type house struct {
	svc     *service.Service
	planner *planner.Planner
	model   *script
	now     time.Time
	chore   domain.Chore
}

func newHouse(t *testing.T) *house {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	h := &house{now: time.Date(2026, 10, 5, 14, 0, 0, 0, time.UTC)}
	now := func() time.Time { return h.now }
	h.svc = service.New(db, now, loc)
	client := func(context.Context) (llm.Client, settings.ProviderConfig, settings.Settings, error) {
		if h.model == nil {
			return nil, settings.ProviderConfig{}, settings.Defaults(), settings.ErrNotConfigured
		}
		return h.model, settings.Defaults().Config(), settings.Defaults(), nil
	}
	h.planner = planner.New(h.svc, stream.NewHub(), client, loc, now)
	every, level := 7, 0.0
	_, err = h.svc.CreateRoom(context.Background(), h.batch(t), "Kitchen", []service.ChoreFields{
		{Title: "Mop", Effort: domain.SizeM, MessFactor: 2, EveryDays: &every, Level: &level}})
	if err != nil {
		t.Fatal(err)
	}
	cs, err := h.svc.ListChores(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	h.chore = cs[0]
	return h
}

func (h *house) batch(t *testing.T) int64 {
	t.Helper()
	b, err := h.svc.NewBatch(context.Background(), domain.ActorUser)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func (h *house) sendChore(t *testing.T) domain.Task {
	t.Helper()
	tasks, err := h.svc.SendChores(context.Background(), h.batch(t), []int64{h.chore.ID})
	if err != nil {
		t.Fatal(err)
	}
	return tasks[0]
}

func (h *house) startDay(t *testing.T) domain.Plan {
	t.Helper()
	_, plan, err := h.planner.StartDay(context.Background(), 3, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	return plan
}

func (h *house) open(t *testing.T, id int64) bool {
	t.Helper()
	task, err := h.svc.GetTask(context.Background(), id)
	if err != nil && !errors.Is(err, service.ErrNotFound) {
		t.Fatal(err)
	}
	return err == nil && task.Status == domain.StatusOpen
}

func TestPlanPromptSaysWhatAChoreIs(t *testing.T) {
	h := newHouse(t)
	task := h.sendChore(t)
	h.now = h.now.Add(48 * time.Hour)
	h.model = &script{t: t, replies: []any{map[string]any{"opening": "ok", "entries": []any{entry(task.ID, domain.TierCould)}}}}
	h.startDay(t)
	if got := system(h.model.sent[0]); !strings.Contains(got, "chore, 2 days overdue") {
		t.Errorf("prompt:\n%s", got)
	}
}

func TestWrapUpReturnsChoresWithoutTriage(t *testing.T) {
	h := newHouse(t)
	ctx := context.Background()
	task := h.sendChore(t)
	if plan := h.startDay(t); len(plan.Entries) != 1 {
		t.Fatalf("plan = %+v", plan)
	}
	// A chore is all that's left, so there's nothing to ask the model about: a call would fail.
	h.model = &script{t: t}
	review, err := h.planner.WrapReview(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(review.Unfinished) != 0 || len(review.Suggestions) != 0 {
		t.Errorf("review = %+v", review)
	}
	h.model = &script{t: t, replies: []any{"A summary.", "A reflection."}}
	batch, _, err := h.planner.WrapUp(ctx, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if h.open(t, task.ID) {
		t.Error("the chore is still in today")
	}
	if got := h.model.sent[0].User; strings.Contains(got, "Mop") {
		t.Errorf("the summary was told about the chore:\n%s", got)
	}
	if err := h.svc.Undo(ctx, batch); err != nil {
		t.Fatal(err)
	}
	if !h.open(t, task.ID) {
		t.Error("undoing the wrap-up didn't bring the chore back")
	}
}

func TestADoneChoreCountsInTheDay(t *testing.T) {
	h := newHouse(t)
	ctx := context.Background()
	task := h.sendChore(t)
	h.startDay(t)
	if _, err := h.svc.SetTaskStatus(ctx, h.batch(t), task.ID, domain.StatusDone); err != nil {
		t.Fatal(err)
	}
	review, err := h.planner.WrapReview(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(review.Done) != 1 {
		t.Errorf("done = %+v", review.Done)
	}
}

func TestMorningReturnsEarlierChoresAndKeepsTodays(t *testing.T) {
	for name, wrap := range map[string]bool{"yesterday never wrapped": false, "yesterday wrapped, then a chore sent": true} {
		t.Run(name, func(t *testing.T) {
			h := newHouse(t)
			ctx := context.Background()
			h.startDay(t)
			if wrap {
				if _, _, err := h.planner.WrapUp(ctx, nil, ""); err != nil {
					t.Fatal(err)
				}
			}
			old := h.sendChore(t)
			h.now = h.now.Add(3 * 24 * time.Hour)
			if _, err := h.planner.MorningReview(ctx); err != nil {
				t.Fatal(err)
			}
			if h.open(t, old.ID) {
				t.Error("the old chore is still open")
			}
			picked := h.sendChore(t)
			// Reloading the morning, then starting the day, closes the earlier day.
			if _, err := h.planner.MorningReview(ctx); err != nil {
				t.Fatal(err)
			}
			plan := h.startDay(t)
			if !h.open(t, picked.ID) || len(plan.Entries) != 1 || plan.Entries[0].TaskID != picked.ID {
				t.Errorf("picked open: %v, plan %+v", h.open(t, picked.ID), plan.Entries)
			}
		})
	}
}

func TestWrapReviewAsksOnlyAboutOrdinaryTasks(t *testing.T) {
	h := newHouse(t)
	ctx := context.Background()
	h.sendChore(t)
	milk, err := h.svc.CreateTask(ctx, h.batch(t), service.TaskFields{Title: "buy milk"})
	if err != nil {
		t.Fatal(err)
	}
	h.startDay(t)
	h.model = &script{t: t, replies: []any{map[string]any{"suggestions": []any{
		map[string]any{"task_id": milk.ID, "action": planner.ActionDrop, "until": ""}}}}}
	review, err := h.planner.WrapReview(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(review.Suggestions) != 1 || review.Suggestions[0].TaskID != milk.ID || review.Fallback {
		t.Errorf("review = %+v", review)
	}
	if got := system(h.model.sent[0]); !strings.Contains(got, "buy milk") || strings.Contains(got, "Mop") {
		t.Errorf("prompt:\n%s", got)
	}
}

func TestAChoresEffortIsntHours(t *testing.T) {
	h := newHouse(t)
	chore := h.sendChore(t)
	m := domain.SizeM
	report, err := h.svc.CreateTask(context.Background(), h.batch(t), service.TaskFields{Title: "write report", Size: &m})
	if err != nil {
		t.Fatal(err)
	}
	// Half an hour before the day ends, no M task fits.
	h.now = time.Date(2026, 10, 5, 17, 0, 0, 0, loc)
	h.model = &script{t: t, replies: []any{map[string]any{"opening": "ok", "entries": []any{
		entry(chore.ID, domain.TierCould), entry(report.ID, domain.TierCould)}}}}
	h.startDay(t)
	_, mop, _ := strings.Cut(system(h.model.sent[0]), "Kitchen: Mop")
	mop, rest, _ := strings.Cut(mop, "write report")
	if strings.Contains(mop, "too big") || !strings.Contains(rest, "too big") {
		t.Errorf("chore:%s\nordinary task:%s", mop, rest)
	}
}
