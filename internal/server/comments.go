package server

import (
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/tcarac/taskboard/internal/db"
	"github.com/tcarac/taskboard/internal/models"
)

// addComment appends a comment to a ticket. Without an author the user's name from settings is used.
func (s *Server) addComment(w http.ResponseWriter, r *http.Request) {
	id, ok := s.resolveTicket(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	var req models.CreateCommentRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if strings.TrimSpace(req.Author) == "" {
		name, err := s.store.UserName()
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		req.Author = name
	}
	c, err := s.store.AddComment(id, req)
	switch {
	case errors.Is(err, db.ErrEmptyComment):
		writeError(w, http.StatusBadRequest, err.Error())
		return
	case err != nil:
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, c)
}
