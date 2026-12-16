package conceptspace

import (
	"image"
	"image/color"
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
		fill(s.img, Rect{44, 122 + i*40, 220, 132 + i*40}, textDark) // text-like bars, 10px tall
	}
	return s
}

var (
	windowBody   = color.RGBA{0xf0, 0xf0, 0xf0, 255}
	windowHeader = color.RGBA{0xc4, 0xc4, 0xc4, 255}
	buttonFace   = color.RGBA{0xe4, 0xe4, 0xe4, 255}
	lightText    = color.RGBA{0xdc, 0xdc, 0xdc, 255}
	green        = color.RGBA{0x30, 0xb0, 0x50, 255}
	orange       = color.RGBA{0xf0, 0x90, 0x20, 255}
)

// drawMenu paints a popup: a light panel with a left column of small icons
// and rows of text-like bars, like an application menu.
func drawMenu(img *image.RGBA, r Rect) {
	fill(img, r, menuColor)
	for i := 0; r.Y0+60+i*26 < r.Y1-20; i++ {
		y := r.Y0 + 60 + i*26
		fill(img, Rect{r.X0 + 8, y, r.X0 + 22, y + 14}, iconBlue)
		fill(img, Rect{r.X0 + 28, y + 2, r.X0 + 28 + 60 + (i%3)*12, y + 12}, textDark)
	}
}

// withOpenMenu draws the applications menu below the applications button.
func (s *synthScreen) withOpenMenu() *synthScreen {
	drawMenu(s.img, Rect{0, 27, 170, 300})
	return s
}

// withWindow draws a window with a header, a title and window buttons at the
// right end of the header; the close button is the rightmost.
func (s *synthScreen) withWindow(r Rect) *synthScreen {
	fill(s.img, r, windowBody)
	fill(s.img, Rect{r.X0, r.Y0, r.X1, r.Y0 + 28}, windowHeader)
	for i := 0; i < 6; i++ { // title text
		x := r.X0 + 12 + i*7
		fill(s.img, Rect{x, r.Y0 + 9, x + 4, r.Y0 + 20}, textDark)
	}
	// three buttons: minimize, maximize, close (rightmost), each with a glyph
	for i, bx := range []int{r.X1 - 96, r.X1 - 64, r.X1 - 32} {
		fill(s.img, Rect{bx, r.Y0 + 2, bx + 28, r.Y0 + 26}, buttonFace)
		gx, gy := bx+9, r.Y0+9
		switch i {
		case 0:
			fill(s.img, Rect{gx, gy + 8, gx + 10, gy + 10}, textDark)
		case 1:
			fill(s.img, Rect{gx, gy, gx + 10, gy + 2}, textDark)
			fill(s.img, Rect{gx, gy + 8, gx + 10, gy + 10}, textDark)
			fill(s.img, Rect{gx, gy, gx + 2, gy + 10}, textDark)
			fill(s.img, Rect{gx + 8, gy, gx + 10, gy + 10}, textDark)
		default:
			for d := 0; d < 10; d++ { // an "x"
				fill(s.img, Rect{gx + d, gy + d, gx + d + 1, gy + d + 1}, textDark)
				fill(s.img, Rect{gx + 9 - d, gy + d, gx + 10 - d, gy + d + 1}, textDark)
			}
		}
	}
	return s
}

// withDesktopIcon draws a colorful icon with its name below it.
func (s *synthScreen) withDesktopIcon(r Rect) *synthScreen {
	fill(s.img, r, green)
	fill(s.img, Rect{r.X0 + 8, r.Y0 + 8, r.X1 - 8, r.Y1 - 8}, orange)
	for i := 0; i < 4; i++ { // the icon's name, light text on the dark desktop
		x := r.X0 + i*12
		fill(s.img, Rect{x, r.Y1 + 4, x + 8, r.Y1 + 15}, lightText)
	}
	return s
}

var red = color.RGBA{0xe0, 0x20, 0x20, 255}
