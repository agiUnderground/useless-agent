package conceptspace

import "strings"

// seedTheWorld2 adds the rest of the vocabulary: places in the file system,
// settings pages, text, the web, office documents, programming, states,
// directions, shapes, more colors, the terminal, media and mail.
func seedTheWorld2(g *Graph) {
	e := g.AddEdge
	add := func(id, name, desc, kind, parent string, alias ...string) {
		c := &Concept{ID: id, Name: name, Description: desc, Kind: kind, Aliases: alias}
		g.AddConcept(c)
		if parent != "" {
			if _, ok := g.Get(parent); ok {
				e(id, parent, RelIsA, 0.95, nil)
			}
		}
	}
	type thing struct{ id, name, alias, desc, parent string }
	group := func(kind string, items []thing) {
		for _, it := range items {
			var al []string
			for _, a := range strings.Split(it.alias, ",") {
				if a = strings.TrimSpace(a); a != "" {
					al = append(al, a)
				}
			}
			if al == nil {
				al = []string{strings.ToLower(it.name)}
			} else if !containsString(al, strings.ToLower(it.name)) {
				al = append([]string{strings.ToLower(it.name)}, al...)
			}
			c := &Concept{ID: it.id, Name: it.name, Description: it.desc, Kind: kind, Aliases: al}
			g.AddConcept(c)
			if it.parent != "" {
				if _, ok := g.Get(it.parent); ok {
					e(it.id, it.parent, RelIsA, 0.95, nil)
				}
			}
		}
	}

	// ---- Places -----------------------------------------------------------------
	group(KindSoftware, []thing{
		{"place.desktop", "Desktop folder", "desktop folder,on the desktop", "the folder shown behind everything", "folder"},
		{"place.documents", "Documents", "documents,my documents,documents folder", "where documents are kept", "folder"},
		{"place.downloads", "Downloads", "downloads,download folder,downloaded files", "where downloads land", "folder"},
		{"place.music", "Music", "music,music folder,my music", "where music is kept", "folder"},
		{"place.pictures", "Pictures", "pictures,pictures folder,images folder,my pictures,photos folder", "where pictures are kept", "folder"},
		{"place.videos", "Videos", "videos,videos folder,movies folder,my videos", "where videos are kept", "folder"},
		{"place.templates", "Templates", "templates,templates folder", "templates for new files", "folder"},
		{"place.public", "Public", "public,public folder,shared folder", "files shared with others", "folder"},
		{"place.trash", "Trash", "trash,trash bin,rubbish bin,recycle bin,wastebasket,deleted files", "where deleted files wait", "folder"},
		{"place.recent", "Recent files", "recent,recent files,recently used,recent documents", "files opened lately", "folder"},
		{"place.bookmarks", "bookmarks", "bookmarks,favorites,favourite folders", "folders marked for quick reach", "folder"},
		{"place.file-system", "File System root", "file system,filesystem,root of the file system,computer", "the whole file system as a place", "folder"},
		{"place.network", "Network places", "network,network places,network folder,other computers,smb,nfs,shared drives", "other computers' shared folders", "folder"},
		{"place.mounted", "Mounted drives", "mounted drives,mounted volumes,removable devices,usb drives,external drives,drives", "disks made available", "file-system"},
		{"place.hidden", "hidden files", "hidden files,dotfiles,hidden folder,show hidden files", "files not shown by default", "file"},
		{"desktop.trash-icon", "Trash icon", "trash icon,trash bin icon,wastebasket icon,recycle bin icon", "the desktop icon of the trash", "desktop.icon"},
		{"desktop.home-icon", "Home icon", "home icon,home folder icon,home directory icon", "the desktop icon of the home folder", "desktop.icon"},
		{"desktop.fs-icon", "File System icon", "file system icon,filesystem icon,computer icon,root icon", "the desktop icon of the file system", "desktop.icon"},
		{"desktop.drive-icon", "drive icon", "drive icon,disk icon,usb icon,volume icon,mounted drive icon", "the desktop icon of a mounted disk", "desktop.icon"},
	})

	// ---- Settings pages --------------------------------------------------------------
	pages := []thing{
		{"settings.appearance", "Appearance", "appearance,look,theme settings,style,icons settings,font settings,cursor settings", "how the desktop looks", "de.settings"},
		{"settings.background", "Background settings", "background settings,desktop settings,wallpaper settings,desktop background settings,backdrop", "the desktop's background", "de.settings"},
		{"settings.display", "Display settings", "display settings,displays,screen settings,monitor settings,resolution settings,display arrangement,night light settings", "the screen", "de.settings"},
		{"settings.window-manager", "Window Manager settings", "window manager settings,window manager tweaks,window behavior,window buttons settings,title font", "how windows behave", "de.settings"},
		{"settings.workspaces", "Workspaces settings", "workspaces settings,virtual desktops settings,number of desktops", "virtual desktops", "de.settings"},
		{"settings.panel", "Panel settings", "panel settings,panel preferences,panel layout,dock settings,dock preferences", "the panel", "de.settings"},
		{"settings.keyboard", "Keyboard settings", "keyboard settings,keyboard shortcuts settings,shortcuts,hotkeys,keybindings,keyboard layout settings,input sources", "the keyboard", "de.settings"},
		{"settings.mouse", "Mouse and Touchpad settings", "mouse settings,touchpad settings,mouse and touchpad,pointer settings,cursor speed", "the mouse", "de.settings"},
		{"settings.notifications", "Notification settings", "notification settings,notifications,do not disturb,alerts", "notifications", "de.settings"},
		{"settings.power", "Power Manager settings", "power settings,power manager,battery settings,energy settings,suspend settings,screen blank settings", "power", "de.settings"},
		{"settings.session", "Session and Startup settings", "session settings,startup settings,autostart,startup applications,login items", "what starts with the session", "de.settings"},
		{"settings.removable-media", "Removable Media settings", "removable media settings,removable devices,auto mount settings,usb settings", "removable disks", "de.settings"},
		{"settings.default-apps", "Default Applications settings", "default applications settings,default apps,preferred applications,file associations,mime types", "which program opens what", "de.settings"},
		{"settings.accessibility", "Accessibility settings", "accessibility settings,accessibility,a11y,zoom settings,high contrast,screen reader,large text", "making the desktop easier to use", "de.settings"},
		{"settings.color-profiles", "Color Profiles settings", "color profiles settings,color management,display calibration,icc profile", "color accuracy", "de.settings"},
		{"settings.about", "About the system", "about settings,about the system,system info,system information,about this computer,details", "what the system is", "de.settings"},
		{"settings.datetime", "Date and Time settings", "date and time settings,date time,time settings,time zone settings,clock settings,network time", "the clock", "de.settings"},
		{"settings.users", "Users settings", "users settings,user accounts,accounts settings,login settings", "user accounts", "de.settings"},
		{"settings.online-accounts", "Online Accounts settings", "online accounts settings,online accounts,accounts,cloud accounts", "internet accounts", "de.settings"},
		{"settings.privacy", "Privacy settings", "privacy settings,privacy,screen lock settings,usage history,location settings,diagnostics", "what is kept private", "de.settings"},
		{"settings.sharing", "Sharing settings", "sharing settings,sharing,file sharing,screen sharing,remote login", "sharing with others", "de.settings"},
		{"settings.sound", "Sound settings", "sound settings,audio settings,volume settings,output settings,input settings,sound", "sound", "de.settings"},
		{"settings.bluetooth", "Bluetooth settings", "bluetooth settings,bluetooth,bluetooth devices", "Bluetooth", "de.settings"},
		{"settings.printers", "Printers settings", "printers settings,printers,printer settings,printing", "printers", "de.settings"},
		{"settings.region", "Region and Language settings", "region settings,language settings,region and language,locale settings,formats", "language and formats", "de.settings"},
		{"settings.screensaver", "Screensaver settings", "screensaver settings,screensaver,lock screen settings,screen lock", "the screensaver", "de.settings"},
		{"settings.search", "Search settings", "search settings,file search settings,search locations,indexing", "search", "de.settings"},
		{"settings.multitasking", "Multitasking settings", "multitasking settings,hot corners settings,window tiling settings,workspaces behavior", "multitasking", "de.settings"},
		{"settings.menu", "Menu settings", "menu settings,whisker menu settings,app menu settings,launcher settings,applications menu settings", "the applications menu", "de.settings"},
		{"settings.desktop-icons", "Desktop Icons settings", "desktop icons settings,desktop icons,icon settings,desktop settings icons", "the desktop icons", "de.settings"},
	}
	group(KindDesktop, pages)
	for _, p := range pages {
		if _, ok := g.Get("app.settings"); ok {
			e("app.settings", p.id, RelShows, 0.7, nil)
		}
	}
	e("settings.background", "act.set-wallpaper", RelAffords, 0.9, nil)
	e("settings.background", "background", RelShows, 0.9, nil)
	e("settings.appearance", "act.change-theme", RelAffords, 0.9, nil)
	e("settings.display", "act.set-brightness", RelAffords, 0.8, nil)
	e("settings.sound", "act.set-volume", RelAffords, 0.8, nil)
	e("settings.keyboard", "shortcut", RelShows, 0.9, nil)

	// ---- Text ------------------------------------------------------------------------
	group(KindAbstract, []thing{
		{"text.character", "character", "character,characters,glyph,symbol,letter", "one mark of writing", "information"},
		{"text.letter", "letter", "letter,letters,alphabet", "a character of an alphabet", "text.character"},
		{"text.word", "word", "word,words", "one or more letters with a meaning", "text"},
		{"text.sentence", "sentence", "sentence,sentences,phrase,clause", "words that say something whole", "text"},
		{"text.paragraph", "paragraph", "paragraph,paragraphs,block of text", "sentences on one matter", "text"},
		{"text.line", "line of text", "line,lines,line of text,text line,row of text", "text across one row", "text"},
		{"text.page", "page", "page,pages,sheet", "one screen or sheet of a document", "text"},
		{"text.column", "column", "column,columns", "a vertical arrangement", "information"},
		{"text.row", "row", "row,rows", "a horizontal arrangement", "information"},
		{"text.indentation", "indentation", "indentation,indent,indenting", "space at the start of a line", "text"},
		{"text.whitespace", "whitespace", "whitespace,spaces,blank space,blank characters", "space without marks", "text"},
		{"text.newline", "newline", "newline,line break,carriage return,enter key press", "the end of a line", "text"},
		{"text.encoding", "character encoding", "encoding,utf-8,utf8,ascii,unicode,charset", "how characters are stored as bytes", "information"},
		{"text.style", "text style", "bold,italic,underline,font weight,font style,strikethrough,monospace,font family", "how text is styled", "information"},
		{"text.alignment", "text alignment", "alignment,left aligned,right aligned,centered,justified", "where text sits in its box", "text"},
		{"text.wrapping", "line wrapping", "wrapping,word wrap,line wrap,wrap text", "breaking long lines", "text"},
		{"text.heading", "heading", "heading,headings,title of a section,section title", "a line naming a section", "text"},
		{"text.caption", "caption", "caption,label under image,figure caption", "text naming a picture", "text"},
		{"text.number", "numeral", "numeral,digits,numeric text,figures", "a written number", "text.character"},
		{"text.spelling", "spelling", "spelling,misspelled,typo,typo mistake,autocorrect", "how words are written", "text"},
		{"text.search", "text search", "text search,find in text,find and replace,replace all", "looking through text", "act.find"},
	})
	add("text", "text", "written language", KindAbstract, "information", "text", "writing", "written text", "words")

	// ---- The web --------------------------------------------------------------------
	group(KindSoftware, []thing{
		{"web.search-engine", "search engine", "search engine,google,duckduckgo,bing,startpage,search", "a site that finds other sites", "web-page"},
		{"web.search-results", "search results", "search results,results page,results list,results", "what a search engine answers", "web-page"},
		{"web.search-field", "search field", "search field,search box,search bar,search input,type to search", "where a search is typed", "desktop.text-field"},
		{"web.bookmark", "bookmark", "bookmark,bookmarks,favorites,favourites,saved page,saved link", "a saved address", "information"},
		{"web.history", "browsing history", "browsing history,history,browser history,visited pages", "pages visited before", "information"},
		{"web.download-bar", "download bar", "download bar,downloads panel,download shelf,download list", "what the browser shows about downloads", "desktop.toolbar"},
		{"web.form", "web form", "form,web form,login form,signup form,checkout form", "fields to fill on a page", "desktop.window-content"},
		{"web.login", "login", "login,log in,sign in,signin,sign-in,logon", "entering an account", "act.type"},
		{"web.logout", "log out of a site", "log out of site,sign out,signout,logout of site", "leaving an account", "act.click"},
		{"web.captcha", "CAPTCHA", "captcha,robot check,i am not a robot,human check", "a check that a person is present", "image"},
		{"web.cookie", "cookie", "cookie,cookies,tracking cookie,cookie consent", "a small record a site keeps", "information"},
		{"web.private-window", "private window", "private window,incognito,incognito window,private browsing", "a window that keeps no history", "desktop.window"},
		{"web.extension", "browser extension", "browser extension,addon,add-on,browser plugin", "a modification to the browser", "program"},
		{"web.popup-ad", "advertisement", "advertisement,ad,ads,popup ad,banner,sponsored,promotion", "paid content on a page", "image"},
		{"web.navigation", "site navigation", "site navigation,nav menu,nav bar,menu bar of a site,site menu", "a site's own menu", "desktop.menu"},
		{"web.footer", "page footer", "page footer,footer,site footer", "the bottom of a page", "desktop.window-content"},
		{"web.header", "page header", "page header,site header,hero,hero section,banner area", "the top of a page", "desktop.window-content"},
		{"web.embed", "embedded content", "embedded content,embed,iframe,embedded video,embedded player", "content from another site inside a page", "image"},
		{"web.streaming", "streaming", "streaming,stream,play online,live stream,broadcast", "playing while downloading", "act.open"},
		{"web.playlist", "playlist", "playlist,queue,play queue,up next", "an ordered set of media", "filek"},
		{"web.channel", "channel", "channel,channels,channel page,channel account,channel profile", "a publisher's page", "web-page"},
		{"web.account", "online account", "online account,account,profile,user profile,subscription", "an identity on a site", "information"},
		{"web.feed", "feed", "feed,news feed,activity feed,timeline of posts,social feed", "a stream of posts", "web-page"},
		{"web.post", "post", "post,posts,message on a forum,comment,tweet,status update", "something published on a site", "information"},
		{"web.video-call", "video call", "video call,call,meeting,conference call,video meeting,video chat,voice call", "a call over the network", "act.open"},
	})
	for _, id := range []string{"web.search-engine", "web.search-results", "web.channel", "web.feed", "web.post", "web.form", "web.popup-ad"} {
		if _, ok := g.Get(id); ok {
			e("desktop.web-browser", id, RelShows, 0.8, nil)
		}
	}
	e("act.search", "web.search-engine", RelMeans, 0.0, nil)

	// ---- Documents and data -------------------------------------------------------------
	group(KindAbstract, []thing{
		{"doc.row", "row", "row,rows,record", "one line of a table", "desktop.table"},
		{"doc.column", "column", "column,columns,field", "one vertical set of a table", "desktop.table"},
		{"doc.cell", "cell", "cell,cells,table cell,sheet cell", "one box of a table", "desktop.table"},
		{"doc.formula", "formula", "formula,formulas,function,spreadsheet formula,sum,expression", "a computation in a cell", "information"},
		{"doc.chart", "chart", "chart,charts,graph,plot,diagram,bar chart,pie chart,line chart", "a picture of data", "image"},
		{"doc.sheet", "sheet", "sheet,sheets,worksheet,spreadsheet sheet,tab of a spreadsheet", "one page of a spreadsheet", "file.spreadsheet"},
		{"doc.slide", "slide", "slide,slides,slide deck,deck,presentation slide", "one page of a presentation", "file.presentation"},
		{"doc.comment", "comment", "comment,comments,annotation,note on text,marginal note", "a remark attached to content", "information"},
		{"doc.revision", "revision", "revision,revision history,track changes,version history,changes", "an earlier or later state of a document", "state"},
		{"doc.header-footer", "header and footer", "page header,page footer,header,footer,running head", "what repeats on every page", "text"},
		{"doc.page-number", "page number", "page number,page numbers,numbering,pagination", "a page's number", "text"},
		{"doc.margin", "margin", "margin,margins,page margins,white space around", "the space around a page's content", "geo.form"},
		{"doc.toc", "table of contents", "table of contents,toc,outline,contents,chapter list", "the list of a document's parts", "text"},
		{"doc.index", "index", "index,index of terms,alphabetical index", "a list of terms and where they are", "text"},
		{"doc.bibliography", "bibliography", "bibliography,references,citations,works cited,sources", "the list of sources", "text"},
		{"doc.footnote", "footnote", "footnote,footnotes,endnote,note at the bottom", "a note at the bottom of a page", "text"},
	})

	// ---- Programming ------------------------------------------------------------------
	group(KindSoftware, []thing{
		{"code.source", "source code file", "source code,source file,code file", "a file of program text", "file.code"},
		{"code.compiler", "compiler", "compiler,gcc,clang,rustc,go build,build tool", "what turns source code into a program", "tool"},
		{"code.interpreter", "interpreter", "interpreter,python,node,ruby,php runtime", "what runs source code directly", "tool"},
		{"code.runtime", "runtime", "runtime,run time,execution environment,vm,virtual machine", "where a program runs", "program"},
		{"code.library", "library", "library,libraries,shared library,so,dll,module,package library", "code other programs use", "program"},
		{"code.framework", "framework", "framework,frameworks,sdk,software development kit,toolkit for developers", "a base to build programs on", "code.library"},
		{"code.api", "API", "api,application programming interface,endpoint,rest api,web api", "how programs talk to each other", "information"},
		{"code.registry", "code registry", "registry,package registry,pypi,npm,crates,maven,central", "where code packages are published", "package-repository"},
		{"code.build", "build", "build,building,compile,make,cmake,compile step", "turning source into a program", "act.run"},
		{"code.test", "test", "test,tests,unit test,unit tests,test suite,run tests", "checking that code works", "act.run"},
		{"code.debug", "debugging", "debug,debugging,debugger,breakpoint,step through,backtrace,stack trace", "finding what is wrong in code", "act.run"},
		{"code.error", "error message", "error,error message,errors,exception,stack trace,traceback,crash", "what a program says when it fails", "information"},
		{"code.warning", "warning", "warning,warnings,warn,warnings list", "what a program says about a risk", "information"},
		{"git.repo", "git repository", "git repository,repo,repository,git repo,clone", "a versioned folder of code", "folder"},
		{"git.commit", "commit", "commit,commits,git commit,check in", "a saved state of a repository", "state"},
		{"git.branch", "branch", "branch,branches,git branch,feature branch,master,main", "a line of work in a repository", "git.repo"},
		{"git.merge", "merge", "merge,merging,merge request,pull request,rebase", "joining lines of work", "act.run"},
		{"git.remote", "remote", "remote,remotes,origin,upstream,github,gitlab,bitbucket,forgejo", "a copy of a repository elsewhere", "git.repo"},
		{"git.tag", "tag", "tag,tags,release,version tag,git tag", "a named point in a repository", "git.commit"},
		{"ci.pipeline", "CI pipeline", "ci,continuous integration,pipeline,workflow,github actions,runner", "automatic building and testing", "program"},
		{"deploy", "deployment", "deploy,deployment,deploying,release to servers,publish,ship", "putting a program where it is used", "act.run"},
		{"docker.container", "container", "container,containers,docker container,docker", "an isolated running system", "os.process"},
		{"docker.image", "container image", "image,docker image,container image,dockerfile", "a saved system to run as a container", "file.iso"},
		{"docker.volume", "volume", "volume,volumes,docker volume,named volume,storage volume", "a container's persistent storage", "file-system"},
		{"db.database", "database", "database,databases,db,sql database,table space", "stored data organized for query", "file"},
		{"db.query", "query", "query,queries,sql,sql query,select statement", "a question to a database", "command"},
		{"db.server", "server program", "server,server program,daemon,backend,service,http server,web server", "a program that serves requests", "program"},
		{"db.client", "client", "client,client program,frontend,app side", "a program that asks a server", "program"},
		{"net.request", "request", "request,requests,http request,api call,call", "what a client sends", "information"},
		{"net.response", "response", "response,responses,http response,reply,answer from server", "what a server answers", "information"},
		{"security.token", "token", "token,api key,access token,bearer token,secret key", "a credential", "information"},
		{"security.certificate", "certificate", "certificate,cert,tls certificate,ssl certificate", "a proof of identity", "information"},
		{"security.password", "password", "password,passwords,passphrase,pin,code,secret", "a secret that proves identity", "information"},
		{"security.encryption", "encryption", "encryption,encrypt,encrypted,cipher,hashing,hash,checksum,sha256,signature", "making data unreadable to others", "information"},
	})

	// ---- States ----------------------------------------------------------------------------
	group(KindAbstract, []thing{
		{"state.closed", "closed", "closed,not open,shut", "not open", "state"},
		{"state.unfocused", "unfocused", "unfocused,inactive window,not focused,in background", "not receiving input", "state"},
		{"state.active", "active", "active,current,live,in use", "in use", "state"},
		{"state.inactive", "inactive", "inactive,idle,not in use,dormant", "not in use", "state"},
		{"state.enabled", "enabled", "enabled,turned on,on,activated", "able to act", "state"},
		{"state.disabled", "disabled", "disabled,turned off,off,deactivated,greyed out", "not able to act", "state"},
		{"state.checked", "checked", "checked,ticked,on,selected yes", "a ticked box", "state"},
		{"state.unchecked", "unchecked", "unchecked,unticked,not ticked,off", "an unticked box", "state"},
		{"state.released", "released", "released,let go,up", "no longer pressed", "state"},
		{"state.loading", "loading", "loading,working,busy,waiting,spinner showing,please wait,thinking", "working on it", "state"},
		{"state.ready", "ready", "ready,idle,available,waiting for input", "waiting to be used", "state"},
		{"state.pending", "pending", "pending,queued,in queue,not yet done,to do", "waiting its turn", "state"},
		{"state.done", "done", "done,finished,complete,completed,over", "finished", "state"},
		{"state.failed", "failed", "failed,broken,errored,did not work", "did not work", "state"},
		{"state.cancelled", "cancelled", "cancelled,canceled,aborted,stopped,called off", "stopped before the end", "state"},
		{"state.paused", "paused", "paused,on hold,suspended", "stopped for now", "state"},
		{"state.running", "running", "running,executing,in progress,going on", "happening now", "state"},
		{"state.stopped", "stopped", "stopped,halted,ended,terminated,not running", "no longer happening", "state"},
		{"state.connected", "connected", "connected,online,linked up", "having a connection", "state"},
		{"state.disconnected", "disconnected", "disconnected,offline,dropped", "without a connection", "state"},
		{"state.locked", "locked", "locked,lock screen showing,locked screen", "needing a password", "state"},
		{"state.unlocked", "unlocked", "unlocked,open session", "not needing a password", "state"},
		{"state.empty", "empty", "empty,blank,nothing inside,cleared,no content", "holding nothing", "state"},
		{"state.full", "full", "full,filled,no space left,at capacity", "holding as much as possible", "state"},
		{"state.expanded", "expanded", "expanded,unfolded", "showing its contents", "state"},
		{"state.collapsed", "collapsed", "collapsed,closed,folded,hidden contents", "not showing its contents", "state"},
	})
	e("state.enabled", "state.active", RelIsA, 0.7, nil)
	e("state.disabled", "state.inactive", RelIsA, 0.7, nil)
	e("state.loading", "state.pending", RelIsA, 0.8, nil)
	e("state.done", "state", RelIsA, 0.95, nil)
	e("state.failed", "state.done", RelIsA, 0.7, nil)
	e("state.cancelled", "state.done", RelIsA, 0.6, nil)
	e("state.checked", "state.selected", RelIsA, 0.7, nil)
	e("desktop.checkbox", "state.checked", RelHasState, 0.5, nil)
	e("desktop.checkbox", "state.unchecked", RelHasState, 0.5, nil)
	e("desktop.switch", "state.enabled", RelHasState, 0.5, nil)
	e("desktop.switch", "state.disabled", RelHasState, 0.5, nil)
	e("ui.accordion", "state.expanded", RelHasState, 0.0, nil)

	// ---- Directions and positions ----------------------------------------------------------
	group(KindRelation, []thing{
		{"rel.up", "above", "up,above,over,higher,upward,upwards,top side", "in the higher direction", "rel.above"},
		{"rel.down", "below", "down,below,under,lower,downward,downwards,beneath,underneath", "in the lower direction", "rel.below"},
		{"rel.center", "middle", "center,centre,middle,central,in the middle,mid", "at the middle", "rel.inside"},
		{"rel.corner-top-left", "top-left corner", "top-left corner,top left corner,upper left corner,top-left,top left", "the corner at the top and left", "rel.top-left"},
		{"rel.corner-top-right", "top-right corner", "top-right corner,top right corner,upper right corner,top-right,top right", "the corner at the top and right", "rel.top-right"},
		{"rel.corner-bottom-left", "bottom-left corner", "bottom-left corner,bottom left corner,lower left corner,bottom-left,bottom left", "the corner at the bottom and left", "rel.bottom-left"},
		{"rel.corner-bottom-right", "bottom-right corner", "bottom-right corner,bottom right corner,lower right corner,bottom-right,bottom right", "the corner at the bottom and right", "rel.bottom-right"},
		{"rel.side", "side", "side,sides,flank,edge side", "an edge of something", "geo.form"},
		{"rel.direction", "direction", "direction,toward,towards,away,inward,outward,forward,backward,forwards,backwards", "the way something points or moves", "geo.form"},
		{"rel.between", "between", "between,in between,among,amongst", "in the space separating", "rel.near"},
		{"rel.around", "around", "around,surrounding,encircling,about", "on all sides", "rel.near"},
	})
	for _, c := range []struct{ id, parent string }{{"rel.top-left", "rel.top"}, {"rel.top-right", "rel.top"}, {"rel.bottom-left", "rel.bottom"}, {"rel.bottom-right", "rel.bottom"}} {
		if _, ok := g.Get(c.id); !ok {
			g.AddConcept(&Concept{ID: c.id, Name: c.id[4:], Description: "a corner of something", Kind: KindRelation, Hidden: true})
		}
		e(c.id, c.parent, RelIsA, 0.9, nil)
	}

	// ---- Shapes and textures ----------------------------------------------------------------
	group(KindGeo, []thing{
		{"geo.circle", "circle", "circle,circular,round", "a ring with one center", "geo.ring"},
		{"geo.ellipse", "ellipse", "ellipse,oval,oval shape", "a stretched circle", "geo.ring"},
		{"geo.polygon", "polygon", "polygon,polygons,many-sided shape", "a shape with straight sides", "geo.form"},
		{"geo.pentagon", "pentagon", "pentagon", "a five-sided shape", "geo.polygon"},
		{"geo.hexagon", "hexagon", "hexagon", "a six-sided shape", "geo.polygon"},
		{"geo.octagon", "octagon", "octagon", "an eight-sided shape", "geo.polygon"},
		{"geo.star", "star", "star,stars", "a shape with points", "geo.form"},
		{"geo.heart", "heart", "heart,hearts", "a shape with two rounded tops and a point", "geo.form"},
		{"geo.arrow", "arrow", "arrow,arrows,chevron", "a shape pointing somewhere", "geo.form"},
		{"geo.cross", "cross", "cross,crosses,plus shape,x shape", "two lines crossing", "geo.form"},
		{"geo.curve", "curve", "curve,curved,arc,bend", "a bent line", "geo.line"},
		{"geo.gradient", "gradient", "gradient,fade,blend of colors", "a smooth change of color", "geo.form"},
		{"geo.shadow", "shadow", "shadow,drop shadow,shading", "a darker area cast by something", "geo.form"},
		{"geo.outline", "outline", "outline,stroke,contour,silhouette", "the line around a form", "geo.form"},
		{"geo.fill", "fill", "fill,filled,solid fill,paint inside", "the color inside a form", "color"},
		{"geo.texture", "texture", "texture,grain,pattern of a surface", "how a surface feels or looks", "geo.form"},
		{"geo.angle", "angle", "angle,angles,corner angle", "the space between two lines", "geo.form"},
		{"geo.grid", "grid", "grid,lattice,mesh", "crossing lines forming cells", "geo.form"},
		{"geo.diagonal", "diagonal", "diagonal,slanted,oblique", "a line across a corner", "geo.line"},
		{"geo.symmetry", "symmetry", "symmetry,symmetric,mirror image,balanced", "the same on both sides", "geo.form"},
	})

	// ---- More colors --------------------------------------------------------------------------
	colors := []struct{ id, name, rgb string }{
		{"color.navy", "navy", "#000080"}, {"color.teal", "teal", "#008080"}, {"color.olive", "olive", "#808000"}, {"color.maroon", "maroon", "#800000"},
		{"color.silver", "silver", "#c0c0c0"}, {"color.gold", "gold", "#ffd700"}, {"color.beige", "beige", "#f5f5dc"}, {"color.tan", "tan", "#d2b48c"},
		{"color.peach", "peach", "#ffe5b4"}, {"color.salmon", "salmon", "#fa8072"}, {"color.coral", "coral", "#ff7f50"}, {"color.crimson", "crimson", "#dc143c"},
		{"color.magenta", "magenta", "#ff00ff"}, {"color.violet", "violet", "#ee82ee"}, {"color.lavender", "lavender", "#e6e6fa"}, {"color.indigo", "indigo", "#4b0082"},
		{"color.cyan", "cyan", "#00ffff"}, {"color.turquoise", "turquoise", "#40e0d0"}, {"color.lime", "lime", "#00ff00"}, {"color.mint", "mint", "#98ff98"},
		{"color.amber", "amber", "#ffbf00"}, {"color.bronze", "bronze", "#cd7f32"}, {"color.charcoal", "charcoal", "#36454f"}, {"color.ivory", "ivory", "#fffff0"},
		{"color.khaki", "khaki", "#c3b091"}, {"color.pink", "pink", "#ffc0cb"}, {"color.sepia", "sepia", "#704214"},
	}
	for _, c := range colors {
		g.AddConcept(&Concept{ID: c.id, Name: c.name, Description: "a color", Kind: KindColor, Aliases: []string{c.name}, Attributes: map[string]any{"rgb": c.rgb}, Probers: []string{"pixel.color"}})
		e(c.id, "color", RelIsA, 1.0, nil)
	}

	// ---- The terminal ---------------------------------------------------------------------------
	group(KindDesktop, []thing{
		{"terminal.history", "command history", "command history,history,previous commands,shell history", "commands typed before", "information"},
		{"terminal.scrollback", "scrollback", "scrollback,scroll back,terminal buffer,backlog", "output that scrolled away", "desktop.output"},
		{"terminal.tab", "terminal tab", "terminal tab,tabs in terminal", "one of several terminals in a window", "desktop.tab"},
		{"terminal.split", "terminal split", "split pane,split terminal,terminal panes", "several terminals in one window", "desktop.window-content"},
		{"terminal.profile", "terminal profile", "terminal profile,profile,terminal theme,terminal colors,terminal font", "how a terminal looks", "config-file"},
		{"terminal.job", "job", "job,jobs,background job,background process,foreground job", "a command the shell runs", "os.process"},
		{"terminal.exit-code", "exit code", "exit code,return code,exit status,return status,rc", "a command's result number", "number"},
		{"terminal.redirection", "redirection", "redirection,redirect,pipe,piping,>,|,tee", "sending output elsewhere", "os.pipe"},
		{"terminal.glob", "wildcard", "wildcard,glob,globbing,pattern match,asterisk,*", "a pattern matching many names", "pattern"},
		{"terminal.alias", "shell alias", "alias,aliases,shell alias,shell function", "a short name for a command", "command"},
		{"terminal.completion", "tab completion", "tab completion,completion,autocomplete,autocompletion,suggestions", "finishing a word with Tab", "act.key"},
		{"terminal.man", "manual page", "man page,manual,man,help page,documentation page,--help", "a command's documentation", "app.help"},
	})
	for _, id := range []string{"terminal.history", "terminal.scrollback", "terminal.tab", "terminal.split", "terminal.job"} {
		e("desktop.terminal", id, RelHasPart, 0.5, map[string]any{"optional": true})
	}
	e("desktop.terminal", "terminal.profile", RelHasPart, 0.6, map[string]any{"optional": true})
	e("desktop.terminal", "terminal.exit-code", RelShows, 0.7, nil)
	e("command", "terminal.exit-code", RelCauses, 0.9, nil)

	// ---- Media and mail ----------------------------------------------------------------------
	group(KindAbstract, []thing{
		{"media.playback", "playback", "play,playing,playback,pause,resume,stop playback", "the state of a player", "state"},
		{"media.shuffle", "shuffle", "shuffle,random order,random play", "playing in random order", "state"},
		{"media.repeat", "repeat", "repeat,loop,looping,repeat one,repeat all", "playing again", "state"},
		{"media.subtitle", "subtitle", "subtitle,subtitles,captions file,sub", "text shown with a video", "file.text"},
		{"media.aspect-ratio", "aspect ratio", "aspect ratio,aspect,widescreen,letterbox,fit to screen", "the shape of a picture", "geo.form"},
		{"media.speed", "playback speed", "playback speed,speed,1.5x,2x,slow motion,fast forward", "how fast media plays", "state"},
		{"media.skip", "skip", "skip,next track,next,previous track,previous,seek,jump to", "going to another place or track", "act.click"},
		{"media.artist", "artist", "artist,performer,band,singer", "who made the music", "information"},
		{"media.album", "album", "album,record,release", "a set of tracks", "file.audio"},
		{"media.genre", "genre", "genre,style of music,kind of music", "a kind of music", "information"},
		{"mail.inbox", "inbox", "inbox,inbox folder,incoming mail", "where mail arrives", "folder"},
		{"mail.outbox", "outbox", "outbox,outbox folder,unsent mail", "mail waiting to be sent", "folder"},
		{"mail.draft", "draft", "draft,drafts,unsent message", "a message not yet sent", "file.text"},
		{"mail.spam", "spam", "spam,junk,junk mail,junk folder", "unwanted mail", "folder"},
		{"mail.attachment", "attachment", "attachment,attachments,attached file,attached files", "a file sent with a message", "file"},
		{"mail.compose", "compose", "compose,write mail,new message,new email,reply,reply all,forward", "writing a message", "act.type"},
		{"mail.send", "send", "send,sending,send mail,send message,send email", "sending a message", "act.click"},
		{"mail.contact", "contact", "contact,contacts,address book,recipient,sender", "a person written to", "information"},
	})
	for _, id := range []string{"mail.inbox", "mail.outbox", "mail.spam", "mail.attachment", "mail.compose", "mail.send", "mail.contact"} {
		e("email", id, RelHasPart, 0.5, map[string]any{"optional": true})
	}
	for _, id := range []string{"media.playback", "media.shuffle", "media.repeat", "media.speed"} {
		e("app.vlc", id, RelHasState, 0.5, nil)
	}
	e("app.vlc", "media.skip", RelAffords, 0.8, nil)
	add("email", "email", "a message sent electronically", KindSoftware, "information", "email", "e-mail", "mail", "message", "e mail")
	e("app.thunderbird", "email", RelShows, 0.95, nil)

	// ---- File manager parts ---------------------------------------------------------------------
	group(KindDesktop, []thing{
		{"fm.places", "places sidebar", "places sidebar,places,sidebar sections,side pane", "the sidebar listing folders", "desktop.sidebar"},
		{"fm.view-toggle", "view toggle", "view toggle,list view,grid view,icon view toggle,view as list,view as icons", "switching how files are shown", "desktop.button"},
		{"fm.sort-menu", "sort menu", "sort menu,sort by,arrange by,order by", "how files are ordered", "desktop.combo-box"},
		{"fm.preview", "preview pane", "preview pane,preview panel,details pane,information pane", "a pane showing the selected file", "desktop.sidebar"},
		{"fm.new-folder-button", "new folder button", "new folder button,new folder,create folder button", "the button making a folder", "desktop.button"},
		{"fm.path-bar", "path bar", "path bar,location bar,address bar,location entry", "where the file manager is", "desktop.address-bar"},
		{"fm.search-button", "search button", "search button,search files,magnifier", "the button opening the search field", "desktop.button"},
		{"fm.view-menu", "view menu", "view menu,view,show hidden,show hidden files,show sidebar", "what the view menu holds", "desktop.menu"},
		{"fm.go-menu", "go menu", "go menu,go,back,forward,up,home folder,open parent", "what the go menu holds", "desktop.menu"},
	})
	for _, id := range []string{"fm.places", "fm.preview"} {
		e("desktop.file-manager", id, RelHasPart, 0.6, map[string]any{"optional": true})
	}
	for _, id := range []string{"fm.view-toggle", "fm.sort-menu", "fm.new-folder-button", "fm.search-button", "fm.view-menu", "fm.go-menu"} {
		e("desktop.file-manager", id, RelHasPart, 0.5, map[string]any{"optional": true})
	}
	e("fm.view-menu", "act.enable", RelAffords, 0.0, nil)
	e("act.enable", "fm.view-toggle", RelMeans, 0.0, nil)
}

