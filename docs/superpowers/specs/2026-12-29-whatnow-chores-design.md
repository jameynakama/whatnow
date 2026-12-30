# Chores: a cleaning tracker inside whatnow (beta)

## Why

The author tracks housecleaning in Sweepy, which has no public API, so its chores can't reach the
day whatnow plans. The app is simple enough to rebuild. Building it inside whatnow reuses the
hosting, sign-in, backups, themes, and phone-ready web client that a separate app would need again,
and lets the planner weigh a chore against the rest of the day.

Chores are not tasks. A task is loose: something to do, move, or drop. A chore stands for mess that
builds up over time and comes back after it's done. The two meet only when a chore is brought into
a day.

## Goals

- See how clean each room is at a glance, and which chores are due when.
- Bring chores into today: from the morning, from Today, from the chores app, or by asking the agent.
- Finishing a chore in either place finishes it in both.
- Correct the state by hand when life happens: a party, a messy bird.
- Off by default. A user who never turns it on sees no difference.

## Non-goals

- Sharing a home between users. One person runs it.
- Any model call inside the chores app. It works fully with no provider set up.
- Creating or editing rooms and chores through the agent. That's done in the chores app.
- A chores picker or chores screens in the TUI. A chore brought into today is a task, so the TUI
  shows and completes it like any other.
- General repeating tasks in whatnow.
- Nudges, streaks, points, and reordering rooms by hand.

## Anti-goals

- Skipped chores piling up in whatnow's task list or in triage.
- A neglected week turning into a wall of chores in today's plan without being asked for.
- A score that hides one filthy thing behind several clean ones.

## Approaches

- **A section of its own, with chores picked into today as tasks** (picked). The plan, what now,
  chat, and TUI work on the task with no new concept. It costs a tap or two each morning.
- **The same section, with due chores joining today on their own.** Nothing to pick, but a
  neglected week lands in the plan all at once.
- **Chores as repeating tasks with a room.** Repeating tasks everywhere, but cleanliness, rooms, and
  sliders would complicate every task for people who never use them.

A separate app was ruled out before these: it duplicates the hosting and leaves an integration to
something nobody else can reach.

## Turning it on

Settings gains `chores`, a boolean that defaults to false. Its toggle is on a **Beta** page in the
settings sidebar and saves at once. It isn't advertised outside settings. When on, the header menu gains **Chores**, Today and the morning gain
their pickers, and the agent gains its tools. Turning it off hides all of that and keeps the data.
Chore tasks already in today stay, and completing one still updates its chore.

## The model

**Room:** `name`, timestamps, soft delete.

**Chore:** `room_id`, `title`, `notes`, timestamps, soft delete, and:

- `effort`: S, M, or L, as a task's size. It's how much effort the chore feels like, not hours, so the
  planner sees it but never calls a chore too big for a gap.
- `mess_factor`: 1, 2, or 3. How much the chore counts toward its room's score, and nothing else.
- One of `every_days` (repeating, 1 or more) or `due_on` (a one-off).
- For a repeating chore, `level` (0 to 100, fractional) and `level_on` (a date): how clean it was,
  and when that was set.
- `last_done_on`, a date or null. A one-off with it set is finished and hidden.

**Cleanliness** is worked out, never stored as it decays. All of it is by calendar date in the
user's time zone, so a chore done at 9pm and one done at 9am on the same day are due together:

- On date `d`: `max(0, level - 100 * (d - level_on) / every_days)`.
- Due on: `level_on + ceil(level * every_days / 100)` days. It's due from that date until it's
  done, and overdue by the days since. A weekly chore set to 50% today is due in 4 days.
- Marking it done sets `level` to 100, and `level_on` and `last_done_on` to today.
- Moving its slider sets `level`, and `level_on` to today. It can go either way. It isn't
  "done", so `last_done_on` stays.
- Changing `every_days` keeps `level` and `level_on`, so the current cleanliness and due date
  follow the new interval.

A new repeating chore asks how clean it is now, starting at 50%.

**A one-off** has no cleanliness, doesn't count toward the score, and is due from `due_on` on.

