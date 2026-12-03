package main

// Small drawing kit: anti-aliased rounded shapes, lines, arcs and text.

import (
	_ "embed"
	"image"
	"image/color"
	"image/draw"
	"math"
	"strings"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
	"golang.org/x/image/vector"
)

//go:embed fonts/Inter-Regular.ttf
var interRegular []byte

//go:embed fonts/Inter-SemiBold.ttf
var interSemi []byte

var fontReg, fontSemi *opentype.Font

func init() {
	fontReg, _ = opentype.Parse(interRegular)
	fontSemi, _ = opentype.Parse(interSemi)
}

func rgb(h uint32) color.RGBA {
	return color.RGBA{uint8(h >> 16), uint8(h >> 8), uint8(h), 255}
}

func rgba(h uint32, a float64) color.RGBA {
	c := rgb(h)
	// premultiplied
	return color.RGBA{uint8(float64(c.R) * a), uint8(float64(c.G) * a), uint8(float64(c.B) * a), uint8(255 * a)}
}

var (
	cBg     = rgb(0x0b0b10)
	cPanel  = rgb(0x15151e)
	cPanel2 = rgb(0x1b1b26)
	cLine   = rgb(0x262633)
	cLine2  = rgb(0x31313f)
	cText   = rgb(0xececf3)
	cMuted  = rgb(0x9a9aae)
	cDim    = rgb(0x6b6b80)
	cAcc    = rgb(0x8b5cf6)
	cAcc2   = rgb(0xa78bfa)
	cGood   = rgb(0x34d399)
	cBad    = rgb(0xf87171)
	cRed    = rgb(0xef4444)
	cWhite  = rgb(0xffffff)
	cLogo   = rgb(0xe4e4ec)
)

type Canvas struct {
	img   *image.RGBA
	W, H  int
	S     float64 // scale: 1 at 1280x800
	base  *image.RGBA
	faces map[[2]int]font.Face
}

func newCanvas(w, h int) *Canvas {
	c := &Canvas{img: image.NewRGBA(image.Rect(0, 0, w, h)), W: w, H: h, faces: map[[2]int]font.Face{}}
	c.S = math.Min(float64(w)/1280, float64(h)/800)
	if c.S < 0.7 {
		c.S = 0.7
	}
	c.makeBase()
	return c
}

// background: dark with a soft purple glow at the top
func (c *Canvas) makeBase() {
	c.base = image.NewRGBA(c.img.Rect)
	cx, cy := float64(c.W)/2, -float64(c.H)*0.15
	rx, ry := float64(c.W)*0.55, float64(c.H)*0.75
	for y := 0; y < c.H; y++ {
		for x := 0; x < c.W; x++ {
			dx, dy := (float64(x)-cx)/rx, (float64(y)-cy)/ry
			d := math.Sqrt(dx*dx + dy*dy)
			g := 0.0
			if d < 1 {
				g = (1 - d) * (1 - d) * 0.22
			}
			// subtle dither against banding
			n := (float64((x*7+y*13)%5) - 2) * 0.6
			r := 11 + (139-11)*g + n
			gg := 11 + (92-11)*g + n
			b := 16 + (246-16)*g + n
			o := y*c.base.Stride + x*4
			c.base.Pix[o], c.base.Pix[o+1], c.base.Pix[o+2], c.base.Pix[o+3] = clamp8(r), clamp8(gg), clamp8(b), 255
		}
	}
}

func clamp8(v float64) uint8 {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return uint8(v + 0.5)
}

func (c *Canvas) clear() { copy(c.img.Pix, c.base.Pix) }

// shape rasterizes a path inside the box x0,y0,x1,y1 and fills it with col.
func (c *Canvas) shape(x0, y0, x1, y1 float64, col color.Color, path func(z *vector.Rasterizer, ox, oy float64)) {
	bx0, by0 := int(math.Floor(x0))-1, int(math.Floor(y0))-1
	bx1, by1 := int(math.Ceil(x1))+1, int(math.Ceil(y1))+1
	if bx0 < 0 {
		bx0 = 0
	}
	if by0 < 0 {
		by0 = 0
	}
	if bx1 > c.W {
		bx1 = c.W
	}
	if by1 > c.H {
		by1 = c.H
	}
	if bx1 <= bx0 || by1 <= by0 {
		return
	}
	z := vector.NewRasterizer(bx1-bx0, by1-by0)
	path(z, float64(bx0), float64(by0))
	z.Draw(c.img, image.Rect(bx0, by0, bx1, by1), image.NewUniform(col), image.Point{})
}

