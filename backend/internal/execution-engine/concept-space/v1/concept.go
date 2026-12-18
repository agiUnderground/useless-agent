// Package conceptspace implements the Concept space execution engine
// (Probabilistic concept space), version 1.
//
// The engine models the desktop as a probabilistic concept graph: every
// concept (a word or short piece of text) is a node whose meaning comes only
// from its relations to other concepts and the probabilities carried by those
// relations. Concepts are recognized on screen through probers (low-level
// pixel/OCR/X11 mechanisms) and a requirement chain: the most probable
// requirements are tested first, hard requirements must be confirmed before a
// concept can be marked as identified, optional ones only shift probability.
package conceptspace

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"sync/atomic"
)

// Relation types used on graph edges.
const (
	RelIsA           = "is-a"           // subclass: From is a kind of To
	RelRequires      = "requires"       // To must be present/true for From to exist
	RelHasPart       = "has-part"       // From consists partly of To
	RelLocated       = "located"        // From is spatially related (To = relation concept)
	RelHasShape      = "has-shape"      // From's extent has the geometric form To
	RelAffords       = "affords"        // From can receive the action To
	RelExpect        = "expect"         // after an action on From, expect To within a time window
	RelExcludes      = "excludes"       // From and To cannot both hold
	RelIs            = "is"             // generic statement (beliefs about the environment)
	RelCauses        = "causes"         // From brings about To
	RelRepresents    = "represents"     // From stands for To
	RelDuration      = "duration"       // From typically takes the time span To
	RelHasColor      = "has-color"      // From is colored like To (To = color concept)
	RelMeans         = "means"          // the goal From is achieved by the action To (parameters in Meta)
	RelHasState      = "has-state"      // From can be in the state To
	RelHasCoordinate = "has-coordinate" // From is positioned at To
	RelUses          = "uses"           // performing From involves To (a device part)
	RelShows         = "shows"          // From displays or contains To (a file manager shows files)
	RelDoneBy        = "done-by"        // From (a program to start, a property to set) is done by running the command To (Meta cmd)
	RelCovers        = "covers"         // From lies over To, so To cannot be seen (a window over the desktop)
	RelExpects       = "expects"        // From needs To to be so for its purpose (an observer expects what it looks at to be visible)
)

// identificationRelations are the edges evaluated as a concept's requirement
// chain during recognition.
var identificationRelations = map[string]bool{
	RelRequires: true,
	RelHasPart:  true,
	RelLocated:  true,
	RelHasShape: true,
}

// Rect is a screen-space rectangle in full-resolution pixels; X1/Y1 are
// exclusive.
type Rect struct {
	X0 int `json:"x0"`
	Y0 int `json:"y0"`
	X1 int `json:"x1"`
	Y1 int `json:"y1"`
}

// W returns the width.
func (r Rect) W() int { return r.X1 - r.X0 }

// H returns the height.
func (r Rect) H() int { return r.Y1 - r.Y0 }

// Area returns the pixel area (0 when empty or inverted).
func (r Rect) Area() int {
	w, h := r.W(), r.H()
	if w <= 0 || h <= 0 {
		return 0
	}
	return w * h
}

// Empty reports whether the rectangle has no area.
func (r Rect) Empty() bool { return r.Area() == 0 }

// Center returns the center point (rounded down).
func (r Rect) Center() (int, int) {
	return r.X0 + r.W()/2, r.Y0 + r.H()/2
}

// Intersection returns the overlapping region (possibly empty).
func (r Rect) Intersection(o Rect) Rect {
	x0 := max(r.X0, o.X0)
	y0 := max(r.Y0, o.Y0)
	x1 := min(r.X1, o.X1)
	y1 := min(r.Y1, o.Y1)
	if x1 <= x0 || y1 <= y0 {
		return Rect{}
	}
	return Rect{X0: x0, Y0: y0, X1: x1, Y1: y1}
}

// IoU returns the intersection-over-union of two rectangles.
func (r Rect) IoU(o Rect) float64 {
	inter := r.Intersection(o).Area()
	if inter == 0 {
		return 0
	}
	union := r.Area() + o.Area() - inter
	if union <= 0 {
		return 0
	}
	return float64(inter) / float64(union)
}

// ContainsRect reports whether o lies entirely inside r.
func (r Rect) ContainsRect(o Rect) bool {
	return o.X0 >= r.X0 && o.Y0 >= r.Y0 && o.X1 <= r.X1 && o.Y1 <= r.Y1
}

