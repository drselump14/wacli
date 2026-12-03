package app

import (
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestParseMediaPreviewSize(t *testing.T) {
	if s, err := ParseMediaPreviewSize(""); err != nil || s.Enabled() {
		t.Fatalf("empty should disable: %+v %v", s, err)
	}
	if s, err := ParseMediaPreviewSize("480x300"); err != nil || s != (MediaPreviewSize{480, 300}) {
		t.Fatalf("got %+v %v", s, err)
	}
	for _, bad := range []string{"480", "x300", "0x10", "-1x5", "axb", "99999x10"} {
		if _, err := ParseMediaPreviewSize(bad); err == nil {
			t.Errorf("%q should fail", bad)
		}
	}
}

func TestWriteMediaPreviewDownscalesKeepingAspect(t *testing.T) {
	src := filepath.Join(t.TempDir(), "photo.jpg")
	img := image.NewRGBA(image.Rect(0, 0, 2000, 1000))
	for y := range 1000 {
		for x := range 2000 {
			img.Set(x, y, color.RGBA{uint8(x), uint8(y), 0, 255})
		}
	}
	f, err := os.Create(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := jpeg.Encode(f, img, nil); err != nil {
		t.Fatal(err)
	}
	f.Close()

	if err := WriteMediaPreview(src, MediaPreviewSize{480, 300}); err != nil {
		t.Fatal(err)
	}
	pf, err := os.Open(src + MediaPreviewSuffix)
	if err != nil {
		t.Fatal(err)
	}
	defer pf.Close()
	cfg, err := png.DecodeConfig(pf)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Width != 480 || cfg.Height != 240 {
		t.Fatalf("want 480x240, got %dx%d", cfg.Width, cfg.Height)
	}
}

func TestWriteMediaPreviewUndecodableFails(t *testing.T) {
	src := filepath.Join(t.TempDir(), "x.webp")
	os.WriteFile(src, []byte("not an image"), 0o600)
	if err := WriteMediaPreview(src, MediaPreviewSize{480, 300}); err == nil {
		t.Fatal("want error")
	}
	if _, err := os.Stat(src + MediaPreviewSuffix); !os.IsNotExist(err) {
		t.Fatal("no preview file should be left behind")
	}
}
