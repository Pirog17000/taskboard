package db

import (
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/oklog/ulid/v2"
	"github.com/tcarac/taskboard/internal/media"
	"github.com/tcarac/taskboard/internal/models"
)

// ErrInvalidStatus возвращается, когда передан статус, которого нет в models.TicketStatuses.
var ErrInvalidStatus = errors.New("invalid ticket status")

type Store struct {
	db *sql.DB
	// mediaBase is the folder whose media subfolder holds the images; empty means next to the executable.
	mediaBase string
}

// SetMediaBase moves the image folder (base/media) away from the executable's folder, for tests.
func (s *Store) SetMediaBase(base string) {
	s.mediaBase = base
}

func NewStore(database *sql.DB) *Store {
	return &Store{db: database}
}

func (s *Store) ClearData() error {
	tables := []string{
		"ticket_dependencies",
		"ticket_links",
		"ticket_fields",
		"ticket_labels",
		"subtasks",
		"questions",
		"tickets",
		"labels",
		"teams",
		"projects",
	}

	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("beginning transaction: %w", err)
	}

	for _, table := range tables {
		if _, err := tx.Exec("DELETE FROM " + table); err != nil {
			tx.Rollback()
			return fmt.Errorf("clearing %s: %w", table, err)
		}
	}

	return tx.Commit()
}

func newID() string {
	return ulid.MustNew(ulid.Timestamp(time.Now()), rand.Reader).String()
}

func (s *Store) ListProjects(status string) ([]models.Project, error) {
	query := "SELECT id, name, prefix, description, icon, color, status, created_at, updated_at FROM projects"
	args := []any{}
	if status != "" {
		query += " WHERE status = ?"
		args = append(args, status)
	}
	query += " ORDER BY created_at DESC"

	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var projects []models.Project
	for rows.Next() {
		var p models.Project
		if err := rows.Scan(&p.ID, &p.Name, &p.Prefix, &p.Description, &p.Icon, &p.Color, &p.Status, &p.CreatedAt, &p.UpdatedAt); err != nil {
			return nil, err
		}
		projects = append(projects, p)
	}
	return projects, rows.Err()
}

