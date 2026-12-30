package chores_test

import (
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/jameynakama/whatnow/internal/chores"
	"github.com/jameynakama/whatnow/internal/domain"
)

func ptr[T any](v T) *T { return &v }

// every is a repeating chore that was at level on a date.
func every(days int, level float64, on domain.Date) domain.Chore {
	return domain.Chore{EveryDays: &days, Level: level, LevelOn: &on, MessFactor: 1}
}

func oneOff(due domain.Date) domain.Chore { return domain.Chore{DueOn: &due, MessFactor: 3} }

func TestCleanlinessDecaysToZeroOverTheInterval(t *testing.T) {
	cases := []struct {
		name  string
		chore domain.Chore
		on    domain.Date
		want  float64
	}{
		{"just done", every(7, 100, "2026-10-01"), "2026-10-01", 100},
		{"halfway", every(14, 100, "2026-10-01"), "2026-10-08", 50},
		{"due", every(7, 100, "2026-10-01"), "2026-10-08", 0},
		{"long overdue stays at zero", every(7, 100, "2026-10-01"), "2026-10-20", 0},
		{"set by hand", every(10, 50, "2026-10-01"), "2026-10-03", 30},
		{"set on what is now tomorrow, after a move west", every(7, 80, "2026-10-02"), "2026-10-01", 80},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := chores.Cleanliness(c.chore, c.on); got != c.want {
				t.Errorf("Cleanliness = %v, want %v", got, c.want)
			}
		})
	}
}

func TestNextDue(t *testing.T) {
	cases := []struct {
		name  string
		chore domain.Chore
		want  domain.Date
	}{
		{"weekly, just done", every(7, 100, "2026-10-01"), "2026-10-08"},
		{"weekly at half rounds up to a whole day", every(7, 50, "2026-10-01"), "2026-10-05"},
		{"dirty is due at once", every(7, 0, "2026-10-01"), "2026-10-01"},
		{"daily is due tomorrow", every(1, 100, "2026-10-01"), "2026-10-02"},
		{"across a month", every(30, 100, "2026-10-15"), "2026-11-14"},
		// 14 days' worth, a hair over from being scaled by lowering its room.
		{"a rounding error adds no day", every(20, 70.0000000000001, "2026-10-01"), "2026-10-15"},
		{"one-off", oneOff("2026-10-09"), "2026-10-09"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := chores.NextDue(c.chore); got != c.want {
				t.Errorf("NextDue = %s, want %s", got, c.want)
			}
		})
	}
}

func TestScoreWeighsByMessFactor(t *testing.T) {
	clean, filthy := every(7, 100, "2026-10-01"), every(7, 0, "2026-10-01")
	filthy.MessFactor = 3
	got, ok := chores.Score([]domain.Chore{clean, filthy, oneOff("2026-09-01")}, "2026-10-01")
	if !ok || got != 25 {
		t.Errorf("Score = %v, %v, want 25", got, ok)
	}
	if _, ok := chores.Score([]domain.Chore{oneOff("2026-09-01")}, "2026-10-01"); ok {
		t.Error("a room of only one-offs has a score")
	}
}

func TestAnnotation(t *testing.T) {
	due := oneOff("2026-10-05")
	for on, want := range map[domain.Date]string{
		"2026-10-05": "chore, due today",
		"2026-10-06": "chore, 1 day overdue",
		"2026-10-08": "chore, 3 days overdue",
		"2026-10-01": "chore, not due until 2026-10-05",
	} {
		if got := chores.Annotation(due, on); got != want {
			t.Errorf("on %s: %q, want %q", on, got, want)
		}
	}
}

func TestBoard(t *testing.T) {
	const today = domain.Date("2026-10-10")
	in := func(id, room int64, factor int, c domain.Chore) domain.Chore {
		c.ID, c.RoomID, c.MessFactor = id, room, factor
		return c
	}
	doneToday, doneBefore := oneOff("2026-10-08"), oneOff("2026-10-08")
	doneToday.LastDoneOn, doneBefore.LastDoneOn = ptr(today), ptr(domain.Date("2026-10-09"))
	rooms := []domain.Room{{ID: 1, Name: "Attic"}, {ID: 2, Name: "Kitchen"}, {ID: 3, Name: "Bathroom"}}
	b := chores.NewBoard(today, rooms, []domain.Chore{
		in(1, 1, 1, oneOff("2026-10-09")),
		in(2, 2, 1, every(10, 100, "2026-10-09")),
		in(3, 3, 2, every(7, 0, "2026-10-01")),
		in(4, 3, 3, every(7, 0, "2026-10-09")),
		in(5, 3, 3, every(7, 0, "2026-10-08")),
		in(6, 3, 1, doneToday),
		in(7, 3, 1, doneBefore),
	}, map[int64]bool{3: true})

	want := []chores.RoomView{
		{ID: 3, Name: "Bathroom", Score: ptr(0.0), Due: 3, WorstID: ptr(int64(5))},
		{ID: 2, Name: "Kitchen", Score: ptr(90.0)},
		{ID: 1, Name: "Attic", Due: 1, WorstID: ptr(int64(1))},
	}
	if diff := cmp.Diff(want, b.Rooms); diff != "" {
		t.Errorf("rooms (-want +got):\n%s", diff)
	}
	if b.Date != today {
		t.Errorf("date = %s", b.Date)
	}
	byID := map[int64]chores.ChoreView{}
	for _, c := range b.Chores {
		byID[c.ID] = c
	}
	if c := byID[3]; !c.InToday || !c.Due || c.Overdue != 9 || c.NextDue != "2026-10-01" || *c.Cleanliness != 0 {
		t.Errorf("chore 3 = %+v", c)
	}
	if c := byID[2]; c.InToday || c.Due || c.Overdue != 0 || *c.Cleanliness != 90 {
		t.Errorf("chore 2 = %+v", c)
	}
	if c := byID[1]; c.Cleanliness != nil || !c.Due {
		t.Errorf("one-off = %+v", c)
	}
	if c, ok := byID[6]; !ok || !c.Finished || c.Due {
		t.Errorf("one-off finished today = %+v, listed %v", c, ok)
	}
	if _, ok := byID[7]; ok {
		t.Error("a one-off finished before today is still listed")
	}
}

func TestPresetsAreUsable(t *testing.T) {
	if len(chores.RoomTypes) != 9 {
		t.Errorf("%d room types, want 9", len(chores.RoomTypes))
	}
	for _, r := range chores.RoomTypes {
		if r.Name == "" || len(r.Chores) == 0 {
			t.Errorf("room type %+v", r)
		}
		for _, c := range r.Chores {
			if c.Title == "" || c.EveryDays < 1 || !c.Effort.Valid() || c.MessFactor < 1 || c.MessFactor > 3 {
				t.Errorf("%s: %+v", r.Name, c)
			}
		}
	}
}