func rrPath(z *vector.Rasterizer, ox, oy, x, y, w, h, r float64) {
	if r > w/2 {
		r = w / 2
	}
	if r > h/2 {
		r = h / 2
	}
	x -= ox
	y -= oy
	k := 0.5523 * r
	f := func(v float64) float32 { return float32(v) }
	z.MoveTo(f(x+r), f(y))
	z.LineTo(f(x+w-r), f(y))
	z.CubeTo(f(x+w-r+k), f(y), f(x+w), f(y+r-k), f(x+w), f(y+r))
	z.LineTo(f(x+w), f(y+h-r))
	z.CubeTo(f(x+w), f(y+h-r+k), f(x+w-r+k), f(y+h), f(x+w-r), f(y+h))
	z.LineTo(f(x+r), f(y+h))
	z.CubeTo(f(x+r-k), f(y+h), f(x), f(y+h-r+k), f(x), f(y+h-r))
	z.LineTo(f(x), f(y+r))
	z.CubeTo(f(x), f(y+r-k), f(x+r-k), f(y), f(x+r), f(y))
	z.ClosePath()
}

// RR fills a rounded rectangle.
func (c *Canvas) RR(x, y, w, h, r float64, col color.Color) {
	c.shape(x, y, x+w, y+h, col, func(z *vector.Rasterizer, ox, oy float64) { rrPath(z, ox, oy, x, y, w, h, r) })
}

// Box is a rounded rectangle with a border.
func (c *Canvas) Box(x, y, w, h, r, bw float64, fill, border color.Color) {
	c.RR(x, y, w, h, r, border)
	c.RR(x+bw, y+bw, w-2*bw, h-2*bw, r-bw, fill)
}

func (c *Canvas) Circle(cx, cy, r float64, col color.Color) { c.RR(cx-r, cy-r, 2*r, 2*r, r, col) }

func (c *Canvas) Ring(cx, cy, r, bw float64, col, inner color.Color) {
	c.Circle(cx, cy, r, col)
	c.Circle(cx, cy, r-bw, inner)
}

// Line draws a thick line with round ends.
func (c *Canvas) Line(x1, y1, x2, y2, w float64, col color.Color) {
	dx, dy := x2-x1, y2-y1
	l := math.Hypot(dx, dy)
	if l == 0 {
		return
	}
	nx, ny := -dy/l*w/2, dx/l*w/2
	c.shape(math.Min(x1, x2)-w, math.Min(y1, y2)-w, math.Max(x1, x2)+w, math.Max(y1, y2)+w, col, func(z *vector.Rasterizer, ox, oy float64) {
		z.MoveTo(float32(x1+nx-ox), float32(y1+ny-oy))
		z.LineTo(float32(x2+nx-ox), float32(y2+ny-oy))
		z.LineTo(float32(x2-nx-ox), float32(y2-ny-oy))
		z.LineTo(float32(x1-nx-ox), float32(y1-ny-oy))
		z.ClosePath()
	})
	c.Circle(x1, y1, w/2, col)
	c.Circle(x2, y2, w/2, col)
}

// Arc draws a thick arc from angle a0 to a1 (radians, clockwise on screen).
func (c *Canvas) Arc(cx, cy, r, w, a0, a1 float64, col color.Color) {
	n := int(math.Abs(a1-a0)/(math.Pi/24)) + 2
	ro, ri := r+w/2, r-w/2
	c.shape(cx-ro, cy-ro, cx+ro, cy+ro, col, func(z *vector.Rasterizer, ox, oy float64) {
		for i := 0; i <= n; i++ {
			a := a0 + (a1-a0)*float64(i)/float64(n)
			x, y := cx+ro*math.Cos(a)-ox, cy+ro*math.Sin(a)-oy
			if i == 0 {
				z.MoveTo(float32(x), float32(y))
			} else {
				z.LineTo(float32(x), float32(y))
			}
		}
		for i := n; i >= 0; i-- {
			a := a0 + (a1-a0)*float64(i)/float64(n)
			z.LineTo(float32(cx+ri*math.Cos(a)-ox), float32(cy+ri*math.Sin(a)-oy))
		}
		z.ClosePath()
	})
	c.Circle(cx+r*math.Cos(a0), cy+r*math.Sin(a0), w/2, col)
	c.Circle(cx+r*math.Cos(a1), cy+r*math.Sin(a1), w/2, col)
}

