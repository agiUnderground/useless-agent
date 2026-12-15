package executionengine

import (
	"context"
	"testing"
)

type testEngine struct {
	info Info
}

func (e testEngine) Info() Info { return e.info }

func (e testEngine) Run(context.Context, *Task, *Dependencies) error { return nil }

func resetRegistryForTest() {
	registryMu.Lock()
	engines = make(map[string]Engine)
	defaultEngine = nil
	registryMu.Unlock()
}

func TestRegistryDefaultAndLookup(t *testing.T) {
	resetRegistryForTest()
	defer resetRegistryForTest()

	Register(testEngine{info: Info{Name: "Alpha", Version: "1"}})
	Register(testEngine{info: Info{Name: "Alpha", Version: "2"}})
	Register(testEngine{info: Info{Name: "Beta", Version: "1", IsDefault: true}})

	if got := DefaultInfo().Name; got != "Beta" {
		t.Fatalf("expected default engine Beta, got %q", got)
	}

	if e, ok := Lookup("", ""); !ok || e.Info().Name != "Beta" {
		t.Fatalf("expected empty lookup to return default, got %+v ok=%v", e, ok)
	}
	if e, ok := Lookup("Alpha", ""); !ok || e.Info().Version != "2" {
		t.Fatalf("expected latest Alpha version 2, got %+v ok=%v", e, ok)
	}
	if e, ok := Lookup("alpha", "v1"); !ok || e.Info().Version != "1" {
		t.Fatalf("expected case-insensitive name and v-prefixed version lookup, got %+v ok=%v", e, ok)
	}
	if _, ok := Lookup("Alpha", "9"); ok {
		t.Fatal("expected unknown exact version to fail")
	}

	list := List()
	if len(list) != 3 {
		t.Fatalf("expected 3 engines, got %d", len(list))
	}
	if list[0].Name != "Alpha" || list[0].Version != "2" || list[1].Version != "1" {
		t.Fatalf("expected Alpha versions newest first, got %+v", list)
	}
}

func TestRegistryLookupWithoutDefault(t *testing.T) {
	resetRegistryForTest()
	defer resetRegistryForTest()

	if _, ok := Lookup("", ""); ok {
		t.Fatal("expected empty registry lookup to fail")
	}
	if info := DefaultInfo(); info.Name != "" {
		t.Fatalf("expected empty default info, got %+v", info)
	}
}
