package db

import (
	"errors"
	"strings"
	"time"

	"github.com/tcarac/taskboard/internal/models"
)

var ErrEmptyComment = errors.New("comment body is empty")

// AddComment appends a comment to a ticket. The caller resolves the default author beforehand.
func (s *Store) AddComment(ticketID string, req models.CreateCommentRequest) (*models.Comment, error) {
	body := strings.TrimSpace(req.Body)
	if body == "" {
		return nil, ErrEmptyComment
	}
	c := models.Comment{
		ID:        newID(),
		TicketID:  ticketID,
		Author:    strings.TrimSpace(req.Author),
		Body:      req.Body,
		CreatedAt: time.Now().UTC(),
	}
	if _, err := s.db.Exec(
		"INSERT INTO ticket_comments (id, ticket_id, author, body, created_at) VALUES (?, ?, ?, ?, ?)",
		c.ID, c.TicketID, c.Author, c.Body, c.CreatedAt,
	); err != nil {
		return nil, err
	}
	return &c, nil
}

// populateComments fills the comments of full (non-compact) tickets, oldest first.
func (s *Store) populateComments(index map[string]*models.Ticket, in string, args []any, compact bool) error {
	if compact {
		return nil
	}
	rows, err := s.db.Query(
		"SELECT id, ticket_id, author, body, created_at FROM ticket_comments WHERE ticket_id IN ("+in+") ORDER BY ticket_id, created_at, rowid",
		args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var c models.Comment
		if err := rows.Scan(&c.ID, &c.TicketID, &c.Author, &c.Body, &c.CreatedAt); err != nil {
			return err
		}
		index[c.TicketID].Comments = append(index[c.TicketID].Comments, c)
	}
	return rows.Err()
}
