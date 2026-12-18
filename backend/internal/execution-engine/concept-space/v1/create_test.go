package conceptspace

import (
	"context"
	"image"
	"strings"
	"testing"
	"time"
)

func TestCreateFolder(t *testing.T) {
	s := newTestSpace(t)
	for text, want := range map[string]string{"create a folder": "", "create a new folder called test": "test", "make a folder named \"my photos\"": "my photos"} {
		res := ResolveLocal(s.Graph(), text)
		if res == nil || res.ActionID != "act.create" {
			t.Fatalf("%q → %+v", text, res)
		}
		if name, _ := res.Params["name"].(string); name != want {
			t.Fatalf("%q name = %q, want %q", text, name, want)
		}
	}
	plans := s.Plans("act.create", "folder")
	if len(plans) == 0 {
		t.Fatal("no way to create a folder")
	}
	// On a bare desktop the file manager is not there: the command way makes the folder.
	rep := &fakeReporter{}
	act := &fakeActuator{}
	r := NewRunner(RunnerDeps{Space: s, TaskID: "mk", Request: `make a folder called "probe"`, Reporter: rep, Actuator: act, NoSentinel: true,
		Capture: func(ctx context.Context) (image.Image, error) { return newSynthScreen(1920, 1080).img, nil }, PollBase: time.Millisecond, PollMax: 2 * time.Millisecond, MaxTime: 3 * time.Second})
	_ = r.Run(context.Background())
	ran := false
	for _, c := range act.commands {
		if strings.Contains(c, "mkdir") && strings.Contains(c, "probe") {
			ran = true
		}
	}
	if !ran {
		t.Fatalf("mkdir was not run: %v (%s)", act.commands, rep.detail)
	}
}

func TestCloseAloneClosesEverything(t *testing.T) {
	s := newTestSpace(t)
	res := ResolveLocal(s.Graph(), "close")
	if res == nil || res.ActionID != "act.close" || res.ActOn != "display" {
		t.Fatalf("close → %+v", res)
	}
}

func TestSemanticParsingRich(t *testing.T) {
	g := SeedGraph()

	// Create dir with case/symbols + path + concept-colliding name.
	if res := ResolveLocal(g, "create dir with name My_Project-1 in /tmp"); res == nil || res.ActionID != "act.create" || res.ConceptID != "folder" || res.Params["name"] != "My_Project-1" || res.Params["path"] != "/tmp" {
		t.Fatalf("create dir with name+path → %+v", res)
	}
	if res := ResolveLocal(g, "create a folder named photos"); res == nil || res.ActionID != "act.create" || res.ConceptID != "folder" || res.Params["name"] != "photos" {
		t.Fatalf("create folder named photos → %+v", res)
	}
	if res := ResolveLocal(g, "create dir foo_bar"); res == nil || res.ActionID != "act.create" || res.ConceptID != "folder" || res.Params["name"] != "foo_bar" {
		t.Fatalf("create dir direct → %+v", res)
	}

	// Close N windows.
	if res := ResolveLocal(g, "close 3 windows"); res == nil || res.ActionID != "act.close" || res.ConceptID != CWindow || res.Params["count"] != 3 {
		t.Fatalf("close 3 windows → %+v", res)
	}
	if res := ResolveLocal(g, "close two windows"); res == nil || res.ActionID != "act.close" || res.ConceptID != CWindow || res.Params["count"] != 2 {
		t.Fatalf("close two windows → %+v", res)
	}

	// Find in filesystem.
	if res := ResolveLocal(g, "find config.json in file system"); res == nil || (res.ActionID != "act.find" && res.ActionID != "act.search") || res.Params["query"] != "config.json" || res.Params["path"] != "/" {
		t.Fatalf("find in fs → %+v", res)
	}
	if res := ResolveLocal(g, "search for notes.txt in Documents"); res == nil || (res.ActionID != "act.find" && res.ActionID != "act.search") || res.Params["query"] != "notes.txt" || res.Params["path"] != "~/Documents" {
		t.Fatalf("search in Documents → %+v", res)
	}

	// Launch unknown / uninstalled app.
	if res := ResolveLocal(g, "launch nonexistentapp123"); res == nil || res.ActionID != "act.open" || res.Params["name"] != "nonexistentapp123" || res.Params["unknownProgram"] != true {
		t.Fatalf("launch unknown app → %+v", res)
	}

	// Clauses preserve case for filenames.
	cls := Clauses("open file manager and create dir MyFolder_2")
	if len(cls) != 2 || cls[0] != "open file manager" || cls[1] != "create dir MyFolder_2" {
		t.Fatalf("clauses = %#v", cls)
	}
}
