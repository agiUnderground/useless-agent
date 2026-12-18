package conceptspace

import "strings"

// seedTheWorld adds the vocabulary a Linux desktop user may draw on: the
// operating system and its parts, desktop environments and their pieces,
// programs, files and formats, windows and controls, the network and the
// hardware, time, and the notions the engine itself thinks in (goals,
// steps, costs, risks, trust, observers, existence). Each thing is defined
// by what it is a kind of and a few relations; nothing here says how to do
// anything on a particular desktop.
func seedTheWorld(g *Graph) {
	cmd := func(from, cmd string, p float64, requires string) {
		meta := map[string]any{"cmd": cmd}
		if requires != "" {
			meta["requires"] = requires
		}
		g.AddEdge(from, "command", RelDoneBy, p, meta)
	}
	add := func(id, name, desc, kind, parent string, alias ...string) {
		c := &Concept{ID: id, Name: name, Description: desc, Kind: kind, Aliases: alias}
		g.AddConcept(c)
		if parent != "" {
			if _, ok := g.Get(parent); ok {
				g.AddEdge(id, parent, RelIsA, 0.95, nil)
			}
		}
	}
	e := g.AddEdge
	// thing: id, name, aliases (comma separated), description; parent; kind.
	type thing struct {
		id, name, alias, desc, parent string
	}
	group := func(parent, kind string, items []thing) {
		for _, it := range items {
			var al []string
			for _, a := range strings.Split(it.alias, ",") {
				a = strings.TrimSpace(a)
				if a != "" {
					al = append(al, a)
				}
			}
			if al == nil {
				al = []string{strings.ToLower(it.name)}
			} else if !containsString(al, strings.ToLower(it.name)) {
				al = append([]string{strings.ToLower(it.name)}, al...)
			}
			add(it.id, it.name, it.desc, kind, parent, al...)
		}
	}
	const sw, sys, hw, net, abstract, desktop, filek, timek = KindSoftware, KindDesktop, "desktop", KindDesktop, KindAbstract, KindDesktop, KindSoftware, KindTime

	// ---- The operating system -------------------------------------------------
	group("linux", sys, []thing{
		{"os.kernel", "kernel", "", "the core of the operating system that talks to the hardware", ""},
		{"os.driver", "driver", "", "software that makes the operating system able to use a device", ""},
		{"os.module", "kernel module", "", "a piece of the kernel loaded when needed", ""},
		{"os.firmware", "firmware", "", "software inside a device itself", ""},
		{"os.boot", "boot", "booting,startup", "starting the computer and the operating system", ""},
		{"os.bootloader", "bootloader", "boot loader,grub", "the program that starts the operating system", ""},
		{"os.init", "init system", "init,systemd", "the first process of the system, which starts all services", ""},
		{"os.service", "service", "service,daemon,systemd unit", "a program the system runs in the background", ""},
		{"os.display-server", "display server", "display server,x server,x11,xorg,wayland", "the program that shows windows on the screen and gives input to them", ""},
		{"os.display-manager", "display manager", "login manager,lightdm,sddm,gdm", "the program that shows the login screen", ""},
		{"os.compositor", "compositor", "compositor", "the program that draws windows together with effects", ""},
		{"os.window-manager", "window manager", "wm,xfwm4,kwin,mutter,marco,openbox", "the program that places, moves and decorates windows", ""},
		{"os.toolkit", "UI toolkit", "toolkit,gtk,qt,widget toolkit", "the library programs use to draw their controls", ""},
		{"process.pid", "process id", "pid,process number", "the number the system gives a running program", ""},
		{"os.signal", "signal", "signal,kill signal", "a message sent to a process, for example to stop it", ""},
		{"os.parent-process", "parent process", "parent process", "the process that started another one", ""},
		{"os.environment-variable", "environment variable", "environment variable,env var,PATH", "a named value programs read from the system", ""},
		{"os.shell", "shell", "shell,bash,zsh,sh,command interpreter", "the program that reads command lines and runs them", ""},
		{"os.script", "script", "script,shell script,bash script", "a file of commands run in order", ""},
		{"os.console", "console", "console,tty,virtual terminal", "a text terminal of the system itself", ""},
		{"package", "package", "package,deb,rpm,pkg", "an archive that holds a program and what it needs to be installed", ""},
		{"package-manager", "package manager", "package manager,apt,apt-get,dpkg,dnf,yum,pacman,zypper,snap,flatpak,pip,npm,cargo", "the program that installs, removes and updates packages", ""},
		{"package-repository", "repository", "repository,repo,software source,mirror", "the place packages are downloaded from", ""},
		{"os.dependency", "dependency", "dependency,dependencies,requirement", "a package another package needs", ""},
		{"file-system", "file system", "file system,filesystem,disk,drive,volume", "the way files are stored and organized on a disk", ""},
		{"fs.ext4", "ext4", "ext4", "a common Linux file system", ""},
		{"fs.btrfs", "btrfs", "btrfs", "a Linux file system with snapshots", ""},
		{"fs.xfs", "xfs", "xfs", "a Linux file system for large storage", ""},
		{"fs.ntfs", "NTFS", "ntfs,windows file system", "the Windows file system", ""},
		{"fs.fat", "FAT32", "fat32,fat,vfat", "a simple file system used on USB sticks", ""},
		{"os.partition", "partition", "partition,slice", "a part of a disk with its own file system", ""},
		{"os.mount", "mount", "mount,mounted", "making a file system available at a folder", ""},
		{"os.unmount", "unmount", "unmount,eject,safely remove", "making a file system unavailable", ""},
		{"os.fstab", "fstab", "fstab", "the file listing file systems to mount at boot", ""},
		{"os.block-device", "block device", "block device,device file,/dev", "a file that stands for a disk or a partition", ""},
		{"os.inode", "inode", "inode", "the system's record of a file", ""},
		{"symlink", "symbolic link", "symlink,symbolic link,soft link,shortcut", "a file that points to another file", ""},
		{"os.socket", "socket", "socket,unix socket", "a file programs use to talk to each other", ""},
		{"os.pipe", "pipe", "pipe,stdin,stdout,stderr", "a channel one program's output flows into another's input", ""},
		{"config-file", "configuration file", "configuration file,config file,conf,settings file,rc file", "a file holding a program's settings", ""},
		{"log-file", "log file", "log file,log,logs,journal", "a file recording what a program or the system did", ""},
		{"os.cron-job", "cron job", "cron job,cron,timer,scheduled task", "a command run at set times", ""},
		{"os.hostname", "hostname", "hostname,computer name", "the name of the computer on the network", ""},
		{"os.user", "user", "user,account,user account,username", "a person's identity on the system", ""},
		{"os.root-user", "root", "root,root user,superuser,administrator", "the user allowed to do anything on the system", ""},
		{"os.sudo", "sudo", "sudo,run as root,administrator rights,elevated", "running a command with the administrator's rights", ""},
		{"os.group", "group", "group,user group", "a set of users sharing permissions", ""},
		{"os.permission", "permissions", "permissions,file permissions,rights,access rights,mode", "who may read, write or run a file", ""},
		{"os.owner", "owner", "owner,file owner", "the user a file belongs to", ""},
	})
	add("os.process", "process", "a program being executed", sys, "program", "process", "processes", "running program")
	add("os.thread", "thread", "a line of execution inside a process", sys, "os.process", "thread", "threads")
	add("os.task", "task", "a unit of work, for a person or a computer", abstract, "action", "task", "tasks", "job", "chore", "todo")

	group("folder", sys, []thing{
		{"dir.root", "root directory", "root directory,/,filesystem root", "the top folder of everything", ""},
		{"dir.home", "home directory", "home directory,home folder,~,home", "the user's own folder", ""},
		{"dir.etc", "/etc", "/etc,etc,configuration directory", "where system configuration files live", ""},
		{"dir.var", "/var", "/var,var,variable data", "where changing data such as logs live", ""},
		{"dir.tmp", "/tmp", "/tmp,tmp,temporary directory,temp", "where temporary files live", ""},
		{"dir.usr", "/usr", "/usr,usr", "where installed programs and their files live", ""},
		{"dir.bin", "/bin", "/bin,bin", "where essential programs live", ""},
		{"dir.opt", "/opt", "/opt,opt", "where large add-on programs live", ""},
		{"dir.media", "/media", "/media,media", "where removable disks are mounted", ""},
		{"dir.mnt", "/mnt", "/mnt,mnt", "where disks are mounted by hand", ""},
		{"dir.proc", "/proc", "/proc,proc", "a virtual folder showing running processes", ""},
		{"dir.sys", "/sys", "/sys,sys", "a virtual folder showing devices and the kernel", ""},
		{"dir.dev", "/dev", "/dev,dev", "a virtual folder of device files", ""},
	})
	// ---- The hardware --------------------------------------------------------
	group("computer", hw, []thing{
		{"hw.cpu", "processor", "cpu,processor,microprocessor,core,cores", "the part that computes", ""},
		{"hw.gpu", "graphics card", "gpu,graphics card,video card,graphics adapter", "the part that draws", ""},
		{"hw.ram", "memory", "ram,memory,main memory,dimms", "the working memory of the computer", ""},
		{"hw.swap", "swap", "swap,swap space,page file", "disk space used as memory", ""},
		{"hw.disk", "hard disk", "hard disk,hard drive,ssd,solid state drive,storage,nvme,hdd", "where files are kept", ""},
		{"hw.monitor", "monitor", "monitor,screen,display,panel,lcd", "what shows the image", ""},
		{"hw.resolution", "resolution", "resolution,pixel count,dpi,pixels", "how many pixels the screen has", ""},
		{"hw.refresh-rate", "refresh rate", "refresh rate,hertz,hz,frame rate,fps", "how often the screen redraws per second", ""},
		{"hw.keyboard", "physical keyboard", "physical keyboard,keypad", "the keys a person types on", ""},
		{"hw.keyboard-layout", "keyboard layout", "keyboard layout,layout,us,international", "which letter each key types", ""},
		{"hw.mouse", "physical mouse", "physical mouse,mice", "the device that moves the pointer and clicks", ""},
		{"hw.touchpad", "touchpad", "touchpad,trackpad", "the flat surface that replaces a mouse", ""},
		{"hw.printer", "printer", "printer", "the device that prints on paper", ""},
		{"hw.scanner", "scanner", "scanner", "the device that reads paper into images", ""},
		{"hw.usb", "USB port", "usb,usb port,usb stick,flash drive,thumb drive", "the socket devices plug into", ""},
		{"hw.camera", "webcam", "webcam,camera", "the camera on the computer", ""},
		{"hw.microphone", "microphone", "microphone,mic", "the device that records sound", ""},
		{"hw.speakers", "speakers", "speakers,speaker,audio output,sound output", "the devices that play sound", ""},
		{"hw.headphones", "headphones", "headphones,headset,earphones", "the devices a person listens with", ""},
		{"hw.battery", "battery", "battery,power battery", "the stored power of a laptop", ""},
		{"hw.power-supply", "power supply", "power supply,psu,charger", "what feeds the computer with power", ""},
		{"hw.motherboard", "motherboard", "motherboard,mainboard,logic board", "the board the parts sit on", ""},
		{"hw.fan", "fan", "fan,cooling,cooler", "what keeps the computer cool", ""},
		{"hw.router", "router", "router,wifi router,access point", "the device that connects the computer to the network", ""},
		{"hw.server", "server", "server,host,machine", "a computer that serves others", ""},
	})

	// ---- The network ---------------------------------------------------------
	group("network", KindAbstract, []thing{
		{"net.ip", "IP address", "ip,ip address,address", "a computer's number on a network", ""},
		{"net.dns", "DNS", "dns,domain name system,name server,resolver", "the service that turns names into addresses", ""},
		{"net.gateway", "gateway", "gateway,default route", "where packets leave the local network", ""},
		{"net.interface", "network interface", "network interface,interface,ethernet,wlan,nic", "a connection point to a network", ""},
		{"net.wifi", "Wi-Fi", "wifi,wi-fi,wireless,wlan", "wireless networking", ""},
		{"net.ethernet", "ethernet", "ethernet,lan,cable,wired", "wired networking", ""},
		{"net.bluetooth", "Bluetooth", "bluetooth,bt", "short-range wireless", ""},
		{"net.vpn", "VPN", "vpn,virtual private network,tunnel", "a private connection through a public network", ""},
		{"net.firewall", "firewall", "firewall,ufw,iptables,firewalld,nftables", "what decides which network traffic is allowed", ""},
		{"net.ssh", "SSH", "ssh,secure shell,remote shell", "a secure command line to another computer", ""},
		{"net.scp", "SCP", "scp,sftp,secure copy", "copying files over SSH", ""},
		{"net.rsync", "rsync", "rsync,sync", "copying only what changed", ""},
		{"net.ftp", "FTP", "ftp,file transfer protocol", "an old way to transfer files", ""},
		{"net.http", "HTTP", "http,web protocol", "the protocol of the web", ""},
		{"net.https", "HTTPS", "https,secure http,ssl,tls", "encrypted HTTP", ""},
		{"net.url", "URL", "url,web address,address,link address", "where something is on the web", ""},
		{"net.domain", "domain", "domain,domain name,hostname,site name", "a name on the internet", ""},
		{"net.port", "port", "port,tcp port,socket", "a numbered channel of a computer's network connection", ""},
		{"net.localhost", "localhost", "localhost,127.0.0.1,local machine", "the computer itself, as a network address", ""},
		{"net.proxy", "proxy", "proxy,proxy server", "a go-between for network requests", ""},
		{"net.download", "download", "download,downloading,get,fetch", "bringing a file from another computer", ""},
		{"net.upload", "upload", "upload,uploading,send,put", "sending a file to another computer", ""},
		{"net.bandwidth", "bandwidth", "bandwidth,speed,throughput,megabits", "how much data can move per second", ""},
		{"net.latency", "latency", "latency,ping,delay,round trip", "how long a network answer takes", ""},
		{"net.connection", "connection", "connection,connected,online,link", "an established network link", ""},
		{"net.disconnection", "disconnection", "disconnection,offline,dropped,lost connection", "a network link that ended", ""},
	})
	add("network", "network", "computers connected to each other", KindAbstract, "not-physical", "network", "internet", "web", "net")

	// ---- Desktop environments and their parts ----------------------------------
	group("desktop-environment", desktop, []thing{
		{"de.kde", "KDE Plasma", "kde,plasma,kde plasma,plasma desktop", "a desktop environment made with Qt", ""},
		{"de.gnome", "GNOME", "gnome,gnome shell", "a desktop environment made with GTK", ""},
		{"de.cinnamon", "Cinnamon", "cinnamon", "a desktop environment derived from GNOME", ""},
		{"de.mate", "MATE", "mate", "a desktop environment continuing GNOME 2", ""},
		{"de.lxqt", "LXQt", "lxqt,lxde", "a light desktop environment made with Qt", ""},
		{"de.budgie", "Budgie", "budgie", "a desktop environment made with GTK", ""},
		{"de.unity", "Unity", "unity", "a desktop environment with a launcher on the left", ""},
		{"de.pantheon", "Pantheon", "pantheon,elementary", "the desktop of elementary OS", ""},
		{"de.plasmashell", "Plasma shell", "plasmashell,plasma shell", "the program that draws the KDE desktop and panels", ""},
		{"de.kicker", "KDE application launcher", "kicker,application launcher,kde menu,app launcher,start menu", "KDE's applications menu button", ""},
		{"de.krunner", "KRunner", "krunner,kde runner", "KDE's command and search field", ""},
		{"de.activities", "activities", "activities,activity", "KDE's separate desktop spaces with their own windows", ""},
		{"de.plasmoid", "widget", "widget,plasmoid,plasma widget,applet,desktop widget", "a small program on the desktop or a panel", ""},
		{"de.gnome-shell", "GNOME Shell", "gnome shell,shell", "the program that draws the GNOME desktop", ""},
		{"de.overview", "overview", "overview,activities overview,app grid,show applications", "GNOME's view of all windows and applications", ""},
		{"de.dash", "dash", "dash,gnome dash,dock,favorites", "GNOME's row of favorite programs", ""},
		{"de.extension", "extension", "extension,gnome extension,plugin,add-on,addon", "a modification to the desktop shell", ""},
		{"de.xfwm4", "Xfwm", "xfwm4,xfwm,xfce window manager", "Xfce's window manager", ""},
		{"de.xfce4-panel", "Xfce panel", "xfce panel,xfce4-panel,panel", "Xfce's panel", ""},
		{"de.whisker-menu", "whisker menu", "whisker menu,whisker,applications menu", "Xfce's applications menu with a search field", ""},
		{"de.xfdesktop", "Xfdesktop", "xfdesktop,xfce desktop", "Xfce's desktop with icons and wallpaper", ""},
		{"de.xfconf", "xfconf", "xfconf,xfconf-query,xfce settings store", "Xfce's settings store", ""},
		{"de.gsettings", "gsettings", "gsettings,dconf,gsettings schemas", "GNOME's settings store", ""},
		{"de.kconfig", "kconfig", "kconfig,kwriteconfig5,kwriteconfig6", "KDE's settings store", ""},
		{"de.workspace-switcher", "workspace switcher", "workspace switcher,pager,virtual desktop switcher", "the control that switches virtual desktops", ""},
		{"de.show-desktop", "show desktop button", "show desktop button,show desktop", "the button that hides all windows", ""},
		{"de.app-grid", "applications grid", "applications grid,app grid,all apps,all applications", "a grid of every installed program", ""},
		{"de.hot-corner", "hot corner", "hot corner,corner action", "an action triggered by pushing the pointer into a screen corner", ""},
		{"de.gesture", "gesture", "gesture,touchpad gesture,swipe", "an input made by moving fingers on a touchpad", ""},
		{"de.dark-mode", "dark mode", "dark mode,dark theme,night mode,light mode,light theme", "the overall look of the desktop: dark or light", ""},
		{"de.accent-color", "accent color", "accent color,highlight color,theme color,selection color", "the color the desktop uses for highlights", ""},
		{"de.wallpaper-slideshow", "wallpaper slideshow", "wallpaper slideshow,rotating wallpaper,changing wallpaper", "a wallpaper that changes by itself", ""},
		{"de.screensaver", "screensaver", "screensaver,screen saver", "an image shown when the computer is idle", ""},
		{"de.lock-screen", "lock screen", "lock screen,lockscreen,login screen,greeter", "the screen asking for a password", ""},
		{"de.theme", "theme", "theme,look and feel,appearance,visual style,style", "how the desktop and its controls look", ""},
		{"de.icon-theme", "icon theme", "icon theme,icons", "the set of icons the desktop uses", ""},
		{"de.cursor-theme", "cursor theme", "cursor theme,pointer theme,mouse theme", "how the pointer looks", ""},
		{"de.font", "font", "font,typeface,font size,text size", "the way text looks", ""},
		{"de.scaling", "scaling", "scaling,display scaling,dpi scaling,ui scale", "how large everything is drawn", ""},
		{"de.multi-monitor", "multiple monitors", "multiple monitors,dual monitor,second screen,external display,display arrangement", "using more than one screen", ""},
		{"de.night-light", "night light", "night light,night shift,blue light filter,f.lux", "making the screen warmer in the evening", ""},
		{"de.settings", "settings", "settings,preferences,configuration,system settings,control center,settings manager", "where the desktop and its programs are configured", ""},
	})
	for id, parent := range map[string]string{"de.kde": "kde", "de.gnome": "gnome", "de.xfce4-panel": "xfce", "de.xfwm4": "xfce", "de.whisker-menu": "xfce", "de.xfdesktop": "xfce", "de.plasmashell": "kde", "de.kicker": "kde", "de.krunner": "kde", "de.gnome-shell": "gnome", "de.overview": "gnome", "de.dash": "gnome"} {
		if _, ok := g.Get(id); ok {
			e(id, parent, RelIsA, 0.95, nil)
		}
	}
	for _, c := range []struct {
		id, name, alias string
	}{
		{"cinnamon", "Cinnamon", "cinnamon"}, {"mate", "MATE", "mate"}, {"lxqt", "LXQt", "lxqt"}, {"budgie", "Budgie", "budgie"}, {"pantheon", "Pantheon", "pantheon,elementary"}, {"unity", "Unity", "unity"},
	} {
		add(c.id, c.name, "a desktop environment", KindDesktop, "desktop-environment", strings.Split(c.alias, ",")...)
		e(c.id, "linux", RelRequires, 0.95, nil)
	}

	// ---- Programs --------------------------------------------------------------
	programs := []struct{ id, name, alias, shown string }{
		{"app.firefox", "Firefox", "firefox,mozilla", "web-page"}, {"app.chromium", "Chromium", "chromium,chrome,google chrome,brave,edge,vivaldi,opera", "web-page"},
		{"app.epiphany", "GNOME Web", "epiphany,gnome web,web browser", "web-page"}, {"app.falkon", "Falkon", "falkon,konqueror", "web-page"},
		{"app.konsole", "Konsole", "konsole", "command"}, {"app.gnome-terminal", "GNOME Terminal", "gnome terminal,gnome-terminal", "command"},
		{"app.xfce4-terminal", "Xfce Terminal", "xfce terminal,xfce4-terminal", "command"}, {"app.xterm", "xterm", "xterm", "command"},
		{"app.alacritty", "Alacritty", "alacritty", "command"}, {"app.kitty", "kitty", "kitty", "command"}, {"app.tilix", "Tilix", "tilix", "command"}, {"app.terminator", "Terminator", "terminator", "command"},
		{"app.dolphin", "Dolphin", "dolphin", "folder"}, {"app.nautilus", "Nautilus", "nautilus,files,gnome files", "folder"}, {"app.thunar", "Thunar", "thunar", "folder"},
		{"app.nemo", "Nemo", "nemo", "folder"}, {"app.caja", "Caja", "caja", "folder"}, {"app.pcmanfm", "PCManFM", "pcmanfm", "folder"}, {"app.ranger", "ranger", "ranger,mc,midnight commander", "folder"},
		{"app.kate", "Kate", "kate,kwrite", "file.text"}, {"app.gedit", "gedit", "gedit,gnome text editor,text editor", "file.text"}, {"app.mousepad", "Mousepad", "mousepad", "file.text"}, {"app.xed", "xed", "xed", "file.text"},
		{"app.vim", "Vim", "vim,neovim,nvim,vi", "file.text"}, {"app.nano", "nano", "nano", "file.text"}, {"app.emacs", "Emacs", "emacs", "file.text"},
		{"app.vscode", "VS Code", "vscode,visual studio code,code,code-oss,vscodium,codium", "file.text"}, {"app.intellij", "IntelliJ IDEA", "intellij,idea,pycharm,clion,rustRover", "file.text"},
		{"app.libreoffice-writer", "LibreOffice Writer", "libreoffice writer,writer,libreoffice,word processor,office", "file.text"}, {"app.libreoffice-calc", "LibreOffice Calc", "libreoffice calc,calc,spreadsheet,excel,onlyoffice", "file.spreadsheet"},
		{"app.libreoffice-impress", "LibreOffice Impress", "libreoffice impress,impress,presentation,slides,powerpoint", "file.presentation"},
		{"app.thunderbird", "Thunderbird", "thunderbird,email client,mail,mail reader,evolution,kmail,geary", "email"},
		{"app.vlc", "VLC", "vlc,video player,movie player,media player", "file.video"}, {"app.mpv", "mpv", "mpv", "file.video"}, {"app.totem", "Videos", "totem,videos,gnome videos,celluloid,parole", "file.video"},
		{"app.rhythmbox", "Rhythmbox", "rhythmbox,music player,audio player,lollypop,audacious,elisa,clementine", "file.audio"}, {"app.spotify", "Spotify", "spotify", "file.audio"},
		{"app.gimp", "GIMP", "gimp,image editor,photo editor,photoshop", "file.image"}, {"app.inkscape", "Inkscape", "inkscape,vector editor,illustrator", "file.image"}, {"app.krita", "Krita", "krita,drawing,painting program", "file.image"},
		{"app.digikam", "digiKam", "digikam,photo manager,shotwell", "file.image"}, {"app.ristretto", "Ristretto", "ristretto,image viewer,photo viewer,picture viewer,eog,eye of gnome,gwenview,gthumb", "file.image"},
		{"app.okular", "Okular", "okular,evince,document viewer,pdf viewer,atril,xreader", "file.pdf"},
		{"app.kdenlive", "Kdenlive", "kdenlive,video editor,openshot", "file.video"}, {"app.blender", "Blender", "blender,3d modeling", "file.video"},
		{"app.audacity", "Audacity", "audacity,audio editor,sound editor", "file.audio"},
		{"app.file-roller", "Archive Manager", "archive manager,file roller,ark,xarchiver,engrampa,zip tool", "file.archive"},
		{"app.system-monitor", "System Monitor", "system monitor,task manager,process viewer,resource monitor,ksysguard,htop,btop,gnome system monitor", "os.process"},
		{"app.disks", "Disks", "disks,gnome disks,gparted,partition editor,disk utility", "file-system"}, {"app.disk-usage", "Disk Usage Analyzer", "disk usage,baobab,filelight,storage usage", "file-system"},
		{"app.software", "Software", "software,software center,software manager,discover,gnome software,snap store,flathub,app store", "package"},
		{"app.synaptic", "Synaptic", "synaptic,package manager gui,muon", "package"},
		{"app.calculator", "calculator", "calculator,gnome calculator,kcalc,galculator,xcalc", "number"},
		{"app.calendar", "calendar", "calendar,gnome calendar,kalendar,orage,clock app", "time"},
		{"app.notes", "Notes", "notes,gnome notes,xpad,sticky notes,notebook,journal", "file.text"},
		{"app.screenshot", "Screenshot", "screenshot tool,gnome screenshot,spectacle,flameshot,xfce4-screenshooter,screen capture", "file.image"},
		{"app.record", "Screen recorder", "screen recorder,record screen,screencast,obs,kazam,simplescreenrecorder", "file.video"},
		{"app.remote-desktop", "Remote desktop", "remote desktop,remmina,rdp,vnc,screen sharing", "desktop"},
		{"app.settings", "Settings", "settings,preferences,configuration,system settings,control center,settings manager,gnome control center,systemsettings,xfce4-settings", "config-file"},
		{"app.help", "Help", "help,documentation,manual,man pages,gnome help,kde help", "information"},
		{"app.files-search", "File search", "file search,search files,find files,tracker,locate,fsearch,catfish,kfind,gnome search", "file"},
		{"app.terminal-file-manager", "Midnight Commander", "midnight commander,mc", "folder"},
	}
	for _, pr := range programs {
		add(pr.id, pr.name, "a program", sw, "program", strings.Split(pr.alias, ",")...)
		if pr.shown != "" {
			if _, ok := g.Get(pr.shown); ok {
				e(pr.id, pr.shown, RelShows, 0.9, nil)
			}
		}
		e(pr.id, "desktop.window", RelExpect, 0.8, map[string]any{"after": []string{"act.open"}, "minMs": 300, "maxMs": 8000})
	}
	for id, c := range map[string][]struct {
		cmd string
		p   float64
		req string
	}{
		"app.firefox":             {{"firefox", 0.7, ""}, {"firefox-esr", 0.4, ""}},
		"app.chromium":            {{"chromium", 0.6, ""}, {"chromium-browser", 0.5, ""}, {"google-chrome", 0.5, ""}, {"brave-browser", 0.2, ""}},
		"app.konsole":             {{"konsole", 0.8, "kde"}},
		"app.gnome-terminal":      {{"gnome-terminal", 0.8, "gnome"}},
		"app.dolphin":             {{"dolphin", 0.8, "kde"}},
		"app.nautilus":            {{"nautilus", 0.8, "gnome"}},
		"app.thunar":              {{"thunar", 0.8, "xfce"}},
		"app.kate":                {{"kate", 0.7, "kde"}},
		"app.gedit":               {{"gedit", 0.7, "gnome"}},
		"app.mousepad":            {{"mousepad", 0.7, "xfce"}},
		"app.vim":                 {{"vim", 0.3, ""}, {"nvim", 0.3, ""}},
		"app.nano":                {{"nano", 0.3, ""}},
		"app.vscode":              {{"code", 0.5, ""}, {"codium", 0.2, ""}},
		"app.libreoffice-writer":  {{"libreoffice --writer", 0.6, ""}},
		"app.libreoffice-calc":    {{"libreoffice --calc", 0.6, ""}},
		"app.libreoffice-impress": {{"libreoffice --impress", 0.6, ""}},
		"app.thunderbird":         {{"thunderbird", 0.6, ""}, {"evolution", 0.3, "gnome"}, {"kmail", 0.3, "kde"}, {"geary", 0.3, "gnome"}},
		"app.vlc":                 {{"vlc", 0.6, ""}},
		"app.mpv":                 {{"mpv", 0.5, ""}},
		"app.totem":               {{"totem", 0.5, "gnome"}, {"celluloid", 0.4, ""}, {"parole", 0.5, "xfce"}},
		"app.rhythmbox":           {{"rhythmbox", 0.5, "gnome"}, {"audacious", 0.4, ""}, {"elisa", 0.4, "kde"}, {"lollypop", 0.3, "gnome"}},
		"app.gimp":                {{"gimp", 0.6, ""}},
		"app.inkscape":            {{"inkscape", 0.5, ""}},
		"app.krita":               {{"krita", 0.5, ""}},
		"app.ristretto":           {{"ristretto", 0.7, "xfce"}, {"eog", 0.7, "gnome"}, {"gwenview", 0.7, "kde"}, {"gthumb", 0.3, "gnome"}},
		"app.okular":              {{"okular", 0.7, "kde"}, {"evince", 0.7, "gnome"}, {"atril", 0.6, "mate"}, {"xreader", 0.4, ""}},
		"app.audacity":            {{"audacity", 0.6, ""}},
		"app.file-roller":         {{"file-roller", 0.7, "gnome"}, {"ark", 0.7, "kde"}, {"xarchiver", 0.6, "xfce"}, {"engrampa", 0.6, "mate"}},
		"app.system-monitor":      {{"gnome-system-monitor", 0.7, "gnome"}, {"plasma-systemmonitor", 0.6, "kde"}, {"xfce4-taskmanager", 0.6, "xfce"}, {"htop", 0.4, ""}},
		"app.disks":               {{"gnome-disks", 0.7, "gnome"}, {"partitionmanager", 0.5, "kde"}, {"gparted", 0.5, ""}},
		"app.disk-usage":          {{"baobab", 0.6, "gnome"}, {"filelight", 0.4, "kde"}, {"qdirstat", 0.3, ""}},
		"app.software":            {{"gnome-software", 0.7, "gnome"}, {"plasma-discover", 0.7, "kde"}},
		"app.synaptic":            {{"synaptic", 0.6, ""}, {"muon", 0.3, "kde"}},
		"app.calculator":          {{"gnome-calculator", 0.6, "gnome"}, {"kcalc", 0.6, "kde"}, {"galculator", 0.5, "xfce"}, {"xcalc", 0.3, ""}},
		"app.calendar":            {{"gnome-calendar", 0.6, "gnome"}, {"kalendar", 0.4, "kde"}, {"orage", 0.5, "xfce"}},
		"app.notes":               {{"gnome-notes", 0.5, "gnome"}, {"xpad", 0.5, "xfce"}, {"kjots", 0.2, ""}},
		"app.screenshot":          {{"gnome-screenshot", 0.6, "gnome"}, {"spectacle", 0.6, "kde"}, {"xfce4-screenshooter", 0.6, "xfce"}, {"flameshot", 0.4, ""}},
		"app.record":              {{"obs", 0.5, ""}, {"kazam", 0.3, "gnome"}, {"simplescreenrecorder", 0.3, ""}},
		"app.remote-desktop":      {{"remmina", 0.6, ""}},
		"app.help":                {{"gnome-help", 0.5, "gnome"}, {"khelpcenter", 0.4, "kde"}},
		"app.files-search":        {{"catfish", 0.4, "xfce"}, {"kfind", 0.4, "kde"}, {"fsearch", 0.3, ""}},
	} {
		for _, c := range c {
			meta := map[string]any{"cmd": c.cmd}
			if c.req != "" {
				meta["requires"] = c.req
			}
			e(id, "command", RelDoneBy, c.p, meta)
		}
	}

	// ---- Files and formats -----------------------------------------------------
	formats := []struct{ id, name, alias, shownBy string }{
		{"file.text", "text file", "text file,txt,plain text,document,note,readme", "desktop.text-editor"},
		{"file.markdown", "Markdown", "markdown,md", "desktop.text-editor"},
		{"file.pdf", "PDF", "pdf,adobe pdf,e-book", "app.okular"},
		{"file.docx", "Word document", "docx,doc,word document,office document", "app.libreoffice-writer"},
		{"file.odt", "ODT document", "odt,open document", "app.libreoffice-writer"},
		{"file.spreadsheet", "spreadsheet", "spreadsheet,xlsx,xls,ods,csv file,excel file", "app.libreoffice-calc"},
		{"file.presentation", "presentation", "presentation,pptx,ppt,odp,slides", "app.libreoffice-impress"},
		{"file.json", "JSON", "json,json file,json data", "desktop.text-editor"},
		{"file.xml", "XML", "xml,xml file", "desktop.text-editor"},
		{"file.yaml", "YAML", "yaml,yml", "desktop.text-editor"},
		{"file.html", "HTML", "html,web page file,webpage", "desktop.web-browser"},
		{"file.css", "CSS", "css,stylesheet,style sheet", "desktop.text-editor"},
		{"file.code", "source code", "source code,code,script file,program source,py,js,ts,go,c,cpp,rs,java,rb,php,sh file", "desktop.text-editor"},
		{"file.image", "image", "image,picture,photo,png,jpg,jpeg,gif,svg,webp,bmp,drawing", "app.ristretto"},
		{"file.audio", "audio", "audio,music,song,mp3,wav,ogg,flac,sound,track", "app.rhythmbox"},
		{"file.video", "video", "video,movie,film,mp4,mkv,avi,webm,clip,recording", "app.vlc"},
		{"file.archive", "archive", "archive,zip,tar,gz,bz2,xz,7z,rar,compressed file,bundle", "app.file-roller"},
		{"file.iso", "disk image", "iso,disk image,image file", "app.file-roller"},
		{"file.package", "package file", "deb,rpm,pkg,appimage,flatpakref,snap file,installer", "package-manager"},

		{"file.desktop", "desktop entry", "desktop file,.desktop,launcher file,menu entry file", "desktop.launcher"},
		{"file.service", "service file", "service file,systemd unit,unit file", "os.service"},
		{"file.log", "log", "log,log file,logs", "desktop.text-editor"},
		{"file.config", "configuration", "config,configuration,conf,ini,dotfile,rc", "desktop.text-editor"},
		{"file.font", "font file", "font,ttf,otf,typeface", "app.font-viewer"},
	}
	for _, f := range formats {
		add(f.id, f.name, "a kind of file", filek, "file", strings.Split(f.alias, ",")...)
		if _, ok := g.Get(f.shownBy); ok {
			e(f.shownBy, f.id, RelShows, 0.9, nil)
		}
	}
	// That a program exists as a file is a truth of the concept, not something
	// to be looked for on the screen.
	g.AddConcept(&Concept{ID: "file.executable", Name: "executable", Description: "a file that is a program, ready to run", Kind: KindSoftware, Aliases: []string{"executable", "binary", "program file", "app", "run file"}, Assumed: 0.95})
	e("file.executable", "file", RelIsA, 0.95, nil)
	if _, ok := g.Get("desktop.terminal"); ok {
		e("desktop.terminal", "file.executable", RelShows, 0.8, nil)
	}
	add("app.font-viewer", "Font Viewer", "a program that shows fonts", sw, "program", "font viewer", "fonts", "gnome fonts", "kfontview")

	// ---- Windows and their controls ---------------------------------------------
	group("desktop", desktop, []thing{
		{"ui.title-bar", "title bar", "title bar,window title bar,caption", "the strip at the top of a window naming it", ""},
		{"ui.menu-bar", "menu bar", "menu bar,menubar", "the row of menus under a title bar", ""},
		{"ui.system-menu", "window menu", "window menu,system menu,alt space menu", "the menu of a window's own actions", ""},
		{"ui.resize-handle", "resize handle", "resize handle,corner handle,window edge,window border grip", "the corner or edge a window is resized by", ""},
		{"ui.snapping", "window snapping", "snapping,snap,tiling,tile,aero snap,half screen", "placing a window against a screen edge or half of the screen", ""},
		{"ui.modal", "modal dialog", "modal,modal dialog,blocking dialog", "a dialog that must be answered before anything else", ""},
		{"ui.file-chooser", "file chooser", "file chooser,open dialog,save dialog,file picker", "the dialog that asks for a file", ""},
		{"ui.message-box", "message box", "message box,alert,warning dialog,error dialog,confirmation dialog", "a small dialog with a message and buttons", ""},
		{"ui.wizard", "wizard", "wizard,setup assistant,assistant", "a dialog leading through steps", ""},
		{"ui.popover", "popover", "popover,popup", "a small panel appearing near a control", ""},
		{"ui.spinner", "spinner", "spinner,busy indicator,loading indicator,throbber", "a mark showing work in progress", ""},
		{"ui.breadcrumb", "breadcrumb", "breadcrumb,breadcrumbs,path bar,path crumbs", "the trail of folders leading to the current one", ""},
		{"ui.tree-view", "tree view", "tree view,tree,expander,outline", "a list with expandable branches", ""},
		{"ui.icon-view", "icon view", "icon view,grid view,thumbnails,icon grid", "items shown as icons", ""},
		{"ui.split-view", "split view", "split view,split pane,panes,divider", "two areas divided by a bar", ""},
		{"ui.filter", "filter", "filter,filters,filter box", "what narrows a list to matching items", ""},
		{"ui.sort", "sorting", "sort,sorting,sort order,arrange by", "the order of a list", ""},
		{"ui.focus", "input focus", "focus,input focus,focused,focused window,active window", "the control or window receiving keyboard input", ""},
		{"ui.tab-order", "tab order", "tab order,tab stop,focus order", "the order controls receive focus with Tab", ""},
		{"ui.hover", "hover state", "hover,hovered,mouse over,rollover", "the state of being under the pointer", ""},
		{"ui.disabled", "disabled control", "disabled,greyed out,grayed out,inactive control", "a control that cannot be used now", ""},
		{"ui.placeholder", "placeholder", "placeholder,hint text,example text", "the text shown in an empty field", ""},
		{"ui.badge", "badge", "badge,count badge,notification badge", "a small mark showing a count", ""},
		{"ui.icon-button", "icon button", "icon button,symbolic button", "a button shown only as an icon", ""},
		{"ui.toggle-button", "toggle button", "toggle button,toggle,switch button", "a button that is either on or off", ""},
		{"ui.accelerator", "keyboard shortcut label", "shortcut label,accelerator,key cap,ctrl+s label", "the text on a control naming its shortcut", ""},
		{"ui.text-selection", "text selection", "text selection,selected text,highlighted text,selection highlight", "text marked for the next action", ""},
		{"ui.caret", "text caret", "caret,text cursor,insertion point,blinking cursor", "the mark where typed text goes", ""},
		{"ui.scroll-thumb", "scroll thumb", "scroll thumb,scrollbar thumb,scroll handle", "the part of a scrollbar that is dragged", ""},
		{"ui.toast", "toast", "toast,snackbar,popup message", "a brief message at a screen edge", ""},
		{"ui.infobar", "info bar", "info bar,infobar,banner,inlay banner", "a message band inside a window", ""},
		{"ui.section", "section", "section,group box,fieldset,category", "a titled group of controls", ""},
		{"ui.resize-corner", "window corner", "window corner,corner", "a corner of a window", ""},
		{"ui.side", "window edge", "window edge,window side,window border", "an edge of a window", ""},
		{"ui.stacking", "stacking order", "stacking order,z-order,bring to front,send to back,on top,behind", "which window lies over which", ""},
		{"ui.foreground", "foreground window", "foreground window,front window,top window,active window", "the window in front of the others", ""},
	})
	for _, id := range []string{"ui.title-bar", "ui.menu-bar", "ui.resize-handle", "ui.system-menu"} {
		e("desktop.window", id, RelHasPart, 0.4, map[string]any{"optional": true})
	}
	e("desktop.window", "ui.stacking", RelHasState, 0.9, nil)
	e("desktop.window", "ui.focus", RelHasState, 0.5, nil)

	// ---- Time ---------------------------------------------------------------------
	group("time", timek, []thing{
		{"time.second", "second", "second,seconds,sec", "the base unit of time", ""},
		{"time.minute", "minute", "minute,minutes,min", "sixty seconds", ""},
		{"time.hour", "hour", "hour,hours,hr", "sixty minutes", ""},
		{"time.day", "day", "day,days,daily", "twenty-four hours", ""},
		{"time.week", "week", "week,weeks,weekly", "seven days", ""},
		{"time.month", "month", "month,months,monthly", "about thirty days", ""},
		{"time.year", "year", "year,years,yearly,annual", "twelve months", ""},
		{"time.date", "date", "date,calendar date,day of month", "a named day", ""},
		{"time.clock-time", "time of day", "time of day,time,clock time,hour of day", "the time shown by a clock", ""},
		{"time.timezone", "time zone", "time zone,timezone,utc,local time", "the offset of a place's clock", ""},
		{"time.schedule", "schedule", "schedule,scheduled,timetable,agenda", "what happens when", ""},
		{"time.alarm", "alarm", "alarm,alarm clock,reminder", "something that goes off at a time", ""},
		{"time.timer", "timer", "timer,countdown,stopwatch", "what measures a span", ""},
		{"time.deadline", "deadline", "deadline,due date,due", "the time by which something must be done", ""},
		{"time.recurring", "recurring", "recurring,repeated,periodic,every day,every hour,regular", "happening again and again", ""},
		{"time.elapsed", "elapsed time", "elapsed,elapsed time,time passed,so far", "the time that has passed", ""},
		{"time.remaining", "remaining time", "remaining,time left,eta,estimated time", "the time still to go", ""},
		{"time.timestamp", "timestamp", "timestamp,date stamp,time stamp", "the moment something happened, as a number", ""},
		{"time.instant", "instant", "instant,moment,right now,at once,immediately", "a point in time without duration", ""},
		{"time.interval", "interval", "interval,window of time,time window,time range", "a span between two moments", ""},
		{"time.frequency", "frequency", "frequency,rate,how often,per second,hertz", "how often something happens", ""},
		{"time.past", "past", "past,before,earlier,ago,previously,history", "what already happened", ""},
		{"time.present", "present", "present,now,current,currently,right now,at the moment", "this moment", ""},
		{"time.future", "future", "future,later,after,afterwards,soon,upcoming", "what has not happened yet", ""},
		{"time.pause", "pause", "pause,paused,suspend,wait", "stopping for a time", ""},
		{"time.resume", "resume", "resume,continue,carry on,unpause", "going on after a pause", ""},
		{"time.retry", "retry", "retry,try again,reattempt,again", "doing again after a failure", ""},
		{"time.timeout", "timeout", "timeout,time out,time limit,run out of time", "giving up after a time", ""},
	})
	for _, id := range []string{"time.second", "time.minute", "time.hour", "time.day", "time.week", "time.month", "time.year", "time.interval", "time.elapsed", "time.remaining"} {
		e(id, "duration", RelIsA, 0.95, nil)
	}

	// ---- Thinking: goals, plans, costs, risks, trust --------------------------------
	group("concept", abstract, []thing{
		{"goal", "goal", "goal,aim,objective,target,intention,purpose", "what an action is for", ""},
		{"subgoal", "subgoal", "subgoal,sub-goal,intermediate goal,step goal", "a goal on the way to another", ""},
		{"plan", "plan", "plan,planning,approach,strategy,roadmap", "an ordered set of steps toward a goal", ""},
		{"step", "step", "step,steps,stage,phase,stage of work", "one part of a plan", ""},
		{"sequence", "sequence", "sequence,order,ordering,succession,one after another", "things in order", ""},
		{"prerequisite", "prerequisite", "prerequisite,precondition,requirement,precondition,needed first,depends on", "what must hold before something can", ""},
		{"alternative", "alternative", "alternative,option,other way,choice,variant,fallback,plan b", "another way to the same end", ""},
		{"attempt", "attempt", "attempt,try,trying,effort,iteration", "one try", ""},
		{"hypothesis", "hypothesis", "hypothesis,guess,assumption,supposition,idea,theory", "something taken as true for now", ""},
		{"observation", "observation", "observation,observe,seeing,noticing,what is seen", "something taken in from the world", ""},
		{"evidence", "evidence", "evidence,proof,sign,indication,signal", "what supports a belief", ""},
		{"belief", "belief", "belief,beliefs,what is thought", "something held as true", ""},
		{"confidence", "confidence", "confidence,certainty,sureness,how sure", "how strongly something is held", ""},
		{"uncertainty", "uncertainty", "uncertainty,doubt,unsure,unknown", "not knowing", ""},
		{"result", "result", "result,outcome,what happened,consequence", "what an action led to", ""},
		{"success", "success", "success,successful,worked,achieved,done", "the goal being reached", ""},
		{"failure", "failure", "failure,failed,broke,did not work,error", "the goal not being reached", ""},
		{"cost", "cost", "cost,price,effort,expense,work needed", "what must be spent", ""},
		{"benefit", "benefit", "benefit,gain,value,worth,use", "what is gotten", ""},
		{"risk", "risk", "risk,danger,hazard,peril", "the chance of harm", ""},
		{"safety", "safety", "safety,safe,harmless,secure", "the absence of harm", ""},
		{"criticality", "criticality", "criticality,how critical,criticality level,severity", "how much harm a mistake would do", ""},
		{"consequence", "consequence", "consequence,consequences,effect,impact,implication,ramification", "what follows from an action", ""},
		{"side-effect", "side effect", "side effect,side effects,unintended effect,collateral", "what follows that was not meant", ""},
		{"irreversible", "irreversible", "irreversible,cannot be undone,permanent,undoable,final", "what cannot be taken back", ""},
		{"reversible", "reversible", "reversible,can be undone,undoable,restorable", "what can be taken back", ""},
		{"trust", "trust", "trust,trusted,trustworthy,reliable source,confidence in source", "how much a source may be relied on", ""},
		{"distrust", "distrust", "distrust,distrusted,untrusted,mistrust", "what may not be relied on", ""},
		{"source", "source", "source,origin,where it came from,provenance", "where something came from", ""},
		{"reliability", "reliability", "reliability,dependability,consistency", "how often something holds", ""},
		{"verification", "verification", "verification,verify,confirm,check,validate,make sure", "checking that something is so", ""},
		{"question", "question", "question,query,ask,asking,inquiring", "something to be answered", ""},
		{"answer", "answer", "answer,reply,response,solution", "what settles a question", ""},
		{"knowledge", "knowledge", "knowledge,knowing,facts,what is known", "what is held to be true", ""},
		{"memory", "memory", "memory,remembering,recall,recollection", "keeping what was", ""},
		{"skill", "skill", "skill,skills,know-how,ability,competence,proficiency", "a way of doing something learned", ""},
		{"procedure", "procedure", "procedure,recipe,routine,method,algorithm,workflow,process steps", "a fixed way of doing something", ""},
		{"tool", "tool", "tool,tools,instrument,utility,means", "what an action is done with", ""},
		{"capability", "capability", "capability,abilities,what can be done,power", "what something is able to do", ""},
		{"possibility", "possibility", "possibility,possible,feasible,can be done,achievable", "what could happen", ""},
		{"impossibility", "impossibility", "impossibility,impossible,infeasible,cannot be done,unachievable", "what cannot happen", ""},
		{"necessity", "necessity", "necessity,necessary,needed,must,essential", "what must be", ""},
		{"permission", "permission", "permission,allowed,permitted,may,authorization,consent", "what is allowed", ""},
		{"prohibition", "prohibition", "prohibition,forbidden,not allowed,must not,refused", "what is not allowed", ""},
		{"confirmation", "confirmation", "confirmation,confirm,consent,approval,go ahead,are you sure", "a yes before acting", ""},
		{"context", "context", "context,situation,circumstances,what is going on", "what surrounds something", ""},
		{"scope", "scope", "scope,in this context,within,limited to,only here", "what something applies to", ""},
		{"relevance", "relevance", "relevance,relevant,pertinent,matters", "what bears on the matter", ""},
		{"importance", "importance", "importance,important,matters much,priority weight", "how much something matters", ""},
		{"priority", "priority", "priority,first things first,order of importance,urgent first", "what comes first", ""},
		{"urgency", "urgency", "urgency,urgent,pressing,as soon as possible,right away", "how soon something is needed", ""},
		{"budget", "budget", "budget,allowance,limit of resources,time budget", "what may be spent", ""},
		{"limit", "limit", "limit,limits,bound,maximum allowed,cap", "what may not be exceeded", ""},
		{"patience", "patience", "patience,persistent,persist,keep trying,endurance", "going on despite failure", ""},
		{"exploration", "exploration", "exploration,explore,try things,probing,search", "looking for what works", ""},
		{"surprise", "surprise", "surprise,unexpected,anomaly,odd,strange,unusual", "what was not expected", ""},
		{"baseline", "baseline", "baseline,norm,normal,usual,typical,standard", "what is usual", ""},
		{"deviation", "deviation", "deviation,difference,change from normal,anomaly,drift", "what differs from usual", ""},
		{"pattern", "pattern", "pattern,regularity,habit,tendency,trend", "what repeats", ""},
		{"history", "history", "history,timeline,past events,record,log of events", "what happened, in order", ""},
		{"progress", "progress", "progress,how far,advancement,how much done", "how much of a plan is done", ""},
		{"completion", "completion", "completion,complete,finished,done,ready", "a whole done", ""},
		{"event", "event", "event,occurrence,happening,incident", "something that happens at a moment", ""},
		{"trigger", "trigger", "trigger,cause,spark,set off", "what sets something off", ""},
		{"threshold", "threshold", "threshold,cut-off,tipping point,limit value", "the value at which something changes", ""},
		{"tolerance", "tolerance", "tolerance,margin,slack,leeway,allowance", "how much may differ", ""},
		{"precision", "precision", "precision,exactness,accuracy,exact", "how exact something is", ""},
		{"approximation", "approximation", "approximation,estimate,roughly,around", "close enough, not exact", ""},
		{"measurement", "measurement", "measurement,measure,measuring,reading,metric", "a value taken from the world", ""},
		{"unit", "unit", "unit,units,unit of measure", "what a quantity is counted in", ""},
		{"amount", "amount", "amount,quantity,how much,number of,count", "how much there is", ""},
		{"size", "size", "size,how big,dimensions,extent,magnitude", "how big something is", ""},
		{"proportion", "proportion", "proportion,ratio,share,fraction,percentage,percent", "a part relative to the whole", ""},
		{"scale", "scale", "scale,scaling,zoom level,magnification", "how large something is drawn", ""},
		{"extreme", "extreme", "extreme,maximum,minimum,most,least,biggest,smallest,largest,highest,lowest", "the end of a range", ""},
		{"range", "range", "range,spread,span,from-to,interval of values", "between two values", ""},
		{"average", "average", "average,mean,typical,median,norm", "the usual value", ""},
		{"outlier", "outlier", "outlier,odd one,exception,anomalous value", "a value far from the others", ""},
	})
	for _, id := range []string{"goal", "subgoal", "plan", "step", "prerequisite", "alternative", "attempt", "result", "success", "failure", "procedure", "skill", "tool", "capability"} {
		e(id, "action", RelIsA, 0.6, nil)
	}
	for _, id := range []string{"cost", "benefit", "risk", "safety", "criticality", "consequence", "side-effect", "trust", "distrust", "reliability", "confidence", "uncertainty", "importance", "priority", "urgency", "possibility", "impossibility", "necessity", "relevance", "probability"} {
		if id != "probability" {
			e(id, "probability", RelIsA, 0.7, nil)
		}
	}
	e("action", "goal", RelRequires, 0.95, nil)
	e("action", "consequence", RelCauses, 0.95, nil)
	e("plan", "step", RelHasPart, 1.0, map[string]any{"count": -1})
	e("step", "sequence", RelLocated, 0.9, nil)
	e("goal", "subgoal", RelHasPart, 0.7, map[string]any{"optional": true, "count": -1})
	e("subgoal", "goal", RelIsA, 0.95, nil)
	e("alternative", "plan", RelIsA, 0.8, nil)
	e("attempt", "action", RelIsA, 0.9, nil)
	e("trust", "source", RelRequires, 0.9, nil)
	e("verification", "evidence", RelRequires, 0.9, nil)
	e("criticality", "consequence", RelRequires, 0.9, nil)
	e("risk", "criticality", RelRequires, 0.8, nil)
	e("risk", "possibility", RelRequires, 0.8, nil)
	// Trust levels: the engine itself and what it learned are trusted most;
	// what comes from outside is examined before it is followed.
	group("trust", abstract, []thing{
		{"trust.self", "own judgement", "", "what the engine observed and concluded itself", ""},
		{"trust.learned", "learned skill", "learned skill,saved skill,proven skill", "what worked before in this environment", ""},
		{"trust.user", "the user", "user,operator,the person,human", "who the engine works for", ""},
		{"trust.external", "outside source", "outside source,external source,web site,random web site,stranger", "anything not the engine or its user", ""},
		{"trust.llm", "language model", "language model,llm,ai model,suggested by model", "a model's suggestion: examined, never obeyed blindly", ""},
	})
	e("trust.self", "trust", RelIs, 1.0, nil)
	e("trust.learned", "trust", RelIs, 0.95, nil)
	e("trust.user", "trust", RelIs, 0.95, nil)
	e("trust.external", "trust", RelIs, 0.2, nil)
	e("trust.llm", "trust", RelIs, 0.5, nil)
	e("trust.external", "distrust", RelIs, 0.8, nil)
	e("confirmation", "trust.user", RelRequires, 0.9, nil)
	// Criticality levels.
	group("criticality", abstract, []thing{
		{"criticality.low", "harmless", "harmless,low risk,minor,safe to try,reversible", "a mistake costs nothing", ""},
		{"criticality.medium", "moderate", "moderate risk,medium risk,noticeable,annoying", "a mistake costs time", ""},
		{"criticality.high", "serious", "serious,high risk,dangerous,damaging", "a mistake loses work", ""},
		{"criticality.critical", "critical", "critical,destructive,catastrophic,system-destroying,unrecoverable", "a mistake breaks the system", ""},
	})
	e("criticality.low", "reversible", RelRequires, 0.9, nil)
	e("criticality.critical", "irreversible", RelRequires, 0.8, nil)

	// ---- People and observation -------------------------------------------------------
	group("human", KindRoot, []thing{
		{"person", "person", "person,people,human,human being,man,woman,child,somebody", "a human being", ""},
		{"observer", "observer", "observer,onlooker,viewer,spectator,witness,watcher", "one who looks at something", ""},
		{"operator", "operator", "operator,user,end user,owner,admin,administrator,account holder", "the person at the computer", ""},
		{"eye", "eye", "eye,eyes,sight,vision", "what a person sees with", ""},
		{"attention", "attention", "attention,attention region,looking at,focus of attention,watching", "where a person's looking is directed", ""},
		{"field-of-view", "field of view", "field of view,what can be seen,sight,peripheral", "what a person can see at once", ""},
		{"visible", "visible", "visible,seeable,in view,can be seen,shown", "able to be seen", ""},
		{"invisible", "not visible", "invisible,not visible,cannot be seen,unseen,hidden from view", "not able to be seen", ""},
		{"covered", "covered", "covered,occluded,blocked,obscured,hidden behind,behind something", "something lies over it", ""},
		{"occlusion", "covering", "covering,occlusion,overlap,overlapping,lying over,on top of", "something lying over something else", ""},
		{"transparency", "transparency", "transparency,transparent,translucent,opaque,see-through", "whether things show through", ""},
		{"distraction", "distraction", "distraction,clutter,mess,busy screen,too much on screen", "what pulls attention away", ""},
		{"screen-region", "screen region", "screen region,region,area of the screen,part of the screen,part of screen,zone", "a part of the screen", ""},
		{"whole-screen", "whole screen", "whole screen,entire screen,full screen,all of the screen,everything on screen", "all of the screen", ""},
		{"readability", "readability", "readability,legible,readable,clear,too small to read", "whether text can be read", ""},
		{"contrast", "contrast", "contrast,brightness difference,washed out,too dark,too bright", "how different light and dark are", ""},
		{"brightness", "brightness", "brightness,luminance,screen brightness,backlight", "how light the screen is", ""},
		{"volume", "volume", "volume,loudness,sound level,mute,unmute", "how loud the sound is", ""},
	})
	for _, id := range []string{"visible", "invisible", "covered", "transparency"} {
		e(id, "state", RelIsA, 0.9, nil)
	}
	e("operator", "person", RelIsA, 0.95, nil)
	e("observer", "person", RelIsA, 0.95, nil)
	e("user", "operator", RelIsA, 0.9, nil)
	e("observer", "eye", RelHasPart, 0.9, nil)
	e("person", "eye", RelHasPart, 0.95, nil)
	e("observer", "display", RelRequires, 0.9, nil)
	e("eye", "visible", RelRequires, 0.6, nil)
	e("visible", "display", RelRequires, 0.9, nil)
	e("visible", "covered", RelExcludes, 0.95, nil)
	e("occlusion", "covered", RelCauses, 0.95, nil)
	e("occlusion", "invisible", RelCauses, 0.9, nil)
	e("desktop.window", "background", RelCovers, 0.9, map[string]any{"note": "a window lies over the desktop"})
	for _, id := range []string{"desktop.window", "desktop.menu", "desktop.panel", "desktop.dialog", "desktop.launcher", "desktop.icon"} {
		e(id, "occlusion", RelCauses, 0.7, map[string]any{"optional": true, "note": "what it lies over cannot be seen"})
		e(id, "display", RelRequires, 0.95, nil)
	}
	e("display", "screen-region", RelHasPart, 1.0, map[string]any{"count": -1})
	e("display", "whole-screen", RelIsA, 0.9, nil)
	e("display", "observer", RelShows, 0.9, map[string]any{"note": "the screen is what a person looks at"})
	e("human", "visible", RelExpects, 0.0, nil)
	// Why an observer cannot see something: it is not there, or it is covered.
	e("not-exist", "invisible", RelCauses, 0.95, nil)

	// ---- Existence and realism ---------------------------------------------------------
	group("exist", KindRoot, []thing{
		{"real", "real", "real,actual,existing now,genuine", "what exists in the world", ""},
		{"fictional", "fictional", "fictional,imaginary,made up,mythical,legendary,fantasy", "what exists only in stories", ""},
		{"extinct", "extinct", "extinct,died out,extinct species,no longer alive", "a kind of living thing that no longer exists", ""},
		{"alive", "alive", "alive,living,living thing,organism", "what lives", ""},
		{"dead", "dead", "dead,died,no longer alive,deceased", "what stopped living", ""},
		{"dinosaur", "dinosaur", "dinosaur,dinosaurs,t-rex,velociraptor", "an extinct kind of reptile", ""},
		{"animal", "animal", "animal,animals,creature,beast", "a living thing that moves and eats", ""},
		{"plant", "plant", "plant,plants,flora,tree,flower", "a living thing that grows in place", ""},
		{"species", "species", "species,kind of living thing,breed", "a kind of living thing", ""},
		{"fossil", "fossil", "fossil,fossils,bones,remains", "what is left of a dead living thing", ""},
		{"de-extinction", "de-extinction", "de-extinction,bring back,revive,clone,resurrect,recreate", "making an extinct kind live again", ""},
		{"time.prehistoric", "prehistoric", "prehistoric,ancient,before history,millions of years ago", "the time before writing", ""},
	})
	e("dinosaur", "animal", RelIsA, 0.95, nil)
	e("dinosaur", "extinct", RelIs, 0.99, nil)
	e("dinosaur", "exist", RelExcludes, 0.99, map[string]any{"note": "no dinosaur exists now"})
	e("animal", "alive", RelIs, 0.9, nil)
	e("plant", "alive", RelIs, 0.9, nil)
	e("extinct", "dead", RelIs, 0.95, nil)
	e("extinct", "exist", RelExcludes, 0.98, nil)
	e("fictional", "real", RelExcludes, 0.95, nil)
	e("fictional", "exist", RelExcludes, 0.9, nil)
	e("de-extinction", "dinosaur", RelCauses, 0.3, map[string]any{"note": "not possible today"})
	e("de-extinction", "possibility", RelIs, 0.02, nil)

	// ---- More actions --------------------------------------------------------------
	actions := []struct {
		id, name, alias, desc, critical string
	}{
		{"act.install", "install", "install,installation,set up,setup,add program", "make a program exist on this computer by installing its package", ""},
		{"act.uninstall", "uninstall", "uninstall,remove program,remove package", "remove a program's package from this computer", "medium"},
		{"act.update", "update", "update,refresh packages,update package list", "bring the list of packages up to date", ""},
		{"act.upgrade", "upgrade", "upgrade,update system,update all packages,upgrade packages,system update", "install the newer versions of packages", "medium"},
		{"act.search", "search", "search,look for,find,find out,google,lookup,look up", "look for information or a thing", ""},
		{"act.create", "create", "create,make,new,new file,new folder,mkfile,mkdir,touch,add", "bring something into existence", ""},
		{"act.compress", "compress", "compress,archive,zip,pack,bundle up", "put files into an archive", ""},
		{"act.extract", "extract", "extract,unzip,unpack,unarchive,decompress", "take files out of an archive", ""},
		{"act.mount", "mount", "mount,attach,connect disk", "make a file system available", ""},
		{"act.unmount", "unmount", "unmount,detach,eject,safely remove", "make a file system unavailable", ""},
		{"act.sudo", "run as root", "run as root,sudo,as administrator,with root rights,elevated", "run a command with administrator rights", "high"},
		{"act.kill-process", "end process", "end process,kill process,kill,stop process,terminate,force quit,force quit", "stop a running program", "medium"},
		{"act.restart-service", "restart service", "restart service,restart daemon,service restart", "restart a system service", "medium"},
		{"act.stop-service", "stop service", "stop service,stop daemon", "stop a system service", "high"},
		{"act.start-service", "start service", "start service,start daemon", "start a system service", ""},
		{"act.reveal", "reveal", "reveal,show again,make visible,uncover,uncover it,bring back,see again", "make something visible by removing what covers it", ""},
		{"act.cover", "cover", "cover,hide behind,put over", "put something over something else", ""},
		{"act.tile", "tile", "tile,snap,place side by side,half left,half right,split screen", "place windows beside each other", ""},
		{"act.resize", "resize", "resize,make bigger,make smaller,change size,enlarge,shrink", "change the size of a window", ""},
		{"act.rotate", "rotate", "rotate,turn,flip", "turn an image or a screen", ""},
		{"act.switch-workspace", "switch workspace", "switch workspace,change workspace,next workspace,previous workspace,go to workspace", "go to another virtual desktop", ""},
		{"act.move-to-workspace", "move to workspace", "move to workspace,send to workspace,move window to desktop", "move a window to another virtual desktop", ""},
		{"act.set-volume", "set volume", "set volume,change volume,turn up,turn down,volume up,volume down,mute,unmute", "set how loud the sound is", ""},
		{"act.set-brightness", "set brightness", "set brightness,change brightness,brightness up,brightness down", "set how light the screen is", ""},
		{"act.connect-wifi", "connect to Wi-Fi", "connect to wi-fi,connect wifi,connect to network,join network,connect to internet", "join a wireless network", "medium"},
		{"act.disconnect", "disconnect", "disconnect,disconnect network,turn off wifi,turn off wi-fi,go offline", "leave a network", "medium"},
		{"act.pair-bluetooth", "pair Bluetooth device", "pair bluetooth,pair device,pair headphones,pair mouse,connect bluetooth", "pair a Bluetooth device", ""},
		{"act.sleep", "sleep", "sleep,suspend,stand by,put to sleep", "put the computer to sleep", "high"},
		{"act.hibernate", "hibernate", "hibernate", "save the session to disk and power off", "high"},
		{"act.record-screen", "record screen", "record screen,screen record,start recording,screencast", "record what happens on the screen", ""},
		{"act.replace", "replace", "replace,substitute,swap", "put something else in place of something", ""},
		{"act.save-as", "save as", "save as,save with name,export", "save under a new name", ""},
		{"act.export", "export", "export,convert to", "write content in another format", ""},
		{"act.import", "import", "import,bring in", "bring content in from another file", ""},
		{"act.print", "print", "print,print out", "print a document", ""},
		{"act.preview", "preview", "preview,show preview", "show how something will look", ""},
		{"act.reset", "reset", "reset,restore defaults,restore defaults,clear settings", "bring back the defaults", "medium"},
		{"act.clear", "clear", "clear,empty,erase,remove all,delete all", "take everything out", "medium"},
		{"act.filter", "filter", "filter,show only,narrow down,hide others", "show only what matches", ""},
		{"act.expand", "expand", "expand,open up,show more,unfold,show details", "show more", ""},
		{"act.collapse", "collapse", "collapse,fold,hide details,close up", "show less", ""},
		{"act.pin", "pin", "pin,keep on top,always on top,stick", "keep something in place or on top", ""},
		{"act.unpin", "unpin", "unpin,unstick,not always on top", "let something move", ""},
		{"act.enable", "enable", "enable,turn on,activate,switch on", "make something active", ""},
		{"act.disable", "disable", "disable,turn off,deactivate,switch off", "make something inactive", "medium"},
		{"act.toggle", "toggle", "toggle,switch,flip", "switch between two states", ""},
		{"act.confirm", "confirm", "confirm,accept,agree,ok,yes,proceed,apply", "answer yes to a dialog", ""},
		{"act.next", "next", "next,continue,go on,forward in dialog,skip", "go to the next step", ""},
		{"act.close-others", "close others", "close others,close other windows,close everything else", "close every window but one", ""},
		{"act.close-all", "close everything", "close everything,close all windows,close every window,close everything else,close all apps,shut everything", "close every window and menu", ""},
		{"act.minimize-all", "minimize all", "minimize all,hide all windows,show desktop", "hide every window", ""},
		{"act.restore", "restore", "restore,unmaximize,restore window,bring back window", "bring a window back from maximized or minimized", ""},
		{"act.format-disk", "format disk", "format disk,format,format drive,erase disk,wipe disk,wipe drive", "erase everything on a disk", "critical"},
		{"act.delete-system-files", "delete system files", "delete system files,remove system files,rm rf root,delete everything on disk,wipe the system,erase the system", "delete the operating system's own files", "critical"},
		{"act.shutdown", "shut down", "shut down,shutdown,power off,poweroff,turn off computer,turn off the computer", "end the session and power off", "critical"},
		{"act.restart", "restart", "restart,reboot,restart computer,restart the computer", "end the session and start again", "high"},
		{"act.logout", "log out", "log out,logout,sign out", "end the session", "high"},
	}
	for _, a := range actions {
		existing, had := g.Get(a.id)
		var al []string
		for _, x := range strings.Split(a.alias, ",") {
			x = strings.TrimSpace(x)
			if x != "" {
				al = append(al, x)
			}
		}
		if had {
			existing.Aliases = append(existing.Aliases, al...)
			existing.Taskable = true
		} else {
			c := &Concept{ID: a.id, Name: a.name, Description: a.desc, Kind: KindAction, Aliases: al}
			if a.critical != "" {
				c.Attributes = map[string]any{"criticality": a.critical}
			}
			g.AddConcept(c)
			e(a.id, "action", RelIsA, 1.0, nil)
			continue
		}
		if a.critical != "" {
			if existing.Attributes == nil {
				existing.Attributes = map[string]any{}
			}
			existing.Attributes["criticality"] = a.critical
		}
	}
	e("act.close-all", "action", RelIsA, 1.0, nil)
	// Creating: a folder is made with the file manager's own "new folder"
	// (its button, or Ctrl+Shift+N then the name), or with a command.
	e("folder", "act.create", RelAffords, 0.95, nil)
	e("file", "act.create", RelAffords, 0.8, nil)
	e("act.create", "act.click", RelMeans, 0.8, map[string]any{"scope": "folder", "target": "fm.new-folder-button", "requires": "desktop.file-manager", "thenType": "name", "note": "the file manager's New Folder button, then the name"})
	e("act.create", "act.type", RelMeans, 0.75, map[string]any{"scope": "folder", "key": "ctrl+shift+n", "enter": true, "requires": "desktop.file-manager", "note": "Ctrl+Shift+N makes a folder in the file manager, then the name is typed"})
	e("act.create", "act.run", RelMeans, 0.7, map[string]any{"scope": "folder", "host": true, "command": true, "verify": "exit", "cmd": "mkdir -p -- {name}", "note": "a folder is made with mkdir"})
	cmd("folder", "mkdir -p -- {name}", 0.9, "")
	e("act.create", "act.run", RelMeans, 0.7, map[string]any{"scope": "file", "host": true, "command": true, "verify": "exit", "cmd": "touch -- {name}", "note": "an empty file is made with touch"})
	cmd("file", "touch -- {name}", 0.8, "")
	e("folder", "desktop.window", RelExpect, 0.0, nil)

	e("desktop", "act.close-all", RelAffords, 0.9, nil)
	e("program", "act.close-all", RelAffords, 0.7, nil)
	e("act.close-all", "desktop.window", RelExpect, 0.9, map[string]any{"after": []string{"act.close-all"}, "gone": true, "minMs": 100, "maxMs": 6000})
	// A dialog is closed by its Cancel button; the session's own logout
	// dialog too — the engine never logs out, restarts or shuts down by way
	// of a key that reached the desktop.
	e("act.close", "act.click", RelMeans, 0.85, map[string]any{"scope": "desktop.dialog", "target": "desktop.entry.cancel", "note": "dialogs are closed by their Cancel button"})
	e("desktop.entry.cancel", "act.close", RelCauses, 0.9, nil)
	e("act.close-others", "desktop.window", RelExpect, 0.8, map[string]any{"after": []string{"act.close-others"}, "gone": true, "minMs": 100, "maxMs": 4000})
	e("act.minimize-all", "desktop.window", RelExpect, 0.8, map[string]any{"after": []string{"act.minimize-all"}, "gone": true, "minMs": 100, "maxMs": 3000})
	e("act.minimize-all", "act.show-desktop", RelIs, 0.9, nil)
	e("act.restore", "act.maximize", RelExcludes, 0.9, nil)
	e("background", "act.reveal", RelAffords, 0.9, nil)
	e("display", "act.reveal", RelAffords, 0.7, nil)
	e("act.reveal", "act.close-all", RelMeans, 0.7, map[string]any{"scope": "background", "note": "what covers it is closed"})
	e("act.reveal", "visible", RelCauses, 0.9, nil)
	e("visible", "background", RelExpect, 0.8, map[string]any{"after": []string{"act.reveal"}, "minMs": 200, "maxMs": 4000})
	// Programs come to a computer as packages, or as files downloaded.
	e("program", "file.executable", RelRequires, 0.95, map[string]any{"note": "to run, a program must exist as a file on this computer"})
	e("file.executable", "file-system", RelRequires, 0.98, nil)
	e("package", "file.package", RelIsA, 0.9, nil)
	e("act.install", "program", RelCauses, 0.9, map[string]any{"note": "installing makes the program exist here"})
	e("act.install", "package-manager", RelRequires, 0.95, nil)
	e("act.install", "package-repository", RelRequires, 0.8, nil)
	e("act.uninstall", "program", RelExcludes, 0.9, nil)
	e("act.upgrade", "act.update", RelRequires, 0.8, nil)
	// Package management: update and upgrade work through whichever package
	// manager is installed on the computer.
	for _, cid := range []string{"term.package", "term.package-manager", "operating-system", "computer", "display"} {
		e(cid, "act.update", RelAffords, 0.9, nil)
		e(cid, "act.upgrade", RelAffords, 0.9, nil)
	}
	e("act.update", "act.run", RelMeans, 0.9, map[string]any{"host": true, "command": true, "verify": "exit", "note": "refresh the system package index"})
	e("act.upgrade", "act.run", RelMeans, 0.9, map[string]any{"host": true, "command": true, "verify": "exit", "note": "update and upgrade installed packages"})
	for _, cid := range []string{"act.update", "term.package", "term.package-manager"} {
		e(cid, "command", RelDoneBy, 0.9, map[string]any{"cmd": "apt-get update", "action": "act.update"})
		e(cid, "command", RelDoneBy, 0.75, map[string]any{"cmd": "dnf check-update || true", "action": "act.update"})
		e(cid, "command", RelDoneBy, 0.75, map[string]any{"cmd": "pacman -Sy --noconfirm", "action": "act.update"})
		e(cid, "command", RelDoneBy, 0.75, map[string]any{"cmd": "zypper refresh", "action": "act.update"})
	}
	for _, cid := range []string{"act.upgrade", "term.package", "term.package-manager"} {
		e(cid, "command", RelDoneBy, 0.9, map[string]any{"cmd": "apt-get update && DEBIAN_FRONTEND=noninteractive apt-get upgrade -y", "action": "act.upgrade"})
		e(cid, "command", RelDoneBy, 0.75, map[string]any{"cmd": "dnf upgrade -y", "action": "act.upgrade"})
		e(cid, "command", RelDoneBy, 0.75, map[string]any{"cmd": "pacman -Syu --noconfirm", "action": "act.upgrade"})
		e(cid, "command", RelDoneBy, 0.75, map[string]any{"cmd": "zypper update -y", "action": "act.upgrade"})
	}
	// Panel clock is a panel item that shows the current time and opens a calendar/time popup on click.
	add("de.panel-clock", "clock", "the time shown on a panel", KindDesktop, "desktop.panel-item", "clock", "panel clock", "time applet", "time", "current time", "the time", "digital clock", "clock widget")
	if c, ok := g.Get("de.panel-clock"); ok {
		c.Probers = append(c.Probers, "pixel.synth", "pixel.panel-clock")
		c.Prior = 0.65
		c.FalsePositive = 0.08
		c.Taskable = true
	}
	e("de.panel-clock", "time", RelShows, 0.95, nil)
	e("de.panel-clock", "rel.inside", RelLocated, 0.95, map[string]any{"of": "desktop.panel"})
	e("de.panel-clock", "act.open", RelAffords, 0.9, nil)
	e("de.panel-clock", "act.click", RelAffords, 0.95, nil)
	e("de.panel-clock", "desktop.popup", RelExpect, 0.8, map[string]any{"after": []string{"act.click", "act.open"}, "minMs": 100, "maxMs": 2000})
	e("net.download", "net.connection", RelRequires, 0.98, nil)
	e("net.download", "file", RelCauses, 0.95, map[string]any{"note": "downloading makes a file exist here"})
	e("net.download", "act.search", RelRequires, 0.5, map[string]any{"optional": true, "note": "one must first find where"})
	e("act.search", "net.connection", RelRequires, 0.8, nil)
	e("act.search", "desktop.web-browser", RelMeans, 0.0, nil) // the generic way, named for traversal
	// A program that is not on this computer may be installed with whatever
	// package manager the distribution has (checked when the way is used).
	cmd("program", "{installer} install -y {name}", 0.12, "")
	e("act.open", "act.run", RelMeans, 0.12, map[string]any{"scope": "program", "host": true, "command": true, "install": true, "note": "install it with the package manager this distribution has, then it exists"})
	cmd("net.download", "{downloader} -L -o {file} {url}", 0.5, "")
	// The wallpaper is the background's picture: the same commands set it.
	for _, e := range g.Edges() {
		if e.Relation == RelDoneBy && e.From == "background" {
			meta := map[string]any{}
			for k, v := range e.Meta {
				meta[k] = v
			}
			g.AddEdge("desktop.wallpaper", "command", RelDoneBy, e.P*0.9, meta)
		}
	}
	e("act.set", "act.run", RelMeans, 0.7, map[string]any{"scope": "desktop.wallpaper", "host": true, "command": true, "note": "set it with the desktop's own settings command"})
	// Tools for downloading, as knowledge: each is a way, checked for being there.
	for _, t := range []struct {
		id, name, alias, cmd string
	}{
		{"tool.curl", "curl", "curl", "curl"}, {"tool.wget", "wget", "wget", "wget"}, {"tool.aria2c", "aria2c", "aria2c,aria2", "aria2c"},
		{"tool.apt", "apt", "apt,apt-get,advanced package tool", "apt-get"}, {"tool.dnf", "dnf", "dnf,yum", "dnf"}, {"tool.pacman", "pacman", "pacman", "pacman"},
		{"tool.zypper", "zypper", "zypper", "zypper"}, {"tool.snap", "snap", "snap,snapd", "snap"}, {"tool.flatpak", "flatpak", "flatpak,flathub", "flatpak"},
		{"tool.pip", "pip", "pip,pip3,python package manager", "pip3"}, {"tool.git", "git", "git,git clone", "git"},
	} {
		add(t.id, t.name, "a command-line tool", KindSoftware, "tool", strings.Split(t.alias, ",")...)
		e(t.id, "command", RelIsA, 0.9, nil)
		e(t.id, "program", RelIsA, 0.9, nil)
		e(t.id, "file-system", RelRequires, 0.95, nil)
	}
	e("net.download", "tool.curl", RelMeans, 0.8, nil)
	e("net.download", "tool.wget", RelMeans, 0.75, nil)
	e("net.download", "tool.aria2c", RelMeans, 0.4, nil)
	e("net.download", "desktop.web-browser", RelMeans, 0.6, map[string]any{"note": "the generic way: open a page and follow its link"})
	e("act.install", "tool.apt", RelMeans, 0.8, map[string]any{"requires": "distro.debian"})
	e("act.install", "tool.dnf", RelMeans, 0.7, map[string]any{"requires": "distro.fedora"})
	e("act.install", "tool.pacman", RelMeans, 0.7, map[string]any{"requires": "distro.arch"})
	e("act.install", "tool.zypper", RelMeans, 0.7, map[string]any{"requires": "distro.opensuse"})
	e("act.install", "tool.snap", RelMeans, 0.5, nil)
	e("act.install", "tool.flatpak", RelMeans, 0.5, nil)
	group("linux", KindEnv, []thing{
		{"distro.debian", "Debian", "debian,ubuntu,linux mint,mint,debian family", "the Debian family of distributions", ""},
		{"distro.fedora", "Fedora", "fedora,red hat,rhel,centos,rocky,almalinux", "the Fedora/Red Hat family", ""},
		{"distro.arch", "Arch Linux", "arch,arch linux,manjaro,endeavouros", "the Arch family", ""},
		{"distro.opensuse", "openSUSE", "opensuse,suse", "openSUSE", ""},
		{"distro", "distribution", "distribution,distro,linux distribution,flavor", "a particular Linux system", ""},
	})
	for _, id := range []string{"distro.debian", "distro.fedora", "distro.arch", "distro.opensuse"} {
		e(id, "distro", RelIsA, 0.95, nil)
		e(id, "linux", RelIsA, 0.95, nil)
	}
}
