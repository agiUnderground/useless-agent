/**
 * Data model of the Concept space execution engine (Probabilistic concept
 * space). Everything here is pure: types, normalizers for the wire format and
 * small helpers used by the panel (formatting, graph layout, colours).
 */

export interface CSRect { x0: number; y0: number; x1: number; y1: number }

export interface CSEvidence {
  id: string;
  concept: string;
  prober: string;
  conf: number;
  rect: CSRect;
  details?: Record<string, unknown>;
  latencyMs?: number;
}

export interface CSTestView { status: string; n: number; hits: number; llr: number; p: number }

export interface CSChainItem {
  order: number;
  edgeId: string;
  relation: string;
  concept: string;
  conceptName: string;
  p: number;
  pBase: number;
  optional?: boolean;
  status: string; // assumed | satisfied | failed | skipped | pending
  conf: number;
  contribution: number;
  evidence?: CSEvidence[];
  note?: string;
}

export interface CSInstance {
  id: string;
  concept: string;
  conceptName: string;
  rect: CSRect;
  anchor: CSEvidence;
  prior: number;
  logOdds: number;
  posterior: number;
  identified: boolean;
  rejected?: boolean;
  rejectReason?: string;
  chain: CSChainItem[];
  firstSeen?: string;
  lastSeen?: string;
  confirmations?: number;
}

export interface CSResolution {
  conceptId: string;
  conceptName: string;
  actionId: string;
  actionName: string;
  by: string;
  confidence: number;
  tokens?: string[];
  reason?: string;
  params?: Record<string, unknown>; // key, mods, text named by the request
  actOn?: string; // concept acted on when it differs from the named one (the named one is what the action should produce)
}

/** One way of reaching a goal on a concept (a `means` edge of the graph). */
export interface CSPlan {
  goal: string;
  primitive: string;
  params?: Record<string, unknown>;
  p: number;
  note?: string;
  requires?: string;
  scope?: string;
  target?: string; // the way acts on an instance of this concept that represents the target (an icon, a launcher)
}

export interface CSAttempt {
  index: number;
  instanceId: string;
  rect: CSRect;
  posterior: number;
  actionId: string;
  at: string;
  outcome: string; // met | missed | error
  note?: string;
  chain?: CSChainItem[];
  latencyMs?: number;
}

export interface CSExpectation {
  conceptId: string;
  conceptName: string;
  relation?: string;
  gone?: boolean; // the concept must have disappeared
  minMs: number;
  maxMs: number;
  status: string; // pending | waiting | met | missed
  actualMs: number;
  posterior: number;
  rect: CSRect;
  test?: CSTestView;
  polls?: number;
}

export interface CSTimelineEvent {
  seq: number;
  at: string;
  offsetMs: number;
  type: string;
  concept?: string;
  prober?: string;
  note?: string;
  expectMinMs?: number;
  expectMaxMs?: number;
  actualMs?: number;
}

export interface CSEpisode {
  id: string;
  taskId: string;
  request: string;
  phase: string;
  outcome: string;
  summary: string;
  startedAt: string;
  updatedAt: string;
  target?: CSResolution;
  attempts: CSAttempt[];
  plans: CSPlan[];
  expectations: CSExpectation[];
  onScreen: CSInstance[];
  instances: CSInstance[];
  chain: CSChainItem[];
  frame?: CSFrame;
  timeline: CSTimelineEvent[];
  llmRequests: number;
}

export interface CSFrame {
  id: number;
  at: string;
  width: number;
  height: number;
  latencyMs: number;
  evidence: number;
  proberRuns: number;
  pixelsProbed: number;
  pixelsTotal: number;
  probedShare: number;
  entropy: number;
  readsByProber?: Record<string, number>;
}

export interface CSScore { tp: number; fp: number; fn: number; precision: number; recall: number; f1: number; samples: number }

export interface CSProber {
  id: string;
  kind: string;
  description: string;
  concepts: string[];
  runs: number;
  avgLatencyMs: number;
  hits: number;
  runtime?: CSScore;
  benchmark?: CSScore;
}

