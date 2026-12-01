package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/tcarac/taskboard/internal/db"
	"github.com/tcarac/taskboard/internal/media"
	"github.com/tcarac/taskboard/internal/models"
	"github.com/tcarac/taskboard/internal/version"
)

type Server struct {
	store  *db.Store
	router chi.Router
}

func New(store *db.Store, webFS fs.FS) *Server {
	s := &Server{store: store}
	s.setupRoutes(webFS)
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.router.ServeHTTP(w, r)
}

func (s *Server) ListenAndServe(port int) error {
	addr := fmt.Sprintf(":%d", port)
	fmt.Printf("Taskboard running at http://localhost:%d\n", port)
	go s.sweepLiveLoop()
	return http.ListenAndServe(addr, s.router)
}

// sweepLiveLoop deletes expired live cards every few seconds.
func (s *Server) sweepLiveLoop() {
	for range time.Tick(5 * time.Second) {
		s.store.SweepExpiredLive()
	}
}

func (s *Server) setupRoutes(webFS fs.FS) {
	r := chi.NewRouter()
	r.Use(middleware.Recoverer)
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   []string{"*"},
		AllowedMethods:   []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Content-Type"},
		AllowCredentials: false,
		MaxAge:           300,
	}))

	r.Route("/api", func(r chi.Router) {
		r.Route("/projects", func(r chi.Router) {
			r.Get("/", s.listProjects)
			r.Post("/", s.createProject)
			r.Get("/{id}", s.getProject)
			r.Put("/{id}", s.updateProject)
			r.Delete("/{id}", s.deleteProject)
		})

		r.Route("/teams", func(r chi.Router) {
			r.Get("/", s.listTeams)
			r.Post("/", s.createTeam)
			r.Get("/{id}", s.getTeam)
			r.Put("/{id}", s.updateTeam)
			r.Delete("/{id}", s.deleteTeam)
		})

		r.Route("/tickets", func(r chi.Router) {
			r.Get("/", s.listTickets)
			r.Post("/", s.createTicket)
			r.Get("/{id}", s.getTicket)
			r.Put("/{id}", s.updateTicket)
			r.Post("/{id}/move", s.moveTicket)
			r.Post("/{id}/archive", s.archiveTicket)
			r.Post("/{id}/unarchive", s.unarchiveTicket)
			r.Delete("/{id}", s.deleteTicket)
			r.Post("/{id}/images", s.uploadImage)
			r.Post("/{id}/subtasks", s.addSubtask)
			r.Post("/{id}/questions", s.addQuestion)
			r.Post("/{id}/comments", s.addComment)
			r.Get("/{id}/fields", s.getTicketFields)
			r.Put("/{id}/fields", s.setTicketFields)
			r.Post("/{id}/dependencies", s.addDependency)
			r.Delete("/{id}/dependencies/{blocker}", s.removeDependency)
			r.Post("/{id}/links", s.addLink)
			r.Delete("/{id}/links/{target}", s.removeLink)
		})

		r.Route("/subtasks", func(r chi.Router) {
			r.Post("/{id}/toggle", s.toggleSubtask)
			r.Put("/{id}", s.updateSubtask)
			r.Delete("/{id}", s.deleteSubtask)
		})

		r.Route("/questions", func(r chi.Router) {
			r.Put("/{id}", s.answerQuestion)
			r.Delete("/{id}", s.deleteQuestion)
		})

		r.Get("/settings", s.getSettings)
		r.Put("/settings", s.updateSettings)

		r.Route("/labels", func(r chi.Router) {
			r.Get("/", s.listLabels)
			r.Post("/", s.createLabel)
			r.Put("/{id}", s.updateLabel)
			r.Delete("/{id}", s.deleteLabel)
		})

		r.Put("/live", s.upsertLive)
		r.Delete("/live", s.removeLive)

		r.Get("/board", s.getBoard)

		r.Get("/version", func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, http.StatusOK, map[string]string{"version": version.Version, "repo": version.RepoURL})
		})
	})

	r.Get("/media/{file}", s.serveMedia)

	if webFS != nil {
		fileServer := http.FileServer(http.FS(webFS))
		r.Get("/*", func(w http.ResponseWriter, r *http.Request) {
			if _, err := fs.Stat(webFS, r.URL.Path[1:]); err != nil {
				r.URL.Path = "/"
			}
			fileServer.ServeHTTP(w, r)
		})
	}

	s.router = r
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func decodeJSON(r *http.Request, v any) error {
	defer r.Body.Close()
	return json.NewDecoder(r.Body).Decode(v)
}

