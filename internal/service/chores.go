package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jameynakama/whatnow/internal/chores"
	"github.com/jameynakama/whatnow/internal/domain"
)

// ChoreFields are a chore's editable fields. Exactly one of EveryDays and DueOn is set. Level is
// read only when a chore starts repeating, and nil means halfway clean; after that, SetChoreLevel
// changes it.
type ChoreFields struct {
	Title      string       `json:"title"`
	Notes      string       `json:"notes"`
	Effort     domain.Size  `json:"effort"`
	MessFactor int          `json:"mess_factor"`
	EveryDays  *int         `json:"every_days"`
	DueOn      *domain.Date `json:"due_on"`
	Level      *float64     `json:"level"`
}

const (
	maxMessFactor = 3
	maxEveryDays  = 3650
	newChoreLevel = 50
)

func (f *ChoreFields) normalize() error {
	f.Title = strings.TrimSpace(f.Title)
	switch {
	case f.Title == "":
		return fmt.Errorf("%w: a chore needs a title", ErrInvalid)
	case !f.Effort.Valid():
		return fmt.Errorf("%w: effort %q", ErrInvalid, f.Effort)
	case f.MessFactor < 1 || f.MessFactor > maxMessFactor:
		return fmt.Errorf("%w: mess factor %d, it must be 1 to %d", ErrInvalid, f.MessFactor, maxMessFactor)
	case (f.EveryDays == nil) == (f.DueOn == nil):
		return fmt.Errorf("%w: a chore either repeats or has a due date", ErrInvalid)
	case f.EveryDays != nil && (*f.EveryDays < 1 || *f.EveryDays > maxEveryDays):
		return fmt.Errorf("%w: a chore can repeat every 1 to %d days", ErrInvalid, maxEveryDays)
	case f.DueOn != nil && !f.DueOn.Valid():
		return fmt.Errorf("%w: due_on %q", ErrInvalid, *f.DueOn)
	case f.Level != nil:
		return checkLevel(*f.Level)
	}
	return nil
}

func checkLevel(level float64) error {
	if level < 0 || level > 100 {
		return fmt.Errorf("%w: cleanliness is 0 to 100", ErrInvalid)
	}
	return nil
}

func (f ChoreFields) applyTo(c *domain.Chore, today domain.Date) {
	c.Title, c.Notes, c.Effort, c.MessFactor = f.Title, f.Notes, f.Effort, f.MessFactor
	wasRepeating, repeats := c.LevelOn != nil, f.EveryDays != nil
	c.EveryDays, c.DueOn = f.EveryDays, f.DueOn
	if wasRepeating == repeats {
		return
	}
	// Last done means finished on a one-off and not on a repeating chore, so it doesn't carry over.
	c.Level, c.LevelOn, c.LastDoneOn = 0, nil, nil
	if repeats {
		c.Level, c.LevelOn = newChoreLevel, &today
		if f.Level != nil {
			c.Level = *f.Level
		}
	}
}

func (s *Service) today() domain.Date { return s.dateOf(s.now()) }

func (s *Service) dateOf(t time.Time) domain.Date {
	return domain.Date(t.In(s.loc).Format(time.DateOnly))
}

// ChoreBoard returns every room and chore as they stand today.
func (s *Service) ChoreBoard(ctx context.Context) (chores.Board, error) {
	rooms, err := s.listRooms(ctx)
	if err != nil {
		return chores.Board{}, err
	}
	cs, err := s.ListChores(ctx)
	if err != nil {
		return chores.Board{}, err
	}
	open, err := openChoreTasks(ctx, s.db, 0)
	if err != nil {
		return chores.Board{}, err
	}
	today := s.today()
	inToday := map[int64]bool{}
	for _, t := range open {
		if s.dateOf(t.CreatedAt) == today {
			inToday[*t.ChoreID] = true
		}
	}
	return chores.NewBoard(today, rooms, cs, inToday), nil
}

// ListChores returns the chores of every room, oldest first, finished one-offs included.
func (s *Service) ListChores(ctx context.Context) ([]domain.Chore, error) {
	return queryChores(ctx, s.db, ``)
}

func (s *Service) CreateRoom(ctx context.Context, batch int64, name string, fields []ChoreFields) (domain.Room, error) {
	name, err := roomName(name)
	if err != nil {
		return domain.Room{}, err
	}
	now := s.now().UTC()
	r := domain.Room{Name: name, CreatedAt: now, UpdatedAt: now}
	err = s.inBatch(ctx, batch, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `INSERT INTO rooms (name, created_at, updated_at) VALUES (?, ?, ?)`,
			r.Name, formatTime(now), formatTime(now))
		if err != nil {
			return err
		}
		if r.ID, err = res.LastInsertId(); err != nil {
			return err
		}
		if err := record(ctx, tx, batch, actionCreate, entityRoom, r.ID, nil, r); err != nil {
			return err
		}
		for _, f := range fields {
			if _, err := s.insertChore(ctx, tx, batch, r.ID, f); err != nil {
				return err
			}
		}
		return nil
	})
	return r, err
}