export interface CSBelief {
  kind: string; // edge | stat
  key: string;
  from?: string;
  to?: string;
  fromName?: string;
  toName?: string;
  relation?: string;
  p: number;
  pBase: number;
  successes?: number;
  failures?: number;
}

export interface CSEntropyCell { index: number; rect: CSRect; changed: number; spike: boolean }

export interface CSEntropy {
  at: string;
  interval: number;
  next: number;
  frameId: number;
  cells: CSEntropyCell[];
  mean: number;
  max: number;
  spikes: number;
  pixels: number;
}

export interface CSFocus { name: string; rect: CSRect; interval: number }

export interface CSTrackedConcept {
  id: string;
  conceptId: string;
  conceptName: string;
  rect: CSRect;
  posterior: number;
  state: 'present' | 'gone';
  firstSeen: string;
  lastSeen: string;
  seenCount: number;
  label?: string;
}

export interface CSMemoryFact {
  key: string;
  conceptId?: string;
  value: unknown;
  confidence: number;
  source: string;
  updatedAt: string;
}

export interface CSWorldEvent {
  seq: number;
  at: string;
  kind: string;
  conceptId?: string;
  conceptName?: string;
  entityId?: string;
  rect?: CSRect;
  summary: string;
  causeSeq?: number;
  durationMs?: number;
}

export interface CSMemoryView {
  entities: CSTrackedConcept[];
  facts: CSMemoryFact[];
  timeline: CSWorldEvent[];
}

export interface CSSnapshot {
  engine: { name: string; fullName: string; version: string };
  env: string;
  phase: string;
  updatedAt: string;
  concepts: number;
  edges: number;
  task?: CSEpisode;
  frame?: CSFrame;
  onScreen: CSInstance[];
  probers: CSProber[];
  beliefs: CSBelief[];
  entropy?: CSEntropy;
  foci?: CSFocus[];
  prototypes?: number;
  memory?: CSMemoryView;
  thresholds: { identify: number; hard: number };
}

export interface CSConcept {
  id: string;
  name: string;
  description: string;
  kind: string;
  aliases?: string[];
  probers?: string[];
  prior: number;
  falsePositive: number;
  salient?: boolean;
  taskable?: boolean;
}

export interface CSEdge {
  id: string;
  from: string;
  to: string;
  relation: string;
  p: number;
  optional?: boolean;
  meta?: Record<string, unknown>;
  pEffective: number;
  successes?: number;
  failures?: number;
}

export interface CSGraph {
  root: string;
  nodes: CSConcept[];
  edges: CSEdge[];
}

export interface CSConceptDetail {
  concept: CSConcept;
  out: CSEdge[];
  in: CSEdge[];
  requirements: CSEdge[];
  anchors: string[];
  instances: CSInstance[];
}

export interface CSEpisodeRecord {
  id: string;
  taskId: string;
  target: string;
  action: string;
  status: string;
  attempts: number;
  startedAt: string;
  endedAt: string;
  duration: number; // nanoseconds
}

export interface CSState {
  snapshot: CSSnapshot;
  episodes: CSEpisodeRecord[];
}

/** Engine names that select the concept-space view. */
export const CONCEPT_SPACE_ENGINE = 'Concept space';

export const isConceptSpaceEngine = (name?: string | null): boolean =>
  !!name && name.trim().toLowerCase() === CONCEPT_SPACE_ENGINE.toLowerCase();

const num = (v: unknown, fallback = 0): number => {
  const n = typeof v === 'number' ? v : Number(v);
  return Number.isFinite(n) ? n : fallback;
};

const str = (v: unknown, fallback = ''): string => (v == null ? fallback : String(v));

const rect = (v: any): CSRect => ({
  x0: num(v?.x0), y0: num(v?.y0), x1: num(v?.x1), y1: num(v?.y1)
});

