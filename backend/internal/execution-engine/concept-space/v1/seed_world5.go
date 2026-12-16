package conceptspace

import (
	"fmt"
	"strings"
)

// seedTheWorld5 adds the finer vocabulary of the Linux desktop: the areas of
// a window and the parts around them, sidebars and panes, search, text input,
// lists and tables, buttons, scrolling, menus, dialogs, notifications, the
// pointer, KDE Plasma, Xfce and the other environments — and the file
// manager in detail, with its working area and its context menu.
func seedTheWorld5(g *Graph) {
	add := func(id, name, desc, kind, parent string, alias ...string) {
		if _, ok := g.Get(id); ok {
			return
		}
		c := &Concept{ID: id, Name: name, Description: desc, Kind: kind, Aliases: alias, Prior: 0.25, FalsePositive: 0.15, Taskable: true}
		g.AddConcept(c)
		if parent != "" {
			if _, ok := g.Get(parent); ok {
				g.AddEdge(id, parent, RelIsA, 0.9, nil)
			}
		}
	}
	group := func(prefix, kind, parent, descFmt string, names []string) {
		for _, n := range names {
			id := prefix + "." + strings.ReplaceAll(strings.ToLower(n), " ", "-")
			add(id, n, fmt.Sprintf(descFmt, n), kind, parent, strings.ToLower(n))
			if !(prefix == "kde" || prefix == "xfce" || prefix == "other") { // parts of an interface are recognized on screen, never asked for
				if c, ok := g.Get(id); ok {
					c.Taskable, c.Passive = false, true
				}
			}
			g.AddEdge(id, "desktop-environment", RelRequires, 0.9, nil)
			switch prefix {
			case "search", "text":
				g.AddEdge(id, "act.type", RelAffords, 0.7, nil)
			case "btn":
				g.AddEdge(id, "act.click", RelAffords, 0.8, nil)
			case "menu":
				g.AddEdge(id, "act.click", RelAffords, 0.7, nil)
			case "scroll":
				g.AddEdge(id, "act.scroll", RelAffords, 0.7, nil)
			case "fm":
				g.AddEdge(id, "desktop.file-manager", RelLocated, 0.8, map[string]any{"of": "desktop.file-manager"})
			}
		}
	}
	// 92 fm
	group("fm", KindDesktop, "", "%s of a file manager", []string{
		"working area", "file list", "file grid", "folder view", "icon caption", "folder icon",
		"file icon", "sort order", "view mode", "zoom level", "hidden files toggle", "show hidden files",
		"filter bar", "location entry", "type a location", "open location dialog", "path entry", "breadcrumb dropdown",
		"recent sidebar", "trash sidebar", "bookmarks sidebar", "copy to", "move to", "copy here",
		"move here", "link here", "paste into folder", "create new", "create new submenu", "new folder entry",
		"new file entry", "new document entry", "create folder dialog", "folder name field", "name field", "inline rename",
		"rename field", "confirm name", "name conflict", "replace dialog", "merge dialog", "skip dialog",
		"properties dialog", "general tab", "permissions tab", "open with tab", "share tab", "disk usage",
		"set as wallpaper", "send to", "compress to", "extract to", "mount archive", "iso image",
		"trash context menu", "restore from trash", "delete permanently", "empty trash confirmation", "invert selection", "select by pattern",
		"copy location", "paste location", "show in folder", "open containing folder", "reveal in file manager", "go to folder",
		"recent files list", "favorites", "pin folder", "quick access", "dual pane", "single pane",
		"filter by date", "filter by type", "search in current folder", "recursive search", "file preview pane", "metadata pane",
		"permissions row", "executable bit", "read write execute", "owner group others", "symbolic link arrow", "empty space",
		"file pane", "content pane", "item view", "details view", "compact view", "extra pane",
		"open as root", "open in terminal",
	})
	// 106 area
	group("area", KindDesktop, "desktop.window", "%s of a window", []string{
		"content area", "document area", "canvas area", "editor area", "drawing area", "preview area",
		"empty area", "blank area", "client area", "title area", "caption", "window frame",
		"window border", "window shadow", "window corner", "rounded corner", "resize corner", "system menu",
		"window list", "task list", "taskbar button", "pinned app", "running indicator", "window group",
		"stacked windows", "cascaded windows", "tiled windows", "snapping", "snap assist", "virtual desktop pager",
		"workspace switcher", "activities overview", "overview", "dashboard", "dock", "launchpad",
		"app grid", "favorites bar", "quick settings", "system tray", "tray icon", "tray arrow",
		"clock applet", "calendar applet", "notification area", "notification banner", "do not disturb", "flyout",
		"panel spacer", "panel handle", "applet", "plasmoid", "widget", "desktop widget",
		"sticky note", "screen edge", "hot corner", "working space", "workspace area", "desktop area",
		"root window", "window content", "window body", "window interior", "inner area", "usable area",
		"visible area", "scroll area", "viewport", "page area", "sheet area", "board",
		"artboard", "slide area", "timeline area", "playlist area", "message area", "conversation",
		"chat area", "reading area", "code area", "terminal area", "map area", "chart area",
		"table area", "form area", "settings area", "gallery", "thumbnail strip", "filmstrip",
		"status area", "footer", "header area", "top bar", "bottom bar", "edge panel",
		"floating toolbar", "floating window", "utility window", "palette window", "inspector window", "child window",
		"parent window", "modal window", "transient window", "splash area",
	})
	// 84 pane
	group("pane", KindDesktop, "desktop.window", "a %s beside the working area", []string{
		"sidebar", "left sidebar", "right sidebar", "places sidebar", "tree sidebar", "navigation pane",
		"folder pane", "folder tree", "places panel", "devices panel", "bookmarks pane", "information panel",
		"properties pane", "inspector", "layers panel", "toolbox", "tool palette", "ribbon",
		"menu ribbon", "side tabs", "split pane", "vertical split", "horizontal split", "column view",
		"miller columns", "cover flow", "preview sidebar", "filter sidebar", "search pane", "advanced search",
		"outline pane", "comments pane", "history pane", "snapshots pane", "variables pane", "debug pane",
		"console pane", "terminal pane", "output pane", "problems pane", "source control pane", "extensions pane",
		"notes pane", "tags pane", "attributes pane", "layers pane", "assets pane", "components pane",
		"styles pane", "colors pane", "swatches pane", "gradients pane", "patterns pane", "brushes pane",
		"fonts pane", "symbols pane", "library pane", "media pane", "effects pane", "transitions pane",
		"audio mixer", "project pane", "sequence pane", "bins pane", "metadata pane", "markers pane",
		"chapters pane", "index pane", "bookmarks panel", "page panel", "layers panel", "selection pane",
		"align pane", "transform pane", "path panel", "stroke panel", "fill panel", "opacity panel",
		"appearance pane", "layout pane", "position pane", "size pane", "spacing pane", "typography pane",
	})
	// 50 search
	group("search", KindDesktop, "desktop.text-field", "a %s for finding things", []string{
		"search bar", "search field", "search box", "search button", "magnifier icon", "clear search button",
		"search results list", "search filter", "search options", "search in folder", "search everywhere", "instant search",
		"find dialog", "find and replace", "find next", "find previous", "match case", "whole words",
		"regular expression search", "highlight matches", "replace all", "replace with", "search scope", "search history",
		"recent searches", "search suggestions", "global search", "quick search", "incremental search", "search as you type",
		"filter field", "query", "search term", "keyword", "search mode", "search category",
		"search by name", "search by content", "search by date", "search by size", "search by type", "save search",
		"smart folder", "search results count", "no results", "refine search", "advanced filter", "exclude term",
		"include term", "wildcard search",
	})
	// 79 text
	group("text", KindDesktop, "desktop.text-field", "%s of text input", []string{
		"text cursor", "caret", "insertion point", "selection highlight", "text selection", "word selection",
		"line selection", "input method", "autocomplete", "suggestion dropdown", "spelling underline", "red squiggle",
		"placeholder text", "input focus", "focus ring", "tab order", "field label", "required field",
		"error message", "validation", "character counter", "password reveal", "caps lock warning", "multiline field",
		"rich text", "plain text", "formatted text", "bullet list", "numbered list", "heading",
		"paragraph", "hyperlink in text", "emoji picker", "special characters", "word wrap", "line break",
		"indentation", "alignment menu", "font selector", "font size selector", "bold button", "italic button",
		"underline button", "strikethrough", "superscript", "subscript", "text color", "highlight color",
		"clear formatting", "undo typing", "redo typing", "paste as plain text", "paste special", "clipboard history",
		"cut selection", "select word", "select line", "select paragraph", "select all text", "move to start",
		"move to end", "delete word", "delete line", "backspace", "enter key", "shift enter",
		"tab character", "auto indent", "smart quotes", "spell check", "grammar check", "autocorrect",
		"text prediction", "voice typing", "dictation", "snippets", "text expansion", "macros",
		"keybindings",
	})
	// 88 grid
	group("grid", KindDesktop, "desktop.window", "%s of lists and tables", []string{
		"row", "column", "cell", "table header", "sticky header", "alternating rows",
		"zebra stripes", "hover highlight", "selected row", "multi select", "range select", "shift select",
		"ctrl select", "drag select", "rubber band selection", "marquee", "inline edit", "editable cell",
		"sort indicator", "sort arrow", "column resize", "freeze column", "row number", "line number",
		"gutter", "outline view", "collapsible section", "expander", "disclosure triangle", "tree expander",
		"child node", "parent node", "leaf node", "root node", "indent level", "tree line",
		"group header", "category header", "section header", "footer row", "total row", "summary row",
		"empty row", "placeholder row", "virtual scrolling", "infinite scroll", "lazy loading", "pagination control",
		"page size", "items per page", "first page", "last page", "next page", "previous page",
		"current page", "row height", "column width", "dense view", "comfortable view", "compact rows",
		"grid lines", "cell border", "cell padding", "cell alignment", "wrap text in cell", "truncate text",
		"tooltip on hover", "double click to edit", "single click to select", "right click menu", "context row menu", "drag handle",
		"reorder rows", "move up", "move down", "sort ascending", "sort descending", "group by",
		"ungroup", "expand all", "collapse all", "check all", "uncheck all", "toggle selection",
		"selection count", "filter chips", "active filters", "clear filters",
	})
	// 101 btn
	group("btn", KindDesktop, "desktop.button", "a %s", []string{
		"primary button", "secondary button", "default button", "destructive button", "split button", "dropdown button",
		"toggle button", "radio group", "button group", "icon button", "flat button", "ghost button",
		"link button", "pill button", "round button", "square button", "hamburger menu", "kebab menu",
		"meatball menu", "overflow button", "ellipsis button", "close icon", "minimize icon", "maximize icon",
		"restore icon", "fullscreen button", "exit fullscreen", "help button", "info button", "warning icon",
		"error icon", "success icon", "busy indicator", "skeleton", "shimmer", "disabled control",
		"greyed out", "read only field", "apply button", "reset button", "browse button", "choose button",
		"pick button", "select file button", "upload button", "download button", "refresh button", "sync button",
		"retry button", "run button", "build button", "debug button", "stop button", "start button",
		"pause button", "resume button", "test button", "deploy button", "publish button", "save all button",
		"discard button", "revert button", "commit button", "push button", "pull button", "merge button",
		"fetch button", "clone button", "share button", "invite button", "export button", "import button",
		"print button", "preview button", "edit button", "delete button", "remove button", "add button",
		"create button", "new button", "duplicate button", "copy button", "move button", "rename button",
		"archive button", "unarchive button", "mute button", "block button", "report button", "flag button",
		"follow button", "like button", "subscribe button", "join button", "leave button", "connect button",
		"disconnect button", "pair button", "scan button", "detect button", "calibrate button",
	})
	// 56 scroll
	group("scroll", KindDesktop, "desktop.panel", "%s for moving through content", []string{
		"scroll bar thumb", "scroll track", "scroll arrow", "smooth scrolling", "horizontal scroll", "vertical scroll",
		"scroll wheel", "touchpad scroll", "page up", "page down", "home key", "end key",
		"go to top", "go to bottom", "back navigation", "breadcrumb trail", "path bar", "location bar",
		"up button", "parent directory button", "recent locations", "history menu", "forward history", "navigation history",
		"back history", "tab history", "jump to", "go to line", "go to definition", "go back",
		"go forward", "scroll position", "scroll offset", "overscroll", "bounce", "scroll lock",
		"auto scroll", "fit width", "fit height", "actual size", "zoom level", "zoom slider",
		"zoom percentage", "reset zoom", "pan", "pan tool", "hand tool", "rotate view",
		"flip view", "mirror view", "grid toggle", "ruler toggle", "guide", "snap to grid",
		"snap to guides", "snap to objects",
	})
	// 74 menu
	group("menu", KindDesktop, "desktop.menu", "%s of menus", []string{
		"menu title", "menu heading", "menu separator", "menu checkbox", "menu radio item", "submenu arrow",
		"cascading menu", "popup menu", "dropdown list", "dropdown arrow", "list box popup", "combo popup",
		"picker popup", "context menu entry", "context menu separator", "shortcut hint", "accelerator", "mnemonic",
		"underlined letter", "menu icon", "disabled menu item", "highlighted menu item", "hovered item", "pinned menu",
		"tear off menu", "search in menu", "recent items menu", "favorites menu", "bookmarks menu", "file menu",
		"edit menu", "view menu", "go menu", "bookmarks menu bar", "tools menu", "help menu",
		"window menu", "application menu", "system menu", "settings menu", "account menu", "user menu",
		"profile menu", "share menu", "export menu", "sort menu", "filter menu", "layout menu",
		"display menu", "insert menu", "format menu", "selection menu", "layer menu", "image menu",
		"object menu", "table menu", "cell menu", "text menu", "paragraph menu", "debug menu",
		"run menu", "git menu", "branch menu", "commit menu", "tags menu", "palette menu",
		"command menu", "widget menu", "applet menu", "panel menu", "desktop menu", "background menu",
		"wallpaper menu", "display settings menu",
	})
	// 72 dlg
	group("dlg", KindDesktop, "desktop.dialog", "%s of dialogs and messages", []string{
		"dialog title", "dialog button bar", "ok button", "cancel button", "apply button", "close button",
		"yes button", "no button", "retry button", "skip button", "ignore button", "save button",
		"dont save button", "progress dialog", "busy dialog", "waiting dialog", "error dialog", "warning dialog",
		"information dialog", "question dialog", "confirmation checkbox", "dont ask again", "remember choice", "license agreement",
		"file overwrite prompt", "replace prompt", "merge prompt", "admin password prompt", "authentication prompt", "polkit dialog",
		"keyring prompt", "ssl warning", "certificate warning", "security warning", "disk full warning", "low battery warning",
		"update available", "restart required", "installation progress", "download progress", "copy progress", "transfer dialog",
		"connecting dialog", "disconnect prompt", "unsaved changes", "save changes prompt", "discard changes", "keep changes",
		"crash report", "error report", "bug report", "feedback dialog", "about box", "version info",
		"credits", "welcome dialog", "setup wizard", "onboarding", "first run", "login dialog",
		"sign in dialog", "sign up dialog", "forgot password", "two factor prompt", "verification code", "consent dialog",
		"terms of service", "privacy policy", "permissions prompt", "location prompt", "camera prompt", "microphone prompt",
	})
	// 37 note
	group("note", KindDesktop, "desktop.dialog", "%s", []string{
		"desktop notification", "toast message", "status message", "inline message", "alert bar", "badge count",
		"attention ping", "urgency", "critical notification", "notification history", "notification center", "clear notifications",
		"notification actions", "dismiss button", "snooze", "reply inline", "mark as read", "mark as unread",
		"mute conversation", "pin notification", "notification sound", "quiet hours", "focus mode", "do not disturb mode",
		"status line", "status text", "progress message", "completion message", "success message", "hint",
		"tip of the day", "coach mark", "walkthrough", "guided tour", "whats new", "changelog dialog",
		"release notes",
	})
	// 52 a11y
	group("a11y", KindDesktop, "", "%s of the pointer and input", []string{
		"accessibility menu", "screen reader", "magnifier", "high contrast", "large text", "on screen keyboard",
		"pointer size", "crosshair cursor", "text cursor", "resize cursor", "busy cursor", "hand cursor",
		"pointer cursor", "wait cursor", "grab cursor", "move cursor", "not allowed cursor", "cursor trail",
		"mouse pointer", "pointer position", "pointer speed", "double click", "triple click", "middle click",
		"right click", "left click", "click and hold", "long press", "drag threshold", "drop target",
		"drop zone", "drag ghost", "drag preview", "hover", "hover state", "pressed state",
		"focused state", "active state", "disabled state", "touch gesture", "swipe", "pinch",
		"rotate gesture", "tap", "two finger scroll", "natural scrolling", "pointer acceleration", "left handed mouse",
		"touchpad gestures", "stylus", "pen pressure", "eraser tip",
	})
	// 87 kde
	group("kde", KindDesktop, "", "%s of KDE Plasma", []string{
		"kickoff launcher", "application launcher", "plasma dashboard", "plasma widget toolbox", "add widgets panel", "panel settings",
		"panel edit mode", "arrange panels", "panel height slider", "panel alignment", "panel floating", "panel opacity",
		"panel pinning", "system tray settings", "digital clock widget", "icons only task manager", "task manager widget", "pager widget",
		"show desktop widget", "present windows", "window effects", "desktop effects", "krunner", "krunner window",
		"krunner results", "plasma notifications", "plasma vault", "klipper", "clipboard history plasmoid", "plasma discover",
		"discover updates", "system settings sidebar", "system settings pages", "icon only view", "breeze theme", "breeze dark",
		"plasma style", "global theme", "window decorations", "decoration buttons", "aurorae", "kwin rules",
		"kwin scripts", "virtual desktop grid", "desktop grid", "overview effect", "present windows effect", "kate",
		"konsole profile", "dolphin places", "dolphin tabs", "dolphin toolbar", "dolphin split view", "dolphin information panel",
		"dolphin terminal panel", "dolphin filter bar", "dolphin search bar", "dolphin location bar", "dolphin breadcrumbs", "dolphin create new",
		"dolphin new folder", "ark archive tool", "gwenview", "okular", "spectacle", "kdenlive",
		"krita", "kmail", "kontact", "akregator", "kopete", "konversation",
		"dolphin service menu", "servicemenu", "dolphin actions", "filelight", "partition manager", "muon",
		"apper", "kimtoy", "kcmshell", "plasmashell process", "kwin process", "kded",
		"kglobalaccel", "plasma session", "sddm greeter",
	})
	// 52 xfce
	group("xfce", KindDesktop, "", "%s of Xfce", []string{
		"whisker menu search", "whisker favorites", "whisker categories", "xfce4 panel", "panel items", "panel plugin",
		"panel preferences", "window buttons plugin", "launcher plugin", "clock plugin", "systray plugin", "show desktop plugin",
		"workspace switcher plugin", "xfwm4 window manager", "xfwm4 titlebar", "xfwm4 buttons", "xfdesktop", "desktop menu",
		"desktop icons settings", "thunar toolbar", "thunar side pane", "thunar path bar", "thunar statusbar", "thunar open location",
		"thunar custom actions", "mousepad", "ristretto", "parole", "xfce4 settings", "xfce4 appearance",
		"xfce4 session", "xfce4 power manager", "xfce4 notify", "xfce4 screenshooter", "xfce4 taskmanager", "xfce4 terminal tabs",
		"xfce4 terminal toolbar", "garcon menu", "tumbler", "xfconf", "xfwm4 compositing", "xfwm4 window snapping",
		"xfwm4 keyboard shortcuts", "whisker menu button", "applications menu plugin", "directory menu plugin", "places plugin", "clock plugin settings",
		"notification plugin", "pulseaudio plugin", "power manager plugin", "xfce4 mixer",
	})
	// 33 other
	group("other", KindDesktop, "", "%s", []string{
		"gnome shell", "top bar", "activities button", "app grid button", "dash to dock", "workspaces view",
		"quick settings menu", "notification list", "nautilus sidebar", "nautilus path bar", "gnome control center", "cinnamon menu",
		"mint menu", "mate menu", "mate panel", "unity launcher", "pantheon dock", "plank dock",
		"docky", "cairo dock", "lxpanel", "lxde menu", "lxqt panel", "budgie panel",
		" enlightenment shelf", "i3bar", "polybar", "waybar", "sway bar", "tint2",
		"openbox menu", "fluxbox toolbar", "boxpager",
	})
	// The working area: where the file manager shows the files. A right-click
	// on it opens the file manager's context menu, which offers to create a
	// folder; the name is typed after. (Dolphin: Create New > Folder, Thunar:
	// Create Folder, Nautilus: New Folder — all read as "new folder".)
	g.AddEdge("desktop.file-manager", "fm.working-area", RelHasPart, 0.97, map[string]any{"hard": true})
	g.AddEdge("fm.working-area", "rel.inside", RelLocated, 1.0, map[string]any{"of": "desktop.file-manager"})
	g.AddEdge("fm.working-area", "act.right-click", RelAffords, 0.95, nil)
	g.AddEdge("fm.working-area", "desktop.context-menu", RelExpect, 0.95, map[string]any{"after": []string{"act.right-click"}, "minMs": 100, "maxMs": 2000, "spatial": "rel.near"})
	if c, ok := g.Get("fm.new-folder-entry"); ok {
		c.Aliases = append(c.Aliases, "create folder", "create new folder", "new directory", "create directory")
		c.Taskable = false // a menu entry is found by its name on screen, never the object of a request
	}
	g.AddEdge("fm.create-new-submenu", "fm.new-folder-entry", RelHasPart, 0.8, nil)
	g.AddEdge("desktop.context-menu", "fm.new-folder-entry", RelHasPart, 0.6, nil)
	g.AddEdge("act.create", "act.right-click", RelMeans, 0.8, map[string]any{"scope": "folder", "target": "fm.working-area", "requires": "desktop.file-manager",
		"thenClick": "fm.new-folder-entry", "thenType": "name", "note": "right-click the file manager's working area, choose Create Folder in the context menu, type the name"})
	g.AddEdge("fm.working-area", "pixel.working-area", RelRepresents, 0.9, nil)
	if c, ok := g.Get("fm.working-area"); ok {
		c.Probers = append(c.Probers, "pixel.working-area")
	}

	// How long things take to show up or go away (nothing is instant): a
	// verification looks for a thing no earlier than it can appear and no
	// shorter than it can take — a big program needs seconds, a menu a
	// fraction of one. Specific concepts override their kind.
	durations := []struct {
		id           string
		minMs, maxMs float64
		note         string
	}{
		{"desktop.context-menu", 80, 900, "opens at once, closes in a blink"},
		{"desktop.dropdown", 80, 900, "opens at once"},
		{"desktop.tooltip", 400, 2000, "appears after the pointer rests"},
		{"desktop.menu", 150, 2000, "animates open"},
		{"desktop.applications-menu", 200, 3000, "a launcher menu takes a moment"},
		{"desktop.dialog", 200, 2000, "a dialog takes a moment"},
		{"note.desktop-notification", 100, 600, "shows at once"},
		{"de.lock-screen", 200, 2000, "locks or unlocks in a moment"},
		{"desktop.window", 150, 3500, "a small program's window"},
		{"desktop.window-header", 150, 3500, "with its window"},
		{"desktop.terminal", 300, 3500, "a terminal opens quickly"},
		{"desktop.file-manager", 300, 3500, "a file manager opens quickly"},
		{"desktop.text-editor", 400, 5000, "an editor takes a moment"},
		{"desktop.web-browser", 1500, 15000, "a browser takes seconds"},
		{"net.browser", 1500, 15000, "a browser takes seconds"},
		{"app.ide", 2000, 20000, "an IDE takes seconds"},
		{"app.office-suite", 2000, 20000, "an office suite takes seconds"},
		{"app.word-processor", 1500, 15000, "a word processor takes seconds"},
		{"app.spreadsheet", 1500, 15000, "a spreadsheet takes seconds"},
		{"app.video-editor", 3000, 30000, "a video editor takes many seconds"},
		{"app.image-editor", 2000, 20000, "an image editor takes seconds"},
		{"app.virtual-machine", 3000, 60000, "a virtual machine boots"},
		{"app.remote-desktop", 2000, 20000, "a remote desktop connects"},
		{"app.mail-client", 1500, 15000, "a mail program takes seconds"},
		{"background", 100, 2000, "a changed wallpaper shows in a moment"},
		{"file", 100, 1500, "a new file appears in its list"},
		{"folder", 100, 1500, "a new folder appears in its list"},
		{"desktop.panel", 100, 1500, "a panel redraws"},
	}
	for _, d := range durations {
		if _, ok := g.Get(d.id); ok {
			g.AddEdge(d.id, "time", RelDuration, 0.9, map[string]any{"minMs": d.minMs, "maxMs": d.maxMs, "note": d.note, "scope": "appear"})
		}
	}
}
