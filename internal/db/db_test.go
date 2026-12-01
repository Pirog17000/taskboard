package db

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tcarac/taskboard/internal/media"
	"github.com/tcarac/taskboard/internal/models"
)

func newTestStore(t *testing.T) (*Store, string) {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "test.db")
	database, err := OpenAt(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	return NewStore(database), dbPath
}

func mustTicket(t *testing.T, s *Store, projectID, title string) *models.Ticket {
	t.Helper()
	tk, err := s.CreateTicket(models.CreateTicketRequest{ProjectID: projectID, Title: title, Description: "Описание " + title})
	if err != nil {
		t.Fatal(err)
	}
	return tk
}

func TestMigrationBackup(t *testing.T) {
	s, dbPath := newTestStore(t)
	backups := filepath.Join(filepath.Dir(dbPath), "backups")
	if _, err := os.Stat(backups); err == nil {
		t.Fatal("fresh database must not produce a backup")
	}

	if _, err := s.db.Exec("DROP TABLE ticket_fields; DELETE FROM schema_migrations WHERE version = '003_ticket_fields.sql'"); err != nil {
		t.Fatal(err)
	}
	if err := runMigrations(s.db, filepath.Dir(dbPath)); err != nil {
		t.Fatal(err)
	}
	files, err := filepath.Glob(filepath.Join(backups, "pre-003_ticket_fields-*.db"))
	if err != nil || len(files) != 1 {
		t.Fatalf("expected one pre-migration backup, got %v (%v)", files, err)
	}
}

