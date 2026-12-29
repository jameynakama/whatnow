# Chores Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A cleaning tracker inside whatnow, off by default, whose chores can be brought into today as tasks.

**Architecture:** `internal/chores` holds the pure rules (cleanliness, due dates, scores, presets). `service` stores rooms and chores and is where a chore and its task stay in step, each change one undoable batch. The planner clears leftovers, the agent gets tools, and `/chores` is its own section of the web client.

**Tech Stack:** Go 1.27, SQLite, SvelteKit 3 with Svelte 5 runes, Vitest, Playwright. No new dependencies.

**Spec:** `docs/superpowers/specs/2026-12-29-whatnow-chores-design.md`

## Global Constraints

- Off by default. With `settings.chores` false: no menu item, pickers, agent tools, or context block. Data and existing chore tasks keep working.
- All chore dates are calendar dates in the user's time zone.
- `chore_id` on a task is the only link. "In today" is an open, undeleted task with that `chore_id`, created today (local).
- Sending always means today, and sets neither `due_on` nor `not_before`.
- No model call anywhere under `/chores`.
- Follow `CONTRIBUTING.md`: comments say why, errors are plain sentences, web tests start with "Should", tokens not raw colors.
- Commits: conventional prefixes, no `Co-Authored-By`.

## Review Focus

1. Lowering a room, or sliding to 0, a chore that's already overdue: it stays overdue by the same days (Task 2).
2. Undoing a wrap-up after its chore was sent again: refused, never two open tasks for one chore (Task 3).
3. Undoing the creation of a room that has since gained chores: its chores vanish with it, and nothing errors (Task 2).
4. An absurd interval, such as 1,000,000 days: refused, with 3650 as the most (Task 2).
5. The chores picked this morning, when yesterday was never wrapped: they survive starting the day (Task 4).

---

### Task 1: The rules

**Files:** Create `internal/chores/chores.go`, `internal/chores/presets.go`, `internal/chores/chores_test.go`. Modify `internal/domain/domain.go`.

**Interfaces, produced:**
```go
// domain
type Room struct { ID int64; Name string; CreatedAt, UpdatedAt time.Time; DeletedAt *time.Time }
type Chore struct {
  ID, RoomID int64; Title, Notes string; Effort Size; MessFactor int
  EveryDays *int; DueOn *Date          // exactly one is set
  Level float64; LevelOn *Date         // repeating only
  LastDoneOn *Date; CreatedAt, UpdatedAt time.Time; DeletedAt *time.Time
}                                       // snake_case JSON
// Task gains ChoreID *int64 `json:"chore_id"`

// chores
func Cleanliness(c domain.Chore, on domain.Date) float64
func NextDue(c domain.Chore) domain.Date
func Overdue(c domain.Chore, on domain.Date) int      // days past due, negative before it
func Finished(c domain.Chore) bool                    // a one-off that's done
func Score(cs []domain.Chore, on domain.Date) (float64, bool)
func Annotation(c domain.Chore, on domain.Date) string
type ChoreView struct { domain.Chore; Cleanliness *float64 `json:"cleanliness"`; NextDue domain.Date `json:"next_due"`; Overdue int `json:"overdue"`; Due, InToday, Finished bool }
type RoomView struct { ID int64; Name string; Score *float64; Due int; WorstID *int64 `json:"worst_id"` }
type Board struct { Date domain.Date; Rooms []RoomView; Chores []ChoreView }
func NewBoard(today domain.Date, rooms []domain.Room, cs []domain.Chore, inToday map[int64]bool) Board
type Preset struct { Title string; EveryDays int; Effort domain.Size; MessFactor int }
type RoomType struct { Name string; Chores []Preset }
var RoomTypes []RoomType                              // the spec's table, in its order
```

- [ ] **Step 1: Failing table tests** in `chores_test.go`:
  - Weekly at 100 on the 1st: 100 on the 1st, 0 on the 8th, still 0 on the 20th. Due the 8th.
  - Weekly at 50 on the 1st: due the 5th. At 0: due the 1st. Daily done today: due tomorrow.
  - Weekly done on the 1st, changed to every 14: 50 on the 8th, due the 15th.
  - `level_on` after the date asked about (a time zone moved west) gives `level`, not more.
  - Score of 100 at factor 1 and 0 at factor 3 is 25. A room of only one-offs has none.
  - Board: rooms dirtiest first, no score last; worst is the due chore with the highest mess factor, then the longest overdue; a one-off counts as due but not in the score; a one-off finished today is listed as finished, one finished earlier isn't.
  - Annotations: "chore, due today", "chore, 3 days overdue", "chore, 1 day overdue", "chore, not due until 2026-10-09".
- [ ] **Step 2:** `go test ./internal/chores/` fails to build.
- [ ] **Step 3: Implement.** Due is `level_on + ceil(level*every/100 - 1e-9)` days; the epsilon keeps a level scaled by a room slider from rounding up a day.
- [ ] **Step 4:** `go test ./internal/chores/` passes. **Step 5:** Commit `feat: chore cleanliness rules and presets`.

