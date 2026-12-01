package db

import (
	"errors"
	"testing"

	"github.com/tcarac/taskboard/internal/models"
)

func TestUpdateSubtaskTitle(t *testing.T) {
	s, _ := newTestStore(t)
	p, err := s.CreateProject(models.CreateProjectRequest{Name: "Port", Prefix: "UE"})
	if err != nil {
		t.Fatal(err)
	}
	tk := mustTicket(t, s, p.ID, "T")
	sub, err := s.AddSubtask(tk.ID, models.CreateSubtaskRequest{Title: "old"})
	if err != nil {
		t.Fatal(err)
	}

	renamed, err := s.UpdateSubtaskTitle(sub.ID, "  new title  ")
	if err != nil {
		t.Fatal(err)
	}
	if renamed.Title != "new title" || renamed.ID != sub.ID {
		t.Fatalf("unexpected subtask %+v", renamed)
	}

	if _, err := s.UpdateSubtaskTitle(sub.ID, "   "); !errors.Is(err, ErrEmptySubtask) {
		t.Fatalf("blank title: want ErrEmptySubtask, got %v", err)
	}
	if _, err := s.UpdateSubtaskTitle("missing", "x"); !errors.Is(err, ErrSubtaskNotFound) {
		t.Fatalf("unknown id: want ErrSubtaskNotFound, got %v", err)
	}
}
