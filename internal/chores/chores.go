// Package chores works out how clean the house is: how far each chore has decayed since it was
// done, when it's due, and each room's score. It counts in calendar days, so a chore done late in
// the evening comes due with one done that morning. The package does no I/O.
package chores

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/jameynakama/whatnow/internal/domain"
)

// Cleanliness is how clean a repeating chore is on a date, from 0 to 100. It runs down evenly over
// the chore's interval and stops at 0. A one-off has none, and is 0.
func Cleanliness(c domain.Chore, on domain.Date) float64 {
	if c.EveryDays == nil {
		return 0
	}
	// A move west can make the date before the one it was set on.
	elapsed := max(0, daysBetween(*c.LevelOn, on))
	return max(0, c.Level-100*float64(elapsed)/float64(*c.EveryDays))
}

// NextDue is the date a chore comes due, or came due if it's overdue.
func NextDue(c domain.Chore) domain.Date {
	if c.EveryDays == nil {
		return *c.DueOn
	}
	// A level scaled by lowering its room can sit a rounding error over a whole day.
	days := math.Ceil(c.Level*float64(*c.EveryDays)/100 - 1e-9)
	return addDays(*c.LevelOn, int(days))
}

// Overdue is how many days past due a chore is on a date. It's negative before then.
func Overdue(c domain.Chore, on domain.Date) int { return daysBetween(NextDue(c), on) }

// Finished reports whether a chore is a one-off that has been done.
func Finished(c domain.Chore) bool { return c.EveryDays == nil && c.LastDoneOn != nil }

// Score is the average cleanliness of the repeating chores, weighed by mess factor. It's false
// when there are none.
func Score(cs []domain.Chore, on domain.Date) (float64, bool) {
	var sum, weight float64
	for _, c := range cs {
		if c.EveryDays != nil {
			sum += Cleanliness(c, on) * float64(c.MessFactor)
			weight += float64(c.MessFactor)
		}
	}
	if weight == 0 {
		return 0, false
	}
	return sum / weight, true
}

// Annotation tells the model what a task that came from a chore is.
func Annotation(c domain.Chore, on domain.Date) string {
	switch n := Overdue(c, on); {
	case n < 0:
		return fmt.Sprintf("chore, not due until %s", NextDue(c))
	case n == 0:
		return "chore, due today"
	case n == 1:
		return "chore, 1 day overdue"
	default:
		return fmt.Sprintf("chore, %d days overdue", n)
	}
}

// ChoreView is a chore as it stands today.
type ChoreView struct {
	domain.Chore
	// Cleanliness is nil for a one-off.
	Cleanliness *float64    `json:"cleanliness"`
	NextDue     domain.Date `json:"next_due"`
	Due         bool        `json:"due"`
	// Overdue is how many days past due it is, or 0.
	Overdue int `json:"overdue"`
	// InToday means it has an open task in today.
	InToday  bool `json:"in_today"`
	Finished bool `json:"finished"`
}

// RoomView is a room as it stands today.
type RoomView struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	// Score is nil for a room with no repeating chores.
	Score *float64 `json:"score"`
	Due   int      `json:"due"`
	// WorstID is the due chore that matters most: the highest mess factor, then the longest overdue.
	WorstID *int64 `json:"worst_id"`
}

// Board is the whole house today.
type Board struct {
	Date domain.Date `json:"date"`
	// Rooms are dirtiest first. Rooms with no score come last.
	Rooms []RoomView `json:"rooms"`
	// Chores leaves out one-offs finished before today.
	Chores []ChoreView `json:"chores"`
}

// NewBoard works out the house from its rooms and chores. inToday holds the IDs of chores with an
// open task in today.
func NewBoard(today domain.Date, rooms []domain.Room, cs []domain.Chore, inToday map[int64]bool) Board {
	b := Board{Date: today, Rooms: []RoomView{}, Chores: []ChoreView{}}
	inRoom := map[int64][]domain.Chore{}
	for _, c := range cs {
		inRoom[c.RoomID] = append(inRoom[c.RoomID], c)
		if Finished(c) && *c.LastDoneOn != today {
			continue
		}
		v := ChoreView{Chore: c, NextDue: NextDue(c), InToday: inToday[c.ID], Finished: Finished(c)}
		if c.EveryDays != nil {
			level := Cleanliness(c, today)
			v.Cleanliness = &level
		}
		if late := Overdue(c, today); !v.Finished && late >= 0 {
			v.Due, v.Overdue = true, late
		}
		b.Chores = append(b.Chores, v)
	}
	for _, r := range rooms {
		v := RoomView{ID: r.ID, Name: r.Name}
		if score, ok := Score(inRoom[r.ID], today); ok {
			v.Score = &score
		}
		var worst *domain.Chore
		for _, c := range inRoom[r.ID] {
			if Finished(c) || Overdue(c, today) < 0 {
				continue
			}
			v.Due++
			if worst == nil || worse(c, *worst, today) {
				worst, v.WorstID = &c, &c.ID
			}
		}
		b.Rooms = append(b.Rooms, v)
	}
	slices.SortStableFunc(b.Rooms, func(a, b RoomView) int {
		if a.Score == nil || b.Score == nil {
			return cmp.Compare(btoi(a.Score == nil), btoi(b.Score == nil))
		}
		return cmp.Compare(*a.Score, *b.Score)
	})
	return b
}

func worse(a, b domain.Chore, on domain.Date) bool {
	if a.MessFactor != b.MessFactor {
		return a.MessFactor > b.MessFactor
	}
	return Overdue(a, on) > Overdue(b, on)
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

func addDays(d domain.Date, n int) domain.Date {
	t, _ := time.Parse(time.DateOnly, string(d))
	return domain.Date(t.AddDate(0, 0, n).Format(time.DateOnly))
}

func daysBetween(from, to domain.Date) int {
	a, _ := time.Parse(time.DateOnly, string(from))
	b, _ := time.Parse(time.DateOnly, string(to))
	return int(b.Sub(a).Hours() / 24)
}