// Check draws a check mark centred on cx,cy with size s.
func (c *Canvas) Check(cx, cy, s, w float64, col color.Color) {
	c.Line(cx-s*0.42, cy+s*0.02, cx-s*0.12, cy+s*0.32, w, col)
	c.Line(cx-s*0.12, cy+s*0.32, cx+s*0.45, cy-s*0.3, w, col)
}

// ---- text ----

func (c *Canvas) face(bold bool, px float64) font.Face {
	k := [2]int{int(px * 4), 0}
	if bold {
		k[1] = 1
	}
	if f, ok := c.faces[k]; ok {
		return f
	}
	src := fontReg
	if bold {
		src = fontSemi
	}
	f, _ := opentype.NewFace(src, &opentype.FaceOptions{Size: px, DPI: 72, Hinting: font.HintingNone})
	c.faces[k] = f
	return f
}

func (c *Canvas) Measure(s string, px float64, bold bool) float64 {
	return float64(font.MeasureString(c.face(bold, px), s)) / 64
}

const (
	alignLeft = iota
	alignCenter
	alignRight
)

// Text draws one line; y is the baseline.
func (c *Canvas) Text(s string, x, y, px float64, bold bool, col color.Color, align int) float64 {
	w := c.Measure(s, px, bold)
	switch align {
	case alignCenter:
		x -= w / 2
	case alignRight:
		x -= w
	}
	d := font.Drawer{Dst: c.img, Src: image.NewUniform(col), Face: c.face(bold, px),
		Dot: fixed.Point26_6{X: fixed.Int26_6(x * 64), Y: fixed.Int26_6(y * 64)}}
	d.DrawString(s)
	return w
}

// Wrap splits s into lines that fit maxW.
func (c *Canvas) Wrap(s string, px float64, bold bool, maxW float64) []string {
	var out []string
	for _, para := range strings.Split(s, "\n") {
		line := ""
		for _, word := range strings.Fields(para) {
			try := word
			if line != "" {
				try = line + " " + word
			}
			if line != "" && c.Measure(try, px, bold) > maxW {
				out = append(out, line)
				line = word
			} else {
				line = try
			}
		}
		out = append(out, line)
	}
	return out
}

// Para draws wrapped text and returns the y below it.
func (c *Canvas) Para(s string, x, y, px float64, bold bool, col color.Color, maxW float64, align int) float64 {
	lh := px * 1.5
	for _, l := range c.Wrap(s, px, bold, maxW) {
		c.Text(l, x, y+px, px, bold, col, align)
		y += lh
	}
	return y
}

// ---- Orbit logo (same drawing as logo.svg, 100x100 units) ----

func (c *Canvas) Logo(x, y, size float64, gap color.Color) {
	u := size / 100
	ell := func(t float64) (float64, float64) {
		a := -32 * math.Pi / 180
		ex, ey := 47*math.Cos(t), 19*math.Sin(t)
		return x + (50+ex*math.Cos(a)-ey*math.Sin(a))*u, y + (50+ex*math.Sin(a)+ey*math.Cos(a))*u
	}
	half := func(t0, t1, w float64, col color.Color) {
		n := 48
		px, py := ell(t0)
		for i := 1; i <= n; i++ {
			qx, qy := ell(t0 + (t1-t0)*float64(i)/float64(n))
			c.Line(px, py, qx, qy, w*u, col)
			px, py = qx, qy
		}
	}
	// back half of the ring, behind the server
	half(math.Pi, 2*math.Pi, 6.5, cAcc)
	for i := 0; i < 3; i++ {
		c.RR(x+25*u, y+(25+17.75*float64(i))*u, 50*u, 14.5*u, 4.5*u, cLogo)
	}
	c.Circle(x+66*u, y+32.25*u, 3.3*u, cAcc)
	c.Circle(x+66*u, y+50*u, 3.3*u, cAcc)
	// front half, with a gap so it passes in front of the server
	half(0, math.Pi, 13, gap)
	half(0, math.Pi, 6.5, cAcc)
}

// helper for full-screen dimming
func (c *Canvas) Dim(a float64) {
	draw.Draw(c.img, c.img.Rect, image.NewUniform(rgba(0x000000, a)), image.Point{}, draw.Over)
}

type vectorRasterizer = vector.Rasterizer
