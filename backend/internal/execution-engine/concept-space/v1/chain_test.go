package conceptspace

import (
	"strings"
	"testing"

	executionengine "useless-agent/internal/execution-engine"
)

// The chain of tasks is reported as one task: the per-clause runners' status
// reports never reach the task, only the chain's own final report does.
func TestChainReporterHoldsStatus(t *testing.T) {
	rep := &fakeReporter{}
	chain := &chainReporter{Reporter: rep}
	chain.UpdateSubtask("t", 1, "Task 1 of 2", true, nil)
	chain.UpdateTaskStatus("t", executionengine.StatusCompleted, "first clause done")
	chain.UpdateTaskStatus("t", executionengine.StatusBroken, "second clause failed")
	if rep.status != "" {
		t.Fatalf("a clause's status leaked to the task: %q", rep.status)
	}
	if len(rep.subtasks) == 0 {
		t.Fatalf("progress must be forwarded: %+v", rep)
	}
	chain.Reporter.UpdateTaskStatus("t", executionengine.StatusBroken, "1. open — done; 2. close — failed")
	if rep.status != executionengine.StatusBroken {
		t.Fatalf("final status = %q", rep.status)
	}
}

func TestClauses(t *testing.T) {
	cases := map[string][]string{
		"open the applications menu and close it":             {"open the applications menu", "close it"},
		"open a terminal, type ls then press enter":           {"open a terminal", "type ls", "press enter"},
		"drag and drop the file":                              {"drag and drop the file"},
		"open terminal and firefox":                           {"open terminal and firefox"},
		"maximize the window; move it to the top-left corner": {"maximize the window", "move it to the top-left corner"},
	}
	for text, want := range cases {
		got := Clauses(text)
		if len(got) != len(want) {
			t.Errorf("%q → %v, want %v", text, got, want)
			continue
		}
		for i := range want {
			if got[i] != want[i] {
				t.Errorf("%q[%d] = %q, want %q", text, i, got[i], want[i])
			}
		}
	}
}

func TestPronounCarriesTheThing(t *testing.T) {
	cases := map[[2]string]string{
		{"close it", "applications menu"}:      "close applications menu",
		{"then close it", "applications menu"}: "close applications menu",
		{"close that", "file manager"}:         "close file manager",
	}
	for in, want := range cases {
		got := replacePronoun(in[0], in[1])
		got = strings.TrimPrefix(got, "then ")
		if got != want {
			t.Errorf("replacePronoun(%q, %q) = %q, want %q", in[0], in[1], got, want)
		}
	}
	if !hasBarePronoun("and close it") || hasBarePronoun("and close the menu") {
		t.Fatal("pronoun detection off")
	}
}
