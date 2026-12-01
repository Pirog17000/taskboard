package mcp

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/tcarac/taskboard/internal/db"
	"github.com/tcarac/taskboard/internal/media"
	"github.com/tcarac/taskboard/internal/models"
	"github.com/tcarac/taskboard/internal/version"
)

type MCPServer struct {
	store *db.Store
}

func NewServer(store *db.Store) *MCPServer {
	return &MCPServer{store: store}
}

type jsonrpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      any             `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type jsonrpcResponse struct {
	JSONRPC string    `json:"jsonrpc"`
	ID      any       `json:"id,omitempty"`
	Result  any       `json:"result,omitempty"`
	Error   *rpcError `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type toolDef struct {
	Name        string     `json:"name"`
	Description string     `json:"description"`
	InputSchema jsonSchema `json:"inputSchema"`
}

type jsonSchema struct {
	Type       string                `json:"type"`
	Properties map[string]schemaProp `json:"properties,omitempty"`
	Required   []string              `json:"required,omitempty"`
}

type schemaProp struct {
	Type        string      `json:"type"`
	Description string      `json:"description"`
	Enum        []string    `json:"enum,omitempty"`
	Items       *jsonSchema `json:"items,omitempty"`

	AdditionalProperties *schemaProp `json:"additionalProperties,omitempty"`
}

// ticketProps добавляет к схеме инструмента поля id и key, по которым определяется тикет.
func ticketProps(extra map[string]schemaProp) map[string]schemaProp {
	props := map[string]schemaProp{
		"id":  {Type: "string", Description: "Ticket ID (a key such as UE-71 is accepted too)"},
		"key": {Type: "string", Description: "Ticket key: project prefix + number, e.g. UE-71 (case-insensitive); alternative to id"},
	}
	for k, v := range extra {
		props[k] = v
	}
	return props
}

// archivedProp is the archived argument of the read tools: archived tickets are hidden unless asked for.
var archivedProp = schemaProp{Type: "string", Description: "only = archived tickets only; include = active and archived (default: active only)", Enum: []string{"only", "include"}}

type textContent struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

func (s *MCPServer) Run() error {
	reader := bufio.NewReader(os.Stdin)
	writer := os.Stdout

	for {
		line, err := reader.ReadBytes('\n')
		if err != nil {
			if err == io.EOF {
				return nil
			}
			return fmt.Errorf("reading stdin: %w", err)
		}

		var req jsonrpcRequest
		if err := json.Unmarshal(line, &req); err != nil {
			continue
		}

		resp := s.handleRequest(req)
		if resp == nil {
			continue
		}

		data, err := json.Marshal(resp)
		if err != nil {
			continue
		}
		data = append(data, '\n')
		writer.Write(data)
	}
}

func (s *MCPServer) handleRequest(req jsonrpcRequest) *jsonrpcResponse {
	switch req.Method {
	case "initialize":
		return &jsonrpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"protocolVersion": "2024-11-05",
				"capabilities": map[string]any{
					"tools": map[string]any{},
				},
				"serverInfo": map[string]any{
					"name":    "taskboard",
					"version": version.Version,
				},
			},
		}

	case "notifications/initialized":
		return nil

	case "tools/list":
		return &jsonrpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"tools": s.toolDefinitions(),
			},
		}

	case "tools/call":
		return s.handleToolCall(req)

	default:
		return &jsonrpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error:   &rpcError{Code: -32601, Message: "method not found: " + req.Method},
		}
	}
}

func (s *MCPServer) handleToolCall(req jsonrpcRequest) *jsonrpcResponse {
	var params struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if err := json.Unmarshal(req.Params, &params); err != nil {
		return &jsonrpcResponse{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{Code: -32602, Message: "invalid params"}}
	}

	result, err := s.callTool(params.Name, params.Arguments)
	if err != nil {
		return &jsonrpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"content": []textContent{{Type: "text", Text: fmt.Sprintf("Error: %s", err.Error())}},
				"isError": true,
			},
		}
	}

	data, _ := json.Marshal(result)
	return &jsonrpcResponse{
		JSONRPC: "2.0",
		ID:      req.ID,
		Result: map[string]any{
			"content": []textContent{{Type: "text", Text: string(data)}},
		},
	}
}

// ticketRef — ссылка на тикет: ID или ключ вида "UE-71" в любом из полей id, key, ticketId.
type ticketRef struct {
	ID       string `json:"id"`
	Key      string `json:"key"`
	TicketID string `json:"ticketId"`
}

func (s *MCPServer) resolve(r ticketRef) (string, error) {
	for _, v := range []string{r.ID, r.Key, r.TicketID} {
		if v != "" {
			return s.store.ResolveTicketID(v)
		}
	}
	return "", fmt.Errorf("ticket id or key is required")
}

// addImages fills t.Images from the /media/<file> links of the description, with the absolute file path of each.
func (s *MCPServer) addImages(t *models.Ticket) {
	dir, err := s.store.MediaDir()
	if err != nil {
		return
	}
	for _, name := range media.Links(t.Description) {
		path := filepath.Join(dir, name)
		_, statErr := os.Stat(path)
		t.Images = append(t.Images, models.ImageRef{URL: media.URLPrefix + name, Path: path, Missing: statErr != nil})
	}
}

// ticketAck — короткий ответ инструментов записи: ключ, заголовок, статус, имена тегов, поля, блокеры, связи и счётчики подзадач.
type ticketAck struct {
	Key             string            `json:"key"`
	Title           string            `json:"title"`
	Status          string            `json:"status"`
	Labels          []string          `json:"labels,omitempty"`
	Fields          map[string]string `json:"fields,omitempty"`
	BlockedByKeys   []string          `json:"blockedByKeys,omitempty"`
	OpenBlockerKeys []string          `json:"openBlockerKeys,omitempty"`
	Links           []models.LinkRef  `json:"links,omitempty"`
	SubtasksDone    int               `json:"subtasksDone,omitempty"`
	SubtasksTotal   int               `json:"subtasksTotal,omitempty"`
	ArchivedAt      *time.Time        `json:"archivedAt,omitempty"`
	QuestionsOpen   int               `json:"questionsOpen,omitempty"`
	QuestionsTotal  int               `json:"questionsTotal,omitempty"`
}

// liveAck — короткий ответ upsert_live_card.
type liveAck struct {
	Key      string `json:"key"`
	LiveID   string `json:"liveId"`
	Progress int    `json:"progress"`
	State    string `json:"state"`
}

const ackNote = "Returns a short acknowledgement: key, title, status, tag names, fields, blockedByKeys, openBlockerKeys, links, subtask counts and question counts (questionsOpen/questionsTotal), archivedAt when archived (use get_ticket for the description)."

