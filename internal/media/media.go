// Package media stores ticket images in the "media" folder next to the database file.
// The database keeps only the relative address (/media/<file>) inside the ticket description.
package media

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/gif"
	_ "image/jpeg" // decoders for Encode
	_ "image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/gen2brain/webp" // cgo-free libwebp (wazero); also registers the WebP decoder
	"golang.org/x/image/draw"
)

// Quality of the WebP files: on upload, and after the ticket is done.
const (
	UploadQuality = 85
	DoneQuality   = 60
	DoneMaxSide   = 1280
	// DoneMark ends the name stem of an already compressed image; the random part is hex, so it cannot clash.
	DoneMark = "z"
)

// MaxSize is the largest accepted image, in bytes.
const MaxSize = 20 << 20

// URLPrefix is the address prefix under which the web server serves the folder.
const URLPrefix = "/media/"

// ErrBadImage means the content is not one of the allowed image types.
var ErrBadImage = errors.New("unsupported image type: only png, jpeg, gif and webp are accepted")

// ErrTooLarge means the image is over MaxSize.
var ErrTooLarge = errors.New("image is larger than 20 MB")

var extByType = map[string]string{
	"image/png":  ".png",
	"image/jpeg": ".jpg",
	"image/gif":  ".gif",
	"image/webp": ".webp",
}

// Dir returns the media folder next to the taskboard executable (<exe dir>/media) and creates it on first use.
func Dir() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("finding executable: %w", err)
	}
	return DirIn(filepath.Dir(exe))
}

// DirIn returns base/media and creates it on first use.
func DirIn(base string) (string, error) {
	dir := filepath.Join(base, "media")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("creating media directory: %w", err)
	}
	return dir, nil
}

// LegacyDir is the folder where images were kept before: media next to the database file (in %APPDATA%).
// It is only read from, as a fallback for links made earlier; nothing is created there.
func LegacyDir(dbPath string) string {
	return filepath.Join(filepath.Dir(dbPath), "media")
}

// Save reads an image from r (at most MaxSize), checks its type by content and stores it as <ticketID>-<random>.<ext>.
// Still images are re-encoded to WebP (quality 85, same size); a GIF is stored as it is so animation survives.
// It returns the file name.
func Save(dir, ticketID string, r io.Reader) (string, error) {
	data, err := io.ReadAll(io.LimitReader(r, MaxSize+1))
	if err != nil {
		return "", err
	}
	if len(data) > MaxSize {
		return "", ErrTooLarge
	}
	ext, ok := extByType[http.DetectContentType(data)]
	if !ok {
		return "", ErrBadImage
	}
	if ext != ".gif" {
		if data, err = reencode(data, 0, UploadQuality); err != nil {
			return "", fmt.Errorf("%w: %v", ErrBadImage, err)
		}
		ext = ".webp"
	}
	var b [6]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	name := ticketID + "-" + hex.EncodeToString(b[:]) + ext
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
		return "", err
	}
	return name, nil
}

// reencode decodes a still image, scales it down so its longer side is at most maxSide (0 = keep) and encodes lossy WebP.
func reencode(data []byte, maxSide, quality int) ([]byte, error) {
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if b := img.Bounds(); maxSide > 0 && (b.Dx() > maxSide || b.Dy() > maxSide) {
		w, h := maxSide, b.Dy()*maxSide/b.Dx()
		if b.Dy() > b.Dx() {
			w, h = b.Dx()*maxSide/b.Dy(), maxSide
		}
		dst := image.NewNRGBA(image.Rect(0, 0, max(w, 1), max(h, 1)))
		draw.CatmullRom.Scale(dst, dst.Bounds(), img, b, draw.Over, nil)
		img = dst
	}
	var out bytes.Buffer
	if err := webp.Encode(&out, img, webp.Options{Quality: quality}); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// IsCompressed reports whether the file name carries the "done" mark.
func IsCompressed(name string) bool {
	return strings.HasSuffix(strings.TrimSuffix(name, filepath.Ext(name)), DoneMark)
}

// Compress writes a smaller copy of a stored still image (longer side at most 1280 px, WebP quality 60) next to it
// and returns its new name; the old file is left for the caller to remove. It returns "" (no error) when there is
// nothing to do: the file is absent, already compressed, or a GIF.
func Compress(dir, name string) (string, error) {
	ext := strings.ToLower(filepath.Ext(name))
	if !ValidName(name) || IsCompressed(name) || ext == ".gif" {
		return "", nil
	}
	data, err := os.ReadFile(filepath.Join(dir, name))
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if _, err := gif.DecodeConfig(bytes.NewReader(data)); err == nil {
		return "", nil // a GIF stored under another extension: leave it alone
	}
	out, err := reencode(data, DoneMaxSide, DoneQuality)
	if err != nil {
		return "", err
	}
	newName := strings.TrimSuffix(name, filepath.Ext(name)) + DoneMark + ".webp"
	if err := os.WriteFile(filepath.Join(dir, newName), out, 0o644); err != nil {
		return "", err
	}
	return newName, nil
}

// SaveFile copies a local image file into dir like Save.
func SaveFile(dir, ticketID, path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	return Save(dir, ticketID, f)
}

// ValidName reports whether name is a plain file name (no separators, no "..").
func ValidName(name string) bool {
	return name != "" && name != "." && !strings.Contains(name, "..") && !strings.ContainsAny(name, `/\:`) && filepath.Base(name) == name
}

// RemoveForTicket deletes every file in dir whose name starts with "<ticketID>-".
func RemoveForTicket(dir, ticketID string) {
	if ticketID == "" {
		return
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if !e.IsDir() && strings.HasPrefix(e.Name(), ticketID+"-") {
			os.Remove(filepath.Join(dir, e.Name()))
		}
	}
}

// Markdown builds the image link inserted into a description.
func Markdown(name, alt string) string {
	if alt == "" {
		alt = "image"
	}
	alt = strings.NewReplacer("[", "(", "]", ")", "\r", " ", "\n", " ").Replace(alt)
	return "![" + alt + "](" + URLPrefix + name + ")"
}

var linkRe = regexp.MustCompile(`/media/([^/\s)"'<>\\]+)`)

// Links returns the file names of all /media/<file> links found in text, without duplicates.
func Links(text string) []string {
	var out []string
	seen := map[string]bool{}
	for _, m := range linkRe.FindAllStringSubmatch(text, -1) {
		if ValidName(m[1]) && !seen[m[1]] {
			seen[m[1]] = true
			out = append(out, m[1])
		}
	}
	return out
}

// RelinkCompressed rewrites every /media/<name> link in text whose file is absent while its compressed twin
// (<base>z.webp) exists to the twin, so a description saved from a copy made before the ticket went done stays valid.
// A missing file without a twin is left as it is.
func RelinkCompressed(dir, text string) string {
	for _, name := range Links(text) {
		if IsCompressed(name) {
			continue
		}
		if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
			continue
		}
		twin := strings.TrimSuffix(name, filepath.Ext(name)) + DoneMark + ".webp"
		if _, err := os.Stat(filepath.Join(dir, twin)); err == nil {
			text = strings.ReplaceAll(text, URLPrefix+name, URLPrefix+twin)
		}
	}
	return text
}
