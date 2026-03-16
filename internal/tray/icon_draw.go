package tray

import (
	"image"
	"image/color"
	"image/draw"
	"math"

	"codeberg.org/daniel-ciaglia/systemd-tray/internal/model"
)

// iconSizes are the pixel dimensions supplied to the SNI pixmap array.
// The desktop shell picks the best fit.
var iconSizes = []int{16, 22, 32}

// DrawMatrix renders a dot-matrix icon of the given pixel size and returns
// raw ARGB32 bytes suitable for the SNI wire format.
//
// Grid sizing: minimum 2 columns × 1 row, maximum 9×9.
// Cells are square; the grid is centred within the icon.
// Dot edges are anti-aliased via sub-pixel coverage blending.
func DrawMatrix(states []model.UnitDisplayState, sizePx int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, sizePx, sizePx))

	// Fill background.
	bg := hexColor("#1b2031")
	draw.Draw(img, img.Bounds(), &image.Uniform{bg}, image.Point{}, draw.Src)

	n := len(states)
	if n == 0 {
		// Empty state: single small grey dot in the centre.
		drawCircleAA(img, float64(sizePx)/2, float64(sizePx)/2, float64(sizePx)/8, hexColor("#6b7280"))
		return toARGB32(img)
	}

	// Grid sizing: minimum 2 columns, maximum 9×9.
	cols := max(int(math.Ceil(math.Sqrt(float64(n)))), 2)
	cols = min(cols, 9)
	rows := min((n+cols-1)/cols, 9) // ceil division, capped at 9

	// Square cells sized to fit the larger dimension; grid is centred in the icon.
	cellSize := float64(sizePx) / float64(max(cols, rows))
	offsetX := (float64(sizePx) - float64(cols)*cellSize) / 2
	offsetY := (float64(sizePx) - float64(rows)*cellSize) / 2
	radius := cellSize * 0.35

	for i, state := range states {
		if i >= cols*rows {
			break // cap at grid capacity
		}
		row := i / cols
		col := i % cols
		cx := offsetX + (float64(col)+0.5)*cellSize
		cy := offsetY + (float64(row)+0.5)*cellSize
		drawCircleAA(img, cx, cy, radius, hexColor(state.DotColor()))
	}

	return toARGB32(img)
}

// MultiSizePixmaps returns ARGB32 pixel data at each standard icon size,
// formatted for the deedles.dev/tray icon pixmap property.
func MultiSizePixmaps(states []model.UnitDisplayState) []IconPixmap {
	result := make([]IconPixmap, len(iconSizes))
	for i, size := range iconSizes {
		result[i] = IconPixmap{
			Width:  size,
			Height: size,
			Data:   DrawMatrix(states, size),
		}
	}
	return result
}

// IconPixmap holds one size of ARGB32 icon data for SNI.
type IconPixmap struct {
	Width  int
	Height int
	Data   []byte // ARGB32 bytes: 4 bytes per pixel in ARGB order
}

// drawCircleAA fills a circle centred at (cx, cy) with radius r using
// sub-pixel coverage blending for anti-aliased edges.
func drawCircleAA(img *image.RGBA, cx, cy, r float64, c color.RGBA) {
	x0 := int(cx - r - 1)
	x1 := int(cx + r + 2)
	y0 := int(cy - r - 1)
	y1 := int(cy + r + 2)
	bounds := img.Bounds()
	for py := y0; py <= y1; py++ {
		for px := x0; px <= x1; px++ {
			if !image.Pt(px, py).In(bounds) {
				continue
			}
			// Distance from pixel centre to circle centre.
			dx := float64(px) + 0.5 - cx
			dy := float64(py) + 0.5 - cy
			dist := math.Sqrt(dx*dx + dy*dy)
			// coverage transitions from 1→0 over the outermost pixel.
			coverage := r + 0.5 - dist
			if coverage <= 0 {
				continue
			}
			if coverage >= 1 {
				img.SetRGBA(px, py, c)
				continue
			}
			// Alpha-blend dot colour over existing background pixel.
			dst := img.RGBAAt(px, py)
			img.SetRGBA(px, py, color.RGBA{
				R: uint8(float64(c.R)*coverage + float64(dst.R)*(1-coverage) + 0.5),
				G: uint8(float64(c.G)*coverage + float64(dst.G)*(1-coverage) + 0.5),
				B: uint8(float64(c.B)*coverage + float64(dst.B)*(1-coverage) + 0.5),
				A: uint8(float64(c.A)*coverage + float64(dst.A)*(1-coverage) + 0.5),
			})
		}
	}
}

// toARGB32 converts a Go image.RGBA (RGBA byte order) to ARGB32 bytes
// as required by the SNI D-Bus wire format.
// See research.md §3 Custom icon rendering recommendation.
func toARGB32(img *image.RGBA) []byte {
	bounds := img.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	out := make([]byte, w*h*4)
	for y := range h {
		for x := range w {
			i := img.PixOffset(x+bounds.Min.X, y+bounds.Min.Y)
			r := img.Pix[i+0]
			g := img.Pix[i+1]
			b := img.Pix[i+2]
			a := img.Pix[i+3]
			j := (y*w + x) * 4
			out[j+0] = a // ARGB: alpha first
			out[j+1] = r
			out[j+2] = g
			out[j+3] = b
		}
	}
	return out
}

// hexColor parses a "#rrggbb" hex string into a color.RGBA.
func hexColor(hex string) color.RGBA {
	if len(hex) != 7 || hex[0] != '#' {
		return color.RGBA{A: 0xff}
	}
	r := hexByte(hex[1], hex[2])
	g := hexByte(hex[3], hex[4])
	b := hexByte(hex[5], hex[6])
	return color.RGBA{R: r, G: g, B: b, A: 0xff}
}

func hexByte(hi, lo byte) byte {
	return nibble(hi)<<4 | nibble(lo)
}

func nibble(c byte) byte {
	switch {
	case c >= '0' && c <= '9':
		return c - '0'
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10
	}
	return 0
}
