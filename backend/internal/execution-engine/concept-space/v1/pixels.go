package conceptspace

import (
	"image"
)

// rgb is a 24-bit color.
type rgb struct{ R, G, B uint8 }

// toRGB converts an image into a dense RGB buffer (fast path for RGBA-like
// images, which is what the screenshot capture produces).
func toRGB(img image.Image) ([]rgb, int, int) {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	pix := make([]rgb, w*h)
	switch im := img.(type) {
	case *image.RGBA:
		for y := 0; y < h; y++ {
			row := im.Pix[(y+b.Min.Y)*im.Stride:]
			for x := 0; x < w; x++ {
				i := (x + b.Min.X) * 4
				pix[y*w+x] = rgb{row[i], row[i+1], row[i+2]}
			}
		}
	case *image.NRGBA:
		for y := 0; y < h; y++ {
			row := im.Pix[(y+b.Min.Y)*im.Stride:]
			for x := 0; x < w; x++ {
				i := (x + b.Min.X) * 4
				a := uint32(row[i+3])
				if a == 0 {
					continue
				}
				r := uint32(row[i]) * 0xff / a
				g := uint32(row[i+1]) * 0xff / a
				bb := uint32(row[i+2]) * 0xff / a
				pix[y*w+x] = rgb{uint8(r), uint8(g), uint8(bb)}
			}
		}
	default:
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				r, g, bb, _ := img.At(x+b.Min.X, y+b.Min.Y).RGBA()
				pix[y*w+x] = rgb{uint8(r >> 8), uint8(g >> 8), uint8(bb >> 8)}
			}
		}
	}
	return pix, w, h
}

// similar reports whether two colors are within tol on every channel.
func similar(a, b rgb, tol int) bool {
	d := int(a.R) - int(b.R)
	if d > tol || d < -tol {
		return false
	}
	d = int(a.G) - int(b.G)
	if d > tol || d < -tol {
		return false
	}
	d = int(a.B) - int(b.B)
	return d <= tol && d >= -tol
}

// dist is the maximum per-channel difference.
func dist(a, b rgb) int {
	d1 := int(a.R) - int(b.R)
	if d1 < 0 {
		d1 = -d1
	}
	d2 := int(a.G) - int(b.G)
	if d2 < 0 {
		d2 = -d2
	}
	d3 := int(a.B) - int(b.B)
	if d3 < 0 {
		d3 = -d3
	}
	return max(d1, max(d2, d3))
}

// downscale averages factor×factor blocks.
func downscale(pix []rgb, w, h, factor int) ([]rgb, int, int) {
	ow, oh := (w+factor-1)/factor, (h+factor-1)/factor
	out := make([]rgb, ow*oh)
	for oy := 0; oy < oh; oy++ {
		for ox := 0; ox < ow; ox++ {
			var r, g, b, n int
			for y := oy * factor; y < min(h, (oy+1)*factor); y++ {
				for x := ox * factor; x < min(w, (ox+1)*factor); x++ {
					c := pix[y*w+x]
					r += int(c.R)
					g += int(c.G)
					b += int(c.B)
					n++
				}
			}
			out[oy*ow+ox] = rgb{uint8(r / n), uint8(g / n), uint8(b / n)}
		}
	}
	return out, ow, oh
}

// component is a connected set of similar-color pixels on a grid.
type component struct {
	ID               int
	Rect             Rect // grid coordinates, X1/Y1 exclusive
	Area             int
	SumR, SumG, SumB int64
}

// Mean returns the mean color of the component.
func (c component) Mean() rgb {
	if c.Area == 0 {
		return rgb{}
	}
	return rgb{uint8(c.SumR / int64(c.Area)), uint8(c.SumG / int64(c.Area)), uint8(c.SumB / int64(c.Area))}
}

// Fill returns the fraction of the bounding box covered by the component.
func (c component) Fill() float64 {
	a := c.Rect.Area()
	if a == 0 {
		return 0
	}
	return float64(c.Area) / float64(a)
}

