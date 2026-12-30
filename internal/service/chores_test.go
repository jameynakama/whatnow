package service_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/jameynakama/whatnow/internal/chores"
	"github.com/jameynakama/whatnow/internal/domain"
	"github.com/jameynakama/whatnow/internal/service"
)

const day = 24 * time.Hour

func repeating(title string, days, factor int, level float64) service.ChoreFields {
	return service.ChoreFields{Title: title, Effort: domain.SizeM, MessFactor: factor, EveryDays: &days, Level: &level}
}

func oneOff(title string, due domain.Date) service.ChoreFields {
	return service.ChoreFields{Title: title, Effort: domain.SizeS, MessFactor: 1, DueOn: &due}
}

func createRoom(t *testing.T, svc *service.Service, name string, fields ...service.ChoreFields) (domain.Room, []domain.Chore) {
	t.Helper()
	ctx := context.Background()
	room, err := svc.CreateRoom(ctx, newBatch(t, svc, domain.ActorUser), name, fields)
	if err != nil {
		t.Fatal(err)
	}
	all, err := svc.ListChores(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var made []domain.Chore
	for _, c := range all {
		if c.RoomID == room.ID {
			made = append(made, c)
		}
	}
	return room, made
}

func board(t *testing.T, svc *service.Service) chores.Board {
	t.Helper()
	b, err := svc.ChoreBoard(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func choreView(t *testing.T, svc *service.Service, id int64) chores.ChoreView {
	t.Helper()
	for _, c := range board(t, svc).Chores {
		if c.ID == id {
			return c
		}
	}
	t.Fatalf("chore %d isn't on the board", id)
	return chores.ChoreView{}
}

func TestCreateRoomWithItsChores(t *testing.T) {
	svc, _ := newService(t)
	unset := repeating("Dust", 30, 1, 0)
	unset.Level = nil
	room, made := createRoom(t, svc, " Kitchen ", repeating("Mop", 14, 2, 100), unset, oneOff("Fix tap", "2026-10-09"))
	if room.Name != "Kitchen" || len(made) != 3 {
		t.Fatalf("room %+v with %d chores", room, len(made))
	}
	if c := choreView(t, svc, made[0].ID); c.Title != "Mop" || c.NextDue != "2026-10-19" || c.Effort != domain.SizeM || c.MessFactor != 2 {
		t.Errorf("Mop = %+v", c)
	}
	if c := choreView(t, svc, made[1].ID); *c.Cleanliness != 50 {
		t.Errorf("a chore given no level starts at %v, want 50", *c.Cleanliness)
	}
	if c := choreView(t, svc, made[2].ID); c.NextDue != "2026-10-09" || c.Cleanliness != nil {
		t.Errorf("one-off = %+v", c)
	}
}

func TestChoreFieldsAreChecked(t *testing.T) {
	svc, _ := newService(t)
	ctx := context.Background()
	room, _ := createRoom(t, svc, "Kitchen")
	with := func(change func(*service.ChoreFields)) service.ChoreFields {
		f := repeating("Mop", 7, 1, 50)
		change(&f)
		return f
	}
	cases := map[string]service.ChoreFields{
		"blank title":        with(func(f *service.ChoreFields) { f.Title = " " }),
		"bad effort":         with(func(f *service.ChoreFields) { f.Effort = "XL" }),
		"factor too low":     with(func(f *service.ChoreFields) { f.MessFactor = 0 }),
		"factor too high":    with(func(f *service.ChoreFields) { f.MessFactor = 4 }),
		"interval of zero":   with(func(f *service.ChoreFields) { f.EveryDays = ptr(0) }),
		"interval too long":  with(func(f *service.ChoreFields) { f.EveryDays = ptr(3651) }),
		"level too high":     with(func(f *service.ChoreFields) { f.Level = ptr(101.0) }),
		"level below zero":   with(func(f *service.ChoreFields) { f.Level = ptr(-1.0) }),
		"both kinds at once": with(func(f *service.ChoreFields) { f.DueOn = ptr(domain.Date("2026-10-09")) }),
		"neither kind":       with(func(f *service.ChoreFields) { f.EveryDays = nil }),
		"bad date":           oneOff("Fix tap", "someday"),
	}
	for name, f := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := svc.CreateChore(ctx, newBatch(t, svc, domain.ActorUser), room.ID, f); !errors.Is(err, service.ErrInvalid) {
				t.Errorf("err = %v, want ErrInvalid", err)
			}
		})
	}
	if _, err := svc.CreateRoom(ctx, newBatch(t, svc, domain.ActorUser), " ", nil); !errors.Is(err, service.ErrInvalid) {
		t.Errorf("blank room name: %v", err)
	}
	if _, err := svc.CreateChore(ctx, newBatch(t, svc, domain.ActorUser), 99, repeating("Mop", 7, 1, 50)); !errors.Is(err, service.ErrNotFound) {
		t.Errorf("unknown room: %v", err)
	}
	if n := len(board(t, svc).Chores); n != 0 {
		t.Errorf("%d chores were made", n)
	}
}

