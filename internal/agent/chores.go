package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"github.com/jameynakama/whatnow/internal/chores"
	"github.com/jameynakama/whatnow/internal/domain"
	js "github.com/jameynakama/whatnow/internal/jsonschema"
	"github.com/jameynakama/whatnow/internal/service"
)

var choreIDs = js.Prop("chore_ids", js.Array(js.Integer("A chore's id, from list_chores.")))

// choreTools are offered only when chores are on.
var choreTools = []tool{
	{"list_chores", "List every chore by room: how clean it is, how often it comes up, its effort and mess factor, when it was last done, when it's next due, and whether it's in today.",
		js.Object(), listChores},
	{"send_chores", "Bring chores into today as tasks. They wait in the unplanned tray until the next replan.",
		js.Object(choreIDs), sendChores},
	{"return_chores", "Take chores out of today. They stay due in the chores app.", js.Object(choreIDs), returnChores},
	{"complete_chore", "Mark a chore done, whether or not it's in today.",
		js.Object(js.Prop("chore_id", js.Integer("The chore's id, from list_chores."))), completeChore},
	{"set_cleanliness", "Correct how clean a chore or a whole room is, such as after a party. A room can only go down.",
		js.Object(js.Prop("target", js.Enum("What to set.", "chore", "room")),
			js.Prop("id", js.Integer("The chore's or room's id, from list_chores.")),
			js.Prop("percent", js.Integer("How clean it is now: 100 is just cleaned, 0 is due."))), setCleanliness},
}

// house renders the rooms for the context, which is enough to know when to look further.
func house(b chores.Board) string {
	var out strings.Builder
	out.WriteString("\nTheir house, from the chores app:\n")
	if len(b.Rooms) == 0 {
		out.WriteString("(no rooms yet)\n")
	}
	for _, r := range b.Rooms {
		fmt.Fprintf(&out, "- %s: ", r.Name)
		if r.Score != nil {
			fmt.Fprintf(&out, "%d%% clean, ", percent(*r.Score))
		}
		fmt.Fprintf(&out, "%d due\n", r.Due)
	}
	var in []string
	for _, c := range b.Chores {
		if c.InToday {
			in = append(in, c.Title)
		}
	}
	if len(in) > 0 {
		fmt.Fprintf(&out, "In today: %s\n", strings.Join(in, ", "))
	}
	return out.String()
}

func percent(level float64) int { return int(math.Round(level)) }

// choreBrief is a chore as the model reads it.
type choreBrief struct {
	ID           int64        `json:"id"`
	Title        string       `json:"title"`
	RoomID       int64        `json:"room_id"`
	Room         string       `json:"room"`
	Notes        string       `json:"notes,omitempty"`
	PercentClean *int         `json:"percent_clean,omitempty"`
	EveryDays    *int         `json:"every_days,omitempty"`
	Effort       domain.Size  `json:"effort"`
	MessFactor   int          `json:"mess_factor"`
	LastDoneOn   *domain.Date `json:"last_done_on,omitempty"`
	NextDue      domain.Date  `json:"next_due"`
	DaysOverdue  int          `json:"days_overdue,omitempty"`
	InToday      bool         `json:"in_today"`
}

func listChores(ctx context.Context, t *turn, _ json.RawMessage) (string, any, error) {
	b, err := t.agent.svc.ChoreBoard(ctx)
	if err != nil {
		return "", nil, err
	}
	rooms := map[int64]string{}
	for _, r := range b.Rooms {
		rooms[r.ID] = r.Name
	}
	out := []choreBrief{}
	for _, c := range b.Chores {
		if c.Finished {
			continue
		}
		brief := choreBrief{ID: c.ID, Title: c.Title, RoomID: c.RoomID, Room: rooms[c.RoomID], Notes: c.Notes, EveryDays: c.EveryDays,
			Effort: c.Effort, MessFactor: c.MessFactor, LastDoneOn: c.LastDoneOn, NextDue: c.NextDue, DaysOverdue: c.Overdue, InToday: c.InToday}
		if c.Cleanliness != nil {
			p := percent(*c.Cleanliness)
			brief.PercentClean = &p
		}
		out = append(out, brief)
	}
	return "Looked at chores", out, nil
}

type choreIDArgs struct {
	ChoreIDs []int64 `json:"chore_ids"`
}

func sendChores(ctx context.Context, t *turn, input json.RawMessage) (string, any, error) {
	in, err := args[choreIDArgs](input)
	if err != nil {
		return "", nil, err
	}
	batch, err := t.batch(ctx)
	if err != nil {
		return "", nil, err
	}
	tasks, err := t.agent.svc.SendChores(ctx, batch, in.ChoreIDs)
	if err != nil {
		return "", nil, err
	}
	out := []brief{}
	for _, task := range tasks {
		out = append(out, briefOf(task))
	}
	return fmt.Sprintf("Brought in %s", count(len(tasks))), out, nil
}

func returnChores(ctx context.Context, t *turn, input json.RawMessage) (string, any, error) {
	in, err := args[choreIDArgs](input)
	if err != nil {
		return "", nil, err
	}
	batch, err := t.batch(ctx)
	if err != nil {
		return "", nil, err
	}
	if err := t.agent.svc.ReturnChores(ctx, batch, in.ChoreIDs); err != nil {
		return "", nil, err
	}
	return fmt.Sprintf("Took out %s", count(len(in.ChoreIDs))), map[string]bool{"returned": true}, nil
}

func count(n int) string {
	if n == 1 {
		return "1 chore"
	}
	return fmt.Sprintf("%d chores", n)
}

func completeChore(ctx context.Context, t *turn, input json.RawMessage) (string, any, error) {
	in, err := args[struct {
		ChoreID int64 `json:"chore_id"`
	}](input)
	if err != nil {
		return "", nil, err
	}
	batch, err := t.batch(ctx)
	if err != nil {
		return "", nil, err
	}
	c, err := t.agent.svc.CompleteChore(ctx, batch, in.ChoreID)
	if err != nil {
		return "", nil, err
	}
	return fmt.Sprintf("Done: %q", c.Title), map[string]any{"done": true, "next_due": chores.NextDue(c)}, nil
}

func setCleanliness(ctx context.Context, t *turn, input json.RawMessage) (string, any, error) {
	in, err := args[struct {
		Target  string  `json:"target"`
		ID      int64   `json:"id"`
		Percent float64 `json:"percent"`
	}](input)
	if err != nil {
		return "", nil, err
	}
	batch, err := t.batch(ctx)
	if err != nil {
		return "", nil, err
	}
	switch in.Target {
	case "chore":
		c, err := t.agent.svc.SetChoreLevel(ctx, batch, in.ID, in.Percent)
		if err != nil {
			return "", nil, err
		}
		return fmt.Sprintf("Set %q to %d%% clean", c.Title, percent(in.Percent)), map[string]any{"next_due": chores.NextDue(c)}, nil
	case "room":
		if err := t.agent.svc.LowerRoom(ctx, batch, in.ID, in.Percent); err != nil {
			return "", nil, err
		}
		return fmt.Sprintf("Lowered a room to %d%% clean", percent(in.Percent)), map[string]bool{"lowered": true}, nil
	}
	return "", nil, fmt.Errorf("%w: target %q is not chore or room", service.ErrInvalid, in.Target)
}
