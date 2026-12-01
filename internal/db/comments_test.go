package db

import (
	"errors"
	"testing"

	"github.com/tcarac/taskboard/internal/models"
)

func TestCommentsAreReturnedWithAuthorInOrder(t *testing.T) {
	s, _ := newTestStore(t)
	p, err := s.CreateProject(models.CreateProjectRequest{Name: "Port", Prefix: "UE"})
	if err != nil {
		t.Fatal(err)
	}
	tk := mustTicket(t, s, p.ID, "T")

	if _, err := s.AddComment(tk.ID, models.CreateCommentRequest{Author: "Агент", Body: "first"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddComment(tk.ID, models.CreateCommentRequest{Author: "Миша", Body: "second"}); err != nil {
		t.Fatal(err)
	}

	got, err := s.GetTicket(tk.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Comments) != 2 {
		t.Fatalf("want 2 comments, got %d", len(got.Comments))
	}
	if got.Comments[0].Author != "Агент" || got.Comments[0].Body != "first" ||
		got.Comments[1].Author != "Миша" || got.Comments[1].Body != "second" {
		t.Fatalf("unexpected comments %+v", got.Comments)
	}

	compact, err := s.GetTicketCompact(tk.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(compact.Comments) != 0 {
		t.Fatal("compact ticket must not carry comments")
	}
}

func TestEmptyCommentIsRejected(t *testing.T) {
	s, _ := newTestStore(t)
	if _, err := s.AddComment("any", models.CreateCommentRequest{Author: "A", Body: "   "}); !errors.Is(err, ErrEmptyComment) {
		t.Fatalf("want ErrEmptyComment, got %v", err)
	}
}

func TestUserNameDefaultAndSet(t *testing.T) {
	s, _ := newTestStore(t)
	name, err := s.UserName()
	if err != nil || name != DefaultUserName {
		t.Fatalf("default name: got %q, %v", name, err)
	}
	if _, err := s.SetUserName("   "); !errors.Is(err, ErrBadUserName) {
		t.Fatalf("blank name must be rejected, got %v", err)
	}
	if _, err := s.SetUserName("Миша"); err != nil {
		t.Fatal(err)
	}
	if name, _ := s.UserName(); name != "Миша" {
		t.Fatalf("saved name not returned: %q", name)
	}
}
