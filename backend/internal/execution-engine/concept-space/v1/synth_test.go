package conceptspace

import (
	"image"
	"image/color"

	"useless-agent/internal/ocr"
)

// synthScreen builds a simplified XFCE-like screen: black desktop, a light
// top panel with an applications button (blue icon, dark text blocks, arrow)
// at the left and grey systray blocks at the right.
type synthScreen struct {
	img *image.RGBA
}

func newSynthScreen(w, h int) *synthScreen {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	fill(img, Rect{0, 0, w, h}, color.RGBA{0, 0, 0, 255})
	return &synthScreen{img: img}
}

func fill(img *image.RGBA, r Rect, c color.RGBA) {
	for y := r.Y0; y < r.Y1; y++ {
		for x := r.X0; x < r.X1; x++ {
			img.SetRGBA(x, y, c)
		}
	}
}

var (
	panelColor  = color.RGBA{0xf6, 0xf5, 0xf4, 255}
	borderColor = color.RGBA{0xb2, 0xac, 0xa6, 255}
	iconBlue    = color.RGBA{0x00, 0xaa, 0xde, 255}
	iconDark    = color.RGBA{0x07, 0x0c, 0x0f, 255}
	textDark    = color.RGBA{0x22, 0x22, 0x22, 255}
	greyBlock   = color.RGBA{0xad, 0xac, 0xab, 255}
	menuColor   = color.RGBA{0xf7, 0xf7, 0xf7, 255}
)

// withPanel draws a 27px top panel with a border row.
func (s *synthScreen) withPanel() *synthScreen {
	fill(s.img, Rect{0, 0, 1920, 26}, panelColor)
	fill(s.img, Rect{0, 26, 1920, 27}, borderColor)
	return s
}

// withApplicationsButton draws the icon, a text-like run of dark blocks and an arrow.
func (s *synthScreen) withApplicationsButton() *synthScreen {
	fill(s.img, Rect{2, 5, 16, 21}, iconBlue)
	fill(s.img, Rect{6, 12, 13, 15}, iconDark)
	for i := 0; i < 12; i++ {
		x := 17 + i*7
		fill(s.img, Rect{x, 8, x + 4, 20}, textDark)
	}
	fill(s.img, Rect{99, 8, 103, 12}, textDark)
	fill(s.img, Rect{104, 8, 108, 17}, greyBlock)
	return s
}

// withSystray draws grey blocks at the right end of the panel.
func (s *synthScreen) withSystray() *synthScreen {
	fill(s.img, Rect{1615, 0, 1646, 27}, greyBlock)
	fill(s.img, Rect{1666, 0, 1696, 27}, greyBlock)
	return s
}

// withMenu draws a popup menu below the button.
func (s *synthScreen) withMenu() *synthScreen {
	fill(s.img, Rect{0, 27, 500, 527}, menuColor)
	fill(s.img, Rect{20, 60, 200, 90}, color.RGBA{0x34, 0x65, 0xa4, 255})
	for i := 0; i < 8; i++ {
		fill(s.img, Rect{20, 120 + i*40, 34, 134 + i*40}, iconBlue)
		fill(s.img, Rect{44, 124 + i*40, 220, 130 + i*40}, textDark)
	}
	return s
}

// ocrStub returns fixed labels for the synthetic screen: the applications
// label where the text blocks are, and "root" at the right end.
func ocrStub(image.Image) []ocr.TesseractBoundingBox {
	return []ocr.TesseractBoundingBox{
		{Text: "Applications", Confidence: 92, BoundingBox: ocr.Box{XMin: 17, YMin: 8, XMax: 101, YMax: 20}},
		{Text: "root", Confidence: 80, BoundingBox: ocr.Box{XMin: 1870, YMin: 8, XMax: 1920, YMax: 20}},
	}
}
