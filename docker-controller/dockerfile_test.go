package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The KDE Dockerfile is a format string filled with fmt.Sprintf, so every
// literal % in it must be escaped: its own `printf '%s\n'` once came out as
// `%!s(MISSING)` and failed the build — right after the ten-minute apt step.
// This renders the template and runs its start.sh step the way the builder
// would, so a broken one fails here in a second instead.
func TestKdeDockerfileRendersAndItsStartStepRuns(t *testing.T) {
	d := fmt.Sprintf(kdeDockerfile, "useless-agent-backend:latest")
	if strings.Contains(d, "%!") || strings.Contains(d, "MISSING") {
		t.Fatalf("the template has an unescaped verb:\n%s", d)
	}
	if !strings.HasPrefix(d, "FROM useless-agent-backend:latest\n") {
		t.Fatalf("the base image is not filled in:\n%s", d)
	}
	// Without the X11 session and its window manager the image only has the
	// Wayland session, which cannot run under Xvfb (seen: plasmashell up, no
	// kwin, no panel).
	for _, pkg := range []string{"plasma-session-x11", "kwin-x11"} {
		if !strings.Contains(d, pkg) {
			t.Fatalf("the image does not install %s:\n%s", pkg, d)
		}
	}

	i := strings.Index(d, "RUN printf")
	if i < 0 {
		t.Fatalf("the template has no start.sh step")
	}
	out := filepath.Join(t.TempDir(), "start.sh")
	cmd := strings.ReplaceAll(strings.TrimPrefix(d[i:], "RUN "), "/app/start.sh", out)
	if b, err := exec.Command("/bin/sh", "-c", cmd).CombinedOutput(); err != nil {
		t.Fatalf("the start.sh step failed: %v\n%s", err, b)
	}
	script, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"#!/bin/bash\n", "startplasma-x11", "exec ./main"} {
		if !strings.Contains(string(script), want) {
			t.Fatalf("start.sh lacks %q:\n%s", want, script)
		}
	}
}
