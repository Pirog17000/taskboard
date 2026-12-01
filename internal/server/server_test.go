package server

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tcarac/taskboard/internal/db"
	"github.com/tcarac/taskboard/internal/models"
)

var tinyPNG = makePNG(64, 48)

// makePNG returns a w x h smooth png (photo-like, so lossy WebP is smaller than it).
func makePNG(w, h int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{uint8(x / 8), uint8(y / 4), uint8((x + y) / 16), 255})
		}
	}
	var b bytes.Buffer
	png.Encode(&b, img)
	return b.Bytes()
}

func setup(t *testing.T) (*Server, *models.Ticket, string) {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "t.db")
	database, err := db.OpenAt(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	store := db.NewStore(database)
	mediaBase := t.TempDir()
	store.SetMediaBase(mediaBase)
	p, err := store.CreateProject(models.CreateProjectRequest{Name: "Port", Prefix: "UE"})
	if err != nil {
		t.Fatal(err)
	}
	tk, err := store.CreateTicket(models.CreateTicketRequest{ProjectID: p.ID, Title: "T"})
	if err != nil {
		t.Fatal(err)
	}
	return New(store, nil), tk, filepath.Join(mediaBase, "media")
}

func upload(t *testing.T, s *Server, ref string, data []byte) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, _ := mw.CreateFormFile("file", "../../evil.png")
	fw.Write(data)
	mw.Close()
	req := httptest.NewRequest("POST", "/api/tickets/"+ref+"/images", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	return rec
}

func TestUploadFetchAndDelete(t *testing.T) {
	s, tk, dir := setup(t)
	rec := upload(t, s, tk.DisplayKey(), tinyPNG)
	if rec.Code != 200 {
		t.Fatalf("upload: %d %s", rec.Code, rec.Body)
	}
	var res struct{ URL, Markdown string }
	json.Unmarshal(rec.Body.Bytes(), &res)
	if !strings.HasPrefix(res.URL, "/media/"+tk.ID+"-") || res.Markdown != "![image]("+res.URL+")" {
		t.Fatalf("bad response %+v", res)
	}
	if _, err := os.Stat(filepath.Join(dir, strings.TrimPrefix(res.URL, "/media/"))); err != nil {
		t.Fatal("file not stored in media folder")
	}

	get := httptest.NewRecorder()
	s.ServeHTTP(get, httptest.NewRequest("GET", res.URL, nil))
	if get.Code != 200 || !bytes.HasPrefix(get.Body.Bytes(), []byte("RIFF")) || !strings.HasSuffix(res.URL, ".webp") {
		t.Fatalf("fetch: %d", get.Code)
	}

	del := httptest.NewRecorder()
	s.ServeHTTP(del, httptest.NewRequest("DELETE", "/api/tickets/"+tk.ID, nil))
	if del.Code != 204 {
		t.Fatalf("delete: %d", del.Code)
	}
	if left, _ := os.ReadDir(dir); len(left) != 0 {
		t.Fatalf("images must be removed with the ticket, left %d", len(left))
	}
}

func TestUploadRefusesNonImage(t *testing.T) {
	s, tk, dir := setup(t)
	rec := upload(t, s, tk.ID, []byte("<html>not an image</html>"))
	if rec.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("want 415, got %d", rec.Code)
	}
	if left, _ := os.ReadDir(dir); len(left) != 0 {
		t.Fatal("nothing must be stored")
	}
}

func TestUploadUnknownTicket(t *testing.T) {
	s, _, _ := setup(t)
	if rec := upload(t, s, "NOPE-1", tinyPNG); rec.Code != http.StatusNotFound {
		t.Fatalf("want 404, got %d", rec.Code)
	}
}

func TestMediaRefusesTraversal(t *testing.T) {
	s, _, _ := setup(t)
	for _, p := range []string{"/media/..%2Ft.db", "/media/%2e%2e", "/media/a%5Cb.png", "/media/..%5Ct.db"} {
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, httptest.NewRequest("GET", p, nil))
		if rec.Code == 200 {
			t.Errorf("%s must be refused, got 200", p)
		}
	}
}

func TestMediaMissingIs404(t *testing.T) {
	s, _, _ := setup(t)
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest("GET", "/media/gone-1.webp", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("want 404, got %d", rec.Code)
	}
}