// components finds 4-connected components of similar colors (union-find over
// left/top neighbors). tol is the per-channel tolerance.
func components(pix []rgb, w, h, tol int) []component {
	if w <= 0 || h <= 0 {
		return nil
	}
	parent := make([]int, w*h)
	for i := range parent {
		parent[i] = i
	}
	var find func(int) int
	find = func(i int) int {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	union := func(a, b int) {
		ra, rb := find(a), find(b)
		if ra != rb {
			parent[rb] = ra
		}
	}
	for y := 0; y < h; y++ {
		row := y * w
		for x := 0; x < w; x++ {
			i := row + x
			c := pix[i]
			if x > 0 && similar(c, pix[i-1], tol) {
				union(i, i-1)
			}
			if y > 0 && similar(c, pix[i-w], tol) {
				union(i, i-w)
			}
		}
	}
	index := make(map[int]int, 1024)
	out := make([]component, 0, 1024)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			i := y*w + x
			root := find(i)
			idx, ok := index[root]
			if !ok {
				idx = len(out)
				index[root] = idx
				out = append(out, component{ID: idx, Rect: Rect{X0: x, Y0: y, X1: x + 1, Y1: y + 1}})
			}
			c := &out[idx]
			c.Area++
			c.SumR += int64(pix[i].R)
			c.SumG += int64(pix[i].G)
			c.SumB += int64(pix[i].B)
			if x+1 > c.Rect.X1 {
				c.Rect.X1 = x + 1
			}
			if y+1 > c.Rect.Y1 {
				c.Rect.Y1 = y + 1
			}
		}
	}
	return out
}

// scaled converts a grid rectangle to full-resolution coordinates.
func scaled(r Rect, factor, fullW, fullH int) Rect {
	out := Rect{X0: r.X0 * factor, Y0: r.Y0 * factor, X1: r.X1 * factor, Y1: r.Y1 * factor}
	return out.Clamp(fullW, fullH)
}

// modeColor returns the dominant color of a region and the share of its
// pixels within tol of it.
func modeColor(pix []rgb, w, h int, r Rect, tol int) (rgb, float64) {
	r = r.Clamp(w, h)
	n := r.Area()
	if n == 0 {
		return rgb{}, 0
	}
	type bucket struct {
		n          int
		sr, sg, sb int64
	}
	hist := make(map[uint32]*bucket, 256)
	for y := r.Y0; y < r.Y1; y++ {
		for x := r.X0; x < r.X1; x++ {
			c := pix[y*w+x]
			key := uint32(c.R>>3)<<10 | uint32(c.G>>3)<<5 | uint32(c.B>>3)
			b := hist[key]
			if b == nil {
				b = &bucket{}
				hist[key] = b
			}
			b.n++
			b.sr += int64(c.R)
			b.sg += int64(c.G)
			b.sb += int64(c.B)
		}
	}
	var best *bucket
	for _, b := range hist {
		if best == nil || b.n > best.n {
			best = b
		}
	}
	mode := rgb{uint8(best.sr / int64(best.n)), uint8(best.sg / int64(best.n)), uint8(best.sb / int64(best.n))}
	count := 0
	for y := r.Y0; y < r.Y1; y++ {
		for x := r.X0; x < r.X1; x++ {
			if similar(pix[y*w+x], mode, tol) {
				count++
			}
		}
	}
	return mode, float64(count) / float64(n)
}

// rowShare returns the fraction of a row within tol of color c.
func rowShare(pix []rgb, w, h, y int, c rgb, tol int) float64 {
	if y < 0 || y >= h || w == 0 {
		return 0
	}
	count := 0
	for x := 0; x < w; x++ {
		if similar(pix[y*w+x], c, tol) {
			count++
		}
	}
	return float64(count) / float64(w)
}

// rowMode returns the dominant color of a row and its share.
func rowMode(pix []rgb, w, h, y int, tol int) (rgb, float64) {
	if y < 0 || y >= h || w == 0 {
		return rgb{}, 0
	}
	return modeColor(pix, w, h, Rect{X0: 0, Y0: y, X1: w, Y1: y + 1}, tol)
}
