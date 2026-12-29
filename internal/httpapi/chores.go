package httpapi

import (
	"net/http"

	"github.com/jameynakama/whatnow/internal/chores"
	"github.com/jameynakama/whatnow/internal/service"
)

func (s *Server) choreBoard(w http.ResponseWriter, r *http.Request) {
	board, err := s.Service.ChoreBoard(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, board)
}

func (s *Server) chorePresets(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, chores.RoomTypes)
}

type choreIDs struct {
	IDs []int64 `json:"ids"`
}

func (s *Server) sendChores(w http.ResponseWriter, r *http.Request) {
	writeBody(s, w, r, http.StatusOK, func(batch int64, body choreIDs) (any, error) {
		return s.Service.SendChores(r.Context(), batch, body.IDs)
	})
}

func (s *Server) returnChores(w http.ResponseWriter, r *http.Request) {
	writeBody(s, w, r, http.StatusOK, func(batch int64, body choreIDs) (any, error) {
		return nil, s.Service.ReturnChores(r.Context(), batch, body.IDs)
	})
}

func (s *Server) updateChore(w http.ResponseWriter, r *http.Request) {
	writeIDBody(s, w, r, http.StatusOK, func(batch, id int64, f service.ChoreFields) (any, error) {
		return s.Service.UpdateChore(r.Context(), batch, id, f)
	})
}

func (s *Server) deleteChore(w http.ResponseWriter, r *http.Request) {
	s.writeID(w, r, func(batch, id int64) (any, error) { return nil, s.Service.DeleteChore(r.Context(), batch, id) })
}

func (s *Server) completeChore(w http.ResponseWriter, r *http.Request) {
	s.writeID(w, r, func(batch, id int64) (any, error) { return s.Service.CompleteChore(r.Context(), batch, id) })
}

type level struct {
	Level float64 `json:"level"`
}

func (s *Server) setChoreLevel(w http.ResponseWriter, r *http.Request) {
	writeIDBody(s, w, r, http.StatusOK, func(batch, id int64, body level) (any, error) {
		return s.Service.SetChoreLevel(r.Context(), batch, id, body.Level)
	})
}

func (s *Server) createRoom(w http.ResponseWriter, r *http.Request) {
	type room struct {
		Name   string                `json:"name"`
		Chores []service.ChoreFields `json:"chores"`
	}
	writeBody(s, w, r, http.StatusCreated, func(batch int64, body room) (any, error) {
		return s.Service.CreateRoom(r.Context(), batch, body.Name, body.Chores)
	})
}

func (s *Server) renameRoom(w http.ResponseWriter, r *http.Request) {
	type name struct {
		Name string `json:"name"`
	}
	writeIDBody(s, w, r, http.StatusOK, func(batch, id int64, body name) (any, error) {
		return s.Service.RenameRoom(r.Context(), batch, id, body.Name)
	})
}

func (s *Server) deleteRoom(w http.ResponseWriter, r *http.Request) {
	s.writeID(w, r, func(batch, id int64) (any, error) { return nil, s.Service.DeleteRoom(r.Context(), batch, id) })
}

func (s *Server) lowerRoom(w http.ResponseWriter, r *http.Request) {
	writeIDBody(s, w, r, http.StatusOK, func(batch, id int64, body level) (any, error) {
		return nil, s.Service.LowerRoom(r.Context(), batch, id, body.Level)
	})
}

func (s *Server) createChore(w http.ResponseWriter, r *http.Request) {
	writeIDBody(s, w, r, http.StatusCreated, func(batch, id int64, f service.ChoreFields) (any, error) {
		return s.Service.CreateChore(r.Context(), batch, id, f)
	})
}

// writeID is write for a request that needs only the ID in its path.
func (s *Server) writeID(w http.ResponseWriter, r *http.Request, op func(batch, id int64) (any, error)) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, err)
		return
	}
	s.write(w, r, http.StatusOK, func(batch int64) (any, error) { return op(batch, id) })
}

// writeBody is write for a request with a JSON body.
func writeBody[T any](s *Server, w http.ResponseWriter, r *http.Request, status int, op func(batch int64, body T) (any, error)) {
	var body T
	if err := decode(r, &body); err != nil {
		writeError(w, err)
		return
	}
	s.write(w, r, status, func(batch int64) (any, error) { return op(batch, body) })
}

// writeIDBody is writeBody for a request with an ID in its path too.
func writeIDBody[T any](s *Server, w http.ResponseWriter, r *http.Request, status int, op func(batch, id int64, body T) (any, error)) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, err)
		return
	}
	writeBody(s, w, r, status, func(batch int64, body T) (any, error) { return op(batch, id, body) })
}
