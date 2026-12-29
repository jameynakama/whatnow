package service_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/jameynakama/whatnow/internal/domain"
	"github.com/jameynakama/whatnow/internal/service"
)

func sendChores(t *testing.T, svc *service.Service, ids ...int64) []domain.Task {
	t.Helper()
	tasks, err := svc.SendChores(context.Background(), newBatch(t, svc, domain.ActorUser), ids)
	if err != nil {
		t.Fatal(err)
	}
	return tasks
}

func openTasks(t *testing.T, svc *service.Service) []domain.Task {
	t.Helper()
	all, err := svc.ListTasks(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	open := []domain.Task{}
	for _, task := range all {
		if task.Status == domain.StatusOpen {
			open = append(open, task)
		}
	}
	return open
}

func TestSendChoreMakesATask(t *testing.T) {
	svc, _ := newService(t)
	f := repeating("Mop", 7, 2, 0)
	f.Notes = "use the good mop"
	_, made := createRoom(t, svc, "Kitchen", f)
	tasks := sendChores(t, svc, made[0].ID)
	if len(tasks) != 1 {
		t.Fatalf("%d tasks", len(tasks))
	}
	got := tasks[0]
	if got.Title != "Kitchen: Mop" || got.Notes != "use the good mop" || *got.Size != domain.SizeM || *got.ChoreID != made[0].ID {
		t.Errorf("task = %+v", got)
	}
	if got.DueOn != nil || got.NotBefore != nil {
		t.Errorf("the task has dates: %v, %v", got.DueOn, got.NotBefore)
	}
	if !choreView(t, svc, made[0].ID).InToday {
		t.Error("the chore isn't in today")
	}
	// Sending again adds nothing, even twice in one list.
	if again := sendChores(t, svc, made[0].ID, made[0].ID); len(again) != 0 || len(openTasks(t, svc)) != 1 {
		t.Errorf("sent again: %d new, %d open", len(again), len(openTasks(t, svc)))
	}
}

func TestSendReplacesATaskFromAnEarlierDay(t *testing.T) {
	svc, clock := newService(t)
	_, made := createRoom(t, svc, "Kitchen", repeating("Mop", 7, 2, 0))
	old := sendChores(t, svc, made[0].ID)[0]
	clock.advance(day)
	if choreView(t, svc, made[0].ID).InToday {
		t.Error("yesterday's task counts as in today")
	}
	fresh := sendChores(t, svc, made[0].ID)
	if open := openTasks(t, svc); len(fresh) != 1 || len(open) != 1 || open[0].ID == old.ID {
		t.Errorf("fresh %d, open %+v", len(fresh), open)
	}
}

func TestSendRefusesTheWholeListForOneBadChore(t *testing.T) {
	svc, _ := newService(t)
	ctx := context.Background()
	_, made := createRoom(t, svc, "Kitchen", repeating("Mop", 7, 2, 0), oneOff("Fix tap", "2026-10-05"))
	if _, err := svc.CompleteChore(ctx, newBatch(t, svc, domain.ActorUser), made[1].ID); err != nil {
		t.Fatal(err)
	}
	for id, want := range map[int64]error{made[1].ID: service.ErrConflict, 99: service.ErrNotFound} {
		if _, err := svc.SendChores(ctx, newBatch(t, svc, domain.ActorUser), []int64{made[0].ID, id}); !errors.Is(err, want) {
			t.Errorf("chore %d: %v, want %v", id, err, want)
		}
	}
	if open := openTasks(t, svc); len(open) != 0 {
		t.Errorf("open tasks = %+v", open)
	}
}

// Each way a chore and its task change together, and what undoing it brings back.
func TestAChoreAndItsTaskStayInStep(t *testing.T) {
	ctx := context.Background()
	type state struct {
		status        domain.Status // empty when the task is deleted
		done, inToday bool
		listed        bool // the chore is still on the board
	}
	before := state{domain.StatusOpen, false, true, true}
	cases := []struct {
		name  string
		write func(svc *service.Service, batch int64, room domain.Room, c domain.Chore, task domain.Task) error
		want  state
	}{
		{"the task is completed", func(svc *service.Service, b int64, _ domain.Room, _ domain.Chore, task domain.Task) error {
			_, err := svc.SetTaskStatus(ctx, b, task.ID, domain.StatusDone)
			return err
		}, state{domain.StatusDone, true, false, true}},
		{"the chore is done in the chores app", func(svc *service.Service, b int64, _ domain.Room, c domain.Chore, _ domain.Task) error {
			_, err := svc.CompleteChore(ctx, b, c.ID)
			return err
		}, state{domain.StatusDone, true, false, true}},
		{"it's taken out", func(svc *service.Service, b int64, _ domain.Room, c domain.Chore, _ domain.Task) error {
			return svc.ReturnChores(ctx, b, []int64{c.ID})
		}, state{"", false, false, true}},
		{"the task is dropped", func(svc *service.Service, b int64, _ domain.Room, _ domain.Chore, task domain.Task) error {
			_, err := svc.SetTaskStatus(ctx, b, task.ID, domain.StatusDropped)
			return err
		}, state{domain.StatusDropped, false, false, true}},
		{"the task is deleted", func(svc *service.Service, b int64, _ domain.Room, _ domain.Chore, task domain.Task) error {
			return svc.DeleteTask(ctx, b, task.ID)
		}, state{"", false, false, true}},
		{"the chore is deleted", func(svc *service.Service, b int64, _ domain.Room, c domain.Chore, _ domain.Task) error {
			return svc.DeleteChore(ctx, b, c.ID)
		}, state{"", false, false, false}},
		{"the room is deleted", func(svc *service.Service, b int64, r domain.Room, _ domain.Chore, _ domain.Task) error {
			return svc.DeleteRoom(ctx, b, r.ID)
		}, state{"", false, false, false}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc, _ := newService(t)
			room, made := createRoom(t, svc, "Kitchen", repeating("Mop", 7, 2, 0))
			task := sendChores(t, svc, made[0].ID)[0]
			read := func() state {
				var s state
				if got, err := svc.GetTask(ctx, task.ID); err == nil {
					s.status = got.Status
				}
				for _, c := range board(t, svc).Chores {
					s.done, s.inToday, s.listed = c.LastDoneOn != nil && *c.Cleanliness == 100, c.InToday, true
				}
				return s
			}
			batch := newBatch(t, svc, domain.ActorUser)
			if err := tc.write(svc, batch, room, made[0], task); err != nil {
				t.Fatal(err)
			}
			if got := read(); got != tc.want {
				t.Errorf("got %+v, want %+v", got, tc.want)
			}
			if err := svc.Undo(ctx, batch); err != nil {
				t.Fatal(err)
			}
			if got := read(); got != before {
				t.Errorf("after undo %+v, want %+v", got, before)
			}
		})
	}
}

