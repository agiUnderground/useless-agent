package executionengine

import (
	"sort"
	"strconv"
	"strings"
	"sync"
)

var (
	registryMu    sync.RWMutex
	engines       = make(map[string]Engine)
	defaultEngine Engine
)

// Register adds an engine to the global registry. The first engine marked as
// default (or the first registered engine) becomes the default selection.
func Register(engine Engine) {
	if engine == nil {
		return
	}
	info := engine.Info()
	key := info.Key()
	if key == "/" {
		return
	}

	registryMu.Lock()
	defer registryMu.Unlock()

	engines[key] = engine
	if info.IsDefault || defaultEngine == nil {
		defaultEngine = engine
	}
}

// Lookup returns the engine for a name/version pair. An empty name selects the
// default engine. An empty version selects the latest registered version of the
// named engine.
func Lookup(name, version string) (Engine, bool) {
	registryMu.RLock()
	defer registryMu.RUnlock()

	name = normalizeName(name)
	version = normalizeVersion(version)
	if name == "" {
		if defaultEngine == nil {
			return nil, false
		}
		return defaultEngine, true
	}

	if e, ok := engines[name+"/"+version]; ok {
		return e, true
	}

	var best Engine
	var bestInfo Info
	for _, e := range engines {
		info := e.Info()
		if !strings.EqualFold(normalizeName(info.Name), name) {
			continue
		}
		if version != "" && normalizeVersion(info.Version) != version {
			continue
		}
		if best == nil || compareVersions(info.Version, bestInfo.Version) > 0 {
			best = e
			bestInfo = info
		}
	}
	return best, best != nil
}

// List returns all registered engines sorted by name and newest version first.
func List() []Info {
	registryMu.RLock()
	infos := make([]Info, 0, len(engines))
	for _, e := range engines {
		infos = append(infos, e.Info())
	}
	registryMu.RUnlock()

	sort.Slice(infos, func(i, j int) bool {
		if infos[i].Name != infos[j].Name {
			return infos[i].Name < infos[j].Name
		}
		return compareVersions(infos[i].Version, infos[j].Version) > 0
	})
	return infos
}

// DefaultInfo returns the identity of the default engine.
func DefaultInfo() Info {
	registryMu.RLock()
	defer registryMu.RUnlock()
	if defaultEngine == nil {
		return Info{}
	}
	return defaultEngine.Info()
}

func normalizeName(name string) string {
	return strings.TrimSpace(name)
}

func normalizeVersion(version string) string {
	version = strings.TrimSpace(version)
	if len(version) > 1 && (version[0] == 'v' || version[0] == 'V') {
		return version[1:]
	}
	return version
}

// compareVersions compares numeric dot-separated versions, falling back to
// string comparison for non-numeric parts.
func compareVersions(a, b string) int {
	aParts := strings.Split(normalizeVersion(a), ".")
	bParts := strings.Split(normalizeVersion(b), ".")
	for i := 0; i < len(aParts) || i < len(bParts); i++ {
		var av, bv int
		if i < len(aParts) {
			av, _ = strconv.Atoi(aParts[i])
		}
		if i < len(bParts) {
			bv, _ = strconv.Atoi(bParts[i])
		}
		if av != bv {
			if av < bv {
				return -1
			}
			return 1
		}
	}
	return strings.Compare(a, b)
}
