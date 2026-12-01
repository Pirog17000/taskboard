package media

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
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

func TestDirIsNextToExecutable(t *testing.T) {
	dir, err := Dir()
	if err != nil {
		t.Fatal(err)
	}
	exe, _ := os.Executable()
	if dir != filepath.Join(filepath.Dir(exe), "media") {
		t.Fatalf("unexpected dir %s", dir)
	}
}

func TestDirInCreatesFolder(t *testing.T) {
	root := t.TempDir()
	dir, err := DirIn(root)
	if err != nil {
		t.Fatal(err)
	}
	if dir != filepath.Join(root, "media") {
		t.Fatalf("unexpected dir %s", dir)
	}
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		t.Fatal("media folder was not created")
	}
}

func TestSaveAndRemove(t *testing.T) {
	dir := t.TempDir()
	name, err := Save(dir, "T1", bytes.NewReader(tinyPNG))
	if err != nil || !strings.HasPrefix(name, "T1-") || !strings.HasSuffix(name, ".webp") {
		t.Fatalf("name %q err %v", name, err)
	}
	other, _ := Save(dir, "T10", bytes.NewReader(tinyPNG))
	RemoveForTicket(dir, "T1")
	if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
		t.Fatal("file of the ticket must be removed")
	}
	if _, err := os.Stat(filepath.Join(dir, other)); err != nil {
		t.Fatal("file of another ticket must stay")
	}
}

func TestSaveRefusesNonImage(t *testing.T) {
	if _, err := Save(t.TempDir(), "T1", strings.NewReader("hello, not an image")); err != ErrBadImage {
		t.Fatalf("want ErrBadImage, got %v", err)
	}
}

func TestValidNameAndLinks(t *testing.T) {
	for _, bad := range []string{"", "..", "../x.png", "a/b.png", `a\b.png`, "a..b.png"} {
		if ValidName(bad) {
			t.Errorf("%q must be invalid", bad)
		}
	}
	got := Links("a ![x](/media/T1-ab.png) and ![y](/media/T1-ab.png) ![z](/media/T2-cd.jpg)")
	if len(got) != 2 || got[0] != "T1-ab.png" || got[1] != "T2-cd.jpg" {
		t.Fatalf("links %v", got)
	}
}

func TestSaveWebPAndCompress(t *testing.T) {
	dir := t.TempDir()
	big := makePNG(2000, 1000)
	name, err := Save(dir, "T1", bytes.NewReader(big))
	if err != nil || !strings.HasSuffix(name, ".webp") {
		t.Fatalf("name %q err %v", name, err)
	}
	first, _ := os.ReadFile(filepath.Join(dir, name))
	small, err := Compress(dir, name)
	if err != nil || !IsCompressed(small) {
		t.Fatalf("compress: %q %v", small, err)
	}
	data, _ := os.ReadFile(filepath.Join(dir, small))
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width != 1280 || cfg.Height != 640 || len(data) >= len(first) {
		t.Fatalf("cfg %+v err %v size %d vs %d", cfg, err, len(data), len(first))
	}
	if again, err := Compress(dir, small); err != nil || again != "" {
		t.Fatalf("second compress must do nothing: %q %v", again, err)
	}
	if none, err := Compress(dir, "T1-absent.webp"); err != nil || none != "" {
		t.Fatalf("absent file must be skipped: %q %v", none, err)
	}
}