// ContainsPoint reports whether the point lies inside r.
func (r Rect) ContainsPoint(x, y int) bool {
	return x >= r.X0 && y >= r.Y0 && x < r.X1 && y < r.Y1
}

// Overlaps reports whether the rectangles share any pixel.
func (r Rect) Overlaps(o Rect) bool { return !r.Intersection(o).Empty() }

// ContainmentOf returns the fraction of o's area covered by r.
func (r Rect) ContainmentOf(o Rect) float64 {
	if o.Area() == 0 {
		return 0
	}
	return float64(r.Intersection(o).Area()) / float64(o.Area())
}

// Pad grows (or shrinks, for negative p) the rectangle by p pixels.
func (r Rect) Pad(p int) Rect {
	return Rect{X0: r.X0 - p, Y0: r.Y0 - p, X1: r.X1 + p, Y1: r.Y1 + p}
}

// Clamp confines the rectangle to the given bounds.
func (r Rect) Clamp(w, h int) Rect {
	out := Rect{X0: max(0, r.X0), Y0: max(0, r.Y0), X1: min(w, r.X1), Y1: min(h, r.Y1)}
	if out.X1 <= out.X0 || out.Y1 <= out.Y0 {
		return Rect{}
	}
	return out
}

// Aspect returns width/height (0 when empty).
func (r Rect) Aspect() float64 {
	if r.W() <= 0 || r.H() <= 0 {
		return 0
	}
	return float64(r.W()) / float64(r.H())
}

// Concept kinds.
const (
	KindRoot     = "root"     // most fundamental notions
	KindMeta     = "meta"     // meta-concepts (something, anything)
	KindAbstract = "abstract" // notions built from other concepts
	KindGeo      = "geometry" // geometric forms
	KindRelation = "relation" // spatial relations
	KindTime     = "time"     // time spans
	KindAction   = "action"   // actions the engine can perform
	KindDesktop  = "desktop"  // desktop environment concepts
	KindEnv      = "env"      // environment beliefs (fluid)
	KindSoftware = "software" // programs and processes
	KindColor    = "color"    // colors (with an rgb attribute)
)

// Concept is a node of the concept space. Its meaning is defined by its
// edges; the description is kept deliberately minimal.
type Concept struct {
	ID            string         `json:"id"`
	Name          string         `json:"name"`
	Description   string         `json:"description"`
	Kind          string         `json:"kind"`
	Aliases       []string       `json:"aliases,omitempty"`
	Probers       []string       `json:"probers,omitempty"`
	Prior         float64        `json:"prior"`                // prior probability an instance is present on a screen
	FalsePositive float64        `json:"falsePositive"`        // base rate of its evidence among random candidates
	Assumed       float64        `json:"assumed,omitempty"`    // >0: taken as satisfied without probing (e.g. computer exists)
	Salient       bool           `json:"salient,omitempty"`    // evaluated on every full observation
	Taskable      bool           `json:"taskable,omitempty"`   // can be the target of a task (resolvable by aliases)
	Passive       bool           `json:"passive,omitempty"`    // recognized on screen, never the object of a request
	Hidden        bool           `json:"hidden,omitempty"`     // not listed in "on screen" summaries
	Attributes    map[string]any `json:"attributes,omitempty"` // intrinsic properties (e.g. the rgb of a color)
}

// Edge is a directed, probabilistic relation between two concepts.
type Edge struct {
	ID       string         `json:"id"`
	From     string         `json:"from"`
	To       string         `json:"to"`
	Relation string         `json:"relation"`
	P        float64        `json:"p"` // belief that the relation holds
	Optional bool           `json:"optional,omitempty"`
	Meta     map[string]any `json:"meta,omitempty"`
}

// Key returns a stable key for the edge.
func (e Edge) Key() string { return e.From + "|" + e.Relation + ">" + e.To }

