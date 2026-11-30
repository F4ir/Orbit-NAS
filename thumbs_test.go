package main

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestThumbs(t *testing.T) {
	// 400x200: red left half, blue right half
	src := image.NewRGBA(image.Rect(0, 0, 400, 200))
	for y := 0; y < 200; y++ {
		for x := 0; x < 400; x++ {
			c := color.RGBA{255, 0, 0, 255}
			if x >= 200 {
				c = color.RGBA{0, 0, 255, 255}
			}
			src.Set(x, y, c)
		}
	}
	s := shrink(src, 320)
	if s.Bounds().Dx() != 320 || s.Bounds().Dy() != 160 {
		t.Fatalf("shrink size %v", s.Bounds())
	}
	o := orient(s, 6) // phone held upright: turn 90 degrees to the right
	if o.Bounds().Dx() != 160 || o.Bounds().Dy() != 320 {
		t.Fatalf("orient size %v", o.Bounds())
	}
	if r, _, b, _ := o.At(80, 10).RGBA(); r>>8 < 200 || b>>8 > 50 {
		t.Errorf("top should be red after turning")
	}
	// EXIF orientation from a hand made JPEG header
	exif := []byte("Exif\x00\x00MM\x00\x2a\x00\x00\x00\x08\x00\x01\x01\x12\x00\x03\x00\x00\x00\x01\x00\x06\x00\x00\x00\x00\x00\x00")
	seg := append([]byte{0xFF, 0xE1, byte((len(exif) + 2) >> 8), byte(len(exif) + 2)}, exif...)
	var buf bytes.Buffer
	jpeg.Encode(&buf, src, nil)
	j := buf.Bytes()
	photo := append(append(append([]byte{}, j[:2]...), seg...), j[2:]...)
	if got := exifOrientation(photo); got != 6 {
		t.Fatalf("orientation %d", got)
	}
	// through the API, with cache
	oldData, oldRoot := dataDir, filesRoot
	dataDir, filesRoot = t.TempDir(), t.TempDir()
	defer func() { dataDir, filesRoot = oldData, oldRoot }()
	p := filepath.Join(filesRoot, "pool", "photo.jpg")
	os.MkdirAll(filepath.Dir(p), 0755)
	os.WriteFile(p, photo, 0644)
	for i := 0; i < 2; i++ {
		rec := httptest.NewRecorder()
		apiFilesThumb(rec, httptest.NewRequest("GET", "/api/files/thumb?path="+p, nil))
		img, err := jpeg.Decode(rec.Body)
		if rec.Code != 200 || err != nil || img.Bounds().Dy() != 320 || img.Bounds().Dx() != 160 {
			t.Fatalf("api thumb %d %v", rec.Code, err)
		}
	}
	if ents, _ := os.ReadDir(thumbDir()); len(ents) != 1 {
		t.Error("not cached")
	}
	rec := httptest.NewRecorder()
	apiFilesThumb(rec, httptest.NewRequest("GET", "/api/files/thumb?path=/etc/passwd", nil))
	if rec.Code == 200 {
		t.Error("outside path served")
	}
}