func (s *MCPServer) ack(id string) (any, error) {
	t, err := s.store.GetTicketCompact(id)
	if err != nil {
		return nil, err
	}
	if t == nil {
		return nil, fmt.Errorf("ticket not found")
	}
	a := ticketAck{
		Key:             t.DisplayKey(),
		Title:           t.Title,
		Status:          t.Status,
		Fields:          t.Fields,
		BlockedByKeys:   t.BlockedByKeys,
		OpenBlockerKeys: t.OpenBlockerKeys,
		Links:           t.Links,
		SubtasksDone:    t.SubtasksDone,
		SubtasksTotal:   t.SubtasksTotal,
		QuestionsOpen:   t.QuestionsOpen,
		QuestionsTotal:  t.QuestionsTotal,
		ArchivedAt:      t.ArchivedAt,
	}
	for _, l := range t.Labels {
		a.Labels = append(a.Labels, l.Name)
	}
	return a, nil
}

// archiveKeysMax caps the keys listed in an archive or restore answer.
const archiveKeysMax = 200

// changeArchive archives (archived=true) or restores the tickets given by keys and, when filter has a label or status, the tickets it matches.
// Live cards and tickets already in the wanted state are skipped; it returns the number changed and up to archiveKeysMax keys.
func (s *MCPServer) changeArchive(keys []string, filter models.TicketFilter, archived bool) (int, []string, error) {
	var picked []models.Ticket
	if len(keys) > 0 {
		ids, err := s.store.ResolveTicketIDs(keys)
		if err != nil {
			return 0, nil, err
		}
		listed, err := s.store.GetTicketsByIDs(ids, true)
		if err != nil {
			return 0, nil, err
		}
		picked = append(picked, listed...)
	}
	if filter.Label != "" || filter.Status != "" {
		filter.Compact = true
		matched, err := s.store.ListTickets(filter)
		if err != nil {
			return 0, nil, err
		}
		picked = append(picked, matched...)
	}

	seen := map[string]bool{}
	ids := []string{}
	shown := []string{}
	for _, t := range picked {
		isArchived := t.ArchivedAt != nil
		if seen[t.ID] || t.Kind == models.KindLive || isArchived == archived {
			continue
		}
		seen[t.ID] = true
		ids = append(ids, t.ID)
		if len(shown) < archiveKeysMax {
			shown = append(shown, t.DisplayKey())
		}
	}
	n, err := s.store.SetTicketsArchived(ids, archived)
	return n, shown, err
}