func (s *Server) listProjects(w http.ResponseWriter, r *http.Request) {
	status := r.URL.Query().Get("status")
	projects, err := s.store.ListProjects(status)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if projects == nil {
		projects = []models.Project{}
	}
	writeJSON(w, http.StatusOK, projects)
}

func (s *Server) getProject(w http.ResponseWriter, r *http.Request) {
	p, err := s.store.GetProject(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if p == nil {
		writeError(w, http.StatusNotFound, "project not found")
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) createProject(w http.ResponseWriter, r *http.Request) {
	var req models.CreateProjectRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if req.Name == "" || req.Prefix == "" {
		writeError(w, http.StatusBadRequest, "name and prefix are required")
		return
	}
	p, err := s.store.CreateProject(req)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, p)
}

func (s *Server) updateProject(w http.ResponseWriter, r *http.Request) {
	var req models.UpdateProjectRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	p, err := s.store.UpdateProject(chi.URLParam(r, "id"), req)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if p == nil {
		writeError(w, http.StatusNotFound, "project not found")
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) deleteProject(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteProject(chi.URLParam(r, "id")); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) listTeams(w http.ResponseWriter, r *http.Request) {
	teams, err := s.store.ListTeams()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if teams == nil {
		teams = []models.Team{}
	}
	writeJSON(w, http.StatusOK, teams)
}

func (s *Server) getTeam(w http.ResponseWriter, r *http.Request) {
	t, err := s.store.GetTeam(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if t == nil {
		writeError(w, http.StatusNotFound, "team not found")
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func (s *Server) createTeam(w http.ResponseWriter, r *http.Request) {
	var req models.CreateTeamRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if req.Name == "" {
		writeError(w, http.StatusBadRequest, "name is required")
		return
	}
	t, err := s.store.CreateTeam(req)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, t)
}

func (s *Server) updateTeam(w http.ResponseWriter, r *http.Request) {
	var req models.UpdateTeamRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	t, err := s.store.UpdateTeam(chi.URLParam(r, "id"), req)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if t == nil {
		writeError(w, http.StatusNotFound, "team not found")
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func (s *Server) deleteTeam(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteTeam(chi.URLParam(r, "id")); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) listTickets(w http.ResponseWriter, r *http.Request) {
	filter := models.TicketFilter{
		ProjectID: r.URL.Query().Get("projectId"),
		TeamID:    r.URL.Query().Get("teamId"),
		Status:    r.URL.Query().Get("status"),
		Priority:  r.URL.Query().Get("priority"),
		Label:     r.URL.Query().Get("label"),
		Archived:  r.URL.Query().Get("archived"),

		IncludeLive: r.URL.Query().Get("includeLive") == "true",
	}
	tickets, err := s.store.ListTickets(filter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if tickets == nil {
		tickets = []models.Ticket{}
	}
	writeJSON(w, http.StatusOK, tickets)
}

func (s *Server) getTicket(w http.ResponseWriter, r *http.Request) {
	id, ok := s.resolveTicket(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	t, err := s.store.GetTicket(id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if t == nil {
		writeError(w, http.StatusNotFound, "ticket not found")
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func (s *Server) createTicket(w http.ResponseWriter, r *http.Request) {
	var req models.CreateTicketRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if req.ProjectID == "" || req.Title == "" {
		writeError(w, http.StatusBadRequest, "projectId and title are required")
		return
	}
	t, err := s.store.CreateTicket(req)
	if errors.Is(err, db.ErrInvalidStatus) {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, t)
}

func (s *Server) updateTicket(w http.ResponseWriter, r *http.Request) {
	var req models.UpdateTicketRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	t, err := s.store.UpdateTicket(chi.URLParam(r, "id"), req)
	if errors.Is(err, db.ErrInvalidStatus) {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if t == nil {
		writeError(w, http.StatusNotFound, "ticket not found")
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func (s *Server) moveTicket(w http.ResponseWriter, r *http.Request) {
	var req models.MoveTicketRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if req.Status == "" {
		writeError(w, http.StatusBadRequest, "status is required")
		return
	}
	t, err := s.store.MoveTicket(chi.URLParam(r, "id"), req)
	if errors.Is(err, db.ErrInvalidStatus) || errors.Is(err, db.ErrLiveCard) {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if t == nil {
		writeError(w, http.StatusNotFound, "ticket not found")
		return
	}
	writeJSON(w, http.StatusOK, t)
}

// archiveTicket hides the ticket in the path from ordinary lists and answers the ticket.
func (s *Server) archiveTicket(w http.ResponseWriter, r *http.Request) {
	s.setTicketArchived(w, r, true)
}

// unarchiveTicket restores the ticket in the path to the ordinary lists and answers the ticket.
func (s *Server) unarchiveTicket(w http.ResponseWriter, r *http.Request) {
	s.setTicketArchived(w, r, false)
}

func (s *Server) setTicketArchived(w http.ResponseWriter, r *http.Request, archived bool) {
	id, ok := s.resolveTicket(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	if _, err := s.store.SetTicketsArchived([]string{id}, archived); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.writeTicket(w, id)
}

func (s *Server) deleteTicket(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteTicket(chi.URLParam(r, "id")); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// resolveTicket превращает параметр пути (ID или ключ) в ID тикета; при ошибке сам пишет ответ.
func (s *Server) resolveTicket(w http.ResponseWriter, ref string) (string, bool) {
	id, err := s.store.ResolveTicketID(ref)
	if errors.Is(err, db.ErrTicketNotFound) {
		writeError(w, http.StatusNotFound, err.Error())
		return "", false
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return "", false
	}
	return id, true
}

func (s *Server) writeTicket(w http.ResponseWriter, id string) {
	t, err := s.store.GetTicket(id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func (s *Server) getTicketFields(w http.ResponseWriter, r *http.Request) {
	id, ok := s.resolveTicket(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	t, err := s.store.GetTicket(id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	fields := t.Fields
	if fields == nil {
		fields = map[string]string{}
	}
	writeJSON(w, http.StatusOK, fields)
}

// setTicketFields принимает {имя: значение}; пустое значение удаляет поле. Отвечает тикетом.
func (s *Server) setTicketFields(w http.ResponseWriter, r *http.Request) {
	var fields map[string]string
	if err := decodeJSON(r, &fields); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	id, ok := s.resolveTicket(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	err := s.store.SetTicketFields(id, fields)
	if errors.Is(err, db.ErrInvalidField) {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.writeTicket(w, id)
}

func (s *Server) addDependency(w http.ResponseWriter, r *http.Request) {
	var req models.AddDependencyRequest
	if err := decodeJSON(r, &req); err != nil || req.BlockedBy == "" {
		writeError(w, http.StatusBadRequest, "blockedBy is required")
		return
	}
	id, ok := s.resolveTicket(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	blockerID, ok := s.resolveTicket(w, req.BlockedBy)
	if !ok {
		return
	}
	err := s.store.AddDependency(id, blockerID)
	if errors.Is(err, db.ErrInvalidDependency) {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.writeTicket(w, id)
}

func (s *Server) removeDependency(w http.ResponseWriter, r *http.Request) {
	id, ok := s.resolveTicket(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	blockerID, ok := s.resolveTicket(w, chi.URLParam(r, "blocker"))
	if !ok {
		return
	}
	if err := s.store.RemoveDependency(id, blockerID); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.writeTicket(w, id)
}

// addLink links the ticket in the path to target: {"target": "UE-2", "type": "duplicates"} means it duplicates UE-2.
func (s *Server) addLink(w http.ResponseWriter, r *http.Request) {
	var req models.AddLinkRequest
	if err := decodeJSON(r, &req); err != nil || req.Target == "" {
		writeError(w, http.StatusBadRequest, "target and type are required")
		return
	}
	id, ok := s.resolveTicket(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	targetID, ok := s.resolveTicket(w, req.Target)
	if !ok {
		return
	}
	err := s.store.AddLink(id, targetID, req.Type)
	if errors.Is(err, db.ErrInvalidLink) {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.writeTicket(w, id)
}

// removeLink removes the link from the ticket in the path to the target; the type is in ?type=.
func (s *Server) removeLink(w http.ResponseWriter, r *http.Request) {
	id, ok := s.resolveTicket(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	targetID, ok := s.resolveTicket(w, chi.URLParam(r, "target"))
	if !ok {
		return
	}
	err := s.store.RemoveLink(id, targetID, r.URL.Query().Get("type"))
	if errors.Is(err, db.ErrInvalidLink) {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.writeTicket(w, id)
}

func (s *Server) addSubtask(w http.ResponseWriter, r *http.Request) {
	var req models.CreateSubtaskRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if req.Title == "" {
		writeError(w, http.StatusBadRequest, "title is required")
		return
	}
	st, err := s.store.AddSubtask(chi.URLParam(r, "id"), req)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, st)
}

func (s *Server) toggleSubtask(w http.ResponseWriter, r *http.Request) {
	st, err := s.store.ToggleSubtask(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) updateSubtask(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Title string `json:"title"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	st, err := s.store.UpdateSubtaskTitle(chi.URLParam(r, "id"), req.Title)
	switch {
	case errors.Is(err, db.ErrEmptySubtask):
		writeError(w, http.StatusBadRequest, err.Error())
		return
	case errors.Is(err, db.ErrSubtaskNotFound):
		writeError(w, http.StatusNotFound, err.Error())
		return
	case err != nil:
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) deleteSubtask(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteSubtask(chi.URLParam(r, "id")); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) addQuestion(w http.ResponseWriter, r *http.Request) {
	var req models.CreateQuestionRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if strings.TrimSpace(req.Text) == "" {
		writeError(w, http.StatusBadRequest, "text is required")
		return
	}
	q, err := s.store.AddQuestion(chi.URLParam(r, "id"), req)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, q)
}

func (s *Server) answerQuestion(w http.ResponseWriter, r *http.Request) {
	var req models.AnswerQuestionRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	q, err := s.store.AnswerQuestion(chi.URLParam(r, "id"), req.Answer)
	if errors.Is(err, db.ErrQuestionNotFound) {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, q)
}

func (s *Server) deleteQuestion(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteQuestion(chi.URLParam(r, "id")); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) listLabels(w http.ResponseWriter, r *http.Request) {
	labels, err := s.store.ListLabels(r.URL.Query().Get("archived"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if labels == nil {
		labels = []models.Label{}
	}
	writeJSON(w, http.StatusOK, labels)
}

func (s *Server) createLabel(w http.ResponseWriter, r *http.Request) {
	var req models.CreateLabelRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if req.Name == "" || req.Color == "" {
		writeError(w, http.StatusBadRequest, "name and color are required")
		return
	}
	l, err := s.store.CreateLabel(req)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, l)
}

func (s *Server) updateLabel(w http.ResponseWriter, r *http.Request) {
	var req models.UpdateLabelRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	l, err := s.store.UpdateLabel(chi.URLParam(r, "id"), req)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if l == nil {
		writeError(w, http.StatusNotFound, "label not found")
		return
	}
	writeJSON(w, http.StatusOK, l)
}

func (s *Server) deleteLabel(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteLabel(chi.URLParam(r, "id")); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// upsertLive creates or updates a live card by (projectId, liveId).
func (s *Server) upsertLive(w http.ResponseWriter, r *http.Request) {
	var req models.UpsertLiveRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	t, err := s.store.UpsertLiveCard(req)
	if errors.Is(err, db.ErrInvalidLive) {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, t)
}

// removeLive deletes a live card; the card is addressed by ?projectId= and ?liveId=.
func (s *Server) removeLive(w http.ResponseWriter, r *http.Request) {
	deleted, err := s.store.RemoveLiveCard(r.URL.Query().Get("projectId"), r.URL.Query().Get("liveId"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"deleted": deleted})
}

func (s *Server) getBoard(w http.ResponseWriter, r *http.Request) {
	board, err := s.store.GetBoard(models.TicketFilter{
		ProjectID: r.URL.Query().Get("projectId"),
		Label:     r.URL.Query().Get("label"),
		Archived:  r.URL.Query().Get("archived"),

		IncludeLive: true,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, board)
}

// uploadImage stores a pasted or picked image of a ticket in the media folder and returns its address and Markdown link.
func (s *Server) uploadImage(w http.ResponseWriter, r *http.Request) {
	id, ok := s.resolveTicket(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, media.MaxSize+(1<<20))
	file, _, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "multipart field \"file\" is required (max 20 MB)")
		return
	}
	defer file.Close()
	dir, err := s.store.MediaDir()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	name, err := media.Save(dir, id, file)
	switch {
	case errors.Is(err, media.ErrBadImage):
		writeError(w, http.StatusUnsupportedMediaType, err.Error())
		return
	case errors.Is(err, media.ErrTooLarge):
		writeError(w, http.StatusRequestEntityTooLarge, err.Error())
		return
	case err != nil:
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"url": media.URLPrefix + name, "markdown": media.Markdown(name, "")})
}

// serveMedia serves one stored image by its plain file name.
func (s *Server) serveMedia(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "file")
	if !media.ValidName(name) {
		writeError(w, http.StatusBadRequest, "invalid file name")
		return
	}
	full, ok := s.findMedia(name)
	if !ok {
		writeError(w, http.StatusNotFound, "image not found (the media folder may have been cleaned)")
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeFile(w, r, full)
}
