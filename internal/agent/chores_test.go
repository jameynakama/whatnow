package agent_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/jameynakama/whatnow/internal/chores"
	"github.com/jameynakama/whatnow/internal/domain"
	"github.com/jameynakama/whatnow/internal/llm"
	"github.com/jameynakama/whatnow/internal/service"
)

// home turns chores on and makes a kitchen with a dirty chore and a clean one.
func (f *fixture) home(t *testing.T) (room int64, dirty, clean int64) {
	t.Helper()
	f.settings.Chores = true
	chore := func(title string, level float64) service.ChoreFields {
		every := 10
		return service.ChoreFields{Title: title, Effort: domain.SizeS, MessFactor: 1, EveryDays: &every, Level: &level}
	}
	ctx := context.Background()
	batch, err := f.svc.NewBatch(ctx, domain.ActorUser)
	if err != nil {
		t.Fatal(err)
	}
	r, err := f.svc.CreateRoom(ctx, batch, "Kitchen", []service.ChoreFields{chore("Mop", 0), chore("Dust", 80)})
	if err != nil {
		t.Fatal(err)
	}
	cs, err := f.svc.ListChores(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return r.ID, cs[0].ID, cs[1].ID
}

func (f *fixture) choreNow(t *testing.T, id int64) chores.ChoreView {
	t.Helper()
	b, err := f.svc.ChoreBoard(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return b.Chores[slices.IndexFunc(b.Chores, func(c chores.ChoreView) bool { return c.ID == id })]
}

func TestChoresAreHiddenFromTheModelWhenOff(t *testing.T) {
	f := newFixture(t)
	_, dirty, _ := f.home(t)
	f.settings.Chores = false
	got := results(t, f, call("c1", "send_chores", map[string]any{"chore_ids": []int64{dirty}}))
	if !got[0].IsError || f.choreNow(t, dirty).InToday {
		t.Errorf("result = %+v", got[0])
	}
	req := f.model.chats[0]
	if slices.ContainsFunc(req.Tools, func(tl llm.Tool) bool { return strings.Contains(tl.Name, "chore") }) {
		t.Error("a chore tool is offered")
	}
	if s := system(req.System); strings.Contains(s, "Kitchen") || strings.Contains(s, "list_chores") {
		t.Errorf("the prompt mentions chores:\n%s", s)
	}
}

func TestTheModelSeesTheHouse(t *testing.T) {
	f := newFixture(t)
	_, dirty, _ := f.home(t)
	results(t, f, call("c1", "send_chores", map[string]any{"chore_ids": []int64{dirty}}))
	results(t, f, call("c2", "list_chores", map[string]any{}))
	s := system(f.model.chats[len(f.model.chats)-1].System)
	for _, want := range []string{"Kitchen: 40% clean, 1 due", "In today: Mop"} {
		if !strings.Contains(s, want) {
			t.Errorf("the prompt lacks %q:\n%s", want, s)
		}
	}
}

func TestListChores(t *testing.T) {
	f := newFixture(t)
	f.home(t)
	got := results(t, f, call("c1", "list_chores", map[string]any{}))[0]
	for _, want := range []string{`"room":"Kitchen"`, `"title":"Mop"`, `"percent_clean":80`, `"next_due":"2026-10-13"`, `"every_days":10`} {
		if got.IsError || !strings.Contains(got.Content, want) {
			t.Errorf("list lacks %s: %s", want, got.Content)
		}
	}
}

func TestChoreToolsActInOneUndoableBatch(t *testing.T) {
	f := newFixture(t)
	room, dirty, clean := f.home(t)
	f.model.replies = []any{calls(
		call("c1", "set_cleanliness", map[string]any{"target": "chore", "id": clean, "percent": 60}),
		call("c2", "set_cleanliness", map[string]any{"target": "room", "id": room, "percent": 10}),
		call("c3", "send_chores", map[string]any{"chore_ids": []int64{dirty, clean}}),
		call("c4", "return_chores", map[string]any{"chore_ids": []int64{clean}}),
		call("c5", "complete_chore", map[string]any{"chore_id": dirty}),
	), text("Done.")}
	reply := f.send(t, "the bird destroyed the kitchen, but I mopped")
	for _, u := range reply.Tools {
		if u.Error != "" {
			t.Fatalf("%s: %s", u.Tool, u.Error)
		}
	}
	if d, c := f.choreNow(t, dirty), f.choreNow(t, clean); *d.Cleanliness != 100 || d.InToday || *c.Cleanliness != 20 || c.InToday {
		t.Errorf("mop %+v, dust %+v", d, c)
	}
	if err := f.svc.Undo(context.Background(), reply.BatchID); err != nil {
		t.Fatal(err)
	}
	if d, c := f.choreNow(t, dirty), f.choreNow(t, clean); *d.Cleanliness != 0 || *c.Cleanliness != 80 {
		t.Errorf("after undo, mop %+v, dust %+v", d, c)
	}
}

func TestRaisingARoomFailsTheCall(t *testing.T) {
	f := newFixture(t)
	room, _, _ := f.home(t)
	got := results(t, f, call("c1", "set_cleanliness", map[string]any{"target": "room", "id": room, "percent": 90}),
		call("c2", "set_cleanliness", map[string]any{"target": "house", "id": room, "percent": 9}))
	if !got[0].IsError || !strings.Contains(got[0].Content, "only goes down") || !got[1].IsError {
		t.Errorf("results = %+v", got)
	}
}