const list = <T,>(v: unknown): T[] => (Array.isArray(v) ? (v as T[]) : []);

const normalizeEvidence = (e: any): CSEvidence => ({
  id: str(e?.id),
  concept: str(e?.concept),
  prober: str(e?.prober),
  conf: num(e?.conf),
  rect: rect(e?.rect),
  details: e?.details && typeof e.details === 'object' ? (e.details as Record<string, unknown>) : undefined,
  latencyMs: num(e?.latencyMs)
});

const normalizeChain = (items: unknown): CSChainItem[] =>
  list<any>(items).map(c => ({
    order: num(c?.order),
    edgeId: str(c?.edgeId),
    relation: str(c?.relation),
    concept: str(c?.concept),
    conceptName: str(c?.conceptName),
    p: num(c?.p),
    pBase: num(c?.pBase),
    optional: !!c?.optional,
    status: str(c?.status, 'pending'),
    conf: num(c?.conf),
    contribution: num(c?.contribution),
    evidence: list<any>(c?.evidence).map(normalizeEvidence),
    note: c?.note ? String(c.note) : undefined
  }));

const normalizeInstance = (i: any): CSInstance => ({
  id: str(i?.id),
  concept: str(i?.concept),
  conceptName: str(i?.conceptName),
  rect: rect(i?.rect),
  anchor: normalizeEvidence(i?.anchor),
  prior: num(i?.prior),
  logOdds: num(i?.logOdds),
  posterior: num(i?.posterior),
  identified: !!i?.identified,
  rejected: !!i?.rejected,
  rejectReason: i?.rejectReason ? String(i.rejectReason) : undefined,
  chain: normalizeChain(i?.chain),
  firstSeen: i?.firstSeen ? String(i.firstSeen) : undefined,
  lastSeen: i?.lastSeen ? String(i.lastSeen) : undefined,
  confirmations: num(i?.confirmations)
});

const normalizeExpectation = (e: any): CSExpectation => ({
  conceptId: str(e?.conceptId),
  conceptName: str(e?.conceptName),
  relation: e?.relation ? String(e.relation) : undefined,
  gone: !!e?.gone,
  minMs: num(e?.minMs),
  maxMs: num(e?.maxMs),
  status: str(e?.status, 'pending'),
  actualMs: num(e?.actualMs),
  posterior: num(e?.posterior),
  rect: rect(e?.rect),
  test: e?.test ? { status: str(e.test.status), n: num(e.test.n), hits: num(e.test.hits), llr: num(e.test.llr), p: num(e.test.p) } : undefined,
  polls: num(e?.polls)
});

const normalizeFrame = (f: any): CSFrame | undefined =>
  f ? {
    id: num(f?.id),
    at: str(f?.at),
    width: num(f?.width),
    height: num(f?.height),
    latencyMs: num(f?.latencyMs),
    evidence: num(f?.evidence),
    proberRuns: num(f?.proberRuns),
    pixelsProbed: num(f?.pixelsProbed),
    pixelsTotal: num(f?.pixelsTotal),
    probedShare: num(f?.probedShare),
    entropy: num(f?.entropy),
    readsByProber: f?.readsByProber && typeof f.readsByProber === 'object' ? (f.readsByProber as Record<string, number>) : undefined
  } : undefined;

