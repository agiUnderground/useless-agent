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
