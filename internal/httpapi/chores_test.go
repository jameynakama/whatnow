package httpapi_test

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/jameynakama/whatnow/internal/chores"
	"github.com/jameynakama/whatnow/internal/domain"
	"github.com/jameynakama/whatnow/internal/httpapi"
	"github.com/jameynakama/whatnow/internal/stream"
)

// kitchen makes a room with one dirty chore and returns the board.
func (a *testAPI) kitchen() chores.Board {
	a.t.Helper()
	wantStatus(a.t, a.do(http.MethodPost, "/api/v1/rooms", map[string]any{"name": "Kitchen", "chores": []map[string]any{
		{"title": "Mop", "effort": "M", "mess_factor": 2, "every_days": 7, "level": 0}}}), http.StatusCreated)
	return a.board()
}

func (a *testAPI) board() chores.Board {
	a.t.Helper()
	rec := a.do(http.MethodGet, "/api/v1/chores", nil)
	wantStatus(a.t, rec, http.StatusOK)
	return decodeAs[chores.Board](a.t, rec)
}

func TestFinishingASentChoreCleansTheRoom(t *testing.T) {
	api := newAPI(t)
	b := api.kitchen()
	if len(b.Rooms) != 1 || *b.Rooms[0].Score != 0 || b.Rooms[0].Due != 1 || b.Date != "2026-10-05" {
		t.Fatalf("board = %+v", b)
	}
	id := b.Chores[0].ID

	msgs, unsub := api.hub.Subscribe("batch.applied")
	defer unsub()
	rec := api.do(http.MethodPost, "/api/v1/chores/send", map[string]any{"ids": []int64{id}})
	wantStatus(t, rec, http.StatusOK)
	sent := decodeAs[struct {
		BatchID int64         `json:"batch_id"`
		Data    []domain.Task `json:"data"`
	}](t, rec)
	if len(sent.Data) != 1 || !api.board().Chores[0].InToday {
		t.Fatalf("sent = %+v", sent)
	}
	if m := (<-msgs).Data.(stream.BatchApplied); m.BatchID != sent.BatchID {
		t.Errorf("published batch %d, want %d", m.BatchID, sent.BatchID)
	}
	wantStatus(t, api.do(http.MethodPost, fmt.Sprintf("/api/v1/tasks/%d/status", sent.Data[0].ID), map[string]string{"status": "done"}), http.StatusOK)
	if got := *api.board().Rooms[0].Score; got != 100 {
		t.Errorf("score = %v, want 100", got)
	}
}

func TestChoreRoutes(t *testing.T) {
	api := newAPI(t)
	b := api.kitchen()
	room, chore := fmt.Sprintf("/api/v1/rooms/%d", b.Rooms[0].ID), fmt.Sprintf("/api/v1/chores/%d", b.Chores[0].ID)
	only := func() chores.ChoreView { return api.board().Chores[0] }
	steps := []struct {
		name, method, path string
		body               any
		status             int
		check              func() bool
	}{
		{"set a level", "POST", chore + "/level", map[string]any{"level": 80}, 200, func() bool { return *only().Cleanliness == 80 }},
		{"lower the room", "POST", room + "/level", map[string]any{"level": 20}, 200, func() bool { return *only().Cleanliness == 20 }},
		{"raise the room", "POST", room + "/level", map[string]any{"level": 90}, 400, nil},
		{"edit", "PUT", chore, map[string]any{"title": "Scrub", "effort": "L", "mess_factor": 1, "every_days": 7}, 200,
			func() bool { return only().Title == "Scrub" }},
		{"a bad interval", "PUT", chore, map[string]any{"title": "Scrub", "effort": "L", "mess_factor": 1, "every_days": 0}, 400, nil},
		{"do it", "POST", chore + "/done", nil, 200, func() bool { return *only().Cleanliness == 100 }},
		{"send", "POST", "/api/v1/chores/send", map[string]any{"ids": []int64{b.Chores[0].ID}}, 200, func() bool { return only().InToday }},
		{"take out", "POST", "/api/v1/chores/return", map[string]any{"ids": []int64{b.Chores[0].ID}}, 200, func() bool { return !only().InToday }},
		{"send an unknown chore", "POST", "/api/v1/chores/send", map[string]any{"ids": []int64{99}}, 404, nil},
		{"add another", "POST", room + "/chores", map[string]any{"title": "Fix tap", "effort": "S", "mess_factor": 1, "due_on": "2026-10-09"}, 201,
			func() bool { return len(api.board().Chores) == 2 }},
		{"delete a chore", "DELETE", chore, nil, 200, func() bool { return len(api.board().Chores) == 1 }},
		{"rename the room", "PUT", room, map[string]any{"name": "Galley"}, 200, func() bool { return api.board().Rooms[0].Name == "Galley" }},
		{"delete the room", "DELETE", room, nil, 200, func() bool { return len(api.board().Rooms) == 0 }},
	}
	for _, s := range steps {
		rec := api.do(s.method, s.path, s.body)
		if rec.Code != s.status {
			t.Fatalf("%s: status %d, want %d: %s", s.name, rec.Code, s.status, rec.Body)
		}
		if s.check != nil && !s.check() {
			t.Fatalf("%s: board = %+v", s.name, api.board())
		}
	}
}

func TestChorePresets(t *testing.T) {
	rec := newAPI(t).do(http.MethodGet, "/api/v1/chores/presets", nil)
	wantStatus(t, rec, http.StatusOK)
	if got := decodeAs[[]chores.RoomType](t, rec); len(got) == 0 || got[0].Name != "Kitchen" || len(got[0].Chores) == 0 {
		t.Errorf("presets = %+v", got)
	}
}

func TestChoresAreOffUntilTurnedOn(t *testing.T) {
	api := newAPI(t)
	view := decodeAs[httpapi.SettingsView](t, api.do(http.MethodGet, "/api/v1/settings", nil))
	if view.Settings.Chores {
		t.Error("chores are on by default")
	}
	view.Settings.Chores = true
	wantStatus(t, api.do(http.MethodPut, "/api/v1/settings", view.Settings), http.StatusOK)
	if got := decodeAs[httpapi.SettingsView](t, api.do(http.MethodGet, "/api/v1/settings", nil)); !got.Settings.Chores {
		t.Error("the setting didn't stick")
	}
}
