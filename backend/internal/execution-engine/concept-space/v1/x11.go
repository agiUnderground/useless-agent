package conceptspace

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/BurntSushi/xgb"
	"github.com/BurntSushi/xgb/xproto"
)

// x11Window is the compact description of a mapped X11 window used by the
// X11 prober.
type x11Window struct {
	ID               uint32 `json:"id"`
	Title            string `json:"title"`
	Class            string `json:"class"`
	Instance         string `json:"instance"`
	Type             string `json:"type"`
	X                int    `json:"x"`
	Y                int    `json:"y"`
	Width            int    `json:"width"`
	Height           int    `json:"height"`
	OverrideRedirect bool   `json:"overrideRedirect"`
	Active           bool   `json:"active"`
}

// X11Snapshot returns a JSON list of the mapped top-level windows of a
// display with their geometry, class and type. Unlike the host's window list
// it keeps untitled windows such as panels and popup menus.
func X11Snapshot(display string) (string, error) {
	if display != "" {
		if err := os.Setenv("DISPLAY", display); err != nil {
			return "", err
		}
	}
	conn, err := xgb.NewConn()
	if err != nil {
		return "", fmt.Errorf("x11 connect: %w", err)
	}
	defer conn.Close()
	setup := xproto.Setup(conn)
	screen := setup.DefaultScreen(conn)
	tree, err := xproto.QueryTree(conn, screen.Root).Reply()
	if err != nil {
		return "", fmt.Errorf("x11 query tree: %w", err)
	}
	sw, sh := int(screen.WidthInPixels), int(screen.HeightInPixels)
	activeID := uint32(0)
	if v := x11Property(conn, screen.Root, "_NET_ACTIVE_WINDOW"); len(v) >= 4 {
		activeID = xgb.Get32(v)
	}
	var windows []x11Window
	for _, win := range tree.Children {
		attrs, err := xproto.GetWindowAttributes(conn, win).Reply()
		if err != nil || attrs.MapState != xproto.MapStateViewable {
			continue
		}
		geom, err := xproto.GetGeometry(conn, xproto.Drawable(win)).Reply()
		if err != nil {
			continue
		}
		tr, err := xproto.TranslateCoordinates(conn, win, screen.Root, 0, 0).Reply()
		if err != nil {
			continue
		}
		w := x11Window{ID: uint32(win), X: int(tr.DstX), Y: int(tr.DstY), Width: int(geom.Width), Height: int(geom.Height), OverrideRedirect: attrs.OverrideRedirect, Active: uint32(win) == activeID}
		if w.Width < 20 || w.Height < 20 || w.X+w.Width <= 0 || w.Y+w.Height <= 0 || w.X >= sw || w.Y >= sh || w.X+w.Width <= -50 || w.Y+w.Height <= -50 {
			continue
		}
		w.Instance, w.Class = x11WMClass(conn, win)
		w.Title = x11WMName(conn, win)
		w.Type = x11WindowType(conn, win)
		windows = append(windows, w)
	}
	raw, err := json.Marshal(map[string]interface{}{"windows": windows})
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

// x11Property reads a window property (nil when absent).
func x11Property(conn *xgb.Conn, win xproto.Window, name string) []byte {
	atom, err := xproto.InternAtom(conn, true, uint16(len(name)), name).Reply()
	if err != nil {
		return nil
	}
	reply, err := xproto.GetProperty(conn, false, win, atom.Atom, xproto.AtomAny, 0, 1<<16).Reply()
	if err != nil {
		return nil
	}
	return reply.Value
}

// x11WMClass returns (instance, class) from WM_CLASS.
func x11WMClass(conn *xgb.Conn, win xproto.Window) (string, string) {
	v := x11Property(conn, win, "WM_CLASS")
	parts := strings.Split(strings.TrimRight(string(v), "\x00"), "\x00")
	if len(parts) >= 2 {
		return parts[0], parts[1]
	}
	if len(parts) == 1 {
		return "", parts[0]
	}
	return "", ""
}

// x11WMName returns the window title (_NET_WM_NAME or WM_NAME).
func x11WMName(conn *xgb.Conn, win xproto.Window) string {
	if v := x11Property(conn, win, "_NET_WM_NAME"); len(v) > 0 {
		return strings.TrimRight(string(v), "\x00")
	}
	v := x11Property(conn, win, "WM_NAME")
	return strings.TrimRight(string(v), "\x00")
}

// x11WindowType returns the lower-cased _NET_WM_WINDOW_TYPE ("normal" by default).
func x11WindowType(conn *xgb.Conn, win xproto.Window) string {
	v := x11Property(conn, win, "_NET_WM_WINDOW_TYPE")
	if len(v) < 4 {
		return "normal"
	}
	name, err := xproto.GetAtomName(conn, xproto.Atom(xgb.Get32(v))).Reply()
	if err != nil {
		return "normal"
	}
	return strings.ToLower(strings.TrimPrefix(name.Name, "_NET_WM_WINDOW_TYPE_"))
}