func (s *MCPServer) callTool(name string, args json.RawMessage) (any, error) {
	switch name {
	case "list_projects":
		var a struct {
			Status string `json:"status"`
		}
		json.Unmarshal(args, &a)
		return s.store.ListProjects(a.Status)

	case "get_project":
		var a struct {
			ID string `json:"id"`
		}
		json.Unmarshal(args, &a)
		p, err := s.store.GetProject(a.ID)
		if p == nil && err == nil {
			return nil, fmt.Errorf("project not found")
		}
		return p, err

	case "create_project":
		var a models.CreateProjectRequest
		json.Unmarshal(args, &a)
		return s.store.CreateProject(a)

	case "update_project":
		var a struct {
			ID string `json:"id"`
			models.UpdateProjectRequest
		}
		json.Unmarshal(args, &a)
		return s.store.UpdateProject(a.ID, a.UpdateProjectRequest)

	case "delete_project":
		var a struct {
			ID string `json:"id"`
		}
		json.Unmarshal(args, &a)
		return map[string]bool{"deleted": true}, s.store.DeleteProject(a.ID)

	case "list_teams":
		return s.store.ListTeams()

	case "get_team":
		var a struct {
			ID string `json:"id"`
		}
		json.Unmarshal(args, &a)
		t, err := s.store.GetTeam(a.ID)
		if t == nil && err == nil {
			return nil, fmt.Errorf("team not found")
		}
		return t, err

	case "create_team":
		var a models.CreateTeamRequest
		json.Unmarshal(args, &a)
		return s.store.CreateTeam(a)

	case "update_team":
		var a struct {
			ID string `json:"id"`
			models.UpdateTeamRequest
		}
		json.Unmarshal(args, &a)
		return s.store.UpdateTeam(a.ID, a.UpdateTeamRequest)

	case "delete_team":
		var a struct {
			ID string `json:"id"`
		}
		json.Unmarshal(args, &a)
		return map[string]bool{"deleted": true}, s.store.DeleteTeam(a.ID)

	case "list_tickets":
		var a models.TicketFilter
		json.Unmarshal(args, &a)
		return s.store.ListTickets(a)

	case "tag_overview":
		return s.tagOverview(args)

	case "tags_overview":
		return s.tagsOverview(args)

	case "ticket_sections":
		return s.ticketSections(args)

	case "get_ticket":
		var a struct {
			ticketRef
			Compact bool `json:"compact"`
		}
		json.Unmarshal(args, &a)
		id, err := s.resolve(a.ticketRef)
		if err != nil {
			return nil, err
		}
		if a.Compact {
			return s.store.GetTicketCompact(id)
		}
		t, err := s.store.GetTicket(id)
		if err == nil && t != nil {
			s.addImages(t)
		}
		return t, err

	case "get_tickets":
		var a struct {
			Keys    []string `json:"keys"`
			Compact bool     `json:"compact"`
		}
		json.Unmarshal(args, &a)
		if len(a.Keys) == 0 {
			return nil, fmt.Errorf("keys is required")
		}
		ids, err := s.store.ResolveTicketIDs(a.Keys)
		if err != nil {
			return nil, err
		}
		ts, err := s.store.GetTicketsByIDs(ids, a.Compact)
		for i := range ts {
			s.addImages(&ts[i])
		}
		return ts, err

	case "create_ticket":
		var a models.CreateTicketRequest
		json.Unmarshal(args, &a)
		blockers, err := s.store.ResolveTicketIDs(a.BlockedBy)
		if err != nil {
			return nil, err
		}
		a.BlockedBy = blockers
		t, err := s.store.CreateTicket(a)
		if err != nil {
			return nil, err
		}
		return s.ack(t.ID)

	case "update_ticket":
		var a struct {
			ticketRef
			models.UpdateTicketRequest
		}
		json.Unmarshal(args, &a)
		id, err := s.resolve(a.ticketRef)
		if err != nil {
			return nil, err
		}
		if a.BlockedBy != nil {
			if a.BlockedBy, err = s.store.ResolveTicketIDs(a.BlockedBy); err != nil {
				return nil, err
			}
		}
		if _, err := s.store.UpdateTicket(id, a.UpdateTicketRequest); err != nil {
			return nil, err
		}
		return s.ack(id)

	case "move_ticket":
		var a struct {
			ticketRef
			models.MoveTicketRequest
		}
		json.Unmarshal(args, &a)
		id, err := s.resolve(a.ticketRef)
		if err != nil {
			return nil, err
		}
		if _, err := s.store.MoveTicket(id, a.MoveTicketRequest); err != nil {
			return nil, err
		}
		return s.ack(id)

	case "delete_ticket":
		var a ticketRef
		json.Unmarshal(args, &a)
		id, err := s.resolve(a)
		if err != nil {
			return nil, err
		}
		return map[string]bool{"deleted": true}, s.store.DeleteTicket(id)

	case "archive_tickets":
		var a struct {
			Keys      []string `json:"keys"`
			Label     string   `json:"label"`
			Status    string   `json:"status"`
			ProjectID string   `json:"projectId"`
		}
		json.Unmarshal(args, &a)
		if len(a.Keys) == 0 && a.Label == "" && a.Status == "" {
			return nil, fmt.Errorf("give keys, label or status: archive_tickets never archives the whole board")
		}
		n, keys, err := s.changeArchive(a.Keys, models.TicketFilter{ProjectID: a.ProjectID, Label: a.Label, Status: a.Status}, true)
		return map[string]any{"archived": n, "keys": keys}, err

	case "unarchive_tickets":
		var a struct {
			Keys      []string `json:"keys"`
			Label     string   `json:"label"`
			ProjectID string   `json:"projectId"`
		}
		json.Unmarshal(args, &a)
		if len(a.Keys) == 0 && a.Label == "" {
			return nil, fmt.Errorf("give keys or label: unarchive_tickets needs a selection")
		}
		n, keys, err := s.changeArchive(a.Keys, models.TicketFilter{ProjectID: a.ProjectID, Label: a.Label, Archived: "only"}, false)
		return map[string]any{"unarchived": n, "keys": keys}, err

	case "attach_image":
		var a struct {
			ticketRef
			Path string `json:"path"`
			Alt  string `json:"alt"`
		}
		json.Unmarshal(args, &a)
		if !filepath.IsAbs(a.Path) {
			return nil, fmt.Errorf("path must be an absolute path of a local image file")
		}
		id, err := s.resolve(a.ticketRef)
		if err != nil {
			return nil, err
		}
		dir, err := s.store.MediaDir()
		if err != nil {
			return nil, err
		}
		name, err := media.SaveFile(dir, id, a.Path)
		if err != nil {
			return nil, err
		}
		if err := s.store.AppendToTicket(id, media.Markdown(name, a.Alt)); err != nil {
			return nil, err
		}
		return s.ack(id)

	case "append_to_ticket":
		var a struct {
			ticketRef
			Text string `json:"text"`
		}
		json.Unmarshal(args, &a)
		if a.Text == "" {
			return nil, fmt.Errorf("text is required")
		}
		id, err := s.resolve(a.ticketRef)
		if err != nil {
			return nil, err
		}
		if err := s.store.AppendToTicket(id, a.Text); err != nil {
			return nil, err
		}
		return s.ack(id)

	case "set_ticket_fields":
		var a struct {
			ticketRef
			Fields map[string]string `json:"fields"`
		}
		json.Unmarshal(args, &a)
		if len(a.Fields) == 0 {
			return nil, fmt.Errorf("fields is required")
		}
		id, err := s.resolve(a.ticketRef)
		if err != nil {
			return nil, err
		}
		if err := s.store.SetTicketFields(id, a.Fields); err != nil {
			return nil, err
		}
		return s.ack(id)

	case "add_dependency", "remove_dependency":
		var a struct {
			ticketRef
			BlockedBy string `json:"blockedBy"`
		}
		json.Unmarshal(args, &a)
		id, err := s.resolve(a.ticketRef)
		if err != nil {
			return nil, err
		}
		blockerID, err := s.store.ResolveTicketID(a.BlockedBy)
		if err != nil {
			return nil, err
		}
		if name == "add_dependency" {
			err = s.store.AddDependency(id, blockerID)
		} else {
			err = s.store.RemoveDependency(id, blockerID)
		}
		if err != nil {
			return nil, err
		}
		return s.ack(id)

	case "add_link", "remove_link":
		var a struct {
			ticketRef
			Target string `json:"target"`
			Type   string `json:"type"`
		}
		json.Unmarshal(args, &a)
		id, err := s.resolve(a.ticketRef)
		if err != nil {
			return nil, err
		}
		targetID, err := s.store.ResolveTicketID(a.Target)
		if err != nil {
			return nil, err
		}
		if name == "add_link" {
			err = s.store.AddLink(id, targetID, a.Type)
		} else {
			err = s.store.RemoveLink(id, targetID, a.Type)
		}
		if err != nil {
			return nil, err
		}
		return s.ack(id)

	case "get_board":
		var a models.TicketFilter
		json.Unmarshal(args, &a)
		return s.store.GetBoard(a)

	case "list_labels":
		var a struct {
			Archived string `json:"archived"`
		}
		json.Unmarshal(args, &a)
		return s.store.ListLabels(a.Archived)

	case "create_label":
		var a models.CreateLabelRequest
		json.Unmarshal(args, &a)
		return s.store.CreateLabel(a)

	case "add_label":
		var a struct {
			ticketRef
			Label string `json:"label"`
		}
		json.Unmarshal(args, &a)
		id, err := s.resolve(a.ticketRef)
		if err != nil {
			return nil, err
		}
		if _, err := s.store.AddLabelToTicket(id, a.Label); err != nil {
			return nil, err
		}
		return s.ack(id)

	case "remove_label":
		var a struct {
			ticketRef
			Label string `json:"label"`
		}
		json.Unmarshal(args, &a)
		id, err := s.resolve(a.ticketRef)
		if err != nil {
			return nil, err
		}
		if _, err := s.store.RemoveLabelFromTicket(id, a.Label); err != nil {
			return nil, err
		}
		return s.ack(id)

	case "create_subtask":
		var a struct {
			ticketRef
			Title string `json:"title"`
		}
		json.Unmarshal(args, &a)
		if a.Title == "" {
			return nil, fmt.Errorf("ticketId (or key) and title are required")
		}
		id, err := s.resolve(a.ticketRef)
		if err != nil {
			return nil, err
		}
		return s.store.AddSubtask(id, models.CreateSubtaskRequest{Title: a.Title})

	case "batch_create_subtasks":
		var a struct {
			ticketRef
			Subtasks []struct {
				Title string `json:"title"`
			} `json:"subtasks"`
		}
		json.Unmarshal(args, &a)
		if len(a.Subtasks) == 0 {
			return nil, fmt.Errorf("ticketId (or key) and at least one subtask are required")
		}
		ticketID, err := s.resolve(a.ticketRef)
		if err != nil {
			return nil, err
		}
		type createdSubtask struct {
			ID    string `json:"id"`
			Title string `json:"title"`
		}
		var created []createdSubtask
		for _, sub := range a.Subtasks {
			st, err := s.store.AddSubtask(ticketID, models.CreateSubtaskRequest{Title: sub.Title})
			if err != nil {
				return nil, fmt.Errorf("creating subtask %q: %w", sub.Title, err)
			}
			created = append(created, createdSubtask{ID: st.ID, Title: st.Title})
		}
		return created, nil

	case "delete_subtask":
		var a struct {
			ID string `json:"id"`
		}
		json.Unmarshal(args, &a)
		return map[string]bool{"deleted": true}, s.store.DeleteSubtask(a.ID)

	case "toggle_subtask":
		var a struct {
			ID string `json:"id"`
		}
		json.Unmarshal(args, &a)
		return s.store.ToggleSubtask(a.ID)

	case "list_subtasks":
		var a ticketRef
		json.Unmarshal(args, &a)
		id, err := s.resolve(a)
		if err != nil {
			return nil, err
		}
		return s.store.ListSubtasks(id)

	case "update_subtask":
		var a struct {
			ID    string `json:"id"`
			Title string `json:"title"`
		}
		json.Unmarshal(args, &a)
		if a.ID == "" || strings.TrimSpace(a.Title) == "" {
			return nil, fmt.Errorf("id and title are required")
		}
		return s.store.UpdateSubtaskTitle(a.ID, a.Title)

	case "set_subtask_completed":
		var a struct {
			ID        string `json:"id"`
			Completed *bool  `json:"completed"`
		}
		json.Unmarshal(args, &a)
		if a.ID == "" || a.Completed == nil {
			return nil, fmt.Errorf("id and completed (true or false) are required")
		}
		return s.store.SetSubtaskCompleted(a.ID, *a.Completed)

	case "add_comment":
		var a struct {
			ticketRef
			Body   string `json:"body"`
			Author string `json:"author"`
		}
		json.Unmarshal(args, &a)
		if strings.TrimSpace(a.Body) == "" {
			return nil, fmt.Errorf("ticketId (or key) and body are required")
		}
		id, err := s.resolve(a.ticketRef)
		if err != nil {
			return nil, err
		}
		author := strings.TrimSpace(a.Author)
		if author == "" {
			author = db.DefaultAgentName
		}
		return s.store.AddComment(id, models.CreateCommentRequest{Author: author, Body: a.Body})

	case "add_question":
		var a struct {
			ticketRef
			Text string `json:"text"`
		}
		json.Unmarshal(args, &a)
		if strings.TrimSpace(a.Text) == "" {
			return nil, fmt.Errorf("ticketId (or key) and text are required")
		}
		id, err := s.resolve(a.ticketRef)
		if err != nil {
			return nil, err
		}
		return s.store.AddQuestion(id, models.CreateQuestionRequest{Text: a.Text})

	case "batch_add_questions":
		var a struct {
			ticketRef
			Questions []string `json:"questions"`
		}
		json.Unmarshal(args, &a)
		if len(a.Questions) == 0 {
			return nil, fmt.Errorf("ticketId (or key) and at least one question are required")
		}
		ticketID, err := s.resolve(a.ticketRef)
		if err != nil {
			return nil, err
		}
		type createdQuestion struct {
			ID   string `json:"id"`
			Text string `json:"text"`
		}
		var created []createdQuestion
		for _, text := range a.Questions {
			if strings.TrimSpace(text) == "" {
				continue
			}
			q, err := s.store.AddQuestion(ticketID, models.CreateQuestionRequest{Text: text})
			if err != nil {
				return nil, fmt.Errorf("adding question %q: %w", text, err)
			}
			created = append(created, createdQuestion{ID: q.ID, Text: q.Text})
		}
		return created, nil

	case "answer_question":
		var a struct {
			ID     string `json:"id"`
			Answer string `json:"answer"`
		}
		json.Unmarshal(args, &a)
		if a.ID == "" {
			return nil, fmt.Errorf("id is required")
		}
		return s.store.AnswerQuestion(a.ID, a.Answer)

	case "delete_question":
		var a struct {
			ID string `json:"id"`
		}
		json.Unmarshal(args, &a)
		return map[string]bool{"deleted": true}, s.store.DeleteQuestion(a.ID)

	case "upsert_live_card":
		var a models.UpsertLiveRequest
		json.Unmarshal(args, &a)
		t, err := s.store.UpsertLiveCard(a)
		if err != nil {
			return nil, err
		}
		return liveAck{Key: t.DisplayKey(), LiveID: t.LiveID, Progress: t.Progress, State: t.LiveState}, nil

	case "remove_live_card":
		var a struct {
			ProjectID string `json:"projectId"`
			LiveID    string `json:"liveId"`
		}
		json.Unmarshal(args, &a)
		if a.ProjectID == "" || a.LiveID == "" {
			return nil, fmt.Errorf("projectId and liveId are required")
		}
		deleted, err := s.store.RemoveLiveCard(a.ProjectID, a.LiveID)
		return map[string]bool{"deleted": deleted}, err

	default:
		return nil, fmt.Errorf("unknown tool: %s", name)
	}
}