**A room's score** is the average cleanliness of its repeating chores, weighted by mess factor. A
room without any has no score. The card also names its **worst** due chore: lowest cleanliness, then
highest mess factor, then longest overdue.

**A room's score can't be set by hand**, since it's worked out from its chores. Only the agent can
lower one ("the bird destroyed the living room"). Lowering it to `X` multiplies every repeating
chore's current level by `X / score`, so the score lands on `X`, chores that were dirtier stay
dirtier, and the schedule moves up with them. A room at 0 has nothing to lower. A room gets cleaner
by doing its chores.

These rules are pure functions with no I/O, like `facts`.

## Chores and today's tasks

**A chore task** is an ordinary task with a `chore_id`. It takes the chore's title as
"Kitchen: Mop", its notes, and its effort as size. It has no due date, so adding one doesn't
trigger a replan on its own: in the middle of the day it lands in Unplanned, where the Replan
button is. Sent before the morning plan is made, it's planned with everything else. The model sees
an annotation on it, such as "chore, 3 days overdue".

**In today** means the chore has an open, undeleted task created today. A chore has at most one:
sending one that's already in today does nothing.

**Sending always means today**, whatever day the chore sits on in the schedule. Sending
Wednesday's chores on Tuesday gets ahead on them.

| What happens | The chore | The task |
|---|---|---|
| The task is completed, anywhere | Marked done | Done |
| The chore is marked done in the chores app | Marked done | Done, if it was in today |
| It's taken out, or the task is dropped or deleted | Unchanged, still due | Leaves today |
| The day ends with it unfinished | Unchanged, a little dirtier tomorrow | Deleted, no triage |
| The chore's title, notes, or effort is edited | Changed | Keeps what it was sent with |
| The chore or its room is deleted | Deleted | Deleted, if it was in today |

Each row is one batch, so one undo reverts both sides. Rooms and chores are written through
`service` with activity rows like everything else, and undo learns both entities. An undo that leaves
a chore or its room gone takes the open task with it too.

- **No push.** A chore task can't be put off to a date, since the chore already has its own
  schedule. Its card offers **Back to chores** in place of Push and Drop, and a push through the API,
  the agent, or the TUI is refused with a message saying to take it out instead. Editing one can't
  set `not_before` or `due_on` either, and the editor hides both.
- **No restoring.** A done or dropped chore task can't be set back to open except by undo; send the
  chore again. So the All tasks list shows no Restore on one.
- Taking out a must triggers a replan, as dropping any must does.
- A chore done in the chores app without being in today doesn't show in whatnow's Done today.

**Leftovers never reach triage.** Wrap-up leaves chore tasks out of the review and the model's
suggestions, and deletes the open ones in the same batch as the triage. A day that was never
wrapped is handled when the next morning loads (web and TUI both go through `MorningReview`):
open chore tasks created before today are deleted, before anything is offered or reconciled.
Starting the day then closes that earlier day, and must leave alone the chores picked this morning. The
day summary isn't told about them, so it can't read them as something that slipped. Sending a chore
that still has a task from an earlier day replaces that task.

## Screens

The chores app lives at `/chores`, in its own layout with its own tabs and a link back to whatnow.
It uses the same theme tokens, toasts with undo, and live updates, and doesn't show the chat pane.

```
 Chores    [Rooms] [Today] [Schedule] [All chores]    ← whatnow

 Bathroom      ██░░░░░░░░ 21%   3 due   worst: toilet
 Kitchen       ███████░░░ 68%   1 due
 Living room   █████████░ 90%

 Schedule
 Tue 29   Bathroom: Toilet (S) · Kitchen: Mop (M)    [Send day →]
 Wed 30   Living room: Vacuum (M)                    [Send day →]
```

- **Rooms** (the landing tab): a card per room, dirtiest first, rooms without a score last. Each
  shows its score, how many are due, and the worst. Opening one shows its score and its chores,
  each with its slider, done checkbox, Send, and edit. Rooms are added, renamed, and deleted here.
  Deleting a room or a chore asks first.
