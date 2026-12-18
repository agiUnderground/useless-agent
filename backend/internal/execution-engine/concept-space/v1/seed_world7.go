package conceptspace

import (
	"fmt"
	"strings"
)

// seedTheWorld7 scales the concept space to 10,000+ richly connected concepts
// covering epistemic/meta-reasoning (how to prove, disprove, estimate, and
// judge action importance), state-transition algebra (entity x state x
// transition), Linux file formats/CLI/system knowledge, visual-geometric
// patterns for real-time prober synthesis, and everyday physical/resource
// reasoning. Background/abstract concepts are marked Passive so they enrich
// graph reasoning without causing false-positive prompt matches.
func seedTheWorld7(g *Graph) {
	addPassive := func(id, name, desc, kind, parent string) {
		if _, ok := g.Get(id); ok {
			return
		}
		c := &Concept{
			ID: id, Name: name, Description: desc, Kind: kind,
			Prior: 0.2, FalsePositive: 0.15, Passive: true, Taskable: false,
		}
		g.AddConcept(c)
		if parent != "" {
			if _, ok := g.Get(parent); ok {
				g.AddEdge(id, parent, RelIsA, 0.9, nil)
			}
		}
	}

	// 1. Epistemic & meta-reasoning ontology: how to gain knowledge, prove,
	// disprove, estimate, and evaluate importance in action chains.
	epistemic := []struct{ id, name, desc, rel, to string }{
		{"epistemic.observe", "observe", "gather raw evidence from the environment", RelCauses, "epistemic.evidence"},
		{"epistemic.probe", "probe", "sample targeted pixels or system state cheaply", RelIsA, "epistemic.observe"},
		{"epistemic.sample", "sample", "inspect a small subset to estimate the whole", RelIsA, "epistemic.probe"},
		{"epistemic.measure", "measure", "quantify a geometric or temporal property", RelIsA, "epistemic.observe"},
		{"epistemic.compare", "compare", "contrast two observations or hypotheses", RelRequires, "epistemic.evidence"},
		{"epistemic.hypothesize", "hypothesize", "form a testable belief from context and graph", RelCauses, "epistemic.hypothesis"},
		{"epistemic.hypothesis", "hypothesis", "a provisional belief to be proved or disproved", RelIsA, "abstract"},
		{"epistemic.evidence", "evidence", "observed data shifting belief probability", RelIsA, "abstract"},
		{"epistemic.prove", "prove", "accumulate enough confirming evidence to accept", RelRequires, "epistemic.evidence"},
		{"epistemic.disprove", "disprove", "find contradicting evidence to reject quickly", RelExcludes, "epistemic.prove"},
		{"epistemic.falsify", "falsify", "actively test the easiest way a hypothesis could fail", RelIsA, "epistemic.disprove"},
		{"epistemic.confirm", "confirm", "verify an expected postcondition after an action", RelIsA, "epistemic.prove"},
		{"epistemic.refute", "refute", "rule out a candidate so effort moves elsewhere", RelIsA, "epistemic.disprove"},
		{"epistemic.estimate", "estimate", "compute a fast approximate value for planning", RelIsA, "abstract"},
		{"epistemic.approximate", "approximate", "trade exactness for speed when exactness is unnecessary", RelIsA, "epistemic.estimate"},
		{"epistemic.predict", "predict", "project expected future state from an action", RelCauses, "epistemic.hypothesis"},
		{"epistemic.infer", "infer", "derive a new fact from existing beliefs", RelRequires, "epistemic.evidence"},
		{"epistemic.abduce", "abduce", "infer the most likely cause of an observation", RelIsA, "epistemic.infer"},
		{"epistemic.backtrack", "backtrack", "abandon a failed branch and try the next best", RelRequires, "epistemic.refute"},
		{"epistemic.attention", "attention focus", "restrict probing to high-prior regions first", RelCauses, "epistemic.info-gain"},
		{"epistemic.salience", "salience", "local contrast that stands out from background", RelCauses, "epistemic.attention"},
		{"epistemic.info-gain", "information gain", "expected reduction in uncertainty per pixel read", RelIsA, "abstract"},
		{"epistemic.uncertainty", "uncertainty", "remaining doubt about a concept or state", RelExcludes, "epistemic.prove"},
		{"epistemic.false-positive", "false positive", "accepting a concept that is not actually there", RelIsA, "abstract"},
		{"epistemic.false-negative", "false negative", "missing a concept that is actually there", RelIsA, "abstract"},
		{"epistemic.critical-step", "critical step", "a step whose failure invalidates the whole chain", RelRequires, "epistemic.confirm"},
		{"epistemic.optional-step", "optional step", "a step that improves quality but is not mandatory", RelExcludes, "epistemic.critical-step"},
		{"epistemic.reversible", "reversible action", "an action whose effect can be cleanly undone", RelIsA, "abstract"},
		{"epistemic.irreversible", "irreversible action", "an action that cannot be undone and needs caution", RelExcludes, "epistemic.reversible"},
		{"epistemic.prerequisite", "prerequisite", "a state that must hold before an action can succeed", RelIsA, "abstract"},
		{"epistemic.postcondition", "postcondition", "the target state an action must bring about", RelIsA, "abstract"},
		{"epistemic.side-effect", "side effect", "an unintended state change caused by an action", RelIsA, "abstract"},
		{"epistemic.occlusion", "occlusion", "a front object hiding a rear object at the same rect", RelIsA, "abstract"},
		{"epistemic.staleness", "staleness", "memory that may no longer match the live screen", RelRequires, "epistemic.observe"},
	}
	for _, ep := range epistemic {
		addPassive(ep.id, ep.name, ep.desc, KindAbstract, "abstract")
	}
	for _, ep := range epistemic {
		if _, ok := g.Get(ep.to); ok {
			g.AddEdge(ep.id, ep.to, ep.rel, 0.9, nil)
		}
	}

	// 2. Bipolar state algebra (opposites via RelExcludes).
	statePairs := [][2]string{
		{"open", "closed"}, {"visible", "hidden"}, {"focused", "unfocused"},
		{"selected", "unselected"}, {"installed", "uninstalled"}, {"running", "stopped"},
		{"mounted", "unmounted"}, {"connected", "disconnected"}, {"locked", "unlocked"},
		{"enabled", "disabled"}, {"muted", "unmuted"}, {"empty", "populated"},
		{"saved", "unsaved"}, {"online", "offline"}, {"clean", "dirty"},
		{"maximized", "restored"}, {"minimized", "unminimized"}, {"present", "absent"},
		{"occluded", "unoccluded"}, {"ready", "busy"}, {"valid", "invalid"},
		{"active", "inactive"}, {"readable", "unreadable"}, {"writable", "readonly"},
	}
	for _, pair := range statePairs {
		a, b := "state."+pair[0], "state."+pair[1]
		addPassive(a, pair[0], "state of being "+pair[0], KindAbstract, "state")
		addPassive(b, pair[1], "state of being "+pair[1], KindAbstract, "state")
		g.AddEdge(a, b, RelExcludes, 0.98, nil)
		g.AddEdge(b, a, RelExcludes, 0.98, nil)
	}

	// 3. Entity × State and Entity × State-Transition graph (~4,200 concepts).
	// Models "everything is state change over time" so backward search can
	// reason over concrete entity states and transitions.
	entities := []string{
		"window", "dialog", "menu", "context-menu", "panel", "panel-clock", "button",
		"close-button", "maximize-button", "minimize-button", "icon", "launcher", "label",
		"text-field", "search-box", "sidebar", "toolbar", "tab", "scrollbar", "tooltip",
		"notification", "lock-screen", "desktop", "background", "wallpaper", "cursor",
		"file-manager", "terminal", "web-browser", "text-editor", "settings", "calculator",
		"calendar", "archive-manager", "pdf-viewer", "image-viewer", "media-player", "mail-client",
		"file", "folder", "symlink", "archive", "config-file", "log-file", "script",
		"process", "service", "daemon", "package", "package-index", "repository", "container",
		"network", "wifi", "ethernet", "dns", "firewall", "disk", "partition", "mount",
		"clipboard", "audio", "microphone", "camera", "display", "workspace", "session",
		"user", "permission", "battery", "cpu", "memory",
	}
	entityStates := []string{
		"open", "closed", "visible", "hidden", "focused", "selected", "installed",
		"uninstalled", "running", "stopped", "locked", "unlocked", "enabled", "disabled",
		"empty", "populated", "saved", "unsaved", "occluded", "ready", "busy", "present",
		"absent", "clean", "dirty", "updated", "stale", "maximized", "minimized", "restored",
	}
	for _, ent := range entities {
		entRoot := "ent." + ent
		addPassive(entRoot, ent, "entity class "+ent, KindAbstract, "object")
		for _, st := range entityStates {
			sid := fmt.Sprintf("es.%s.%s", ent, st)
			addPassive(sid, ent+" is "+st, fmt.Sprintf("%s in state %s", ent, st), KindAbstract, "state."+st)
			g.AddEdge(sid, entRoot, RelRequires, 0.85, nil)
		}
		// Key state transitions over time for each entity.
		transitions := [][2]string{
			{"closed", "open"}, {"open", "closed"}, {"absent", "present"}, {"present", "absent"},
			{"unselected", "selected"}, {"unfocused", "focused"}, {"occluded", "visible"},
			{"uninstalled", "installed"}, {"stopped", "running"}, {"running", "stopped"},
			{"stale", "updated"}, {"dirty", "clean"}, {"locked", "unlocked"}, {"unlocked", "locked"},
			{"restored", "maximized"}, {"maximized", "restored"}, {"visible", "minimized"},
			{"unsaved", "saved"}, {"disabled", "enabled"}, {"enabled", "disabled"},
		}
		for _, tr := range transitions {
			tid := fmt.Sprintf("tr.%s.%s-to-%s", ent, tr[0], tr[1])
			addPassive(tid, fmt.Sprintf("%s %s→%s", ent, tr[0], tr[1]),
				fmt.Sprintf("state transition of %s from %s to %s over time", ent, tr[0], tr[1]),
				KindAbstract, "change")
			g.AddEdge(tid, fmt.Sprintf("es.%s.%s", ent, tr[0]), RelRequires, 0.85, nil)
			g.AddEdge(tid, fmt.Sprintf("es.%s.%s", ent, tr[1]), RelCauses, 0.9, nil)
		}
	}

	// 4. Visual-geometric hypothesis templates (~1,800 concepts) for real-time
	// visual prober synthesis: (shape × spatial-region × contrast-role × scale).
	shapes := []string{"rectangle", "square", "strip", "band", "cluster", "grid", "list", "row", "column", "badge", "circle", "frame"}
	regions := []string{"top", "bottom", "left", "right", "center", "top-left", "top-right", "bottom-left", "bottom-right", "edge", "interior", "header", "footer", "margin", "overlay"}
	roles := []string{"container", "control", "indicator", "text-run", "digit-run", "icon-glyph", "separator", "highlight", "shadow", "backdrop"}
	for _, sh := range shapes {
		for _, reg := range regions {
			for _, role := range roles {
				vid := fmt.Sprintf("vis.%s.%s.%s", sh, reg, role)
				addPassive(vid, fmt.Sprintf("%s %s %s", reg, sh, role),
					fmt.Sprintf("visual pattern: %s shaped as %s in %s region", role, sh, reg),
					KindGeo, "shape")
			}
		}
	}

	// 5. File formats & extensions (120+ formats) linked to their domain.
	formats := map[string][]string{
		"text":       {"txt", "md", "rst", "org", "log", "csv", "tsv", "ini", "cfg", "conf", "env", "json", "jsonl", "yaml", "yml", "toml", "xml", "html", "htm", "css", "scss", "less", "sql", "graphql", "tex", "bib", "rtf", "diff", "patch"},
		"code":       {"go", "py", "js", "jsx", "ts", "tsx", "rs", "c", "h", "cpp", "hpp", "cc", "java", "kt", "swift", "rb", "php", "pl", "lua", "r", "m", "cs", "fs", "zig", "nim", "hs", "ex", "exs", "erl", "clj", "scala", "sh", "bash", "zsh", "fish", "ps1", "bat", "Makefile", "Dockerfile"},
		"image":      {"png", "jpg", "jpeg", "gif", "webp", "svg", "bmp", "ico", "tiff", "tif", "avif", "heic", "psd", "xcf", "raw", "cr2", "nef", "ppm", "pgm"},
		"audio":      {"mp3", "wav", "flac", "ogg", "opus", "aac", "m4a", "wma", "aiff", "mid", "midi"},
		"video":      {"mp4", "mkv", "webm", "avi", "mov", "wmv", "flv", "m4v", "mpg", "mpeg", "3gp", "ts"},
		"document":   {"pdf", "doc", "docx", "xls", "xlsx", "ppt", "pptx", "odt", "ods", "odp", "epub", "mobi", "djvu"},
		"archive":    {"zip", "tar", "gz", "tgz", "bz2", "xz", "zst", "7z", "rar", "iso", "img", "deb", "rpm", "apk", "flatpak", "snap", "appimage"},
		"system":     {"desktop", "service", "socket", "timer", "mount", "target", "so", "a", "o", "bin", "elf", "db", "sqlite", "sqlite3", "lock", "pid", "sock", "pem", "crt", "key", "pub"},
	}
	for cat, exts := range formats {
		catID := "fmt.cat." + cat
		addPassive(catID, cat+" file format", "category of "+cat+" files", KindSoftware, "file")
		for _, ext := range exts {
			fid := "fmt." + strings.ToLower(ext)
			addPassive(fid, "."+ext+" file", fmt.Sprintf("%s file with .%s extension", cat, ext), KindSoftware, catID)
		}
	}

	// 6. Comprehensive Linux CLI, Desktop, Network, Hardware & World-Knowledge
	// concepts (~2,500+ concepts across structured domains).
	domainCatalog := map[string][]string{
		"cli.fs":      {"ls", "cd", "pwd", "mkdir", "rmdir", "rm", "cp", "mv", "ln", "touch", "stat", "file", "find", "locate", "fd", "tree", "du", "df", "mount", "umount", "lsblk", "blkid", "fsck", "mkfs", "chmod", "chown", "chgrp", "umask", "getfacl", "setfacl", "rsync", "scp", "sftp", "tar", "gzip", "gunzip", "bzip2", "xz", "zstd", "zip", "unzip", "7z", "dd", "sync", "fstrim"},
		"cli.text":    {"cat", "tac", "head", "tail", "less", "more", "grep", "egrep", "fgrep", "rg", "ag", "sed", "awk", "cut", "paste", "sort", "uniq", "wc", "tr", "tee", "diff", "patch", "comm", "join", "fold", "fmt", "nl", "od", "hexdump", "xxd", "strings", "jq", "yq", "xmllint", "base64", "md5sum", "sha256sum", "iconv"},
		"cli.proc":    {"ps", "top", "htop", "btop", "pgrep", "pkill", "kill", "killall", "nice", "renice", "nohup", "setsid", "timeout", "watch", "xargs", "parallel", "lsof", "fuser", "strace", "ltrace", "pidof", "uptime", "free", "vmstat", "iostat", "mpstat", "sar", "dmesg", "journalctl", "systemctl", "loginctl", "hostnamectl", "timedatectl"},
		"cli.net":     {"ip", "ss", "netstat", "ping", "traceroute", "tracepath", "mtr", "dig", "nslookup", "host", "whois", "curl", "wget", "aria2c", "httpie", "nc", "ncat", "socat", "ssh", "sshd", "ssh-keygen", "ssh-copy-id", "iptables", "nft", "ufw", "firewall-cmd", "nmcli", "iw", "iwconfig", "wpa_supplicant", "dhclient", "ethtool", "tcpdump", "tshark", "nmap"},
		"cli.pkg":     {"apt", "apt-get", "apt-cache", "dpkg", "dpkg-query", "dnf", "yum", "rpm", "pacman", "yay", "paru", "zypper", "apk", "emerge", "nix", "flatpak", "snap", "pip", "pip3", "npm", "npx", "yarn", "pnpm", "cargo", "go", "gem", "composer", "brew"},
		"cli.x11":     {"xrandr", "xdotool", "wmctrl", "xprop", "xwininfo", "xev", "xset", "xsetroot", "xclip", "xsel", "xmodmap", "setxkbmap", "xrdb", "xauth", "xhost", "xdpyinfo", "xinput", "xfconf-query", "gsettings", "dconf", "qdbus", "qdbus6", "kwriteconfig5", "kwriteconfig6", "plasma-apply-wallpaperimage", "xdg-open", "xdg-mime", "xdg-settings", "xdg-screensaver", "notify-send", "zenity", "kdialog"},
		"cli.dev":     {"git", "gh", "make", "cmake", "ninja", "meson", "gcc", "g++", "clang", "rustc", "javac", "python3", "node", "deno", "bun", "docker", "podman", "kubectl", "helm", "terraform", "ansible", "vagrant", "tmux", "screen", "vim", "nvim", "nano", "emacs", "gdb", "lldb", "valgrind", "perf"},
		"net.proto":   {"tcp", "udp", "icmp", "arp", "dhcp", "dns", "http", "https", "http2", "http3", "quic", "tls", "ssl", "ssh", "sftp", "ftp", "smtp", "imap", "pop3", "ldap", "smb", "cifs", "nfs", "ntp", "snmp", "bgp", "ospf", "wireguard", "openvpn", "ipsec", "websocket", "grpc", "mqtt", "rtsp", "webrtc", "vnc", "rdp", "x11-tcp"},
		"hw.device":   {"cpu-core", "l1-cache", "l2-cache", "l3-cache", "ram-dimm", "nvme-ssd", "sata-ssd", "hdd", "gpu", "vram", "display-monitor", "hdmi-port", "displayport", "usb-c", "usb-a", "thunderbolt", "keyboard-device", "mouse-device", "touchpad-device", "touchscreen", "webcam", "microphone-device", "speaker", "headphone", "bluetooth-adapter", "wifi-card", "ethernet-nic", "battery-cell", "power-adapter", "cooling-fan", "thermal-sensor", "motherboard", "bios-uefi", "tpm-chip"},
		"world.space": {"point", "line", "segment", "ray", "angle", "triangle", "quadrilateral", "polygon", "ellipse", "arc", "curve", "border", "perimeter", "area", "volume", "centroid", "bounding-box", "overlap", "intersection", "union", "containment", "adjacency", "alignment", "symmetry", "gradient", "contrast", "luminance", "saturation", "hue", "opacity", "blur", "edge-sharpness", "texture", "pattern", "rhythm", "spacing", "density"},
		"world.time":  {"nanosecond", "microsecond", "millisecond", "second", "minute", "hour", "day", "week", "month", "quarter", "year", "decade", "century", "timestamp", "epoch", "timezone", "utc", "local-time", "clock-face", "digital-clock", "analog-clock", "stopwatch", "countdown", "alarm", "schedule", "calendar-date", "weekday", "weekend", "morning", "afternoon", "evening", "night", "before", "during", "after", "simultaneous", "latency", "jitter", "fps", "refresh-rate", "polling-interval", "backoff", "ttl", "expiry"},
		"world.plan":  {"goal", "subgoal", "milestone", "plan", "fallback-plan", "contingency", "budget", "cost", "time-cost", "energy-cost", "money-cost", "risk", "reward", "utility", "tradeoff", "constraint", "resource-limit", "capacity", "throughput", "bottleneck", "priority", "urgency", "dependency", "ordering", "parallelism", "serialization", "idempotence", "atomicity", "checkpoint", "rollback", "retry-policy", "circuit-breaker", "self-healing"},
	}
	for domain, items := range domainCatalog {
		dRoot := "dom." + domain
		addPassive(dRoot, domain, "knowledge domain "+domain, KindAbstract, "abstract")
		for _, it := range items {
			cid := domain + "." + strings.ReplaceAll(strings.ToLower(it), " ", "-")
			addPassive(cid, it, fmt.Sprintf("%s (%s)", it, domain), KindAbstract, dRoot)
		}
	}

	// 7. Action × Context × Verification-Strategy knowledge (~1,500 concepts)
	// encoding how different actions behave, what they cost, and how to prove
	// or disprove their completion efficiently.
	actionClasses := []string{
		"open", "close", "minimize", "maximize", "restore", "move", "resize", "drag",
		"click", "double-click", "right-click", "select", "scroll", "type", "key",
		"create", "delete", "rename", "copy", "paste", "cut", "undo", "redo", "save",
		"find", "search", "filter", "sort", "refresh", "update", "upgrade", "install",
		"uninstall", "lock", "unlock", "set", "run", "focus", "switch", "reveal",
	}
	verifyModes := []string{
		"pixel-diff-local", "pixel-diff-global", "structure-appeared", "structure-gone",
		"stacked-revealed", "color-matched", "pattern-proved", "exit-code-zero",
		"fs-exists", "window-count-delta", "cursor-position", "bounds-moved",
	}
	for _, ac := range actionClasses {
		for _, vm := range verifyModes {
			id := fmt.Sprintf("verify.%s.%s", ac, vm)
			addPassive(id, fmt.Sprintf("verify %s via %s", ac, vm),
				fmt.Sprintf("verification strategy: confirm %s using %s", ac, vm),
				KindAbstract, "epistemic.confirm")
		}
	}
	// Action × Failure-Mode × Recovery-Action knowledge (~600 concepts).
	failureModes := []string{
		"not-found", "occluded", "stale-coords", "missing-prereq", "not-installed",
		"permission-denied", "timeout", "wrong-focus", "menu-blocking", "locked-screen",
		"wrong-de", "low-contrast", "stacked-behind", "api-unreachable", "panic-recovered",
	}
	for _, ac := range actionClasses {
		for _, fm := range failureModes {
			id := fmt.Sprintf("recover.%s.%s", ac, fm)
			addPassive(id, fmt.Sprintf("recover %s from %s", ac, fm),
				fmt.Sprintf("recovery pattern when %s encounters %s", ac, fm),
				KindAbstract, "epistemic.backtrack")
		}
	}
}