// MetaStrings returns a list meta value; a single string counts as a list.
func (e Edge) MetaStrings(key string) []string {
	if e.Meta == nil {
		return nil
	}
	switch v := e.Meta[key].(type) {
	case string:
		return []string{v}
	case []string:
		return v
	case []any:
		var out []string
		for _, x := range v {
			if s, ok := x.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

// MetaBool returns a boolean meta value.
func (e Edge) MetaBool(key string) bool {
	if e.Meta == nil {
		return false
	}
	v, _ := e.Meta[key].(bool)
	return v
}

// MetaString returns a string meta value ("" when absent).
func (e Edge) MetaString(key string) string {
	if e.Meta == nil {
		return ""
	}
	if v, ok := e.Meta[key].(string); ok {
		return v
	}
	return ""
}

// MetaFloat returns a numeric meta value (0 when absent).
func (e Edge) MetaFloat(key string) float64 {
	if e.Meta == nil {
		return 0
	}
	switch v := e.Meta[key].(type) {
	case float64:
		return v
	case float32:
		return float64(v)
	case int:
		return float64(v)
	case int64:
		return float64(v)
	}
	return 0
}

// MetaWhere returns the "where" constraint map (may be nil).
func (e Edge) MetaWhere() map[string]any {
	if e.Meta == nil {
		return nil
	}
	if m, ok := e.Meta["where"].(map[string]any); ok {
		return m
	}
	return nil
}

// Graph is the in-memory concept graph (nodes, relations, adjacency).
type Graph struct {
	concepts map[string]*Concept
	order    []string
	edges    []*Edge
	out      map[string][]*Edge
	in       map[string][]*Edge
	de       atomic.Value // the desktop environment last seen on screen ("kde", "xfce")
}

// NewGraph creates an empty concept graph.
func NewGraph() *Graph {
	return &Graph{
		concepts: make(map[string]*Concept),
		out:      make(map[string][]*Edge),
		in:       make(map[string][]*Edge),
	}
}

// AddConcept inserts or replaces a concept and applies defaults.
func (g *Graph) AddConcept(c *Concept) *Concept {
	if c.Kind == "" {
		c.Kind = KindAbstract
	}
	if c.Prior <= 0 {
		c.Prior = 0.5
	}
	if c.FalsePositive <= 0 {
		c.FalsePositive = 0.3
	}
	if _, exists := g.concepts[c.ID]; !exists {
		g.order = append(g.order, c.ID)
	}
	g.concepts[c.ID] = c
	return c
}

// AddEdge adds a probabilistic relation; duplicate keys are ignored.
func (g *Graph) AddEdge(from, to, relation string, p float64, meta map[string]any) *Edge {
	// Ways written for a kind of target ("means" edges with a scope) are
	// distinct from the generic way of the same goal, so the scope is part
	// of the edge id.
	id := from + "|" + relation + ">" + to
	if scope, ok := meta["scope"].(string); ok && scope != "" {
		id += "@" + scope
	}
	// Ways that act on different things (a launcher, a menu entry, a run
	// dialog) are different ways.
	if target, ok := meta["target"].(string); ok && target != "" && relation == RelMeans {
		id += ">" + target
	}
	if cmd, ok := meta["cmd"].(string); ok && relation == RelDoneBy {
		id += ":" + cmd
	}
	e := &Edge{ID: id, From: from, To: to, Relation: relation, P: clamp01(p), Meta: meta}
	if relation == RelHasPart || relation == RelLocated || relation == RelHasShape {
		// Parts, locations and shapes usually enrich a concept rather than
		// gate it; seeds opt into hard ones with meta {"hard": true}.
		if _, hard := meta["hard"]; !hard && relation != RelRequires {
			e.Optional = true
		}
	}
	if meta != nil {
		if v, ok := meta["optional"].(bool); ok {
			e.Optional = v
		}
	}
	for _, x := range g.edges {
		if x.ID == e.ID {
			return x
		}
	}
	g.edges = append(g.edges, e)
	g.out[from] = append(g.out[from], e)
	g.in[to] = append(g.in[to], e)
	return e
}

// Get returns a concept by id.
func (g *Graph) Get(id string) (*Concept, bool) {
	c, ok := g.concepts[id]
	return c, ok
}

// Concepts returns all concepts in insertion order.
func (g *Graph) Concepts() []*Concept {
	out := make([]*Concept, 0, len(g.order))
	for _, id := range g.order {
		out = append(out, g.concepts[id])
	}
	return out
}

// ConceptCount returns the number of concepts.
func (g *Graph) ConceptCount() int { return len(g.order) }

// Edges returns all edges in insertion order.
func (g *Graph) Edges() []*Edge { return g.edges }

// EdgeByID returns an edge by id.
func (g *Graph) EdgeByID(id string) (*Edge, bool) {
	for _, e := range g.edges {
		if e.ID == id {
			return e, true
		}
	}
	return nil, false
}

// Out returns outgoing edges of a concept, optionally filtered by relation.
func (g *Graph) Out(id, relation string) []*Edge { return g.filter(g.out[id], relation) }

// In returns incoming edges of a concept, optionally filtered by relation.
func (g *Graph) In(id, relation string) []*Edge { return g.filter(g.in[id], relation) }

func (g *Graph) filter(all []*Edge, relation string) []*Edge {
	var out []*Edge
	for _, e := range all {
		if relation != "" && e.Relation != relation {
			continue
		}
		if !g.applies(e) {
			continue
		}
		out = append(out, e)
	}
	return out
}

// SetDE names the desktop environment the screen belongs to. An edge tagged
// with Meta "de" (a name, or a list of names) holds only in those
// environments; an untagged one holds everywhere. One concept then carries
// the probabilities of every environment — the panel is at the top on Xfce
// and at the bottom on Plasma — instead of a concept per environment.
func (g *Graph) SetDE(de string) {
	if de != "" && g.DE() != de {
		g.de.Store(de)
	}
}

// DE is the desktop environment last seen, "" when none is known.
func (g *Graph) DE() string {
	if v := g.de.Load(); v != nil {
		return v.(string)
	}
	return ""
}

// applies reports whether an edge holds in the current environment.
func (g *Graph) applies(e *Edge) bool {
	de := g.DE()
	if de == "" {
		return true
	}
	want := e.MetaStrings("de")
	if len(want) == 0 {
		return true
	}
	for _, d := range want {
		if d == de {
			return true
		}
	}
	return false
}

// Ancestors returns the transitive is-a ancestors of a concept, nearest first.
func (g *Graph) Ancestors(id string) []string {
	seen := map[string]bool{id: true}
	var out []string
	var walk func(string)
	walk = func(cur string) {
		for _, e := range g.out[cur] {
			if e.Relation != RelIsA || seen[e.To] {
				continue
			}
			seen[e.To] = true
			out = append(out, e.To)
			walk(e.To)
		}
	}
	walk(id)
	return out
}

// Lineage returns the concept followed by its is-a ancestors.
func (g *Graph) Lineage(id string) []string {
	return append([]string{id}, g.Ancestors(id)...)
}

// IsA reports whether id is (transitively) a kind of ancestor.
func (g *Graph) IsA(id, ancestor string) bool {
	if id == ancestor {
		return true
	}
	for _, a := range g.Ancestors(id) {
		if a == ancestor {
			return true
		}
	}
	return false
}

// Requirements returns the identification links of a concept and its is-a
// ancestors (requires, has-part, located, has-shape), de-duplicated and
// ordered by probability: the most probable requirements come first.
func (g *Graph) Requirements(id string) []*Edge {
	type entry struct {
		e    *Edge
		rank int // lineage depth of the concept that declared the edge
	}
	byKey := map[string]*entry{}
	for rank, cid := range g.Lineage(id) {
		for _, e := range g.out[cid] {
			if !identificationRelations[e.Relation] {
				continue
			}
			key := e.To + "|" + e.Relation + "|" + e.MetaString("of") + "|" + fmt.Sprint(e.MetaWhere()) + "|" + e.MetaString("attr") + "=" + e.MetaString("value")
			prev, ok := byKey[key]
			if !ok {
				byKey[key] = &entry{e: e, rank: rank}
			} else if rank < prev.rank {
				prev.e = e
				prev.rank = rank
			}
		}
	}
	out := make([]*Edge, 0, len(byKey))
	for _, en := range byKey {
		out = append(out, en.e)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].P > out[j].P })
	return out
}

// AnchorConcepts returns the concepts whose probers can propose instances for
// id: the concept itself and its is-a ancestors (nearest first). A general
// concept without probers in its lineage (e.g. "button") borrows the probers
// of its direct subclasses (e.g. "panel button").
func (g *Graph) AnchorConcepts(id string) []string {
	var out []string
	for _, cid := range g.Lineage(id) {
		if c, ok := g.concepts[cid]; ok && len(c.Probers) > 0 {
			out = append(out, cid)
		}
	}
	if len(out) > 0 {
		return out
	}
	for _, e := range g.in[id] {
		if e.Relation == RelIsA {
			if c, ok := g.concepts[e.From]; ok && len(c.Probers) > 0 {
				out = append(out, e.From)
			}
		}
	}
	return out
}

// IsAProbability returns the probability that `from` is a kind of `to` along
// the strongest is-a path (1 when identical, 0 when unrelated).
func (g *Graph) IsAProbability(from, to string, p func(*Edge) float64) float64 {
	if from == to {
		return 1
	}
	best := 0.0
	for _, e := range g.out[from] {
		if e.Relation != RelIsA {
			continue
		}
		if v := p(e) * g.IsAProbability(e.To, to, p); v > best {
			best = v
		}
	}
	return best
}

// HasPartTo reports whether a concept (or its kind) has the given concept as
// a major part (an "area": a window, a menu, a text area…) with probability
// >= 0.5: a program has a window, so what can be done to a window can be
// done to the program through its window. Small parts (an icon on a button,
// a title in a header) do not transfer ways.
func (g *Graph) HasPartTo(id, part string) bool {
	if c, ok := g.Get(part); !ok || c.Attributes["area"] != true {
		return false
	}
	for _, cid := range g.Lineage(id) {
		for _, e := range g.Out(cid, RelHasPart) {
			if e.To == part && e.P >= 0.5 {
				return true
			}
		}
	}
	return false
}

// IsObject reports whether a concept is something a request can be about
// (as opposed to an action, a relation, a state or a time span).
func (c *Concept) IsObject() bool {
	switch c.Kind {
	case KindAction, KindRelation, KindTime, KindEnv, KindColor:
		return false
	}
	// A passive concept is recognized on screen but is not what a request
	// is about (a menu entry named "Open" is not what "open the file" means).
	return !c.Hidden && !c.Passive
}

// ProberConcepts lists the concept ids that declare the given prober.
func (g *Graph) ProberConcepts(proberID string) []string {
	var out []string
	for _, c := range g.Concepts() {
		for _, p := range c.Probers {
			if p == proberID {
				out = append(out, c.ID)
				break
			}
		}
	}
	return out
}

// Neighborhood returns a bounded, high-signal subgraph within depth hops of
// id (at most maxNodes nodes and maxEdges edges, prioritized by hop distance
// and edge probability) so hub concepts never explode the UI graph renderer.
func (g *Graph) Neighborhood(id string, depth int) ([]*Concept, []*Edge) {
	const maxNodes = 48
	const maxEdges = 120
	seen := map[string]bool{id: true}
	selected := []string{id}
	frontier := []string{id}
	for d := 0; d < depth && len(selected) < maxNodes; d++ {
		type cand struct {
			id string
			p  float64
		}
		best := map[string]float64{}
		for _, cur := range frontier {
			for _, e := range g.out[cur] {
				if !seen[e.To] && e.P > best[e.To] {
					best[e.To] = e.P
				}
			}
			for _, e := range g.in[cur] {
				if !seen[e.From] && e.P > best[e.From] {
					best[e.From] = e.P
				}
			}
		}
		cands := make([]cand, 0, len(best))
		for cid, p := range best {
			cands = append(cands, cand{cid, p})
		}
		sort.SliceStable(cands, func(i, j int) bool {
			if cands[i].p != cands[j].p {
				return cands[i].p > cands[j].p
			}
			return cands[i].id < cands[j].id
		})
		var next []string
		for _, c := range cands {
			if len(selected) >= maxNodes {
				break
			}
			seen[c.id] = true
			selected = append(selected, c.id)
			next = append(next, c.id)
		}
		frontier = next
	}
	nodes := make([]*Concept, 0, len(selected))
	for _, cid := range selected {
		if c, ok := g.concepts[cid]; ok {
			nodes = append(nodes, c)
		}
	}
	var edges []*Edge
	for _, e := range g.edges {
		if seen[e.From] && seen[e.To] {
			edges = append(edges, e)
		}
	}
	if len(edges) > maxEdges {
		sort.SliceStable(edges, func(i, j int) bool { return edges[i].P > edges[j].P })
		edges = edges[:maxEdges]
	}
	return nodes, edges
}

func clamp01(v float64) float64 {
	if v < 0 || math.IsNaN(v) {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func logit(p float64) float64 {
	p = clamp(p, 1e-6, 1-1e-6)
	return math.Log(p / (1 - p))
}

func sigmoid(x float64) float64 {
	return 1 / (1 + math.Exp(-x))
}

func normalizeText(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}