const normalizeEpisode = (e: any): CSEpisode => ({
  id: str(e?.id),
  taskId: str(e?.taskId),
  request: str(e?.request),
  phase: str(e?.phase, 'idle'),
  outcome: str(e?.outcome),
  summary: str(e?.summary),
  startedAt: str(e?.startedAt),
  updatedAt: str(e?.updatedAt),
  target: e?.target
    ? {
        conceptId: str(e.target.conceptId),
        conceptName: str(e.target.conceptName),
        actionId: str(e.target.actionId),
        actionName: str(e.target.actionName),
        by: str(e.target.by),
        confidence: num(e.target.confidence),
        tokens: list<string>(e.target.tokens),
        reason: e.target.reason ? String(e.target.reason) : undefined,
        params: e.target.params && typeof e.target.params === 'object' ? (e.target.params as Record<string, unknown>) : undefined,
        actOn: e.target.actOn ? String(e.target.actOn) : undefined
      }
    : undefined,
  plans: list<any>(e?.plans).map(pl => ({
    goal: str(pl?.goal),
    primitive: str(pl?.primitive),
    params: pl?.params && typeof pl.params === 'object' ? (pl.params as Record<string, unknown>) : undefined,
    p: num(pl?.p),
    note: pl?.note ? String(pl.note) : undefined,
    requires: pl?.requires ? String(pl.requires) : undefined,
    scope: pl?.scope ? String(pl.scope) : undefined,
    target: pl?.target ? String(pl.target) : undefined
  })),
  attempts: list<any>(e?.attempts).map(a => ({
    index: num(a?.index),
    instanceId: str(a?.instanceId),
    rect: rect(a?.rect),
    posterior: num(a?.posterior),
    actionId: str(a?.actionId),
    at: str(a?.at),
    outcome: str(a?.outcome),
    note: a?.note ? String(a.note) : undefined,
    chain: normalizeChain(a?.chain),
    latencyMs: num(a?.latencyMs)
  })),
  expectations: list<any>(e?.expectations).map(normalizeExpectation),
  onScreen: list<any>(e?.onScreen).map(normalizeInstance),
  instances: list<any>(e?.instances).map(normalizeInstance),
  chain: normalizeChain(e?.chain),
  frame: normalizeFrame(e?.frame),
  timeline: list<any>(e?.timeline).map(t => ({
    seq: num(t?.seq),
    at: str(t?.at),
    offsetMs: num(t?.offsetMs),
    type: str(t?.type),
    concept: t?.concept ? String(t.concept) : undefined,
    prober: t?.prober ? String(t.prober) : undefined,
    note: t?.note ? String(t.note) : undefined,
    expectMinMs: t?.expectMinMs != null ? num(t.expectMinMs) : undefined,
    expectMaxMs: t?.expectMaxMs != null ? num(t.expectMaxMs) : undefined,
    actualMs: t?.actualMs != null ? num(t.actualMs) : undefined
  })),
  llmRequests: num(e?.llmRequests)
});

const normalizeEntropy = (e: any): CSEntropy | undefined =>
  e ? {
    at: str(e?.at),
    interval: num(e?.interval),
    next: num(e?.next),
    frameId: num(e?.frameId),
    cells: list<any>(e?.cells).map(c => ({ index: num(c?.index), rect: rect(c?.rect), changed: num(c?.changed), spike: !!c?.spike })),
    mean: num(e?.mean),
    max: num(e?.max),
    spikes: num(e?.spikes),
    pixels: num(e?.pixels)
  } : undefined;

