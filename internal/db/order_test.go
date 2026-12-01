package db

import (
	"testing"

	"github.com/tcarac/taskboard/internal/models"
)

// A new ticket must land above the existing ones in its own column, and other columns stay untouched.
func TestNewTicketGoesToTopOfColumn(t *testing.T) {
	s, _ := newTestStore(t)
	p, _ := s.CreateProject(models.CreateProjectRequest{Name: "Port", Prefix: "UE"})
	first := mustTicket(t, s, p.ID, "Первый")
	second := mustTicket(t, s, p.ID, "Второй")
	if second.Position >= first.Position {
		t.Fatalf("second position %v must be above first %v", second.Position, first.Position)
	}

	// A ticket in another column does not move the todo column
	if _, err := s.CreateTicket(models.CreateTicketRequest{ProjectID: p.ID, Title: "Бэклог", Status: "backlog"}); err != nil {
		t.Fatal(err)
	}
	tickets, err := s.ListTickets(models.TicketFilter{ProjectID: p.ID, Status: "todo"})
	if err != nil {
		t.Fatal(err)
	}
	if len(tickets) != 2 || tickets[0].ID != second.ID || tickets[1].ID != first.ID {
		t.Fatalf("todo order by position: %+v", tickets)
	}
}
