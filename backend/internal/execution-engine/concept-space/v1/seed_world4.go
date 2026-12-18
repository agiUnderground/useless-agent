package conceptspace

import (
	"fmt"
	"strings"
)

// seedTheWorld4 adds the common vocabulary of a Linux desktop in bulk: the
// controls of its interfaces, files and folders, the command line, the web
// and the network, media, system settings, time and states, the actions one
// performs, relations between things, and the popular programs.
// fmAskable are the file-manager things a request can be about.
var fmAskable = map[string]bool{"trash": true, "restore": true, "show hidden files": true, "sort by name": true, "sort by size": true, "sort by date": true,
	"open in terminal": true, "copy path": true, "extract here": true, "compress": true, "new document": true, "duplicate file": true,
	"bookmarks": true, "recent files": true, "hidden file": true, "hidden folder": true}

func seedTheWorld4(g *Graph) {
	add := func(id, name, desc, kind, parent string, alias ...string) {
		if _, ok := g.Get(id); ok {
			return
		}
		c := &Concept{ID: id, Name: name, Description: desc, Kind: kind, Aliases: alias, Prior: 0.3, FalsePositive: 0.15, Taskable: kind != KindRelation}
		g.AddConcept(c)
		if parent != "" {
			if _, ok := g.Get(parent); ok {
				g.AddEdge(id, parent, RelIsA, 0.95, nil)
			}
		}
	}
	group := func(prefix, kind, parent, descFmt string, names []string) {
		for _, n := range names {
			id := prefix + "." + strings.ReplaceAll(strings.ToLower(n), " ", "-")
			add(id, n, fmt.Sprintf(descFmt, n), kind, parent, strings.ToLower(n))
			if prefix == "fm" { // only what one can ask for; the rest is recognized on screen
				if c, ok := g.Get(id); ok && !fmAskable[n] {
					c.Taskable, c.Passive = false, true
				}
			}
			switch prefix {
			case "ui":
				g.AddEdge(id, "desktop-environment", RelRequires, 0.9, nil)
				g.AddEdge(id, "act.click", RelAffords, 0.6, nil)
			case "fm":
				g.AddEdge(id, "desktop.file-manager", RelLocated, 0.7, map[string]any{"of": "desktop.file-manager"})
			case "term":
				g.AddEdge(id, "terminal", RelRequires, 0.9, nil)
				g.AddEdge(id, "act.type", RelAffords, 0.6, nil)
			case "net":
				g.AddEdge(id, "act.open", RelAffords, 0.6, nil)
			case "media":
				g.AddEdge(id, "act.set", RelAffords, 0.6, nil)
			case "sys":
				g.AddEdge(id, "desktop.settings", RelIsA, 0.9, nil)
				g.AddEdge(id, "act.open", RelAffords, 0.85, nil)
				g.AddEdge(id, "act.set", RelAffords, 0.7, nil)
			case "app":
				g.AddEdge(id, "act.open", RelAffords, 0.9, nil)
				g.AddEdge(id, "desktop.window", RelHasPart, 0.9, nil)
				g.AddEdge(id, "process", RelIsA, 0.9, nil)
			case "act":
				g.AddEdge(id, "change", RelCauses, 0.9, nil)
			}
		}
	}
	// 79 ui
	group("ui", KindDesktop, "", "a %s of a desktop application's interface", []string{
		"toolbar", "status bar", "scroll bar", "tab bar", "tab", "breadcrumb",
		"address bar", "search box", "checkbox", "radio button", "toggle switch", "slider",
		"spinner", "progress bar", "list view", "grid view", "tree view", "icon view",
		"split view", "sidebar", "pane", "tooltip", "notification", "toast",
		"badge", "avatar", "menu bar", "submenu", "separator", "resize handle",
		"splitter", "accordion", "pagination", "stepper", "command palette", "hover card",
		"popover", "sheet", "drawer", "spin box", "text area", "number field",
		"date picker", "time picker", "color picker", "file picker", "font picker", "combo box",
		"list box", "table", "header row", "filter bar", "sort button", "view switcher",
		"navigation bar", "back button", "forward button", "reload button", "home button", "menu button",
		"more button", "overflow menu", "check menu item", "radio menu item", "image view", "preview pane",
		"details pane", "thumbnail", "placeholder", "banner", "alert", "message box",
		"confirmation dialog", "file dialog", "print dialog", "about dialog", "welcome screen", "splash screen",
		"empty state",
	})
	// 52 fm
	group("fm", KindDesktop, "", "%s in a file manager", []string{
		"file name", "file extension", "file size", "file type", "hidden file", "hidden folder",
		"symbolic link", "archive", "compressed file", "read-only file", "temporary file", "backup",
		"trash", "recent files", "bookmarks", "mounts", "network places", "root folder",
		"parent folder", "subfolder", "home folder", "documents", "downloads", "pictures",
		"music", "videos", "templates", "configuration folder", "log file", "clipboard",
		"selection", "file preview", "file properties", "permissions", "owner", "group",
		"modification date", "creation date", "sort by name", "sort by size", "sort by date", "ascending",
		"descending", "show hidden files", "open in terminal", "open with", "copy path", "restore",
		"extract here", "compress", "new document", "duplicate file",
	})
	// 59 term
	group("term", KindSoftware, "", "%s of the command line", []string{
		"shell", "command prompt", "command history", "tab completion", "man page", "help flag",
		"version flag", "standard input", "standard output", "standard error", "exit code", "environment variable",
		"PATH", "alias", "script", "shebang", "pipe", "redirection",
		"wildcard", "glob", "regular expression", "grep", "sed", "awk",
		"find", "xargs", "tar", "gzip", "zip", "unzip",
		"chmod", "chown", "sudo", "root user", "package manager", "package",
		"repository", "dependency", "systemd", "service", "unit file", "journal",
		"cron", "background process", "foreground process", "signal", "kill", "nice",
		"env", "export", "source", "disk usage", "memory usage", "cpu usage",
		"load average", "uptime", "kernel", "driver", "module",
	})
	// 52 net
	group("net", KindDesktop, "", "%s of the web and the network", []string{
		"browser", "browser tab", "tab strip", "bookmark", "bookmarks bar", "history",
		"downloads", "download", "upload", "private window", "incognito", "search engine",
		"search results", "search suggestion", "hyperlink", "link", "form", "submit button",
		"cookie", "cache", "session cookie", "local storage", "certificate", "https",
		"http", "dns", "domain name", "ip address", "port", "localhost",
		"hostname", "firewall", "proxy", "vpn", "wifi", "ethernet",
		"router", "gateway", "subnet", "ping", "latency", "bandwidth",
		"offline", "online", "connection", "reconnect", "server", "client",
		"api", "request", "response", "status code",
	})
	// 41 media
	group("media", KindDesktop, "", "%s of images, sound and video", []string{
		"image viewer", "photo", "video", "video player", "audio", "music",
		"volume", "mute", "microphone", "camera", "playlist", "subtitle",
		"subtitle track", "aspect ratio", "frame rate", "resolution", "pixel density", "zoom",
		"rotate", "crop", "resize", "scale", "flip", "filter",
		"layer", "brush", "canvas", "selection tool", "eraser", "color palette",
		"rgb value", "hex color", "transparency", "opacity", "gradient", "blur",
		"sharpen", "brightness", "contrast", "saturation", "hue",
	})
	// 55 sys
	group("sys", KindDesktop, "", "%s of the system's settings", []string{
		"display settings", "resolution setting", "refresh rate", "night light", "dark mode toggle", "light mode",
		"theme", "icon theme", "font", "font size", "text scaling", "display scaling",
		"keyboard layout", "keyboard shortcut", "mouse speed", "double-click speed", "touchpad", "touchpad tap",
		"bluetooth", "bluetooth device", "printer", "scanner", "power settings", "battery",
		"screen brightness", "volume level", "users", "user account", "password", "date and time",
		"time zone", "language", "region", "privacy", "default applications", "startup applications",
		"autostart", "animations", "wallpaper settings", "screensaver settings", "lock delay", "software updates",
		"software sources", "updates", "about system", "system information", "disk", "partition",
		"storage", "removable drive", "mount", "unmount", "eject", "safe removal",
		"notification settings",
	})
	// Direct commands for common system settings pages (inheriting desktop.settings as fallback).
	for _, sc := range []struct {
		id, cmd, de string
		p           float64
	}{
		{"sys.display-settings", "xfce4-display-settings", "xfce", 0.9},
		{"sys.display-settings", "kcmshell6 kcm_kscreen", "kde", 0.9},
		{"sys.display-settings", "kcmshell5 kcm_kscreen", "kde", 0.8},
		{"sys.display-settings", "gnome-control-center display", "gnome", 0.9},
		{"sys.power-settings", "xfce4-power-manager-settings", "xfce", 0.9},
		{"sys.power-settings", "kcmshell6 kcm_powerdevilprofilesconfig", "kde", 0.85},
		{"sys.power-settings", "gnome-control-center power", "gnome", 0.9},
		{"sys.wallpaper-settings", "xfdesktop-settings", "xfce", 0.9},
		{"sys.wallpaper-settings", "gnome-control-center background", "gnome", 0.9},
	} {
		meta := map[string]any{"cmd": sc.cmd}
		if sc.de != "" {
			meta["requires"] = sc.de
		}
		g.AddEdge(sc.id, "command", RelDoneBy, sc.p, meta)
	}
	// 13 time
	group("time", KindAbstract, "time", "%s as a span of time", []string{
		"millisecond", "second", "minute", "hour", "day", "week",
		"month", "timeout", "delay", "interval", "deadline", "schedule",
		"frequency",
	})
	// 22 state
	group("state", KindAbstract, "state", "being %s", []string{
		"instant", "gradual", "idle", "busy", "loading", "finished",
		"failed", "pending", "ready", "waiting", "running", "stopped",
		"paused", "resumed", "enabled", "disabled", "visible", "hidden",
		"collapsed", "expanded", "active", "inactive",
	})
	// 87 act
	group("act", KindAction, "change", "%s", []string{
		"scroll up", "scroll down", "scroll left", "scroll right", "drag and drop", "select all",
		"deselect", "copy", "paste", "cut", "undo", "redo",
		"save", "save as", "export", "import", "print", "preview",
		"zoom in", "zoom out", "fit to screen", "rotate left", "rotate right", "flip horizontal",
		"flip vertical", "align left", "align right", "center", "distribute", "group",
		"ungroup", "lock position", "unlock position", "enable", "disable", "install",
		"uninstall", "update", "upgrade", "reboot", "shutdown", "suspend",
		"hibernate", "log out", "switch user", "mute", "unmute", "play",
		"pause", "stop", "record", "skip", "repeat", "shuffle",
		"subscribe", "share", "send", "receive", "download", "upload",
		"attach", "detach", "expand", "collapse", "pin", "unpin",
		"bookmark", "filter", "sort", "search", "replace", "clear",
		"reset", "apply", "revert", "confirm", "cancel", "next",
		"previous", "open in new tab", "open in new window", "close tab", "close other tabs", "reopen closed tab",
		"mute tab", "move to trash", "empty trash",
	})
	// 29 rel
	group("rel", KindRelation, "relation", "%s", []string{
		"contains", "opens", "closes", "depends on", "alternative to", "conflicts with",
		"precedes", "follows", "same as", "opposite of", "prevents", "allows",
		"blocks", "hides", "shows", "measures", "unit of", "larger than",
		"smaller than", "inside", "outside", "next to", "left of", "right of",
		"owned by", "created by", "used by", "required by", "version of",
	})
	// 53 app
	group("app", KindSoftware, "program", "the %s program", []string{
		"text editor", "ide", "code editor", "calculator", "calendar", "task manager",
		"system monitor", "archive manager", "disk utility", "terminal emulator", "pdf viewer", "ebook reader",
		"office suite", "word processor", "spreadsheet", "presentation", "drawing app", "paint app",
		"screenshot tool", "screen recorder", "audio editor", "video editor", "image editor", "media player",
		"podcast", "radio", "maps", "weather", "mail client", "contacts",
		"chat", "irc client", "torrent client", "remote desktop", "virtual machine", "emulator",
		"file comparison", "dictionary", "translator", "notes app", "to-do list", "password manager",
		"launcher", "app store", "theme selector", "font viewer", "character map", "disk usage analyzer",
		"log viewer", "package installer", "update manager", "backup tool", "clipboard manager",
	})
}