func (s *Service) RenameRoom(ctx context.Context, batch, id int64, name string) (domain.Room, error) {
	name, err := roomName(name)
	if err != nil {
		return domain.Room{}, err
	}
	var r domain.Room
	err = s.inBatch(ctx, batch, func(tx *sql.Tx) error {
		r, err = s.changeRoom(ctx, tx, batch, id, actionUpdate, func(r *domain.Room) { r.Name = name })
		return err
	})
	return r, err
}

// DeleteRoom deletes a room and every chore in it.
func (s *Service) DeleteRoom(ctx context.Context, batch, id int64) error {
	return s.inBatch(ctx, batch, func(tx *sql.Tx) error {
		cs, err := roomChores(ctx, tx, id)
		if err != nil {
			return err
		}
		for _, c := range cs {
			if err := s.removeChore(ctx, tx, batch, c); err != nil {
				return err
			}
		}
		_, err = s.changeRoom(ctx, tx, batch, id, actionDelete, func(r *domain.Room) {
			deleted := s.now().UTC()
			r.DeletedAt = &deleted
		})
		return err
	})
}

// LowerRoom makes a whole room dirtier, bringing its score down to one given. Every repeating
// chore's level is scaled alike, so the dirtier ones stay dirtier. A room only gets cleaner by
// doing its chores.
func (s *Service) LowerRoom(ctx context.Context, batch, id int64, score float64) error {
	if err := checkLevel(score); err != nil {
		return err
	}
	return s.inBatch(ctx, batch, func(tx *sql.Tx) error {
		if _, err := liveRoom(ctx, tx, id); err != nil {
			return err
		}
		cs, err := roomChores(ctx, tx, id)
		if err != nil {
			return err
		}
		today := s.today()
		current, ok := chores.Score(cs, today)
		if !ok || score >= current {
			return fmt.Errorf("%w: a room's cleanliness only goes down this way, and doing its chores brings it up", ErrInvalid)
		}
		for _, c := range cs {
			if c.EveryDays == nil {
				continue
			}
			if _, err := s.setLevel(ctx, tx, batch, c, chores.Cleanliness(c, today)*score/current); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Service) CreateChore(ctx context.Context, batch, roomID int64, f ChoreFields) (domain.Chore, error) {
	var c domain.Chore
	err := s.inBatch(ctx, batch, func(tx *sql.Tx) error {
		_, err := liveRoom(ctx, tx, roomID)
		if err != nil {
			return err
		}
		c, err = s.insertChore(ctx, tx, batch, roomID, f)
		return err
	})
	return c, err
}

func (s *Service) UpdateChore(ctx context.Context, batch, id int64, f ChoreFields) (domain.Chore, error) {
	if err := f.normalize(); err != nil {
		return domain.Chore{}, err
	}
	return s.onChore(ctx, batch, id, func(tx *sql.Tx, c domain.Chore) (domain.Chore, error) {
		return s.changeChore(ctx, tx, batch, c, actionUpdate, func(c *domain.Chore) { f.applyTo(c, s.today()) })
	})
}

// SetChoreLevel corrects how clean a repeating chore is, such as after a party. It isn't the chore
// being done.
func (s *Service) SetChoreLevel(ctx context.Context, batch, id int64, level float64) (domain.Chore, error) {
	if err := checkLevel(level); err != nil {
		return domain.Chore{}, err
	}
	return s.onChore(ctx, batch, id, func(tx *sql.Tx, c domain.Chore) (domain.Chore, error) {
		if c.EveryDays == nil {
			return c, fmt.Errorf("%w: %q is a one-off, so it has no cleanliness", ErrInvalid, c.Title)
		}
		return s.setLevel(ctx, tx, batch, c, level)
	})
}

// CompleteChore marks a chore done today, along with its open task. A one-off is then finished for
// good.
func (s *Service) CompleteChore(ctx context.Context, batch, id int64) (domain.Chore, error) {
	return s.onChore(ctx, batch, id, func(tx *sql.Tx, c domain.Chore) (domain.Chore, error) {
		if chores.Finished(c) {
			return c, fmt.Errorf("%w: %q is already done", ErrConflict, c.Title)
		}
		if err := s.closeTasks(ctx, tx, batch, c.ID, actionStatus, setStatus(domain.StatusDone)); err != nil {
			return c, err
		}
		return s.markDone(ctx, tx, batch, c)
	})
}

func (s *Service) DeleteChore(ctx context.Context, batch, id int64) error {
	_, err := s.onChore(ctx, batch, id, func(tx *sql.Tx, c domain.Chore) (domain.Chore, error) {
		return c, s.removeChore(ctx, tx, batch, c)
	})
	return err
}

func roomName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", fmt.Errorf("%w: a room needs a name", ErrInvalid)
	}
	return name, nil
}

// inBatch runs fn in a transaction once the batch is known to take writes.
func (s *Service) inBatch(ctx context.Context, batch int64, fn func(*sql.Tx) error) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := batchActor(ctx, tx, batch); err != nil {
			return err
		}
		return fn(tx)
	})
}