- **Today**: what's due, grouped by room, most overdue first. Each can be checked off or sent, with
  **Send all**. A chore already in today says so and offers to take it out. What was done today is
  listed below.
- **Schedule**: today and the 13 days after it. Overdue chores sit under today. Each chore appears
  once, on the date it's next due, not on every repeat after that. Each day has **Send day**.
- **All chores**: every unfinished chore with its room, interval, and next due date, including those
  past the schedule.

**The picker** lists due chores that aren't in today, grouped by room, with nothing checked, and
adds the checked ones. It appears in the morning's brain-dump step, beside the integrations and with
no pull needed, and behind a **Chores** button on Today next to **+ Task**. With nothing due, the
morning leaves it out, and Today's says so and links to the chores app.

## Presets

Adding a room offers a type, or blank. A type fills in a name and a list of chores, which can
be edited, removed, and added to before saving. Adding a chore to a room offers the same presets. They live in
code, not the database; saved chores are ordinary chores.

Each is every N days, effort, mess factor:

| Type | Chores |
|---|---|
| Kitchen | Wipe counters 1 S 2 · Dishes 1 S 3 · Sweep 3 S 2 · Clean sink 7 S 2 · Mop 14 M 2 · Wipe appliances 14 S 1 · Clean out fridge 30 M 2 · Clean oven 90 M 1 |
| Bathroom | Toilet 7 S 3 · Sink and counter 7 S 2 · Mirror 14 S 1 · Shower or tub 14 M 3 · Mop 14 S 2 · Wash towels 7 S 2 |
| Bedroom | Change sheets 14 S 3 · Vacuum 14 S 2 · Dust 30 S 1 · Tidy surfaces 7 S 2 |
| Living room | Tidy up 3 S 2 · Vacuum 7 M 3 · Dust 14 S 1 · Vacuum couch 30 S 1 |
| Office | Clear desk 7 S 2 · Vacuum 14 S 2 · Dust 30 S 1 |
| Laundry | Laundry 7 M 3 · Wipe machines 30 S 1 · Clean washer 60 S 1 |
| Entryway | Sweep 7 S 2 · Tidy shoes and coats 7 S 1 |
| Pet area | Refresh food and water dishes 1 S 3 · Change liner or litter 3 S 3 · Deep clean 30 M 3 |
| Whole home | Take out trash 3 S 3 · Windows 90 L 1 · Baseboards 90 L 1 |

## The agent

With chores on, the live context gains a short block: each room's score and due count, and which
chores are in today. That's enough to know when to look further. Tools, offered only when chores are
on, each acting at once in the turn's batch so undo works as it does now:

- **List chores:** every room and unfinished chore, with cleanliness, interval, effort, mess factor,
  last done, next due, and whether it's in today.
- **Send chores to today**, and **take chores out**, each by chore IDs.
- **Mark a chore done.**
- **Set cleanliness** of a chore, or lower a room's ("the bird destroyed the living room").

Its instructions say that chores come back on their own, so leaving one out is fine, and that what
it brings in should fit the pace and the free time. To place what it added, it replans as it does now.

## Constraints

- `service` knows the time but not the user's time zone, and "done today" needs the date. It gets
  the location.
- The privacy page says what's stored, so it gains rooms and chores.
- The settings page saves the whole settings document, so the toggle has to survive a save from
  every place that writes it, the theme picker included.
- Existing databases migrate with no change to their tasks.

## Testing

- The cleanliness rules, table-driven: decay, floor, due date from a level, the interval change, the
  room score's weighting, the worst chore, and a lowered room landing on its target.
- Time zone: a chore done late in the evening counts for the local date.
- Every row of the chore and task table, each with its undo.
- Sending twice makes one task; push and restore are refused.
- Leftovers: wrap-up, an unwrapped day, and several skipped days leave no chore task open, and none
  reaches triage or its prompt. Chores picked the morning after an unwrapped day survive starting it.
- With chores off: no agent tools, no context block, no menu item.
- End to end: add a room from a preset, bring a chore in from the morning, finish it on Today, and see
  its room get cleaner. Send a day from the schedule and find it in Unplanned.
