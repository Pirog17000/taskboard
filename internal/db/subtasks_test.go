package db

import (
	"testing"

	"github.com/tcarac/taskboard/internal/models"
)

func TestSubtaskListAndSetCompleted(t *testing.T) {
	s, _ := newTestStore(t)
	p, _ := s.CreateProject(models.CreateProjectRequest{Name: "Port", Prefix: "UE"})
	tk := mustTicket(t, s, p.ID, "С подзадачами")
	first, err := s.AddSubtask(tk.ID, models.CreateSubtaskRequest{Title: "Первый шаг"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddSubtask(tk.ID, models.CreateSubtaskRequest{Title: "Второй шаг"}); err != nil {
		t.Fatal(err)
	}

	list, err := s.ListSubtasks(tk.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].Title != "Первый шаг" || list[1].Title != "Второй шаг" {
		t.Fatalf("list in order: %+v", list)
	}

	done, err := s.SetSubtaskCompleted(first.ID, true)
	if err != nil || !done.Completed {
		t.Fatalf("mark done: %+v, %v", done, err)
	}
	// Repeating the same call must keep the state, unlike toggle
	again, err := s.SetSubtaskCompleted(first.ID, true)
	if err != nil || !again.Completed {
		t.Fatalf("repeat mark done: %+v, %v", again, err)
	}
	undone, err := s.SetSubtaskCompleted(first.ID, false)
	if err != nil || undone.Completed {
		t.Fatalf("unmark: %+v, %v", undone, err)
	}

	if _, err := s.SetSubtaskCompleted("нет-такой", true); err == nil {
		t.Fatal("unknown subtask must return an error")
	}
}