func TestMigrationStopsWhenBackupFails(t *testing.T) {
	s, dbPath := newTestStore(t)
	dir := filepath.Dir(dbPath)
	if _, err := s.db.Exec("DROP TABLE ticket_fields; DELETE FROM schema_migrations WHERE version = '003_ticket_fields.sql'"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "backups"), []byte("not a dir"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := runMigrations(s.db, dir); err == nil {
		t.Fatal("migration must fail when backup cannot be written")
	}
	var n int
	s.db.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE name = 'ticket_fields'").Scan(&n)
	if n != 0 {
		t.Fatal("migration ran despite failed backup")
	}
}

func TestTicketLookupFieldsDependenciesCompact(t *testing.T) {
	s, _ := newTestStore(t)
	p, err := s.CreateProject(models.CreateProjectRequest{Name: "Port", Prefix: "UE"})
	if err != nil {
		t.Fatal(err)
	}
	a := mustTicket(t, s, p.ID, "Первый")
	b := mustTicket(t, s, p.ID, "Второй")
	c := mustTicket(t, s, p.ID, "Third")

	id, err := s.ResolveTicketID("ue-2")
	if err != nil || id != b.ID {
		t.Fatalf("key lookup: %v %v", id, err)
	}
	if _, err := s.ResolveTicketID("UE-99"); !errors.Is(err, ErrTicketNotFound) {
		t.Fatalf("want not found, got %v", err)
	}
	if id, _ := s.ResolveTicketID(c.ID); id != c.ID {
		t.Fatal("id lookup")
	}

	if err := s.SetTicketFields(a.ID, map[string]string{"Class": "core", "stage": "3"}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetTicketFields(a.ID, map[string]string{"stage": ""}); err != nil {
		t.Fatal(err)
	}
	got, _ := s.GetTicket(a.ID)
	if len(got.Fields) != 1 || got.Fields["class"] != "core" {
		t.Fatalf("fields: %v", got.Fields)
	}

	if err := s.AddDependency(b.ID, a.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.AddDependency(a.ID, b.ID); !errors.Is(err, ErrInvalidDependency) {
		t.Fatalf("2-cycle must be rejected, got %v", err)
	}
	if err := s.AddDependency(c.ID, b.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.AddDependency(a.ID, c.ID); !errors.Is(err, ErrInvalidDependency) {
		t.Fatalf("3-cycle must be rejected, got %v", err)
	}
	if err := s.AddDependency(a.ID, a.ID); !errors.Is(err, ErrInvalidDependency) {
		t.Fatalf("self-dependency must be rejected, got %v", err)
	}

	got, _ = s.GetTicket(b.ID)
	if got.OpenBlockers != 1 || len(got.BlockedByKeys) != 1 || got.BlockedByKeys[0] != "UE-1" {
		t.Fatalf("blockers: %+v", got)
	}

	unblocked, _ := s.ListTickets(models.TicketFilter{Unblocked: true})
	if len(unblocked) != 1 || unblocked[0].ID != a.ID {
		t.Fatalf("unblocked: %+v", unblocked)
	}
	if _, err := s.MoveTicket(a.ID, models.MoveTicketRequest{Status: "done"}); err != nil {
		t.Fatal(err)
	}
	unblocked, _ = s.ListTickets(models.TicketFilter{Unblocked: true, ProjectID: "ue"})
	if len(unblocked) != 2 {
		t.Fatalf("after done want 2 unblocked, got %d", len(unblocked))
	}

	if err := s.RemoveDependency(c.ID, b.ID); err != nil {
		t.Fatal(err)
	}
	got, _ = s.GetTicket(c.ID)
	if len(got.BlockedBy) != 0 {
		t.Fatal("dependency not removed")
	}

	found, _ := s.ListTickets(models.TicketFilter{Search: "ВТОРОЙ"})
	if len(found) != 1 || found[0].ID != b.ID {
		t.Fatalf("cyrillic search: %+v", found)
	}
	found, _ = s.ListTickets(models.TicketFilter{Search: "ue-3"})
	if len(found) != 1 || found[0].ID != c.ID {
		t.Fatalf("key search: %+v", found)
	}
	found, _ = s.ListTickets(models.TicketFilter{Field: "class=CORE"})
	if len(found) != 1 || found[0].ID != a.ID {
		t.Fatalf("field value filter: %+v", found)
	}
	found, _ = s.ListTickets(models.TicketFilter{Field: "stage"})
	if len(found) != 0 {
		t.Fatalf("field presence filter: %+v", found)
	}

	if _, err := s.AddSubtask(a.ID, models.CreateSubtaskRequest{Title: "x"}); err != nil {
		t.Fatal(err)
	}
	st, _ := s.AddSubtask(a.ID, models.CreateSubtaskRequest{Title: "y"})
	s.ToggleSubtask(st.ID)
	compact, _ := s.GetTicketCompact(a.ID)
	if compact.Description != "" || compact.Subtasks != nil || compact.SubtasksTotal != 2 || compact.SubtasksDone != 1 {
		t.Fatalf("compact: %+v", compact)
	}
	full, _ := s.GetTicket(a.ID)
	if full.Description == "" || len(full.Subtasks) != 2 {
		t.Fatalf("full: %+v", full)
	}

	q1, err := s.AddQuestion(a.ID, models.CreateQuestionRequest{Text: "Какой порт?"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddQuestion(a.ID, models.CreateQuestionRequest{Text: "Второй?"}); err != nil {
		t.Fatal(err)
	}
	answered, err := s.AnswerQuestion(q1.ID, "8080")
	if err != nil || answered.Answer != "8080" || answered.AnsweredAt == nil {
		t.Fatalf("answer: %+v %v", answered, err)
	}
	if _, err := s.AnswerQuestion("missing", "x"); !errors.Is(err, ErrQuestionNotFound) {
		t.Fatalf("want question not found, got %v", err)
	}
	compact, _ = s.GetTicketCompact(a.ID)
	if compact.Questions != nil || compact.QuestionsTotal != 2 || compact.QuestionsOpen != 1 {
		t.Fatalf("compact questions: %+v", compact)
	}
	full, _ = s.GetTicket(a.ID)
	if len(full.Questions) != 2 || full.Questions[0].Answer != "8080" || full.Questions[1].Position != 1 || full.Questions[1].AnsweredAt != nil {
		t.Fatalf("full questions: %+v", full.Questions)
	}
	if err := s.DeleteQuestion(q1.ID); err != nil {
		t.Fatal(err)
	}
	full, _ = s.GetTicket(a.ID)
	if len(full.Questions) != 1 {
		t.Fatalf("question not deleted: %+v", full.Questions)
	}

	board, err := s.GetBoard(models.TicketFilter{ProjectID: "UE", Compact: true})
	if err != nil || len(board.Columns) != 7 || len(board.Columns[5].Tickets) != 1 || len(board.Columns[2].Tickets) != 2 {
		t.Fatalf("board: %+v %v", board, err)
	}
}

func TestArchiveTickets(t *testing.T) {
	s, _ := newTestStore(t)
	p, _ := s.CreateProject(models.CreateProjectRequest{Name: "Port", Prefix: "UE"})
	a := mustTicket(t, s, p.ID, "Первый")
	b := mustTicket(t, s, p.ID, "Второй")
	for _, tk := range []*models.Ticket{a, b} {
		if _, err := s.AddLabelToTicket(tk.ID, "W01:Lamps"); err != nil {
			t.Fatal(err)
		}
	}
	live, err := s.UpsertLiveCard(models.UpsertLiveRequest{ProjectID: p.ID, LiveID: "build", Title: "Сборка", Progress: 10})
	if err != nil {
		t.Fatal(err)
	}

	listed := func(archived string) []models.Ticket {
		t.Helper()
		tickets, err := s.ListTickets(models.TicketFilter{Label: "W01:Lamps", Archived: archived})
		if err != nil {
			t.Fatal(err)
		}
		return tickets
	}
	tagShown := func(archived string) bool {
		t.Helper()
		labels, err := s.ListLabels(archived)
		if err != nil {
			t.Fatal(err)
		}
		for _, l := range labels {
			if l.Name == "W01:Lamps" {
				return true
			}
		}
		return false
	}

	if n, err := s.SetTicketsArchived([]string{a.ID, live.ID}, true); err != nil || n != 1 {
		t.Fatalf("archive one, live card skipped: n=%d err=%v", n, err)
	}
	if got, _ := s.GetTicket(a.ID); got.ArchivedAt == nil {
		t.Fatal("archivedAt not set on archived ticket")
	}
	if got, _ := s.GetTicket(live.ID); got.ArchivedAt != nil {
		t.Fatal("live card must never be archived")
	}
	if n, _ := s.SetTicketsArchived([]string{a.ID}, true); n != 0 {
		t.Fatalf("ticket already archived must not count, got %d", n)
	}
	if got := listed(""); len(got) != 1 || got[0].ID != b.ID {
		t.Fatalf("default must hide the archived ticket: %+v", got)
	}
	if got := listed("only"); len(got) != 1 || got[0].ID != a.ID {
		t.Fatalf("only must return the archived ticket: %+v", got)
	}
	if got := listed("include"); len(got) != 2 {
		t.Fatalf("include must return both tickets, got %d", len(got))
	}
	if !tagShown("") {
		t.Fatal("tag with an active ticket must stay listed")
	}

	if n, _ := s.SetTicketsArchived([]string{b.ID}, true); n != 1 {
		t.Fatalf("archive second, got %d", n)
	}
	if got := listed(""); len(got) != 0 {
		t.Fatalf("default must hide every ticket: %+v", got)
	}
	if got := listed("only"); len(got) != 2 {
		t.Fatalf("only must return both archived tickets, got %d", len(got))
	}
	if tagShown("") {
		t.Fatal("tag whose tickets are all archived must be hidden by default")
	}
	if !tagShown("only") || !tagShown("include") {
		t.Fatal("hidden tag must still be listed with only or include")
	}

	if n, err := s.SetTicketsArchived([]string{a.ID, b.ID}, false); err != nil || n != 2 {
		t.Fatalf("unarchive both: n=%d err=%v", n, err)
	}
	if got, _ := s.GetTicket(a.ID); got.ArchivedAt != nil {
		t.Fatal("unarchive must clear archivedAt")
	}
	if got := listed(""); len(got) != 2 {
		t.Fatalf("after unarchive default must show both, got %d", len(got))
	}
	if !tagShown("") {
		t.Fatal("tag must be listed again after unarchive")
	}
}

func TestAppendToTicket(t *testing.T) {
	s, _ := newTestStore(t)
	p, _ := s.CreateProject(models.CreateProjectRequest{Name: "Port", Prefix: "UE"})
	a := mustTicket(t, s, p.ID, "A")
	if err := s.AppendToTicket(a.ID, "Новое"); err != nil {
		t.Fatal(err)
	}
	got, _ := s.GetTicket(a.ID)
	if !strings.HasSuffix(got.Description, "\n\nНовое") || !strings.HasPrefix(got.Description, "Описание A") {
		t.Fatalf("description: %q", got.Description)
	}
	if err := s.AppendToTicket("missing", "x"); !errors.Is(err, ErrTicketNotFound) {
		t.Fatalf("want not found, got %v", err)
	}
}

func TestMissingMediaIsHarmless(t *testing.T) {
	s, _ := newTestStore(t)
	p, _ := s.CreateProject(models.CreateProjectRequest{Name: "Port", Prefix: "UE"})
	tk, err := s.CreateTicket(models.CreateTicketRequest{ProjectID: p.ID, Title: "T", Description: "![x](/media/" + "gone-ab12.webp)"})
	if err != nil {
		t.Fatal(err)
	}
	// the media folder does not exist at all
	if _, err := s.GetTicket(tk.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.MoveTicket(tk.ID, models.MoveTicketRequest{Status: "done"}); err != nil {
		t.Fatal(err)
	}
	got, _ := s.GetTicket(tk.ID)
	if !strings.Contains(got.Description, "/media/gone-ab12.webp") {
		t.Fatalf("link must stay: %q", got.Description)
	}
	status := "done"
	if _, err := s.UpdateTicket(tk.ID, models.UpdateTicketRequest{Status: &status}); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteTicket(tk.ID); err != nil {
		t.Fatal(err)
	}
}

func TestDoneCompressesImagesOnce(t *testing.T) {
	s, _ := newTestStore(t)
	p, _ := s.CreateProject(models.CreateProjectRequest{Name: "Port", Prefix: "UE"})
	tk, _ := s.CreateTicket(models.CreateTicketRequest{ProjectID: p.ID, Title: "T"})
	dir, _ := s.MediaDir()
	img := image.NewRGBA(image.Rect(0, 0, 1600, 900))
	for i := range img.Pix {
		img.Pix[i] = uint8(i*31 + i/7)
	}
	var buf bytes.Buffer
	png.Encode(&buf, img)
	name, err := media.Save(dir, tk.ID, &buf)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.AppendToTicket(tk.ID, media.Markdown(name, "")); err != nil {
		t.Fatal(err)
	}
	if _, err := s.MoveTicket(tk.ID, models.MoveTicketRequest{Status: "done"}); err != nil {
		t.Fatal(err)
	}
	got, _ := s.GetTicket(tk.ID)
	links := media.Links(got.Description)
	if len(links) != 1 || !media.IsCompressed(links[0]) {
		t.Fatalf("description must link the compressed file: %q", got.Description)
	}
	if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
		t.Fatal("the old file must be removed")
	}
	before, _ := os.ReadFile(filepath.Join(dir, links[0]))
	s.MoveTicket(tk.ID, models.MoveTicketRequest{Status: "todo"})
	s.MoveTicket(tk.ID, models.MoveTicketRequest{Status: "done"})
	after, _ := os.ReadFile(filepath.Join(dir, links[0]))
	if !bytes.Equal(before, after) {
		t.Fatal("a second done must not touch the file")
	}
}

func TestStaleDescriptionGetsCompressedLink(t *testing.T) {
	s, _ := newTestStore(t)
	p, _ := s.CreateProject(models.CreateProjectRequest{Name: "Port", Prefix: "UE"})
	tk, _ := s.CreateTicket(models.CreateTicketRequest{ProjectID: p.ID, Title: "T"})
	dir, _ := s.MediaDir()
	var buf bytes.Buffer
	png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 40, 30)))
	name, err := media.Save(dir, tk.ID, &buf)
	if err != nil {
		t.Fatal(err)
	}
	old := "notes " + media.Markdown(name, "")
	if _, err := s.UpdateTicket(tk.ID, models.UpdateTicketRequest{Description: &old}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.MoveTicket(tk.ID, models.MoveTicketRequest{Status: "done"}); err != nil {
		t.Fatal(err)
	}
	// a client saves the draft it made before the ticket went done
	got, err := s.UpdateTicket(tk.ID, models.UpdateTicketRequest{Description: &old})
	if err != nil {
		t.Fatal(err)
	}
	links := media.Links(got.Description)
	if len(links) != 1 || !media.IsCompressed(links[0]) {
		t.Fatalf("saved description must carry the z link: %q", got.Description)
	}
	if _, err := os.Stat(filepath.Join(dir, links[0])); err != nil {
		t.Fatalf("linked file must exist: %v", err)
	}
}
