package main

import (
	"bytes"
	"crypto/sha1"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"image"
	"image/color"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync/atomic"
)

// Small pictures for the gallery view in Files, made on demand and kept in a cache.

const thumbSize = 320

var (
	thumbSem   = make(chan struct{}, 2) // at most 2 at the same time, a NAS CPU is small
	thumbCount atomic.Int64
)

func thumbDir() string { return filepath.Join(dataDir, "thumbs") }

func apiFilesThumb(w http.ResponseWriter, r *http.Request) {
	p, err := safePath(r.URL.Query().Get("path"))
	if err != nil {
		http.Error(w, "bad path", 400)
		return
	}
	st, err := os.Stat(p)
	if err != nil || st.IsDir() {
		http.Error(w, "not found", 404)
		return
	}
	ext := strings.ToLower(filepath.Ext(p))
	w.Header().Set("Cache-Control", "private, max-age=86400")
	// formats Go cannot read: the browser shows small ones as they are
	if ext == ".webp" || ext == ".svg" || ext == ".bmp" {
		if st.Size() > 3<<20 {
			http.Error(w, "too big", 415)
			return
		}
		if ext == ".svg" {
			w.Header().Set("Content-Security-Policy", "sandbox")
		}
		http.ServeFile(w, r, p)
		return
	}
	if ext != ".jpg" && ext != ".jpeg" && ext != ".png" && ext != ".gif" {
		http.Error(w, "no picture", 415)
		return
	}
	h := sha1.Sum([]byte(fmt.Sprintf("%s|%d|%d", p, st.Size(), st.ModTime().UnixNano())))
	cache := filepath.Join(thumbDir(), hex.EncodeToString(h[:])+".jpg")
	if b, err := os.ReadFile(cache); err == nil {
		w.Header().Set("Content-Type", "image/jpeg")
		w.Write(b)
		return
	}
	if st.Size() > 80<<20 {
		http.Error(w, "too big", 415)
		return
	}
	b, err := func() ([]byte, error) {
		thumbSem <- struct{}{}
		defer func() { <-thumbSem }() // also when a broken picture stops the reader
		return makeThumb(p, ext)
	}()
	if err != nil {
		http.Error(w, "cannot read picture", 415)
		return
	}
	os.MkdirAll(thumbDir(), 0700)
	os.WriteFile(cache, b, 0600)
	if thumbCount.Add(1)%200 == 0 {
		go trimThumbs(400 << 20)
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Write(b)
}

func makeThumb(p, ext string) ([]byte, error) {
	raw, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	// a small file can hold a picture that does not fit in memory
	if c, _, err := image.DecodeConfig(bytes.NewReader(raw)); err != nil || c.Width*c.Height > 120_000_000 {
		return nil, fmt.Errorf("picture is too big")
	}
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	img = shrink(img, thumbSize)
	if ext == ".jpg" || ext == ".jpeg" {
		img = orient(img, exifOrientation(raw))
	}
	var out bytes.Buffer
	if err := jpeg.Encode(&out, img, &jpeg.Options{Quality: 78}); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// shrink scales the picture so the longest side is max, by averaging pixels (looks smooth).
func shrink(src image.Image, max int) image.Image {
	b := src.Bounds()
	sw, sh := b.Dx(), b.Dy()
	if sw <= max && sh <= max {
		return src
	}
	dw, dh := max, sh*max/sw
	if sh > sw {
		dw, dh = sw*max/sh, max
	}
	if dw < 1 {
		dw = 1
	}
	if dh < 1 {
		dh = 1
	}
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	for y := 0; y < dh; y++ {
		y0, y1 := b.Min.Y+y*sh/dh, b.Min.Y+(y+1)*sh/dh
		if y1 <= y0 {
			y1 = y0 + 1
		}
		for x := 0; x < dw; x++ {
			x0, x1 := b.Min.X+x*sw/dw, b.Min.X+(x+1)*sw/dw
			if x1 <= x0 {
				x1 = x0 + 1
			}
			// average at most 4x4 sample points of the block: fast and smooth enough
			var r, g, bl, n uint64
			stepY, stepX := (y1-y0+3)/4, (x1-x0+3)/4
			for yy := y0; yy < y1; yy += stepY {
				for xx := x0; xx < x1; xx += stepX {
					cr, cg, cb, _ := src.At(xx, yy).RGBA()
					r, g, bl, n = r+uint64(cr), g+uint64(cg), bl+uint64(cb), n+1
				}
			}
			dst.Set(x, y, color.RGBA{uint8(r / n >> 8), uint8(g / n >> 8), uint8(bl / n >> 8), 255})
		}
	}
	return dst
}

// exifOrientation reads the rotation a phone camera wrote in the photo (1 = normal).
func exifOrientation(b []byte) int {
	if len(b) < 4 || b[0] != 0xFF || b[1] != 0xD8 {
		return 1
	}
	i := 2
	for i+4 <= len(b) {
		if b[i] != 0xFF {
			return 1
		}
		marker := b[i+1]
		size := int(binary.BigEndian.Uint16(b[i+2:]))
		if size < 2 {
			return 1
		}
		if marker == 0xE1 && i+4+size <= len(b) {
			seg := b[i+4 : i+2+size]
			if len(seg) > 14 && string(seg[:6]) == "Exif\x00\x00" {
				return tiffOrientation(seg[6:])
			}
		}
		if marker == 0xDA {
			return 1
		}
		i += 2 + size
	}
	return 1
}

func tiffOrientation(t []byte) int {
	if len(t) < 8 {
		return 1
	}
	var bo binary.ByteOrder = binary.BigEndian
	if string(t[:2]) == "II" {
		bo = binary.LittleEndian
	}
	off := int(bo.Uint32(t[4:]))
	if off+2 > len(t) {
		return 1
	}
	n := int(bo.Uint16(t[off:]))
	for k := 0; k < n; k++ {
		e := off + 2 + k*12
		if e+12 > len(t) {
			return 1
		}
		if bo.Uint16(t[e:]) == 0x0112 {
			v := int(bo.Uint16(t[e+8:]))
			if v >= 1 && v <= 8 {
				return v
			}
		}
	}
	return 1
}

// orient turns the picture the right way up.
func orient(src image.Image, o int) image.Image {
	if o <= 1 {
		return src
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	swap := o >= 5
	dw, dh := w, h
	if swap {
		dw, dh = h, w
	}
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var dx, dy int
			switch o {
			case 2:
				dx, dy = w-1-x, y
			case 3:
				dx, dy = w-1-x, h-1-y
			case 4:
				dx, dy = x, h-1-y
			case 5:
				dx, dy = y, x
			case 6:
				dx, dy = h-1-y, x
			case 7:
				dx, dy = h-1-y, w-1-x
			case 8:
				dx, dy = y, w-1-x
			}
			dst.Set(dx, dy, src.At(b.Min.X+x, b.Min.Y+y))
		}
	}
	return dst
}

// trimThumbs keeps the cache under max bytes by removing the oldest pictures.
func trimThumbs(max int64) {
	ents, _ := os.ReadDir(thumbDir())
	type f struct {
		p    string
		size int64
		t    int64
	}
	var fs []f
	var total int64
	for _, e := range ents {
		if info, err := e.Info(); err == nil {
			fs = append(fs, f{filepath.Join(thumbDir(), e.Name()), info.Size(), info.ModTime().Unix()})
			total += info.Size()
		}
	}
	sort.Slice(fs, func(i, j int) bool { return fs[i].t < fs[j].t })
	for _, x := range fs {
		if total <= max {
			break
		}
		os.Remove(x.p)
		total -= x.size
	}
}