/** normalizeSnapshot tolerates missing/partial fields from the wire. */
export const normalizeSnapshot = (s: any): CSSnapshot => ({
  engine: {
    name: str(s?.engine?.name, CONCEPT_SPACE_ENGINE),
    fullName: str(s?.engine?.fullName, 'Probabilistic concept space'),
    version: str(s?.engine?.version, '1')
  },
  env: str(s?.env),
  phase: str(s?.phase, 'idle'),
  updatedAt: str(s?.updatedAt),
  concepts: num(s?.concepts),
  edges: num(s?.edges),
  task: s?.task ? normalizeEpisode(s.task) : undefined,
  frame: normalizeSnapshotFrame(s),
  onScreen: list<any>(s?.onScreen).map(normalizeInstance),
  probers: list<any>(s?.probers).map(p => ({
    id: str(p?.id),
    kind: str(p?.kind),
    description: str(p?.description),
    concepts: list<string>(p?.concepts),
    runs: num(p?.runs),
    avgLatencyMs: num(p?.avgLatencyMs),
    hits: num(p?.hits),
    runtime: p?.runtime ? (p.runtime as CSScore) : undefined,
    benchmark: p?.benchmark ? (p.benchmark as CSScore) : undefined
  })),
  beliefs: list<any>(s?.beliefs).map(b => ({
    kind: str(b?.kind),
    key: str(b?.key),
    from: b?.from ? String(b.from) : undefined,
    to: b?.to ? String(b.to) : undefined,
    fromName: b?.fromName ? String(b.fromName) : undefined,
    toName: b?.toName ? String(b.toName) : undefined,
    relation: b?.relation ? String(b.relation) : undefined,
    p: num(b?.p),
    pBase: num(b?.pBase),
    successes: b?.successes != null ? num(b.successes) : undefined,
    failures: b?.failures != null ? num(b.failures) : undefined
  })),
  entropy: normalizeEntropy(s?.entropy),
  foci: list<any>(s?.foci).map(f => ({ name: str(f?.name), rect: rect(f?.rect), interval: num(f?.interval) })),
  prototypes: num(s?.prototypes),
  thresholds: { identify: num(s?.thresholds?.identify, 0.65), hard: num(s?.thresholds?.hard, 0.5) }
});

// The snapshot's own frame is authoritative; fall back to the task's frame.
const normalizeSnapshotFrame = (s: any): CSFrame | undefined => normalizeFrame(s?.frame ?? s?.task?.frame);

/** normalizeState parses the GET /concept-space/state response. */
export const normalizeState = (d: any): CSState => ({
  snapshot: normalizeSnapshot(d?.snapshot),
  episodes: list<any>(d?.episodes).map(e => ({
    id: str(e?.id),
    taskId: str(e?.taskId),
    target: str(e?.target),
    action: str(e?.action),
    status: str(e?.status),
    attempts: num(e?.attempts),
    startedAt: str(e?.startedAt),
    endedAt: str(e?.endedAt),
    duration: num(e?.duration)
  }))
});

export const normalizeGraph = (d: any): { graph: CSGraph; detail?: CSConceptDetail } => {
  const g = d?.graph ?? {};
  const edge = (e: any): CSEdge => ({
    id: str(e?.id),
    from: str(e?.from),
    to: str(e?.to),
    relation: str(e?.relation),
    p: num(e?.p),
    optional: !!e?.optional,
    meta: e?.meta && typeof e.meta === 'object' ? (e.meta as Record<string, unknown>) : undefined,
    pEffective: num(e?.pEffective, num(e?.p)),
    successes: e?.successes != null ? num(e.successes) : undefined,
    failures: e?.failures != null ? num(e.failures) : undefined
  });
  const det = d?.detail;
  return {
    graph: { root: str(g?.root), nodes: list<any>(g?.nodes).map(n => ({
      id: str(n?.id), name: str(n?.name), description: str(n?.description), kind: str(n?.kind),
      aliases: list<string>(n?.aliases), probers: list<string>(n?.probers), prior: num(n?.prior), falsePositive: num(n?.falsePositive),
      salient: !!n?.salient, taskable: !!n?.taskable
    })), edges: list<any>(g?.edges).map(edge) },
    detail: det ? {
      concept: {
        id: str(det?.concept?.id), name: str(det?.concept?.name), description: str(det?.concept?.description), kind: str(det?.concept?.kind),
        aliases: list<string>(det?.concept?.aliases), probers: list<string>(det?.concept?.probers), prior: num(det?.concept?.prior),
        falsePositive: num(det?.concept?.falsePositive), salient: !!det?.concept?.salient, taskable: !!det?.concept?.taskable
      },
      out: list<any>(det?.out).map(edge),
      in: list<any>(det?.in).map(edge),
      requirements: list<any>(det?.requirements).map(edge),
      anchors: list<string>(det?.anchors),
      instances: list<any>(det?.instances).map(normalizeInstance)
    } : undefined
  };
};

// ---------------------------------------------------------------------------
// Formatting helpers
// ---------------------------------------------------------------------------