func (s *MCPServer) toolDefinitions() []toolDef {
	return []toolDef{
		// --- Projects (top-level grouping) ---
		{
			Name:        "list_projects",
			Description: "List all projects with optional status filter. Projects are the top-level grouping — use them like epics or initiatives to organize related work.",
			InputSchema: jsonSchema{
				Type: "object",
				Properties: map[string]schemaProp{
					"status": {Type: "string", Description: "Filter by status", Enum: []string{"active", "archived"}},
				},
			},
		},
		{
			Name:        "get_project",
			Description: "Get detailed project information by ID",
			InputSchema: jsonSchema{
				Type:       "object",
				Properties: map[string]schemaProp{"id": {Type: "string", Description: "Project ID"}},
				Required:   []string{"id"},
			},
		},
		{
			Name: "create_project",
			Description: "Create a new project. Projects are the top-level organizational unit (like epics/initiatives). " +
				"Create a new project for each distinct body of work instead of creating umbrella tickets. " +
				"Hierarchy: Project → Ticket → Subtask. Never create 'epic' or 'umbrella' tickets — use a project for that. " +
				"Use the description field to capture the project's goals, scope, and any high-level context.",
			InputSchema: jsonSchema{
				Type: "object",
				Properties: map[string]schemaProp{
					"name":        {Type: "string", Description: "Project name"},
					"prefix":      {Type: "string", Description: "Short prefix for ticket keys (e.g. AUTH)"},
					"description": {Type: "string", Description: "Project description — goals, scope, context, and any high-level details about this body of work"},
					"icon":        {Type: "string", Description: "Emoji icon"},
					"color":       {Type: "string", Description: "Hex color code"},
				},
				Required: []string{"name", "prefix"},
			},
		},
		{
			Name:        "update_project",
			Description: "Update project properties",
			InputSchema: jsonSchema{
				Type: "object",
				Properties: map[string]schemaProp{
					"id":          {Type: "string", Description: "Project ID"},
					"name":        {Type: "string", Description: "Project name"},
					"prefix":      {Type: "string", Description: "Short prefix"},
					"description": {Type: "string", Description: "Project description — goals, scope, context"},
					"icon":        {Type: "string", Description: "Emoji icon"},
					"color":       {Type: "string", Description: "Hex color"},
					"status":      {Type: "string", Description: "Status", Enum: []string{"active", "archived"}},
				},
				Required: []string{"id"},
			},
		},
		{
			Name:        "delete_project",
			Description: "Delete a project and all its tickets",
			InputSchema: jsonSchema{
				Type:       "object",
				Properties: map[string]schemaProp{"id": {Type: "string", Description: "Project ID"}},
				Required:   []string{"id"},
			},
		},
		// --- Teams ---
		{
			Name:        "list_teams",
			Description: "List all teams",
			InputSchema: jsonSchema{Type: "object"},
		},
		{
			Name:        "get_team",
			Description: "Get detailed team information by ID",
			InputSchema: jsonSchema{
				Type:       "object",
				Properties: map[string]schemaProp{"id": {Type: "string", Description: "Team ID"}},
				Required:   []string{"id"},
			},
		},
		{
			Name:        "create_team",
			Description: "Create a new team",
			InputSchema: jsonSchema{
				Type: "object",
				Properties: map[string]schemaProp{
					"name":  {Type: "string", Description: "Team name"},
					"color": {Type: "string", Description: "Hex color"},
				},
				Required: []string{"name"},
			},
		},
		{
			Name:        "update_team",
			Description: "Update team properties",
			InputSchema: jsonSchema{
				Type: "object",
				Properties: map[string]schemaProp{
					"id":    {Type: "string", Description: "Team ID"},
					"name":  {Type: "string", Description: "Team name"},
					"color": {Type: "string", Description: "Hex color"},
				},
				Required: []string{"id"},
			},
		},
		{
			Name:        "delete_team",
			Description: "Delete a team",
			InputSchema: jsonSchema{
				Type:       "object",
				Properties: map[string]schemaProp{"id": {Type: "string", Description: "Team ID"}},
				Required:   []string{"id"},
			},
		},
		// --- Labels (tags for grouping tickets into sections, e.g. "wave 1") ---
		{
			Name:        "list_labels",
			Description: "List all tags (labels). A tag names the system or area of the project a ticket belongs to (e.g. W07:Weapons); tickets are grouped and filtered by it. Archived tickets are hidden unless archived=include or archived=only (a tag whose tickets are all archived is hidden too).",
			InputSchema: jsonSchema{Type: "object", Properties: map[string]schemaProp{"archived": archivedProp}},
		},
		{
			Name:        "create_label",
			Description: "Create a tag. If a tag with this name already exists, the existing tag is returned.",
			InputSchema: jsonSchema{
				Type: "object",
				Properties: map[string]schemaProp{
					"name":  {Type: "string", Description: "Tag name: the system or area the tickets belong to, e.g. \"W07:Weapons\""},
					"color": {Type: "string", Description: "Hex color, e.g. #3B82F6 (optional)"},
				},
				Required: []string{"name"},
			},
		},
		{
			Name:        "add_label",
			Description: "Attach a tag to a ticket without removing its other tags. The tag is looked up by ID or name (case-insensitive) and created if it does not exist. " + ackNote,
			InputSchema: jsonSchema{
				Type: "object",
				Properties: ticketProps(map[string]schemaProp{
					"ticketId": {Type: "string", Description: "Ticket ID or key (alternative to id / key)"},
					"label":    {Type: "string", Description: "Tag name or tag ID"},
				}),
				Required: []string{"label"},
			},
		},
		{
			Name:        "remove_label",
			Description: "Detach a tag from a ticket. The tag itself is kept. " + ackNote,
			InputSchema: jsonSchema{
				Type: "object",
				Properties: ticketProps(map[string]schemaProp{
					"ticketId": {Type: "string", Description: "Ticket ID or key (alternative to id / key)"},
					"label":    {Type: "string", Description: "Tag name or tag ID"},
				}),
				Required: []string{"label"},
			},
		},
		// --- Tickets (tasks within a project) ---
		{
			Name: "list_tickets",
			Description: "List tickets with full data (description, subtasks, questions, fields, links): can be very large. For a short view of one tag use tag_overview; for one section (task text, questions, fields) use ticket_sections. " +
				"Filter label = a tag name (e.g. W01:Lamps); search does NOT look at tags, it matches key, title and description only. " +
				"Filters: project, team, status, priority, tag, text search, custom field and readiness. Archived tickets are hidden unless archived=include or archived=only. " +
				"Each ticket shows blockedBy (IDs), blockedByKeys (e.g. \"UE-80\"), openBlockers (count of blockers not closed, i.e. neither done nor cancelled) and openBlockerKeys. " +
				"Each ticket also shows links (compact: key and type; for duplicates direction \"out\" = this ticket duplicates the key, \"in\" = the key duplicates this ticket). " +
				"Use compact=true to save tokens: no description, subtasks and questions only as counts (subtasksDone/subtasksTotal, questionsOpen/questionsTotal).",
			InputSchema: jsonSchema{
				Type: "object",
				Properties: map[string]schemaProp{
					"projectId":   {Type: "string", Description: "Filter by project ID or project prefix (e.g. UE)"},
					"teamId":      {Type: "string", Description: "Filter by team ID"},
					"status":      {Type: "string", Description: "Filter by status", Enum: models.TicketStatuses},
					"priority":    {Type: "string", Description: "Filter by priority", Enum: []string{"urgent", "high", "medium", "low"}},
					"label":       {Type: "string", Description: "Filter by tag name or ID, e.g. W01:Lamps (use this, not search, for tags)"},
					"search":      {Type: "string", Description: "Case-insensitive substring over key, title and description (not tags)"},
					"field":       {Type: "string", Description: "Custom field filter: \"name=value\" (value compared case-insensitively) or \"name\" (field is present)"},
					"unblocked":   {Type: "boolean", Description: "If true, only tickets whose blockers are all closed (done or cancelled), or that have none"},
					"compact":     {Type: "boolean", Description: "If true, omit description and return subtasks and questions only as counts (default false)"},
					"includeLive": {Type: "boolean", Description: "If true, also return live progress cards (kind=live, made by upsert_live_card); hidden by default"},
					"archived":    archivedProp,
				},
			},
		},
		{
			Name:        "tag_overview",
			Description: "ONE tag (e.g. W01:Lamps): counts by status and one line per ticket (key, status, title cut to 100 chars). Done and cancelled tickets are left out of the lines unless includeClosed=true; counts always cover all. Archived tickets are hidden unless archived=include or archived=only. Small output: use this to see what is left in a cluster.",
			InputSchema: jsonSchema{
				Type: "object",
				Properties: map[string]schemaProp{
					"label":         {Type: "string", Description: "Tag name, e.g. W01:Lamps"},
					"archived":      archivedProp,
					"includeClosed": {Type: "boolean", Description: "If true, also list done and cancelled tickets (default false)"},
				},
				Required: []string{"label"},
			},
		},
		{
			Name:        "tags_overview",
			Description: "ALL tags starting with a prefix (e.g. W01:) in ONE call: the same as tag_overview for each tag. A ticket with several matching tags appears under each. Prefix is required; the whole board is never returned. Archived tickets are hidden unless archived=include or archived=only.",
			InputSchema: jsonSchema{
				Type: "object",
				Properties: map[string]schemaProp{
					"prefix":        {Type: "string", Description: "Tag name prefix, e.g. W01:"},
					"archived":      archivedProp,
					"includeClosed": {Type: "boolean", Description: "If true, also list done and cancelled tickets (default false)"},
				},
				Required: []string{"prefix"},
			},
		},
		{
			Name:        "ticket_sections",
			Description: "ONE section of many tickets, paged. section=task: text under the '# Задача' heading of the description; section=questions: question and answer list; section=fields: custom fields. Select tickets by label (tag) and optional status, or by keys. Tickets without that section are skipped. Long values are cut to maxChars (default 1500, see truncated). Default limit 20, max 100; total = tickets that have the section; use offset for the next page.",
			InputSchema: jsonSchema{
				Type: "object",
				Properties: map[string]schemaProp{
					"section":  {Type: "string", Description: "What to return", Enum: []string{"task", "questions", "fields"}},
					"label":    {Type: "string", Description: "Tag name, e.g. W01:Lamps (required unless keys is given)"},
					"status":   {Type: "string", Description: "Filter by status (optional, with label)", Enum: models.TicketStatuses},
					"keys":     {Type: "array", Description: "Ticket keys such as UE-846; used instead of label", Items: &jsonSchema{Type: "string"}},
					"offset":   {Type: "integer", Description: "Skip this many tickets (paging, default 0)"},
					"limit":    {Type: "integer", Description: "Tickets per page (default 20, max 100)"},
					"maxChars": {Type: "integer", Description: "Cut each text value to this many characters (default 1500)"},
				},
				Required: []string{"section"},
			},
		},
		{
			Name:        "get_ticket",
			Description: "Get detailed ticket information including subtasks, questions with answers, comments (author and text), labels, custom fields, dependencies and links.Accepts the ticket ID or its key (e.g. UE-71). Archived tickets are returned too (field archivedAt). Images linked from the description are listed in the field images (url and absolute file path to open; missing=true when the file was removed from the media folder; not in compact mode).",
			InputSchema: jsonSchema{
				Type: "object",
				Properties: ticketProps(map[string]schemaProp{
					"compact": {Type: "boolean", Description: "If true, omit description and return subtasks and questions only as counts (default false)"},
				}),
			},
		},
		{
			Name:        "get_tickets",
			Description: "Get several tickets at once by key (e.g. UE-71) or ID, returned in the given order. Fails if any of them does not exist. Archived tickets are returned too (field archivedAt). Images linked from the description are listed in the field images (url and absolute file path to open; missing=true when the file was removed from the media folder; not in compact mode).",
			InputSchema: jsonSchema{
				Type: "object",
				Properties: map[string]schemaProp{
					"keys":    {Type: "array", Description: "Ticket keys such as UE-71 (case-insensitive) or ticket IDs", Items: &jsonSchema{Type: "string"}},
					"compact": {Type: "boolean", Description: "If true, omit description and return subtasks and questions only as counts (default false)"},
				},
				Required: []string{"keys"},
			},
		},
		{
			Name: "create_ticket",
			Description: "Create a ticket (task) within a project. Tickets are concrete, actionable units of work. " +
				"Do NOT create 'epic' or 'umbrella' tickets — use create_project for that level of grouping. " +
				"Use create_subtask or batch_create_subtasks to break tickets into steps. " +
				"Hierarchy: Project → Ticket → Subtask. " +
				"Create a ticket only when the user asked for it or agreed to your proposal. " +
				"A ticket is a short brief, not a history: a plain title, the task under a top-level '# Задача' heading (ticket_sections reads it), then only what helps to start. " + ackNote,
			InputSchema: jsonSchema{
				Type: "object",
				Properties: map[string]schemaProp{
					"projectId":   {Type: "string", Description: "Project ID or project prefix (e.g. UE)"},
					"title":       {Type: "string", Description: "Ticket title: one plain phrase a person outside the project understands; no code names, ticket numbers or bracket marks"},
					"description": {Type: "string", Description: "Short brief in Markdown (about one screen): the task under a top-level '# Задача' heading, then optional sections with starting points, documents and the outline of a new thing"},
					"status":      {Type: "string", Description: "Initial status", Enum: models.TicketStatuses},
					"priority":    {Type: "string", Description: "Priority: a bug is urgent when the product cannot be used and high when a function is broken; a feature is medium; polish and wishes are low", Enum: []string{"urgent", "high", "medium", "low"}},
					"teamId":      {Type: "string", Description: "Team ID"},
					"dueDate":     {Type: "string", Description: "Due date (YYYY-MM-DD)"},
					"labels":      {Type: "array", Description: "Tag names (created automatically if new). Replaces existing tags on update.", Items: &jsonSchema{Type: "string"}},
					"blockedBy":   {Type: "array", Description: "Keys (e.g. UE-80) or IDs of tickets that block this one", Items: &jsonSchema{Type: "string"}},
				},
				Required: []string{"projectId", "title"},
			},
		},
		{
			Name:        "update_ticket",
			Description: "Update ticket properties. Accepts the ticket ID or its key (e.g. UE-71). blockedBy, if given, replaces all dependencies (prefer add_dependency / remove_dependency). " + ackNote,
			InputSchema: jsonSchema{
				Type: "object",
				Properties: ticketProps(map[string]schemaProp{
					"title":       {Type: "string", Description: "Ticket title"},
					"description": {Type: "string", Description: "Description (replaces the whole text; use append_to_ticket to add to it)"},
					"status":      {Type: "string", Description: "Status", Enum: models.TicketStatuses},
					"priority":    {Type: "string", Description: "Priority", Enum: []string{"urgent", "high", "medium", "low"}},
					"teamId":      {Type: "string", Description: "Team ID"},
					"dueDate":     {Type: "string", Description: "Due date (YYYY-MM-DD)"},
					"labels":      {Type: "array", Description: "Tag names (created automatically if new). Replaces existing tags on update.", Items: &jsonSchema{Type: "string"}},
					"blockedBy":   {Type: "array", Description: "Keys or IDs of blocking tickets; replaces existing dependencies", Items: &jsonSchema{Type: "string"}},
				}),
			},
		},
		{
			Name:        "move_ticket",
			Description: "Move ticket to a different status column. Accepts the ticket ID or its key (e.g. UE-71). " + ackNote,
			InputSchema: jsonSchema{
				Type: "object",
				Properties: ticketProps(map[string]schemaProp{
					"status": {Type: "string", Description: "Target status", Enum: models.TicketStatuses},
				}),
				Required: []string{"status"},
			},
		},
		{
			Name:        "delete_ticket",
			Description: "Delete a ticket. Accepts the ticket ID or its key (e.g. UE-71).",
			InputSchema: jsonSchema{
				Type:       "object",
				Properties: ticketProps(nil),
			},
		},
		{
			Name: "archive_tickets",
			Description: "Archive tickets: hidden from list_tickets, get_board and the tag views unless archived=include or archived=only; get_ticket still returns them. " +
				"Give keys (ticket keys such as UE-71) and/or label or status: every ACTIVE ticket matching the label or status (within projectId, if given) is archived too. Live cards are skipped. " +
				"Refused without keys, label or status. Returns {archived: count, keys}.",
			InputSchema: jsonSchema{
				Type: "object",
				Properties: map[string]schemaProp{
					"keys":      {Type: "array", Description: "Ticket keys such as UE-71, or ticket IDs", Items: &jsonSchema{Type: "string"}},
					"label":     {Type: "string", Description: "Tag name or ID: archive its active tickets"},
					"status":    {Type: "string", Description: "Status: archive the active tickets in this status", Enum: models.TicketStatuses},
					"projectId": {Type: "string", Description: "Project ID or prefix; narrows label or status"},
				},
			},
		},
		{
			Name:        "unarchive_tickets",
			Description: "Restore archived tickets to the board: give keys and/or label; every ARCHIVED ticket with that label (within projectId, if given) is restored too. Refused without keys or label. Returns {unarchived: count, keys}.",
			InputSchema: jsonSchema{
				Type: "object",
				Properties: map[string]schemaProp{
					"keys":      {Type: "array", Description: "Ticket keys such as UE-71, or ticket IDs", Items: &jsonSchema{Type: "string"}},
					"label":     {Type: "string", Description: "Tag name or ID: restore its archived tickets"},
					"projectId": {Type: "string", Description: "Project ID or prefix; narrows label"},
				},
			},
		},
		{
			Name: "append_to_ticket",
			Description: "Append text to the ticket description atomically in a single SQL statement (no read-modify-write race): the text is added after a blank line. " +
				"Prefer this over update_ticket when only adding notes. " + ackNote,
			InputSchema: jsonSchema{
				Type: "object",
				Properties: ticketProps(map[string]schemaProp{
					"text": {Type: "string", Description: "Text to append"},
				}),
				Required: []string{"text"},
			},
		},
		{
			Name: "attach_image",
			Description: "Attach a local image file (png, jpeg, gif or webp, up to 20 MB) to a ticket: the file is copied into the taskboard media folder (still images are stored as WebP) and a Markdown image link is appended to the description. " +
				"get_ticket lists the images of a ticket in the field images, each with the absolute file path to open. " + ackNote,
			InputSchema: jsonSchema{
				Type: "object",
				Properties: ticketProps(map[string]schemaProp{
					"path": {Type: "string", Description: "Absolute path of the local image file"},
					"alt":  {Type: "string", Description: "Optional alt text of the image (default: image)"},
				}),
				Required: []string{"path"},
			},
		},
		{
			Name: "set_ticket_fields",
			Description: "Set custom key/value fields on a ticket; use them only when the rules of the project name a field. Field names are case-insensitive (stored lowercase). " +
				"An empty value deletes the field. Other fields are left untouched. " + ackNote,
			InputSchema: jsonSchema{
				Type: "object",
				Properties: ticketProps(map[string]schemaProp{
					"fields": {Type: "object", Description: "Map of field name to value, e.g. {\"class\": \"core\", \"stage\": \"3\"}; \"\" deletes the field", AdditionalProperties: &schemaProp{Type: "string"}},
				}),
				Required: []string{"fields"},
			},
		},
		{
			Name: "add_dependency",
			Description: "Make a ticket blocked by another one. Both are given by ID or key (e.g. UE-80). Self-dependencies and dependency cycles are rejected. " +
				ackNote,
			InputSchema: jsonSchema{
				Type: "object",
				Properties: ticketProps(map[string]schemaProp{
					"blockedBy": {Type: "string", Description: "ID or key of the ticket that blocks this one"},
				}),
				Required: []string{"blockedBy"},
			},
		},
		{
			Name:        "remove_dependency",
			Description: "Remove a dependency: the ticket is no longer blocked by the given ticket. Both are given by ID or key. " + ackNote,
			InputSchema: jsonSchema{
				Type: "object",
				Properties: ticketProps(map[string]schemaProp{
					"blockedBy": {Type: "string", Description: "ID or key of the blocking ticket to remove"},
				}),
				Required: []string{"blockedBy"},
			},
		},
		{
			Name: "add_link",
			Description: "Link a ticket to another one. type relates_to is symmetric (A relates to B is the same as B relates to A). " +
				"type duplicates is directed: the ticket given by id/key duplicates the target, so the target shows \"duplicated by\" and the ticket shows \"duplicate of\". " +
				"Both are given by ID or key (e.g. UE-80). A ticket cannot link to itself; adding an existing link does nothing. " + ackNote,
			InputSchema: jsonSchema{
				Type: "object",
				Properties: ticketProps(map[string]schemaProp{
					"target": {Type: "string", Description: "ID or key of the other ticket"},
					"type":   {Type: "string", Description: "Link type: relates_to or duplicates", Enum: models.LinkTypes},
				}),
				Required: []string{"target", "type"},
			},
		},
		{
			Name: "remove_link",
			Description: "Remove a link between two tickets of the given type. For duplicates the ticket given by id/key must be the duplicate and the target the original, as in add_link. " +
				"Both are given by ID or key. " + ackNote,
			InputSchema: jsonSchema{
				Type: "object",
				Properties: ticketProps(map[string]schemaProp{
					"target": {Type: "string", Description: "ID or key of the other ticket"},
					"type":   {Type: "string", Description: "Link type: relates_to or duplicates", Enum: models.LinkTypes},
				}),
				Required: []string{"target", "type"},
			},
		},
		// --- Board ---
		{
			Name: "get_board",
			Description: "WHOLE board in status columns, very large (hundreds of tickets, tens of thousands of characters even with compact=true). " +
				"Use it only for the full picture. To see one tag (cluster, wave) call tag_overview; for several tags tags_overview; for one section of many tickets ticket_sections. " +
				"Filter label here means a tag; search does NOT look at tags (it matches key, title and description only). Archived tickets are hidden unless archived=include or archived=only.",
			InputSchema: jsonSchema{
				Type: "object",
				Properties: map[string]schemaProp{
					"projectId":   {Type: "string", Description: "Filter by project ID or project prefix, e.g. UE (optional)"},
					"label":       {Type: "string", Description: "Show only tickets with this tag name or ID (optional)"},
					"search":      {Type: "string", Description: "Case-insensitive substring over key, title and description (optional)"},
					"field":       {Type: "string", Description: "Custom field filter: \"name=value\" or \"name\" (optional)"},
					"unblocked":   {Type: "boolean", Description: "If true, only tickets whose blockers are all closed (done or cancelled) (default false)"},
					"compact":     {Type: "boolean", Description: "If true, omit description and return subtasks and questions only as counts (default false)"},
					"includeLive": {Type: "boolean", Description: "If true, also return live progress cards (kind=live); hidden by default"},
					"archived":    archivedProp,
				},
			},
		},
		// --- Subtasks (steps within a ticket) ---
		{
			Name: "create_subtask",
			Description: "Create a subtask (checklist item) on a ticket. Subtasks break a ticket into verifiable steps. " +
				"Hierarchy: Project → Ticket → Subtask. Use batch_create_subtasks when adding multiple subtasks at once.",
			InputSchema: jsonSchema{
				Type: "object",
				Properties: ticketProps(map[string]schemaProp{
					"ticketId": {Type: "string", Description: "Parent ticket ID or key (alternative to id / key)"},
					"title":    {Type: "string", Description: "Subtask description"},
				}),
				Required: []string{"title"},
			},
		},
		{
			Name: "batch_create_subtasks",
			Description: "Create multiple subtasks on a ticket at once. More efficient than calling create_subtask repeatedly. " +
				"Use this when breaking a ticket into its implementation steps.",
			InputSchema: jsonSchema{
				Type: "object",
				Properties: ticketProps(map[string]schemaProp{
					"ticketId": {Type: "string", Description: "Parent ticket ID or key (alternative to id / key)"},
					"subtasks": {Type: "array", Description: "Array of subtask objects, each with a 'title' field", Items: &jsonSchema{
						Type: "object",
						Properties: map[string]schemaProp{
							"title": {Type: "string", Description: "Subtask description"},
						},
						Required: []string{"title"},
					}},
				}),
				Required: []string{"subtasks"},
			},
		},
		{
			Name:        "list_subtasks",
			Description: "List the subtasks (checklist items) of a ticket in their order: id, title, completed. Use the ids with set_subtask_completed or delete_subtask.",
			InputSchema: jsonSchema{
				Type:       "object",
				Properties: ticketProps(map[string]schemaProp{}),
			},
		},
		{
			Name:        "update_subtask",
			Description: "Rename a subtask (its title text). Use the id from list_subtasks or get_ticket.",
			InputSchema: jsonSchema{
				Type: "object",
				Properties: map[string]schemaProp{
					"id":    {Type: "string", Description: "Subtask ID (from list_subtasks or get_ticket)"},
					"title": {Type: "string", Description: "New subtask text"},
				},
				Required: []string{"id", "title"},
			},
		},
		{
			Name:        "set_subtask_completed",
			Description: "Mark a subtask as done (completed=true) or remove the mark (completed=false). Safe to repeat, unlike toggle_subtask.",
			InputSchema: jsonSchema{
				Type: "object",
				Properties: map[string]schemaProp{
					"id":        {Type: "string", Description: "Subtask ID (from list_subtasks or get_ticket)"},
					"completed": {Type: "boolean", Description: "true = checked, false = unchecked"},
				},
				Required: []string{"id", "completed"},
			},
		},
		{
			Name:        "toggle_subtask",
			Description: "Toggle subtask completion status. Prefer set_subtask_completed when the desired state is known.",
			InputSchema: jsonSchema{
				Type:       "object",
				Properties: map[string]schemaProp{"id": {Type: "string", Description: "Subtask ID"}},
				Required:   []string{"id"},
			},
		},
		{
			Name:        "delete_subtask",
			Description: "Delete a subtask from a ticket",
			InputSchema: jsonSchema{
				Type:       "object",
				Properties: map[string]schemaProp{"id": {Type: "string", Description: "Subtask ID"}},
				Required:   []string{"id"},
			},
		},
		// --- Questions (for the user to answer in the web UI) ---
		{
			Name:        "add_question",
			Description: "Add a question for the user to a ticket; the user answers it in the web UI and get_ticket then returns the answer.",
			InputSchema: jsonSchema{
				Type: "object",
				Properties: ticketProps(map[string]schemaProp{
					"ticketId": {Type: "string", Description: "Ticket ID or key (alternative to id / key)"},
					"text":     {Type: "string", Description: "Question text"},
				}),
				Required: []string{"text"},
			},
		},
		{
			Name:        "add_comment",
			Description: "Add a comment to a ticket, visible in the web UI with its author and time. get_ticket returns the comments in field comments (author, body). The author defaults to \"Агент\".",
			InputSchema: jsonSchema{
				Type: "object",
				Properties: ticketProps(map[string]schemaProp{
					"ticketId": {Type: "string", Description: "Ticket ID or key (alternative to id / key)"},
					"body":     {Type: "string", Description: "Comment text (Markdown)"},
					"author":   {Type: "string", Description: "Author name shown on the comment; default \"Агент\""},
				}),
				Required: []string{"body"},
			},
		},
		{
			Name:        "batch_add_questions",
			Description: "Add several questions for the user to a ticket at once; more efficient than calling add_question repeatedly.",
			InputSchema: jsonSchema{
				Type: "object",
				Properties: ticketProps(map[string]schemaProp{
					"ticketId":  {Type: "string", Description: "Ticket ID or key (alternative to id / key)"},
					"questions": {Type: "array", Description: "Question texts", Items: &jsonSchema{Type: "string"}},
				}),
				Required: []string{"questions"},
			},
		},
		{
			Name:        "answer_question",
			Description: "Set or replace the answer of a question; an empty answer marks it unanswered again.",
			InputSchema: jsonSchema{
				Type: "object",
				Properties: map[string]schemaProp{
					"id":     {Type: "string", Description: "Question ID"},
					"answer": {Type: "string", Description: "Answer text"},
				},
				Required: []string{"id", "answer"},
			},
		},
		{
			Name:        "delete_question",
			Description: "Delete a question from a ticket.",
			InputSchema: jsonSchema{
				Type:       "object",
				Properties: map[string]schemaProp{"id": {Type: "string", Description: "Question ID"}},
				Required:   []string{"id"},
			},
		},
		// --- Live cards (progress of a running build or test, shown specially on the board) ---
		{
			Name: "upsert_live_card",
			Description: "Create or update a live progress card on the board (a build, a test run): a short title, a progress bar, one status line and up to 4 body lines. " +
				"The same liveId updates the same card instead of creating a second one; the card is created in in_progress, sorts to the top of its column and cannot be moved by hand. " +
				"Live cards are hidden from list_tickets and get_board unless includeLive=true. Returns the ticket key.",
			InputSchema: jsonSchema{
				Type: "object",
				Properties: map[string]schemaProp{
					"projectId":        {Type: "string", Description: "Project ID or prefix, e.g. UE"},
					"liveId":           {Type: "string", Description: "Stable caller-chosen id of the card, e.g. r0_60; the same liveId updates the same card"},
					"title":            {Type: "string", Description: "Short one-line title, e.g. \"Сборка R0\""},
					"progress":         {Type: "integer", Description: "Progress 0..100"},
					"progressText":     {Type: "string", Description: "One short line: what is happening now, e.g. \"сборка: 312 из 513 файлов\""},
					"state":            {Type: "string", Description: "running (default, blue), ok (green) or failed (red)", Enum: models.LiveStates},
					"lines":            {Type: "array", Description: "Up to 4 short lines shown as the card body", Items: &jsonSchema{Type: "string"}},
					"expiresInSeconds": {Type: "integer", Description: "Delete the card this many seconds from now; omitted = keep the current expiry, 0 = never expire"},
				},
				Required: []string{"projectId", "liveId", "title", "progress"},
			},
		},
		{
			Name:        "remove_live_card",
			Description: "Delete the live progress card with this liveId; returns {deleted: true|false}.",
			InputSchema: jsonSchema{
				Type: "object",
				Properties: map[string]schemaProp{
					"projectId": {Type: "string", Description: "Project ID or prefix"},
					"liveId":    {Type: "string", Description: "liveId given to upsert_live_card"},
				},
				Required: []string{"projectId", "liveId"},
			},
		},
	}
}