func TestEditingAChoreLeavesItsTaskAsSent(t *testing.T) {
	svc, _ := newService(t)
	ctx := context.Background()
	_, made := createRoom(t, svc, "Kitchen", repeating("Mop", 7, 2, 0))
	task := sendChores(t, svc, made[0].ID)[0]
	if _, err := svc.UpdateChore(ctx, newBatch(t, svc, domain.ActorUser), made[0].ID, repeating("Scrub", 7, 2, 0)); err != nil {
		t.Fatal(err)
	}
	got, err := svc.GetTask(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff(task, got); diff != "" {
		t.Errorf("task changed (-want +got):\n%s", diff)
	}
}

func TestAChoreTaskCannotBePutOffOrReopened(t *testing.T) {
	svc, _ := newService(t)
	ctx := context.Background()
	_, made := createRoom(t, svc, "Kitchen", repeating("Mop", 7, 2, 0))
	task := sendChores(t, svc, made[0].ID)[0]
	later := ptr(domain.Date("2026-10-08"))
	batch := func() int64 { return newBatch(t, svc, domain.ActorUser) }

	if _, err := svc.PushTask(ctx, batch(), task.ID, *later); !errors.Is(err, service.ErrInvalid) {
		t.Errorf("push: %v", err)
	}
	for name, f := range map[string]service.TaskFields{
		"due_on":     {Title: "Mop", DueOn: later},
		"not_before": {Title: "Mop", NotBefore: later},
	} {
		if _, err := svc.UpdateTask(ctx, batch(), task.ID, f); !errors.Is(err, service.ErrInvalid) {
			t.Errorf("set %s: %v", name, err)
		}
	}
	if got, err := svc.UpdateTask(ctx, batch(), task.ID, service.TaskFields{Title: "Mop well"}); err != nil || got.Title != "Mop well" || got.ChoreID == nil {
		t.Errorf("rename: %+v, %v", got, err)
	}
	for _, closed := range []domain.Status{domain.StatusDropped, domain.StatusDone} {
		if _, err := svc.SetTaskStatus(ctx, batch(), task.ID, closed); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.SetTaskStatus(ctx, batch(), task.ID, domain.StatusOpen); !errors.Is(err, service.ErrInvalid) {
			t.Errorf("reopen from %s: %v", closed, err)
		}
	}
}

func TestUndoNeverLeavesTwoOpenTasksForAChore(t *testing.T) {
	svc, _ := newService(t)
	ctx := context.Background()
	_, made := createRoom(t, svc, "Kitchen", repeating("Mop", 7, 2, 0))
	sendChores(t, svc, made[0].ID)
	taken := newBatch(t, svc, domain.ActorUser)
	if err := svc.ReturnChores(ctx, taken, []int64{made[0].ID}); err != nil {
		t.Fatal(err)
	}
	sendChores(t, svc, made[0].ID)
	if err := svc.Undo(ctx, taken); !errors.Is(err, service.ErrConflict) {
		t.Errorf("err = %v, want ErrConflict", err)
	}
	if n := len(openTasks(t, svc)); n != 1 {
		t.Errorf("%d open tasks", n)
	}
}

func TestChoreTasksBefore(t *testing.T) {
	svc, clock := newService(t)
	ctx := context.Background()
	_, made := createRoom(t, svc, "Kitchen", repeating("Mop", 7, 2, 0), repeating("Sweep", 3, 2, 0))
	createTask(t, svc, "an ordinary task")
	old := sendChores(t, svc, made[0].ID)[0]
	clock.advance(19*60*60*1e9 + 30*60*1e9) // 23:30 local, already the 6th in UTC
	late := sendChores(t, svc, made[1].ID)[0]
	for date, want := range map[domain.Date][]int64{
		"2026-10-05": {},
		"2026-10-06": {old.ID, late.ID},
	} {
		tasks, err := svc.ChoreTasksBefore(ctx, date)
		if err != nil {
			t.Fatal(err)
		}
		got := []int64{}
		for _, task := range tasks {
			got = append(got, task.ID)
		}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("before %s (-want +got):\n%s", date, diff)
		}
	}
}