### Task 2: Rooms and chores in the service

**Files:** Create `internal/store/migrations/0010_chores.sql`, `internal/service/chores.go`, `internal/service/chores_test.go`. Modify `internal/service/{service,tasks,undo}.go`, and every `service.New` caller.

**Interfaces, produced:**
```go
func New(db *sql.DB, now func() time.Time, loc *time.Location) *Service
type ChoreFields struct { Title, Notes string; Effort domain.Size; MessFactor int; EveryDays *int; DueOn *domain.Date; Level *float64 }
func (s *Service) ChoreBoard(ctx) (chores.Board, error)
func (s *Service) ListChores(ctx) ([]domain.Chore, error)   // live chores in live rooms
func (s *Service) CreateRoom(ctx, batch int64, name string, cs []ChoreFields) (domain.Room, error)
func (s *Service) RenameRoom(ctx, batch, id int64, name string) (domain.Room, error)
func (s *Service) DeleteRoom(ctx, batch, id int64) error
func (s *Service) LowerRoom(ctx, batch, id int64, score float64) error
func (s *Service) CreateChore(ctx, batch, roomID int64, f ChoreFields) (domain.Chore, error)
func (s *Service) UpdateChore(ctx, batch, id int64, f ChoreFields) (domain.Chore, error)
func (s *Service) DeleteChore(ctx, batch, id int64) error
func (s *Service) SetChoreLevel(ctx, batch, id int64, level float64) (domain.Chore, error)
func (s *Service) CompleteChore(ctx, batch, id int64) (domain.Chore, error)
```
The migration makes `rooms` and `chores`, and adds a nullable `tasks.chore_id`. `Level` is read when creating (nil is 50) and when a one-off becomes repeating; otherwise an update ignores it.

- [ ] **Step 1: Failing tests:** create with presets then read the board; both or neither of `every_days` and `due_on` refused; bad effort, factor 0 or 4, level 101, every 0 and 3651 refused with `ErrInvalid`; completing sets level 100, `level_on` and `last_done_on`; completing at 23:30 local, already tomorrow in UTC, uses the local date; a finished one-off can't be completed again (`ErrConflict`); lowering a room at 80 to 40 halves each level and lands on 40, and raising it is refused; Review Focus 1 and 3; changing the interval keeps level and `level_on`; undo of each write restores the board.
- [ ] **Step 2:** They fail. **Step 3: Implement**, with `entityRoom`, `entityChore`, and reverts.
- [ ] **Step 4:** `go test ./...` passes. **Step 5:** Commit `feat: store rooms and chores`.

### Task 3: Chore tasks

**Files:** Modify `internal/service/{chores,tasks,undo}.go`, `internal/service/chores_test.go`.

**Interfaces, produced:**
```go
func (s *Service) SendChores(ctx, batch int64, ids []int64) ([]domain.Task, error)
func (s *Service) ReturnChores(ctx, batch int64, ids []int64) error
func (s *Service) ChoreTasksBefore(ctx, date domain.Date) ([]domain.Task, error) // open, created before date, local
```

- [ ] **Step 1: Failing tests**, one per row of the spec's chore and task table, each followed by its undo, plus: the task is titled "Kitchen: Mop" with the chore's notes and size and no dates; sending twice makes one task; sending over yesterday's task replaces it; sending a finished one-off or unknown ID is refused and sends none of the list; push, setting `due_on` or `not_before`, and reopening are refused with `ErrInvalid`; editing a chore task's title works; Review Focus 2.
- [ ] **Step 2:** They fail. **Step 3: Implement.** `changeTask`'s callback returns an error so a write can refuse. The refusal reads "a chore can't be put off to a date; send it back to chores instead".
- [ ] **Step 4:** Pass. **Step 5:** Commit `feat: bring chores into today as tasks`.

### Task 4: Leftovers and what the model sees

**Files:** Modify `internal/planner/{planner,review,close}.go`, `internal/facts/facts.go`, their tests.

**Interfaces:** `facts.Input` gains `Chores map[int64]domain.Chore`, by chore ID.

- [ ] **Step 1: Failing tests:** a planned chore task is absent from `WrapReview` and from its prompt; wrapping deletes it in the triage batch, and undoing that batch brings it back; wrapping with only a chore left still clears it; `MorningReview` clears chore tasks from before today and keeps today's, whether or not the last day was wrapped; Review Focus 5 through `StartDay`; the plan prompt has the chore annotation.
- [ ] **Step 2:** They fail. **Step 3: Implement.** `Close` clears chore tasks created before the later of today and the day after the one it closes. `outcome` leaves chore tasks out of unfinished; done ones stay in done.
- [ ] **Step 4:** Pass. **Step 5:** Commit `feat: return unfinished chores at the end of the day`.

### Task 5: Setting and API

**Files:** Modify `internal/settings/settings.go`, `internal/httpapi/server.go`. Create `internal/httpapi/chores.go`, `internal/httpapi/chores_test.go`.