func TestCompleteChoreCountsTheLocalDate(t *testing.T) {
	svc, clock := newService(t)
	_, made := createRoom(t, svc, "Kitchen", repeating("Mop", 7, 1, 0))
	clock.t = time.Date(2026, 10, 7, 4, 30, 0, 0, time.UTC) // 23:30 on the 6th, local
	c, err := svc.CompleteChore(context.Background(), newBatch(t, svc, domain.ActorUser), made[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if c.Level != 100 || *c.LevelOn != "2026-10-06" || *c.LastDoneOn != "2026-10-06" {
		t.Errorf("chore = %+v", c)
	}
}

func TestFinishedOneOffCannotBeDoneAgain(t *testing.T) {
	svc, _ := newService(t)
	ctx := context.Background()
	_, made := createRoom(t, svc, "Kitchen", oneOff("Fix tap", "2026-10-09"))
	if _, err := svc.CompleteChore(ctx, newBatch(t, svc, domain.ActorUser), made[0].ID); err != nil {
		t.Fatal(err)
	}
	if !choreView(t, svc, made[0].ID).Finished {
		t.Error("the one-off isn't finished")
	}
	if _, err := svc.CompleteChore(ctx, newBatch(t, svc, domain.ActorUser), made[0].ID); !errors.Is(err, service.ErrConflict) {
		t.Errorf("err = %v, want ErrConflict", err)
	}
}

func TestSetChoreLevel(t *testing.T) {
	svc, clock := newService(t)
	ctx := context.Background()
	_, made := createRoom(t, svc, "Kitchen", repeating("Mop", 10, 1, 100), oneOff("Fix tap", "2026-10-09"))
	clock.advance(2 * day)
	c, err := svc.SetChoreLevel(ctx, newBatch(t, svc, domain.ActorUser), made[0].ID, 30)
	if err != nil {
		t.Fatal(err)
	}
	if c.LastDoneOn != nil || chores.NextDue(c) != "2026-10-10" {
		t.Errorf("chore = %+v, due %s", c, chores.NextDue(c))
	}
	for id, level := range map[int64]float64{made[0].ID: 101, made[1].ID: 50} {
		if _, err := svc.SetChoreLevel(ctx, newBatch(t, svc, domain.ActorUser), id, level); !errors.Is(err, service.ErrInvalid) {
			t.Errorf("chore %d at %v: %v", id, level, err)
		}
	}
}

func TestLowerRoomScalesItsChores(t *testing.T) {
	svc, _ := newService(t)
	ctx := context.Background()
	room, made := createRoom(t, svc, "Living room",
		repeating("Vacuum", 7, 3, 80), repeating("Dust", 14, 1, 80), oneOff("Hang art", "2026-10-09"))
	if err := svc.LowerRoom(ctx, newBatch(t, svc, domain.ActorUser), room.ID, 40); err != nil {
		t.Fatal(err)
	}
	if got := *board(t, svc).Rooms[0].Score; got != 40 {
		t.Errorf("score = %v, want 40", got)
	}
	if a, b := choreView(t, svc, made[0].ID), choreView(t, svc, made[1].ID); *a.Cleanliness != 40 || *b.Cleanliness != 40 {
		t.Errorf("levels = %v, %v", *a.Cleanliness, *b.Cleanliness)
	}
	for _, score := range []float64{40, 90, -1} {
		if err := svc.LowerRoom(ctx, newBatch(t, svc, domain.ActorUser), room.ID, score); !errors.Is(err, service.ErrInvalid) {
			t.Errorf("to %v: %v, want ErrInvalid", score, err)
		}
	}
	empty, _ := createRoom(t, svc, "Attic")
	if err := svc.LowerRoom(ctx, newBatch(t, svc, domain.ActorUser), empty.ID, 0); !errors.Is(err, service.ErrInvalid) {
		t.Errorf("a room with no score: %v", err)
	}
}

func TestMakingAnOverdueChoreDirtierKeepsItOverdue(t *testing.T) {
	svc, clock := newService(t)
	ctx := context.Background()
	room, made := createRoom(t, svc, "Bathroom", repeating("Toilet", 7, 3, 0), repeating("Mirror", 30, 1, 100))
	clock.advance(4 * day)
	if err := svc.LowerRoom(ctx, newBatch(t, svc, domain.ActorUser), room.ID, 0); err != nil {
		t.Fatal(err)
	}
	if got := choreView(t, svc, made[0].ID).Overdue; got != 4 {
		t.Errorf("after lowering the room, overdue = %d, want 4", got)
	}
	if _, err := svc.SetChoreLevel(ctx, newBatch(t, svc, domain.ActorUser), made[0].ID, 0); err != nil {
		t.Fatal(err)
	}
	if got := choreView(t, svc, made[0].ID).Overdue; got != 4 {
		t.Errorf("after its own slider, overdue = %d, want 4", got)
	}
	if got := choreView(t, svc, made[1].ID); !got.Due || got.Overdue != 0 {
		t.Errorf("the clean chore = %+v, want due today", got)
	}
}

func TestUpdateChore(t *testing.T) {
	svc, clock := newService(t)
	ctx := context.Background()
	_, made := createRoom(t, svc, "Kitchen", repeating("Mop", 7, 1, 100))
	clock.advance(7 * day)
	update := func(f service.ChoreFields) chores.ChoreView {
		t.Helper()
		if _, err := svc.UpdateChore(ctx, newBatch(t, svc, domain.ActorUser), made[0].ID, f); err != nil {
			t.Fatal(err)
		}
		return choreView(t, svc, made[0].ID)
	}
	// The level sent with an edit is ignored: the slider sets it.
	if c := update(repeating("Mop the floor", 14, 3, 5)); c.Title != "Mop the floor" || c.MessFactor != 3 || *c.Cleanliness != 50 || c.NextDue != "2026-10-19" {
		t.Errorf("with a longer interval = %+v", c)
	}
	if _, err := svc.CompleteChore(ctx, newBatch(t, svc, domain.ActorUser), made[0].ID); err != nil {
		t.Fatal(err)
	}
	if c := update(oneOff("Mop once", "2026-10-20")); c.Finished || c.Cleanliness != nil || c.NextDue != "2026-10-20" {
		t.Errorf("as a one-off = %+v, want it still to do", c)
	}
	if c := update(repeating("Mop", 10, 1, 70)); *c.Cleanliness != 70 || c.NextDue != "2026-10-19" {
		t.Errorf("repeating again = %+v", c)
	}
}

func TestUndoRestoresTheBoard(t *testing.T) {
	ctx := context.Background()
	writes := map[string]func(svc *service.Service, batch int64, room domain.Room, c domain.Chore) error{
		"create room": func(svc *service.Service, batch int64, _ domain.Room, _ domain.Chore) error {
			_, err := svc.CreateRoom(ctx, batch, "Office", []service.ChoreFields{repeating("Dust", 30, 1, 50)})
			return err
		},
		"rename room": func(svc *service.Service, batch int64, r domain.Room, _ domain.Chore) error {
			_, err := svc.RenameRoom(ctx, batch, r.ID, "Galley")
			return err
		},
		"delete room": func(svc *service.Service, batch int64, r domain.Room, _ domain.Chore) error {
			return svc.DeleteRoom(ctx, batch, r.ID)
		},
		"lower room": func(svc *service.Service, batch int64, r domain.Room, _ domain.Chore) error {
			return svc.LowerRoom(ctx, batch, r.ID, 10)
		},
		"create chore": func(svc *service.Service, batch int64, r domain.Room, _ domain.Chore) error {
			_, err := svc.CreateChore(ctx, batch, r.ID, oneOff("Fix tap", "2026-10-09"))
			return err
		},
		"update chore": func(svc *service.Service, batch int64, _ domain.Room, c domain.Chore) error {
			_, err := svc.UpdateChore(ctx, batch, c.ID, oneOff("Once", "2026-10-09"))
			return err
		},
		"set level": func(svc *service.Service, batch int64, _ domain.Room, c domain.Chore) error {
			_, err := svc.SetChoreLevel(ctx, batch, c.ID, 5)
			return err
		},
		"complete chore": func(svc *service.Service, batch int64, _ domain.Room, c domain.Chore) error {
			_, err := svc.CompleteChore(ctx, batch, c.ID)
			return err
		},
		"delete chore": func(svc *service.Service, batch int64, _ domain.Room, c domain.Chore) error {
			return svc.DeleteChore(ctx, batch, c.ID)
		},
	}
	for name, write := range writes {
		t.Run(name, func(t *testing.T) {
			svc, clock := newService(t)
			room, made := createRoom(t, svc, "Kitchen", repeating("Mop", 14, 2, 60), repeating("Dishes", 2, 3, 80))
			clock.advance(time.Hour)
			before := board(t, svc)
			batch := newBatch(t, svc, domain.ActorUser)
			if err := write(svc, batch, room, made[0]); err != nil {
				t.Fatal(err)
			}
			if cmp.Equal(before, board(t, svc)) {
				t.Fatal("the write changed nothing")
			}
			if err := svc.Undo(ctx, batch); err != nil {
				t.Fatal(err)
			}
			if diff := cmp.Diff(before, board(t, svc)); diff != "" {
				t.Errorf("after undo (-want +got):\n%s", diff)
			}
		})
	}
}

func TestUndoingARoomHidesChoresAddedSince(t *testing.T) {
	svc, _ := newService(t)
	ctx := context.Background()
	batch := newBatch(t, svc, domain.ActorUser)
	room, err := svc.CreateRoom(ctx, batch, "Attic", nil)
	if err != nil {
		t.Fatal(err)
	}
	c, err := svc.CreateChore(ctx, newBatch(t, svc, domain.ActorUser), room.ID, repeating("Dust", 30, 1, 50))
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.Undo(ctx, batch); err != nil {
		t.Fatal(err)
	}
	if b := board(t, svc); len(b.Rooms) != 0 || len(b.Chores) != 0 {
		t.Errorf("board = %+v", b)
	}
	if _, err := svc.CompleteChore(ctx, newBatch(t, svc, domain.ActorUser), c.ID); !errors.Is(err, service.ErrNotFound) {
		t.Errorf("completing the hidden chore: %v", err)
	}
}