func TestUndoNeverLeavesATaskWithoutItsChore(t *testing.T) {
	ctx := context.Background()
	open := func(svc *service.Service, id int64) bool {
		_, err := svc.GetTask(ctx, id)
		return err == nil
	}
	t.Run("the room's creation is undone while its chore is in today", func(t *testing.T) {
		svc, _ := newService(t)
		batch := newBatch(t, svc, domain.ActorUser)
		if _, err := svc.CreateRoom(ctx, batch, "Attic", []service.ChoreFields{repeating("Dust", 30, 1, 0)}); err != nil {
			t.Fatal(err)
		}
		task := sendChores(t, svc, board(t, svc).Chores[0].ID)[0]
		if err := svc.Undo(ctx, batch); err != nil {
			t.Fatal(err)
		}
		if open(svc, task.ID) {
			t.Error("the task outlived its chore")
		}
	})
	t.Run("taking a chore out is undone after the chore was deleted", func(t *testing.T) {
		svc, _ := newService(t)
		_, made := createRoom(t, svc, "Kitchen", repeating("Mop", 7, 2, 0))
		task := sendChores(t, svc, made[0].ID)[0]
		batch := newBatch(t, svc, domain.ActorUser)
		if err := svc.ReturnChores(ctx, batch, []int64{made[0].ID}); err != nil {
			t.Fatal(err)
		}
		if err := svc.DeleteChore(ctx, newBatch(t, svc, domain.ActorUser), made[0].ID); err != nil {
			t.Fatal(err)
		}
		if err := svc.Undo(ctx, batch); err != nil {
			t.Fatal(err)
		}
		if open(svc, task.ID) {
			t.Error("the task came back without its chore")
		}
	})
}