// seedTheWorld3: the last small things a desktop shows.
func seedTheWorld3(g *Graph) {
	e := g.AddEdge
	group := func(kind, parent string, items []struct{ id, name, alias, desc string }) {
		for _, it := range items {
			var al []string
			for _, a := range strings.Split(it.alias, ",") {
				if a = strings.TrimSpace(a); a != "" {
					al = append(al, a)
				}
			}
			g.AddConcept(&Concept{ID: it.id, Name: it.name, Description: it.desc, Kind: kind, Aliases: al})
			if _, ok := g.Get(parent); ok {
				e(it.id, parent, RelIsA, 0.9, nil)
			}
		}
	}
	group(KindDesktop, "desktop", []struct{ id, name, alias, desc string }{
		{"ui.hamburger-menu", "hamburger menu", "hamburger menu,main menu button,app menu button,three lines button,menu button in app", "a window's own main menu, shown by an icon of three lines"},
		{"ui.overflow-menu", "overflow menu", "overflow menu,more button,more options,kebab menu,three dots,see more,extra menu", "what does not fit, shown by three dots"},
		{"ui.quick-settings", "quick settings", "quick settings,quick controls,control center pull down,system menu,system tray menu,status menu", "the panel's menu of toggles"},
		{"ui.notification-banner", "notification banner", "notification banner,banner notification,popup notification,heads up notification", "a notification shown at the top of the screen"},
		{"ui.grip", "grip", "grip,drag handle,resize grip,splitter handle,pane divider handle", "what is dragged to resize or move"},
		{"ui.ruler", "ruler", "ruler, rulers, measurement bar", "a bar showing position and size"},
		{"ui.zoom", "zoom control", "zoom control,zoom slider,zoom buttons,zoom level,magnification,magnifier,zoom in,zoom out", "how large content is shown"},
		{"ui.highlight", "highlight", "highlight,highlighted,highlighting,marked,emphasis", "what is marked out"},
		{"ui.pinned-app", "pinned application", "pinned app,pinned,pinned to dock,pinned to taskbar,favorite in dock,dock favorite", "an application kept on the dock"},
		{"ui.recent-menu", "recent files menu", "recent files menu,recent documents menu,recently opened menu", "a menu of files opened lately"},
		{"ui.splash", "splash screen", "splash screen,loading screen,startup screen,startup splash", "what a program shows while starting"},
		{"ui.tooltip-delay", "tooltip delay", "tooltip delay,tooltip timing,hover delay", "how long before a tooltip shows"},
		{"ui.cursor", "mouse pointer", "mouse pointer,pointer,arrow,mouse arrow,pointer icon,cursor", "the mark showing where the mouse points"},
		{"ui.text-cursor", "text cursor", "text cursor,i-beam,ibeam,insertion cursor", "the pointer shape over text"},
	})
	e("ui.hamburger-menu", "desktop.menu", RelIsA, 0.8, nil)
	e("ui.overflow-menu", "desktop.menu", RelIsA, 0.8, nil)
	e("ui.quick-settings", "desktop.menu", RelIsA, 0.8, nil)
	e("ui.notification-banner", "desktop.notification", RelIsA, 0.9, nil)
	e("ui.zoom", "act.zoom-in", RelAffords, 0.9, nil)
	e("ui.zoom", "act.zoom-out", RelAffords, 0.9, nil)
	e("ui.pinned-app", "desktop.launcher", RelIsA, 0.9, nil)
	e("ui.recent-menu", "desktop.menu", RelIsA, 0.8, nil)
	e("ui.cursor", "desktop.cursor", RelIsA, 0.95, nil)
	e("ui.text-cursor", "desktop.caret", RelIsA, 0.7, nil)
	e("desktop.window", "ui.hamburger-menu", RelHasPart, 0.4, map[string]any{"optional": true})
	e("desktop.window", "ui.overflow-menu", RelHasPart, 0.3, map[string]any{"optional": true})
	e("desktop.window", "ui.zoom", RelHasPart, 0.4, map[string]any{"optional": true})
	e("desktop.window", "ui.grip", RelHasPart, 0.3, map[string]any{"optional": true})
	e("desktop.window", "ui.splash", RelExcludes, 0.0, nil)
	e("ui.splash", "state.loading", RelIs, 0.9, nil)
	e("ui.splash", "desktop.window", RelIsA, 0.7, nil)
}