**Interfaces:** `Settings.Chores bool` as `chores`. Under `/api/v1`, writes answer with `Mutation`:

| Route | Body |
|---|---|
| `GET /chores` | the `Board` |
| `GET /chores/presets` | `[]RoomType` |
| `POST /chores/send`, `POST /chores/return` | `{ids}` |
| `POST /rooms` | `{name, chores}` |
| `PUT /rooms/{id}`, `DELETE /rooms/{id}` | `{name}`, none |
| `POST /rooms/{id}/level` | `{level}` |
| `POST /rooms/{id}/chores` | `ChoreFields` |
| `PUT /chores/{id}`, `DELETE /chores/{id}` | `ChoreFields`, none |
| `POST /chores/{id}/done`, `POST /chores/{id}/level` | none, `{level}` |

- [ ] **Step 1: Failing tests:** make a room from fields, send a chore, finish its task through `/tasks/{id}/status`, and read the chore back at 100; the send publishes `batch.applied`; an unknown chore is 404 and a bad interval 400; `chores` round-trips through `/settings` and defaults to false.
- [ ] **Step 2–4:** Fail, implement, pass. **Step 5:** Commit `feat: chores API and beta setting`.

### Task 6: The agent

**Files:** Create `internal/agent/chores.go`, `internal/agent/chores_test.go`. Modify `internal/agent/{agent,tools,context,instructions}.go`.

**Tools:** `list_chores()`, `send_chores(chore_ids)`, `return_chores(chore_ids)`, `complete_chore(chore_id)`, `set_cleanliness(target: chore|room, id, percent)`.

- [ ] **Step 1: Failing tests:** with chores off, no chore tool is offered, one called anyway fails, and the prompt has no chores block; with them on, the block names each room's score and due count and what's in today; each tool changes what it says in the turn's batch, and undoing the reply reverts it; raising a room comes back as a failed call.
- [ ] **Step 2–4:** Fail, implement, pass. **Step 5:** Commit `feat: let the assistant manage chores`.

### Task 7: The chores app

**Files:** Create `web/src/lib/chores.ts`, `chores.test.ts`, `chores.svelte.ts`; `web/src/lib/components/{Meter,ChoreRow,ChoreForm,RoomForm}.svelte`; `web/src/routes/chores/{+layout,+page}.svelte`, `rooms/[id]/+page.svelte`, `today/+page.svelte`, `schedule/+page.svelte`, `all/+page.svelte`. Modify `web/src/lib/{api,live.svelte}.ts`.

**Interfaces, produced in `chores.ts`:**
```ts
due(board): ChoreView[]                         // unfinished and due: longest overdue first, then mess factor
byRoom(board, chores): { room: RoomView; chores: ChoreView[] }[]  // in the order chores first name a room
schedule(board, days = 14): { date: string; chores: ChoreView[] }[]  // overdue under today, empty days left out
sendable(chores): number[]                      // IDs not in today
fieldsFrom(form): { fields: ChoreFields } | { error: string }
```
`chores.svelte.ts` exports `chores` with `board`, `refresh()`, and `changed()`, which refetches only once something has loaded it. `live` calls `changed()` on batches, undos, reconnects, and catching up on focus.

- [ ] **Step 1: Failing Vitest tests** for each function above, including a chore due on day 14 (index 13) shown and day 15 not, and a blank title and an interval of 0 refused.
- [ ] **Step 2–3:** Fail, implement the functions, then the screens from the spec's Screens section. Range inputs write on `change`, not `input`.
- [ ] **Step 4:** `npm test` and `npm run check` pass. **Step 5:** Commit `feat: chores app`.

### Task 8: Chores in whatnow's own screens

**Files:** Create `web/src/lib/components/ChorePicker.svelte`. Modify `Header`, `TaskCard`, `TaskEditor`, the Today, morning, settings, and privacy pages.

- [ ] **Step 1:** Build: the Beta toggle; the menu item; the picker in the morning's dump step (hidden when nothing's due) and behind Today's **Chores** button (says so and links to `/chores`); **Back to chores** in place of Push and Drop on a chore card; no Restore on a closed one; no date fields when editing one; rooms and chores named on the privacy page.
- [ ] **Step 2:** `npm run check` and `npm test` pass. **Step 3:** Commit `feat: pick chores from the morning and Today`.

### Task 9: End to end, and the docs

**Files:** Create `web/e2e/chores.spec.ts`. Modify `README.md`, `docs/superpowers/specs/2026-10-05-whatnow-design.md`.

- [ ] **Step 1:** Specs for the design's two end-to-end flows, plus: no Chores in the menu until it's turned on, and wrap-up doesn't list a chore.
- [ ] **Step 2:** `just test`, `just lint`, `just e2e` all pass. Look at every new screen at desktop and phone widths, in the default theme and a dark one.
- [ ] **Step 3:** A README bullet, and a line in the parent design's data model pointing at the chores spec. Commit `test: chores end to end` and `docs: describe chores`.
