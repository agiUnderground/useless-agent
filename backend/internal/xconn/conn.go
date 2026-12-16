// Package xconn keeps one X11 connection per display for the whole process.
//
// The X library used here leaves two goroutines and its buffers behind for
// every connection ever opened, even after Close; the engine connects many
// times a second while it watches the screen, so connections are shared.
package xconn

import (
	"fmt"
	"os"
	"sync"

	"github.com/BurntSushi/xgb"
)

var (
	mu   sync.Mutex
	disp string
	conn *xgb.Conn
)

// Shared returns the process-wide connection to a display (the display of
// the environment when empty).
func Shared(display string) (*xgb.Conn, error) {
	mu.Lock()
	defer mu.Unlock()
	if conn != nil && disp == display {
		return conn, nil
	}
	if display != "" {
		if err := os.Setenv("DISPLAY", display); err != nil {
			return nil, fmt.Errorf("x11 display: %w", err)
		}
	}
	c, err := xgb.NewConn()
	if err != nil {
		return nil, fmt.Errorf("x11 connect: %w", err)
	}
	if conn != nil {
		conn.Close()
	}
	conn, disp = c, display
	return c, nil
}
