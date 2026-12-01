package db

import (
	"database/sql"
	"errors"
	"strings"

	"github.com/tcarac/taskboard/internal/models"
)

var (
	ErrSubtaskNotFound = errors.New("subtask not found")
	ErrEmptySubtask    = errors.New("subtask title is empty")
)

// UpdateSubtaskTitle renames a subtask. The title is trimmed; a blank title is rejected.
func (s *Store) UpdateSubtaskTitle(id, title string) (*models.Subtask, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return nil, ErrEmptySubtask
	}
	res, err := s.db.Exec("UPDATE subtasks SET title = ? WHERE id = ?", title, id)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, ErrSubtaskNotFound
	}
	var st models.Subtask
	err = s.db.QueryRow("SELECT id, ticket_id, title, completed, position FROM subtasks WHERE id = ?", id).
		Scan(&st.ID, &st.TicketID, &st.Title, &st.Completed, &st.Position)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrSubtaskNotFound
	}
	return &st, err
}