func (s *Store) GetProject(id string) (*models.Project, error) {
	var p models.Project
	err := s.db.QueryRow(
		"SELECT id, name, prefix, description, icon, color, status, created_at, updated_at FROM projects WHERE id = ?", id,
	).Scan(&p.ID, &p.Name, &p.Prefix, &p.Description, &p.Icon, &p.Color, &p.Status, &p.CreatedAt, &p.UpdatedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return &p, err
}

func (s *Store) CreateProject(req models.CreateProjectRequest) (*models.Project, error) {
	p := models.Project{
		ID:          newID(),
		Name:        req.Name,
		Prefix:      req.Prefix,
		Description: req.Description,
		Icon:        req.Icon,
		Color:       req.Color,
		Status:      "active",
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	}
	if p.Color == "" {
		p.Color = "#3B82F6"
	}

	_, err := s.db.Exec(
		"INSERT INTO projects (id, name, prefix, description, icon, color, status, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)",
		p.ID, p.Name, p.Prefix, p.Description, p.Icon, p.Color, p.Status, p.CreatedAt, p.UpdatedAt,
	)
	return &p, err
}

func (s *Store) UpdateProject(id string, req models.UpdateProjectRequest) (*models.Project, error) {
	p, err := s.GetProject(id)
	if err != nil || p == nil {
		return nil, err
	}

	if req.Name != nil {
		p.Name = *req.Name
	}
	if req.Prefix != nil {
		p.Prefix = *req.Prefix
	}
	if req.Description != nil {
		p.Description = *req.Description
	}
	if req.Icon != nil {
		p.Icon = *req.Icon
	}
	if req.Color != nil {
		p.Color = *req.Color
	}
	if req.Status != nil {
		p.Status = *req.Status
	}
	p.UpdatedAt = time.Now()

	_, err = s.db.Exec(
		"UPDATE projects SET name=?, prefix=?, description=?, icon=?, color=?, status=?, updated_at=? WHERE id=?",
		p.Name, p.Prefix, p.Description, p.Icon, p.Color, p.Status, p.UpdatedAt, p.ID,
	)
	return p, err
}

func (s *Store) DeleteProject(id string) error {
	_, err := s.db.Exec("DELETE FROM projects WHERE id = ?", id)
	return err
}

func (s *Store) ListTeams() ([]models.Team, error) {
	rows, err := s.db.Query("SELECT id, name, color, created_at FROM teams ORDER BY created_at DESC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var teams []models.Team
	for rows.Next() {
		var t models.Team
		if err := rows.Scan(&t.ID, &t.Name, &t.Color, &t.CreatedAt); err != nil {
			return nil, err
		}
		teams = append(teams, t)
	}
	return teams, rows.Err()
}

func (s *Store) GetTeam(id string) (*models.Team, error) {
	var t models.Team
	err := s.db.QueryRow("SELECT id, name, color, created_at FROM teams WHERE id = ?", id).
		Scan(&t.ID, &t.Name, &t.Color, &t.CreatedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return &t, err
}

func (s *Store) CreateTeam(req models.CreateTeamRequest) (*models.Team, error) {
	t := models.Team{
		ID:        newID(),
		Name:      req.Name,
		Color:     req.Color,
		CreatedAt: time.Now(),
	}
	if t.Color == "" {
		t.Color = "#6366F1"
	}

	_, err := s.db.Exec("INSERT INTO teams (id, name, color, created_at) VALUES (?, ?, ?, ?)",
		t.ID, t.Name, t.Color, t.CreatedAt)
	return &t, err
}

func (s *Store) UpdateTeam(id string, req models.UpdateTeamRequest) (*models.Team, error) {
	t, err := s.GetTeam(id)
	if err != nil || t == nil {
		return nil, err
	}

	if req.Name != nil {
		t.Name = *req.Name
	}
	if req.Color != nil {
		t.Color = *req.Color
	}

	_, err = s.db.Exec("UPDATE teams SET name=?, color=? WHERE id=?", t.Name, t.Color, t.ID)
	return t, err
}

func (s *Store) DeleteTeam(id string) error {
	_, err := s.db.Exec("DELETE FROM teams WHERE id = ?", id)
	return err
}

func (s *Store) nextTicketNumber(projectID string) (int, error) {
	var num int
	err := s.db.QueryRow("SELECT COALESCE(MAX(number), 0) + 1 FROM tickets WHERE project_id = ?", projectID).Scan(&num)
	return num, err
}

func (s *Store) ListTickets(filter models.TicketFilter) ([]models.Ticket, error) {
	query := "SELECT " + ticketColumns + ticketFrom + " WHERE 1=1"
	args := []any{}

	if filter.ProjectID != "" {
		query += " AND t.project_id = ?"
		args = append(args, s.resolveProjectID(filter.ProjectID))
	}
	if filter.TeamID != "" {
		query += " AND t.team_id = ?"
		args = append(args, filter.TeamID)
	}
	if filter.Status != "" {
		query += " AND t.status = ?"
		args = append(args, filter.Status)
	}
	if filter.Priority != "" {
		query += " AND t.priority = ?"
		args = append(args, filter.Priority)
	}
	if filter.Label != "" {
		labelIDs, err := s.findLabelIDs(filter.Label)
		if err != nil {
			return nil, err
		}
		if len(labelIDs) == 0 {
			query += " AND 0 = 1"
		} else {
			query += " AND t.id IN (SELECT ticket_id FROM ticket_labels WHERE label_id IN (" + placeholders(len(labelIDs)) + "))"
			for _, id := range labelIDs {
				args = append(args, id)
			}
		}
	}
	switch filter.Archived {
	case "only":
		query += " AND t.archived_at IS NOT NULL"
	case "include": // archived and active tickets alike
	default:
		query += " AND t.archived_at IS NULL"
	}
	if !filter.IncludeLive {
		query += " AND COALESCE(t.kind, '') <> 'live'"
	} else if err := s.SweepExpiredLive(); err != nil {
		return nil, err
	}
	// Live cards sort to the top of their column
	query += " ORDER BY (COALESCE(t.kind, '') = 'live') DESC, t.position ASC, t.created_at DESC"

	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	tickets, err := scanTickets(rows)
	if err != nil {
		return nil, err
	}

	if q := strings.ToLower(strings.TrimSpace(filter.Search)); q != "" {
		kept := tickets[:0]
		for _, t := range tickets {
			if matchesSearch(t, q) {
				kept = append(kept, t)
			}
		}
		tickets = kept
	}

	if err := s.populate(tickets, filter.Compact); err != nil {
		return nil, err
	}

	if filter.Field != "" || filter.Unblocked {
		kept := tickets[:0]
		for _, t := range tickets {
			if filter.Field != "" && !matchesField(t, filter.Field) {
				continue
			}
			if filter.Unblocked && t.OpenBlockers > 0 {
				continue
			}
			kept = append(kept, t)
		}
		tickets = kept
	}

	return tickets, nil
}

func (s *Store) GetTicket(id string) (*models.Ticket, error) {
	tickets, err := s.GetTicketsByIDs([]string{id}, false)
	if err != nil || len(tickets) == 0 {
		return nil, err
	}
	return &tickets[0], nil
}

func (s *Store) CreateTicket(req models.CreateTicketRequest) (*models.Ticket, error) {
	req.ProjectID = s.resolveProjectID(req.ProjectID)
	num, err := s.nextTicketNumber(req.ProjectID)
	if err != nil {
		return nil, fmt.Errorf("getting next ticket number: %w", err)
	}

	status := req.Status
	if status == "" {
		status = "todo"
	}
	if !models.IsValidTicketStatus(status) {
		return nil, fmt.Errorf("%w: %q", ErrInvalidStatus, status)
	}
	priority := req.Priority
	if priority == "" {
		priority = "medium"
	}

	// A new ticket goes to the top of its column: one step above the current first active card
	var topPos float64
	s.db.QueryRow(
		"SELECT COALESCE(MIN(position), 0) - 1000 FROM tickets WHERE status = ? AND archived_at IS NULL AND COALESCE(kind, '') <> ?",
		status, models.KindLive,
	).Scan(&topPos)

	t := models.Ticket{
		ID:          newID(),
		ProjectID:   req.ProjectID,
		TeamID:      req.TeamID,
		Number:      num,
		Title:       req.Title,
		Description: req.Description,
		Status:      status,
		Priority:    priority,
		Position:    topPos,
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	}

	if req.DueDate != nil {
		parsed, err := time.Parse("2006-01-02", *req.DueDate)
		if err == nil {
			t.DueDate = &parsed
		}
	}

	_, err = s.db.Exec(
		`INSERT INTO tickets (id, project_id, team_id, number, title, description, status, priority, due_date, position, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		t.ID, t.ProjectID, t.TeamID, t.Number, t.Title, t.Description, t.Status, t.Priority, t.DueDate, t.Position, t.CreatedAt, t.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}

	if len(req.Labels) > 0 {
		labelIDs, err := s.resolveLabelIDs(req.Labels)
		if err != nil {
			return nil, err
		}
		for _, labelID := range labelIDs {
			s.db.Exec("INSERT OR IGNORE INTO ticket_labels (ticket_id, label_id) VALUES (?, ?)", t.ID, labelID)
		}
	}

	if len(req.BlockedBy) > 0 {
		for _, blockerID := range req.BlockedBy {
			s.db.Exec("INSERT OR IGNORE INTO ticket_dependencies (ticket_id, blocked_by_id) VALUES (?, ?)", t.ID, blockerID)
		}
	}

	return s.GetTicket(t.ID)
}

func (s *Store) UpdateTicket(id string, req models.UpdateTicketRequest) (*models.Ticket, error) {
	t, err := s.GetTicket(id)
	if err != nil || t == nil {
		return nil, err
	}

	if req.Title != nil {
		t.Title = *req.Title
	}
	if req.Description != nil {
		t.Description = *req.Description
	}
	if req.Status != nil {
		if !models.IsValidTicketStatus(*req.Status) {
			return nil, fmt.Errorf("%w: %q", ErrInvalidStatus, *req.Status)
		}
		t.Status = *req.Status
	}
	if req.Priority != nil {
		t.Priority = *req.Priority
	}
	if req.Position != nil {
		t.Position = *req.Position
	}
	if req.TeamID != nil {
		t.TeamID = req.TeamID
	}
	if req.DueDate != nil {
		parsed, err := time.Parse("2006-01-02", *req.DueDate)
		if err == nil {
			t.DueDate = &parsed
		}
	}
	if req.Description != nil {
		if dir, err := s.MediaDir(); err == nil {
			t.Description = media.RelinkCompressed(dir, t.Description)
		}
	}
	t.UpdatedAt = time.Now()

	_, err = s.db.Exec(
		`UPDATE tickets SET team_id=?, title=?, description=?, status=?, priority=?, due_date=?, position=?, updated_at=? WHERE id=?`,
		t.TeamID, t.Title, t.Description, t.Status, t.Priority, t.DueDate, t.Position, t.UpdatedAt, t.ID,
	)
	if err != nil {
		return nil, err
	}

	if req.Labels != nil {
		labelIDs, err := s.resolveLabelIDs(req.Labels)
		if err != nil {
			return nil, err
		}
		s.db.Exec("DELETE FROM ticket_labels WHERE ticket_id = ?", id)
		for _, labelID := range labelIDs {
			s.db.Exec("INSERT OR IGNORE INTO ticket_labels (ticket_id, label_id) VALUES (?, ?)", id, labelID)
		}
	}

	if req.BlockedBy != nil {
		s.db.Exec("DELETE FROM ticket_dependencies WHERE ticket_id = ?", id)
		for _, blockerID := range req.BlockedBy {
			s.db.Exec("INSERT OR IGNORE INTO ticket_dependencies (ticket_id, blocked_by_id) VALUES (?, ?)", id, blockerID)
		}
	}

	if t.Status == "done" {
		s.compressImages(id)
	}
	return s.GetTicket(id)
}

func (s *Store) MoveTicket(id string, req models.MoveTicketRequest) (*models.Ticket, error) {
	if !models.IsValidTicketStatus(req.Status) {
		return nil, fmt.Errorf("%w: %q", ErrInvalidStatus, req.Status)
	}
	var kind string
	s.db.QueryRow("SELECT COALESCE(kind, '') FROM tickets WHERE id = ?", id).Scan(&kind)
	if kind == models.KindLive {
		return nil, ErrLiveCard
	}
	now := time.Now()
	position := float64(0)
	if req.Position != nil {
		position = *req.Position
	} else {
		var maxPos float64
		s.db.QueryRow("SELECT COALESCE(MAX(position), 0) + 1000 FROM tickets WHERE status = ?", req.Status).Scan(&maxPos)
		position = maxPos
	}

	_, err := s.db.Exec("UPDATE tickets SET status=?, position=?, updated_at=? WHERE id=?",
		req.Status, position, now, id)
	if err != nil {
		return nil, err
	}
	if req.Status == "done" {
		s.compressImages(id)
	}
	return s.GetTicket(id)
}

// MediaDir returns the image folder next to the taskboard executable, creating it on first use.
func (s *Store) MediaDir() (string, error) {
	if s.mediaBase != "" {
		return media.DirIn(s.mediaBase)
	}
	return media.Dir()
}

// LegacyMediaDir returns the image folder used before images moved next to the executable (next to the database).
// Links made back then still point there, so the server falls back to it when a file is not found.
func (s *Store) LegacyMediaDir() (string, error) {
	var file string
	if err := s.db.QueryRow("SELECT file FROM pragma_database_list WHERE name = 'main'").Scan(&file); err != nil {
		return "", err
	}
	if file == "" {
		return "", fmt.Errorf("database has no file, no media folder")
	}
	return media.LegacyDir(file), nil
}

// compressImages shrinks the still images of a ticket that just became done and rewrites their links in the
// description. A compressed file gets the media.DoneMark name suffix, so it is never compressed twice. Absent
// files are skipped; a failure on one image is logged and never fails the status change.
func (s *Store) compressImages(id string) {
	var desc string
	if err := s.db.QueryRow("SELECT COALESCE(description, '') FROM tickets WHERE id = ?", id).Scan(&desc); err != nil {
		return
	}
	names := media.Links(desc)
	if len(names) == 0 {
		return
	}
	dir, err := s.MediaDir()
	if err != nil {
		return
	}
	for _, name := range names {
		if !strings.HasPrefix(name, id+"-") {
			continue
		}
		newName, err := media.Compress(dir, name)
		if err != nil {
			log.Printf("taskboard: compressing %s: %v", name, err)
			continue
		}
		if newName == "" {
			continue
		}
		if _, err := s.db.Exec("UPDATE tickets SET description = replace(description, ?, ?) WHERE id = ?",
			media.URLPrefix+name, media.URLPrefix+newName, id); err != nil {
			os.Remove(filepath.Join(dir, newName))
			log.Printf("taskboard: relinking %s: %v", name, err)
			continue
		}
		os.Remove(filepath.Join(dir, name))
	}
}

// DeleteTicket removes the ticket and its images from the media folder.
func (s *Store) DeleteTicket(id string) error {
	if _, err := s.db.Exec("DELETE FROM tickets WHERE id = ?", id); err != nil {
		return err
	}
	if dir, err := s.MediaDir(); err == nil {
		media.RemoveForTicket(dir, id)
	}
	return nil
}

// SetTicketsArchived archives (archived=true) or restores the tickets in one UPDATE; live cards and tickets already in that state are skipped. It returns the number changed.
func (s *Store) SetTicketsArchived(ids []string, archived bool) (int, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	now := time.Now()
	var stamp any // nil clears archived_at
	toChange := "archived_at IS NOT NULL"
	if archived {
		stamp = now
		toChange = "archived_at IS NULL"
	}
	args := []any{stamp, now}
	for _, id := range ids {
		args = append(args, id)
	}
	res, err := s.db.Exec(
		"UPDATE tickets SET archived_at = ?, updated_at = ? WHERE id IN ("+placeholders(len(ids))+") AND COALESCE(kind, '') <> 'live' AND "+toChange,
		args...)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	return int(n), err
}

func (s *Store) GetBoard(filter models.TicketFilter) (*models.Board, error) {
	tickets, err := s.ListTickets(filter)
	if err != nil {
		return nil, err
	}

	board := &models.Board{
		ProjectID: filter.ProjectID,
		Columns:   make([]models.Column, len(models.TicketStatuses)),
	}
	columnOf := make(map[string]int, len(models.TicketStatuses))
	for i, status := range models.TicketStatuses {
		columnOf[status] = i
		board.Columns[i] = models.Column{Status: status, Tickets: []models.Ticket{}}
	}
	for _, t := range tickets {
		if i, ok := columnOf[t.Status]; ok {
			board.Columns[i].Tickets = append(board.Columns[i].Tickets, t)
		}
	}
	return board, nil
}

// ListLabels lists tags by name. archived "" hides a tag whose tickets are all archived, "only" lists tags with an archived ticket, "include" lists all.
func (s *Store) ListLabels(archived string) ([]models.Label, error) {
	query := "SELECT id, name, color FROM labels l"
	switch archived {
	case "only":
		query += " WHERE EXISTS (SELECT 1 FROM ticket_labels tl JOIN tickets t ON t.id = tl.ticket_id WHERE tl.label_id = l.id AND t.archived_at IS NOT NULL)"
	case "include":
	default:
		query += " WHERE NOT EXISTS (SELECT 1 FROM ticket_labels tl JOIN tickets t ON t.id = tl.ticket_id WHERE tl.label_id = l.id)" +
			" OR EXISTS (SELECT 1 FROM ticket_labels tl JOIN tickets t ON t.id = tl.ticket_id WHERE tl.label_id = l.id AND t.archived_at IS NULL)"
	}
	rows, err := s.db.Query(query + " ORDER BY name")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var labels []models.Label
	for rows.Next() {
		var l models.Label
		if err := rows.Scan(&l.ID, &l.Name, &l.Color); err != nil {
			return nil, err
		}
		labels = append(labels, l)
	}
	return labels, rows.Err()
}

// findLabelIDs возвращает ID тегов, подходящих под ссылку: точный ID или имя без учёта регистра
// (strings.EqualFold корректно работает и с кириллицей, в отличие от SQLite NOCASE).
func (s *Store) findLabelIDs(ref string) ([]string, error) {
	labels, err := s.ListLabels("include") // hidden (fully archived) tags must still resolve by name
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, l := range labels {
		if l.ID == ref || strings.EqualFold(l.Name, ref) {
			ids = append(ids, l.ID)
		}
	}
	return ids, nil
}

// resolveLabelIDs превращает ссылки на теги (ID или имя) в ID.
// Если тег с таким именем не найден, он создаётся с серым цветом по умолчанию.
func (s *Store) resolveLabelIDs(refs []string) ([]string, error) {
	ids := make([]string, 0, len(refs))
	for _, ref := range refs {
		ref = strings.TrimSpace(ref)
		if ref == "" {
			continue
		}
		found, err := s.findLabelIDs(ref)
		if err != nil {
			return nil, err
		}
		if len(found) > 0 {
			ids = append(ids, found[0])
			continue
		}
		id := newID()
		if _, err := s.db.Exec("INSERT INTO labels (id, name, color) VALUES (?, ?, ?)", id, ref, "#64748B"); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, nil
}

// CreateLabel создаёт тег. Если тег с таким именем (без учёта регистра) уже есть, возвращает его.
func (s *Store) CreateLabel(req models.CreateLabelRequest) (*models.Label, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, fmt.Errorf("label name is required")
	}
	if req.Color == "" {
		req.Color = "#64748B"
	}
	found, err := s.findLabelIDs(name)
	if err != nil {
		return nil, err
	}
	if len(found) > 0 {
		var l models.Label
		err := s.db.QueryRow("SELECT id, name, color FROM labels WHERE id = ?", found[0]).Scan(&l.ID, &l.Name, &l.Color)
		return &l, err
	}
	l := models.Label{ID: newID(), Name: name, Color: req.Color}
	_, err = s.db.Exec("INSERT INTO labels (id, name, color) VALUES (?, ?, ?)", l.ID, l.Name, l.Color)
	return &l, err
}

// AddLabelToTicket добавляет тег к тикету. ref — ID или имя тега; несуществующий тег создаётся.
func (s *Store) AddLabelToTicket(ticketID, ref string) (*models.Ticket, error) {
	t, err := s.GetTicket(ticketID)
	if err != nil {
		return nil, err
	}
	if t == nil {
		return nil, fmt.Errorf("ticket not found")
	}
	ids, err := s.resolveLabelIDs([]string{ref})
	if err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return nil, fmt.Errorf("label name is required")
	}
	if _, err := s.db.Exec("INSERT OR IGNORE INTO ticket_labels (ticket_id, label_id) VALUES (?, ?)", ticketID, ids[0]); err != nil {
		return nil, err
	}
	return s.GetTicket(ticketID)
}

// RemoveLabelFromTicket снимает тег с тикета (ID или имя). Сам тег в системе остаётся.
func (s *Store) RemoveLabelFromTicket(ticketID, ref string) (*models.Ticket, error) {
	t, err := s.GetTicket(ticketID)
	if err != nil {
		return nil, err
	}
	if t == nil {
		return nil, fmt.Errorf("ticket not found")
	}
	ids, err := s.findLabelIDs(strings.TrimSpace(ref))
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		if _, err := s.db.Exec("DELETE FROM ticket_labels WHERE ticket_id = ? AND label_id = ?", ticketID, id); err != nil {
			return nil, err
		}
	}
	return s.GetTicket(ticketID)
}

func (s *Store) UpdateLabel(id string, req models.UpdateLabelRequest) (*models.Label, error) {
	var l models.Label
	err := s.db.QueryRow("SELECT id, name, color FROM labels WHERE id = ?", id).Scan(&l.ID, &l.Name, &l.Color)
	if err != nil {
		return nil, err
	}
	if req.Name != nil {
		l.Name = *req.Name
	}
	if req.Color != nil {
		l.Color = *req.Color
	}
	_, err = s.db.Exec("UPDATE labels SET name=?, color=? WHERE id=?", l.Name, l.Color, l.ID)
	return &l, err
}

func (s *Store) DeleteLabel(id string) error {
	_, err := s.db.Exec("DELETE FROM labels WHERE id = ?", id)
	return err
}

func (s *Store) AddSubtask(ticketID string, req models.CreateSubtaskRequest) (*models.Subtask, error) {
	var maxPos int
	s.db.QueryRow("SELECT COALESCE(MAX(position), -1) + 1 FROM subtasks WHERE ticket_id = ?", ticketID).Scan(&maxPos)

	st := models.Subtask{
		ID:       newID(),
		TicketID: ticketID,
		Title:    req.Title,
		Position: maxPos,
	}
	_, err := s.db.Exec("INSERT INTO subtasks (id, ticket_id, title, completed, position) VALUES (?, ?, ?, ?, ?)",
		st.ID, st.TicketID, st.Title, st.Completed, st.Position)
	return &st, err
}

func (s *Store) ToggleSubtask(id string) (*models.Subtask, error) {
	_, err := s.db.Exec("UPDATE subtasks SET completed = NOT completed WHERE id = ?", id)
	if err != nil {
		return nil, err
	}
	var st models.Subtask
	err = s.db.QueryRow("SELECT id, ticket_id, title, completed, position FROM subtasks WHERE id = ?", id).
		Scan(&st.ID, &st.TicketID, &st.Title, &st.Completed, &st.Position)
	return &st, err
}

// ListSubtasks returns the subtasks of a ticket in their order.
func (s *Store) ListSubtasks(ticketID string) ([]models.Subtask, error) {
	rows, err := s.db.Query("SELECT id, ticket_id, title, completed, position FROM subtasks WHERE ticket_id = ? ORDER BY position", ticketID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []models.Subtask{}
	for rows.Next() {
		var st models.Subtask
		if err := rows.Scan(&st.ID, &st.TicketID, &st.Title, &st.Completed, &st.Position); err != nil {
			return nil, err
		}
		list = append(list, st)
	}
	return list, rows.Err()
}

// SetSubtaskCompleted sets the completion flag explicitly (unlike ToggleSubtask, repeating the call is safe).
func (s *Store) SetSubtaskCompleted(id string, completed bool) (*models.Subtask, error) {
	res, err := s.db.Exec("UPDATE subtasks SET completed = ? WHERE id = ?", completed, id)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, fmt.Errorf("subtask %q not found", id)
	}
	var st models.Subtask
	err = s.db.QueryRow("SELECT id, ticket_id, title, completed, position FROM subtasks WHERE id = ?", id).
		Scan(&st.ID, &st.TicketID, &st.Title, &st.Completed, &st.Position)
	return &st, err
}

func (s *Store) DeleteSubtask(id string) error {
	_, err := s.db.Exec("DELETE FROM subtasks WHERE id = ?", id)
	return err
}