func (s *Service) onChore(ctx context.Context, batch, id int64, fn func(*sql.Tx, domain.Chore) (domain.Chore, error)) (domain.Chore, error) {
	var c domain.Chore
	err := s.inBatch(ctx, batch, func(tx *sql.Tx) error {
		var err error
		if c, err = liveChore(ctx, tx, id); err != nil {
			return err
		}
		c, err = fn(tx, c)
		return err
	})
	return c, err
}

func (s *Service) insertChore(ctx context.Context, tx *sql.Tx, batch, roomID int64, f ChoreFields) (domain.Chore, error) {
	if err := f.normalize(); err != nil {
		return domain.Chore{}, err
	}
	now := s.now().UTC()
	c := domain.Chore{RoomID: roomID, CreatedAt: now, UpdatedAt: now}
	f.applyTo(&c, s.today())
	res, err := tx.ExecContext(ctx,
		`INSERT INTO chores (room_id, title, notes, effort, mess_factor, every_days, due_on, level, level_on, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		c.RoomID, c.Title, c.Notes, string(c.Effort), c.MessFactor, c.EveryDays, toNull(c.DueOn), c.Level, toNull(c.LevelOn),
		formatTime(now), formatTime(now))
	if err != nil {
		return c, err
	}
	if c.ID, err = res.LastInsertId(); err != nil {
		return c, err
	}
	return c, record(ctx, tx, batch, actionCreate, entityChore, c.ID, nil, c)
}

// setLevel leaves a chore that's already at 0 alone when it's set to 0, since starting it over from
// today would forget how long it has been overdue.
func (s *Service) setLevel(ctx context.Context, tx *sql.Tx, batch int64, c domain.Chore, level float64) (domain.Chore, error) {
	today := s.today()
	if level == 0 && chores.Cleanliness(c, today) == 0 {
		return c, nil
	}
	return s.changeChore(ctx, tx, batch, c, actionUpdate, func(c *domain.Chore) { c.Level, c.LevelOn = level, &today })
}

func (s *Service) markDone(ctx context.Context, tx *sql.Tx, batch int64, c domain.Chore) (domain.Chore, error) {
	today := s.today()
	return s.changeChore(ctx, tx, batch, c, actionStatus, func(c *domain.Chore) {
		c.LastDoneOn = &today
		if c.EveryDays != nil {
			c.Level, c.LevelOn = 100, &today
		}
	})
}

func (s *Service) removeChore(ctx context.Context, tx *sql.Tx, batch int64, c domain.Chore) error {
	if err := s.closeTasks(ctx, tx, batch, c.ID, actionDelete, s.markDeleted); err != nil {
		return err
	}
	_, err := s.changeChore(ctx, tx, batch, c, actionDelete, func(c *domain.Chore) {
		deleted := s.now().UTC()
		c.DeletedAt = &deleted
	})
	return err
}

func (s *Service) changeChore(ctx context.Context, tx *sql.Tx, batch int64, before domain.Chore, action string, change func(*domain.Chore)) (domain.Chore, error) {
	c := before
	change(&c)
	c.UpdatedAt = s.now().UTC()
	if err := writeChore(ctx, tx, c); err != nil {
		return c, err
	}
	return c, record(ctx, tx, batch, action, entityChore, c.ID, before, c)
}

func (s *Service) changeRoom(ctx context.Context, tx *sql.Tx, batch, id int64, action string, change func(*domain.Room)) (domain.Room, error) {
	before, err := liveRoom(ctx, tx, id)
	if err != nil {
		return before, err
	}
	r := before
	change(&r)
	r.UpdatedAt = s.now().UTC()
	if err := writeRoom(ctx, tx, r); err != nil {
		return r, err
	}
	return r, record(ctx, tx, batch, action, entityRoom, id, before, r)
}

const roomColumns = `id, name, created_at, updated_at, deleted_at`

func (s *Service) listRooms(ctx context.Context) ([]domain.Room, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+roomColumns+` FROM rooms WHERE deleted_at IS NULL ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	rooms := []domain.Room{}
	for rows.Next() {
		r, err := scanRoom(rows)
		if err != nil {
			return nil, err
		}
		rooms = append(rooms, r)
	}
	return rooms, rows.Err()
}

func liveRoom(ctx context.Context, q querier, id int64) (domain.Room, error) {
	r, err := scanRoom(q.QueryRowContext(ctx, `SELECT `+roomColumns+` FROM rooms WHERE id = ? AND deleted_at IS NULL`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return r, fmt.Errorf("%w: room %d", ErrNotFound, id)
	}
	return r, err
}

func scanRoom(row scanner) (domain.Room, error) {
	var r domain.Room
	var createdAt, updatedAt string
	var deletedAt sql.NullString
	if err := row.Scan(&r.ID, &r.Name, &createdAt, &updatedAt, &deletedAt); err != nil {
		return r, err
	}
	var err error
	if r.CreatedAt, err = parseTime(createdAt); err != nil {
		return r, err
	}
	if r.UpdatedAt, err = parseTime(updatedAt); err != nil {
		return r, err
	}
	r.DeletedAt, err = parseNullTime(deletedAt)
	return r, err
}

// writeRoom overwrites every column a batch can change. Undo uses it to restore a snapshot.
func writeRoom(ctx context.Context, tx *sql.Tx, r domain.Room) error {
	_, err := tx.ExecContext(ctx, `UPDATE rooms SET name = ?, updated_at = ?, deleted_at = ? WHERE id = ?`,
		r.Name, formatTime(r.UpdatedAt), formatNullTime(r.DeletedAt), r.ID)
	return err
}

const choreColumns = `c.id, c.room_id, c.title, c.notes, c.effort, c.mess_factor, c.every_days, c.due_on, c.level,
	c.level_on, c.last_done_on, c.created_at, c.updated_at, c.deleted_at`

// queryChores reads live chores matching a condition, which starts with AND when there is one. A
// chore whose room is gone is gone too: undoing a room's creation deletes only the room.
func queryChores(ctx context.Context, q querier, where string, args ...any) ([]domain.Chore, error) {
	rows, err := q.QueryContext(ctx, `SELECT `+choreColumns+` FROM chores c JOIN rooms r ON r.id = c.room_id
		WHERE c.deleted_at IS NULL AND r.deleted_at IS NULL `+where+` ORDER BY c.id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cs := []domain.Chore{}
	for rows.Next() {
		c, err := scanChore(rows)
		if err != nil {
			return nil, err
		}
		cs = append(cs, c)
	}
	return cs, rows.Err()
}

func roomChores(ctx context.Context, q querier, roomID int64) ([]domain.Chore, error) {
	return queryChores(ctx, q, `AND c.room_id = ?`, roomID)
}

func liveChore(ctx context.Context, q querier, id int64) (domain.Chore, error) {
	cs, err := queryChores(ctx, q, `AND c.id = ?`, id)
	if err != nil {
		return domain.Chore{}, err
	}
	if len(cs) == 0 {
		return domain.Chore{}, fmt.Errorf("%w: chore %d", ErrNotFound, id)
	}
	return cs[0], nil
}

func scanChore(row scanner) (domain.Chore, error) {
	var c domain.Chore
	var dueOn, levelOn, lastDoneOn, deletedAt sql.NullString
	var createdAt, updatedAt string
	err := row.Scan(&c.ID, &c.RoomID, &c.Title, &c.Notes, &c.Effort, &c.MessFactor, &c.EveryDays, &dueOn, &c.Level,
		&levelOn, &lastDoneOn, &createdAt, &updatedAt, &deletedAt)
	if err != nil {
		return c, err
	}
	c.DueOn = fromNull[domain.Date](dueOn)
	c.LevelOn = fromNull[domain.Date](levelOn)
	c.LastDoneOn = fromNull[domain.Date](lastDoneOn)
	if c.CreatedAt, err = parseTime(createdAt); err != nil {
		return c, err
	}
	if c.UpdatedAt, err = parseTime(updatedAt); err != nil {
		return c, err
	}
	c.DeletedAt, err = parseNullTime(deletedAt)
	return c, err
}

// writeChore overwrites every column a batch can change. Undo uses it to restore a snapshot.
func writeChore(ctx context.Context, tx *sql.Tx, c domain.Chore) error {
	_, err := tx.ExecContext(ctx,
		`UPDATE chores SET title = ?, notes = ?, effort = ?, mess_factor = ?, every_days = ?, due_on = ?, level = ?,
		 level_on = ?, last_done_on = ?, updated_at = ?, deleted_at = ? WHERE id = ?`,
		c.Title, c.Notes, string(c.Effort), c.MessFactor, c.EveryDays, toNull(c.DueOn), c.Level, toNull(c.LevelOn),
		toNull(c.LastDoneOn), formatTime(c.UpdatedAt), formatNullTime(c.DeletedAt), c.ID)
	return err
}

// errChoreDates refuses to put a chore's task off: the chore already has its own schedule.
var errChoreDates = fmt.Errorf("%w: a chore can't be put off to a date; send it back to chores instead", ErrInvalid)

// SendChores brings chores into today as tasks, and returns the new ones. A chore already in today is
// left as it is, and a task left over from an earlier day is replaced. The tasks have no dates, so
// they wait to be planned rather than setting off a replan. If any chore can't be sent, none is.
func (s *Service) SendChores(ctx context.Context, batch int64, ids []int64) ([]domain.Task, error) {
	sent := []domain.Task{}
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		actor, err := batchActor(ctx, tx, batch)
		if err != nil {
			return err
		}
		for _, id := range ids {
			c, err := liveChore(ctx, tx, id)
			if err != nil {
				return err
			}
			if chores.Finished(c) {
				return fmt.Errorf("%w: %q is already done", ErrConflict, c.Title)
			}
			open, err := openChoreTasks(ctx, tx, id)
			if err != nil {
				return err
			}
			if len(open) > 0 && s.dateOf(open[0].CreatedAt) == s.today() {
				continue
			}
			if err := s.closeTasks(ctx, tx, batch, id, actionDelete, s.markDeleted); err != nil {
				return err
			}
			room, err := liveRoom(ctx, tx, c.RoomID)
			if err != nil {
				return err
			}
			now := s.now().UTC()
			t := domain.Task{Title: room.Name + ": " + c.Title, Notes: c.Notes, Size: &c.Effort, Refs: []domain.Ref{},
				Status: domain.StatusOpen, CreatedBy: actor, CreatedAt: now, UpdatedAt: now, ChoreID: &id}
			if err := insertTask(ctx, tx, &t); err != nil {
				return err
			}
			if err := record(ctx, tx, batch, actionCreate, entityTask, t.ID, nil, t); err != nil {
				return err
			}
			sent = append(sent, t)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return sent, nil
}

// ReturnChores takes chores out of today. The chores themselves don't change.
func (s *Service) ReturnChores(ctx context.Context, batch int64, ids []int64) error {
	return s.inBatch(ctx, batch, func(tx *sql.Tx) error {
		for _, id := range ids {
			if _, err := liveChore(ctx, tx, id); err != nil {
				return err
			}
			if err := s.closeTasks(ctx, tx, batch, id, actionDelete, s.markDeleted); err != nil {
				return err
			}
		}
		return nil
	})
}

// ChoreTasksBefore returns the open chore tasks brought in before a date: what's left over from
// earlier days.
func (s *Service) ChoreTasksBefore(ctx context.Context, date domain.Date) ([]domain.Task, error) {
	open, err := openChoreTasks(ctx, s.db, 0)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(open, func(t domain.Task) bool { return s.dateOf(t.CreatedAt) >= date }), nil
}

func (s *Service) closeTasks(ctx context.Context, tx *sql.Tx, batch, choreID int64, action string, change func(*domain.Task) error) error {
	open, err := openChoreTasks(ctx, tx, choreID)
	if err != nil {
		return err
	}
	for _, t := range open {
		if _, err := s.changeTaskIn(ctx, tx, batch, t, action, change); err != nil {
			return err
		}
	}
	return nil
}

// openChoreTasks returns a chore's open tasks, or every chore's when choreID is 0. A chore has at
// most one.
func openChoreTasks(ctx context.Context, q querier, choreID int64) ([]domain.Task, error) {
	rows, err := q.QueryContext(ctx, `SELECT `+taskColumns+` FROM tasks
		WHERE chore_id IS NOT NULL AND (? = 0 OR chore_id = ?) AND status = ? AND deleted_at IS NULL ORDER BY id`,
		choreID, choreID, domain.StatusOpen)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	tasks := []domain.Task{}
	for rows.Next() {
		t, err := scanTask(rows)
		if err != nil {
			return nil, err
		}
		tasks = append(tasks, t)
	}
	return tasks, rows.Err()
}