/** Human description of a way: what primitive action performs the goal and with what. */
export const describePlan = (plan: CSPlan): string => {
  const params = plan.params ?? {};
  const parts: string[] = [];
  const target = (plan.target ?? params.target) as string | undefined;
  if (target) parts.push(`on ${shortConcept(String(target))}`);
  if (params.key) parts.push(`key ${String(params.key)}`);
  if (params.where) parts.push(String(params.where));
  if (params.text) parts.push(`"${String(params.text)}"`);
  if (plan.scope) parts.push(`for ${shortConcept(plan.scope)}`);
  const what = plan.primitive === plan.goal ? plan.primitive.replace('act.', '') : `${shortConcept(plan.goal)} by ${plan.primitive.replace('act.', '')}`;
  return `${what}${parts.length ? ` (${parts.join(', ')})` : ''} · p ${fmtP(plan.p)}${plan.note ? ` — ${plan.note}` : ''}`;
};

export const fmtP = (p: number): string => (Number.isFinite(p) ? p.toFixed(2) : '—');

export const fmtMs = (ms: number): string => {
  if (!Number.isFinite(ms)) return '—';
  if (ms < 1000) return `${Math.round(ms)}ms`;
  return `${(ms / 1000).toFixed(ms < 10000 ? 2 : 1)}s`;
};

export const fmtWindow = (minMs: number, maxMs: number): string => `${fmtMs(minMs)} – ${fmtMs(maxMs)}`;

export const fmtRect = (r: CSRect): string => `(${r.x0},${r.y0}) ${r.x1 - r.x0}×${r.y1 - r.y0}`;

export const fmtAge = (iso?: string, now = Date.now()): string => {
  if (!iso) return '—';
  const t = Date.parse(iso);
  if (!Number.isFinite(t)) return '—';
  return fmtMs(Math.max(0, now - t));
};

export const fmtCount = (n: number): string => (n >= 1e6 ? `${(n / 1e6).toFixed(2)}M` : n >= 1e3 ? `${(n / 1e3).toFixed(1)}k` : `${n}`);

/** Strip the dotted namespace for display: desktop.applications-button → applications button. */
export const shortConcept = (id: string): string => {
  const tail = id.split('.').pop() ?? id;
  return tail.replace(/-/g, ' ');
};

export const PHASE_LABELS: Record<string, string> = {
  idle: 'IDLE',
  resolve: 'RESOLVING',
  observe: 'OBSERVING',
  recognize: 'RECOGNIZING',
  act: 'ACTING',
  verify: 'VERIFYING',
  learn: 'LEARNING',
  done: 'DONE'
};

export const EVENT_LABELS: Record<string, string> = {
  resolve: 'resolve',
  observe: 'observe',
  spike: 'entropy spike',
  persist: 'persist',
  act: 'act',
  expect: 'expect',
  met: 'met',
  missed: 'missed',
  learn: 'learn',
  completed: 'completed',
  broken: 'broken',
  canceled: 'canceled'
};

// Concept colours (stable per concept kind, readable on the dark panel).
const KIND_COLORS: Record<string, string> = {
  root: '#c9a6ff',
  meta: '#c9a6ff',
  abstract: '#b0b8c4',
  geometry: '#7cc0e8',
  relation: '#8bd450',
  time: '#f0a35e',
  action: '#ffd166',
  desktop: '#5fd3a0',
  env: '#f4a3c0'
};

export const conceptColor = (kind?: string): string => KIND_COLORS[kind ?? 'abstract'] ?? '#b0b8c4';

// ---------------------------------------------------------------------------
// Graph layout (pure): the root concept sits in the centre, concepts found by
// breadth-first search form concentric rings; edges are drawn as lines.
// ---------------------------------------------------------------------------

export interface GraphNode { id: string; x: number; y: number; concept: CSConcept; ring: number }
export interface GraphEdgeView { edge: CSEdge; x1: number; y1: number; x2: number; y2: number; mx: number; my: number }

