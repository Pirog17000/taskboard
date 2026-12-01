package server

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"

	"github.com/tcarac/taskboard/internal/db"
)

type settingsBody struct {
	UserName string `json:"userName"`
}

func (s *Server) getSettings(w http.ResponseWriter, r *http.Request) {
	name, err := s.store.UserName()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, settingsBody{UserName: name})
}

func (s *Server) updateSettings(w http.ResponseWriter, r *http.Request) {
	var req settingsBody
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	name, err := s.store.SetUserName(req.UserName)
	switch {
	case errors.Is(err, db.ErrBadUserName):
		writeError(w, http.StatusBadRequest, err.Error())
		return
	case err != nil:
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, settingsBody{UserName: name})
}

// findMedia returns the full path of a stored image: first in the folder next to the executable, then in the
// old folder next to the database, where images were kept before.
func (s *Server) findMedia(name string) (string, bool) {
	for _, dirOf := range []func() (string, error){s.store.MediaDir, s.store.LegacyMediaDir} {
		dir, err := dirOf()
		if err != nil {
			continue
		}
		full := filepath.Join(dir, name)
		if st, err := os.Stat(full); err == nil && !st.IsDir() {
			return full, true
		}
	}
	return "", false
}