export const layoutGraph = (
  graph: CSGraph,
  width: number,
  height: number,
  selected?: string | null
): { nodes: GraphNode[]; edges: GraphEdgeView[] } => {
  const byId = new Map(graph.nodes.map(n => [n.id, n]));
  const root = selected && byId.has(selected) ? selected : graph.root;
  const adjacency = new Map<string, Set<string>>();
  const link = (a: string, b: string) => {
    if (!adjacency.has(a)) adjacency.set(a, new Set());
    adjacency.get(a)!.add(b);
  };
  for (const e of graph.edges) {
    if (!byId.has(e.from) || !byId.has(e.to)) continue;
    link(e.from, e.to);
    link(e.to, e.from);
  }
  const ringOf = new Map<string, number>([[root, 0]]);
  const rings: string[][] = [[root]];
  const queue = [root];
  while (queue.length > 0) {
    const cur = queue.shift()!;
    const r = ringOf.get(cur)!;
    for (const next of adjacency.get(cur) ?? []) {
      if (ringOf.has(next)) continue;
      ringOf.set(next, r + 1);
      if (!rings[r + 1]) rings[r + 1] = [];
      rings[r + 1].push(next);
      queue.push(next);
    }
  }
  // Unreachable nodes go to the outermost ring.
  for (const n of graph.nodes) {
    if (!ringOf.has(n.id)) {
      const r = rings.length;
      ringOf.set(n.id, r);
      rings[r] = [n.id];
    }
  }
  const cx = width / 2;
  const cy = height / 2;
  const maxRing = Math.max(1, rings.length - 1);
  const radius = Math.min(width, height) / 2 - 34;
  const nodes: GraphNode[] = [];
  rings.forEach((ids, ring) => {
    const r = ring === 0 ? 0 : (radius * ring) / maxRing;
    ids.forEach((id, i) => {
      const angle = (2 * Math.PI * i) / ids.length - Math.PI / 2 + (ring % 2) * (Math.PI / ids.length);
      nodes.push({ id, x: cx + r * Math.cos(angle), y: cy + r * Math.sin(angle), concept: byId.get(id)!, ring });
    });
  });
  const pos = new Map(nodes.map(n => [n.id, n]));
  const edges: GraphEdgeView[] = [];
  for (const e of graph.edges) {
    const a = pos.get(e.from);
    const b = pos.get(e.to);
    if (!a || !b) continue;
    edges.push({ edge: e, x1: a.x, y1: a.y, x2: b.x, y2: b.y, mx: (a.x + b.x) / 2, my: (a.y + b.y) / 2 });
  }
  return { nodes, edges };
};

/** Scale a full-resolution rect to overlay coordinates. */
export const scaleRect = (r: CSRect, scaleX: number, scaleY: number, ox = 0, oy = 0): CSRect => ({
  x0: ox + r.x0 * scaleX,
  y0: oy + r.y0 * scaleY,
  x1: ox + r.x1 * scaleX,
  y1: oy + r.y1 * scaleY
});

/** Position of the expectation marker within a time axis [0, axisMaxMs]. */
export const timePosition = (ms: number, axisMaxMs: number): number =>
  axisMaxMs > 0 ? Math.max(0, Math.min(1, ms / axisMaxMs)) : 0;

/** The widest expected window of an episode (time axis length). */
export const timelineAxisMs = (events: CSTimelineEvent[], fallback = 3000): number => {
  let max = 0;
  for (const e of events) {
    if (e.expectMaxMs) max = Math.max(max, e.expectMaxMs);
    if (e.actualMs) max = Math.max(max, e.actualMs);
  }
  return max > 0 ? max * 1.1 : fallback;
};

/** Probers sorted by total pixel reads (busiest first). */
export const sortProbersByReads = (probers: CSProber[], reads?: Record<string, number>): CSProber[] =>
  [...probers].sort((a, b) => (reads?.[b.id] ?? 0) - (reads?.[a.id] ?? 0));
