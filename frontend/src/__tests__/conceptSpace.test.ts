import { describe, it, expect } from 'vitest';
import {
  describePlan,
  normalizeSnapshot,
  normalizeState,
  normalizeGraph,
  isConceptSpaceEngine,
  layoutGraph,
  scaleRect,
  timePosition,
  timelineAxisMs,
  fmtMs,
  fmtWindow,
  shortConcept,
  conceptColor,
  sortProbersByReads,
  CSSnapshot,
  CSGraph
} from '../conceptSpace';

const snapshot: CSSnapshot = normalizeSnapshot({
  engine: { name: 'Concept space', fullName: 'Probabilistic concept space', version: '1' },
  env: '1920x1080',
  phase: 'verify',
  updatedAt: '2026-12-15T22:00:00Z',
  concepts: 69,
  edges: 135,
  prototypes: 1,
  thresholds: { identify: 0.65, hard: 0.5 },
  frame: { id: 5, width: 1920, height: 1080, pixelsProbed: 33862, pixelsTotal: 2073600, probedShare: 0.01633, entropy: 0.0078, evidence: 9, proberRuns: 12, readsByProber: { 'pixel.panel-items': 10447, 'pixel.regions': 3600 } },
  task: {
    id: 'ep-1',
    taskId: 'task-1',
    request: 'open applications menu',
    phase: 'verify',
    outcome: '',
    summary: '',
    startedAt: '2026-12-15T22:00:00Z',
    updatedAt: '2026-12-15T22:00:03Z',
    target: { conceptId: 'desktop.applications-button', conceptName: 'applications button', actionId: 'act.open', actionName: 'open', by: 'local', confidence: 0.8, tokens: ['open', 'applications', 'menu'], params: { key: 'esc' } },
    plans: [{ goal: 'act.open', primitive: 'act.click', p: 0.85 }],
    attempts: [],
    expectations: [
      { conceptId: 'desktop.menu', conceptName: 'menu', relation: 'rel.below', minMs: 150, maxMs: 4000, status: 'waiting', actualMs: 0, posterior: 0, rect: { x0: 0, y0: 0, x1: 0, y1: 0 } }
    ],
    onScreen: [
      { id: 'i1', concept: 'desktop.applications-button', conceptName: 'applications button', rect: { x0: 0, y0: 0, x1: 111, y1: 27 }, anchor: { id: 'e2', concept: 'desktop.panel-button', prober: 'pixel.panel-items', conf: 0.9, rect: { x0: 0, y0: 0, x1: 111, y1: 27 } }, prior: 0.35, logOdds: 7.1, posterior: 0.999, identified: true, chain: [], firstSeen: '2026-12-15T22:00:00Z', lastSeen: '2026-12-15T22:00:01Z', confirmations: 2 },
      { id: 'i2', concept: 'desktop.panel', conceptName: 'panel', rect: { x0: 0, y0: 0, x1: 1920, y1: 27 }, anchor: { id: 'e1', concept: 'desktop.panel', prober: 'pixel.panel', conf: 0.94, rect: { x0: 0, y0: 0, x1: 1920, y1: 27 } }, prior: 0.8, logOdds: 2.7, posterior: 0.94, identified: true, chain: [] }
    ],
    instances: [],
    chain: [
      { order: 0, edgeId: 'anchor:e2', relation: 'candidate', concept: 'desktop.panel-button', conceptName: 'panel button', p: 0.98, pBase: 0.98, status: 'satisfied', conf: 0.9, contribution: 1.08, evidence: [{ id: 'e2', concept: 'desktop.panel-button', prober: 'pixel.panel-items', conf: 0.9, rect: { x0: 0, y0: 0, x1: 111, y1: 27 }, details: { contentRect: { x0: 2, y0: 5, x1: 108, y1: 21 } } }], note: 'proposed by pixel.panel-items' },
      { order: 1, edgeId: 'x', relation: 'requires', concept: 'desktop.panel', conceptName: 'panel', p: 1, pBase: 1, status: 'satisfied', conf: 0.89, contribution: 1.37, evidence: [], note: 'pixel.panel' },
      { order: 7, edgeId: 'y', relation: 'requires', concept: 'desktop.label', conceptName: 'text', p: 0.7, pBase: 0.7, optional: true, status: 'failed', conf: 0.02, contribution: -1.13, evidence: [], note: 'no evidence' }
    ],
    timeline: [
      { seq: 1, at: '2026-12-15T22:00:00Z', offsetMs: 0, type: 'resolve', concept: 'desktop.applications-button', note: 'click → applications button' },
      { seq: 5, at: '2026-12-15T22:00:02Z', offsetMs: 1951, type: 'expect', concept: 'desktop.menu', note: 'menu', expectMinMs: 150, expectMaxMs: 4000 },
      { seq: 8, at: '2026-12-15T22:00:04Z', offsetMs: 4458, type: 'met', concept: 'desktop.menu', note: 'menu at (12,35)', expectMinMs: 150, expectMaxMs: 4000, actualMs: 2507 }
    ],
    llmRequests: 0
  },
  probers: [
    { id: 'pixel.panel', kind: 'pixel', description: 'panel', concepts: ['desktop.panel'], runs: 1, avgLatencyMs: 0.1, hits: 1, runtime: { tp: 1, fp: 0, fn: 0, precision: 1, recall: 1, f1: 1, samples: 1 } },
    { id: 'pixel.text', kind: 'pixel', description: 'text', concepts: ['desktop.label'], runs: 4, avgLatencyMs: 0.2, hits: 1 },
    { id: 'pixel.regions', kind: 'pixel', description: 'regions', concepts: ['geo.rectangle'], runs: 3, avgLatencyMs: 0.3, hits: 3 }
  ],
  onScreen: [
    { id: 'i1', concept: 'desktop.applications-button', conceptName: 'applications button', rect: { x0: 0, y0: 0, x1: 111, y1: 27 }, anchor: { id: 'e2', concept: 'desktop.panel-button', prober: 'pixel.panel-items', conf: 0.9, rect: { x0: 0, y0: 0, x1: 111, y1: 27 } }, prior: 0.35, logOdds: 7.1, posterior: 0.999, identified: true, chain: [], firstSeen: '2026-12-15T22:00:00Z', lastSeen: '2026-12-15T22:00:01Z', confirmations: 2 }
  ],
  beliefs: [{ kind: 'edge', key: 'a|requires>b', from: 'a', to: 'b', relation: 'requires', p: 0.75, pBase: 0.7, successes: 1, failures: 0 }],
  entropy: { at: '2026-12-15T22:00:04Z', interval: 5e8, next: 8e8, frameId: 9, cells: [{ index: 0, rect: { x0: 0, y0: 0, x1: 160, y1: 135 }, changed: 0.31, spike: true }], mean: 0.01, max: 0.31, spikes: 1, pixels: 1536 }
});

describe('concept space normalizers', () => {
  it('parses a full snapshot and keeps numbers, frames and chains intact', () => {
    expect(snapshot.engine.fullName).toBe('Probabilistic concept space');
    expect(snapshot.env).toBe('1920x1080');
    expect(snapshot.frame?.pixelsProbed).toBe(33862);
    expect(snapshot.frame?.readsByProber?.['pixel.regions']).toBe(3600);
    expect(snapshot.task?.target?.tokens).toEqual(['open', 'applications', 'menu']);
    expect(snapshot.task?.target?.params?.key).toBe('esc');
    expect(snapshot.task?.plans[0].primitive).toBe('act.click');
    expect(snapshot.task?.expectations[0].relation).toBe('rel.below');
    expect(snapshot.task?.expectations[0].test).toBeUndefined();
    expect(snapshot.onScreen[0].identified).toBe(true);
    expect(snapshot.onScreen[0].confirmations).toBe(2);
    expect(snapshot.task?.chain[2].status).toBe('failed');
    expect(snapshot.task?.chain[0].evidence[0].details?.contentRect).toEqual({ x0: 2, y0: 5, x1: 108, y1: 21 });
    expect(snapshot.entropy?.cells[0].spike).toBe(true);
    expect(snapshot.prototypes).toBe(1);
    expect(snapshot.thresholds.identify).toBe(0.65);
  });

  it('tolerates empty and partial payloads', () => {
    const s = normalizeSnapshot({});
    expect(s.phase).toBe('idle');
    expect(s.onScreen).toEqual([]);
    expect(s.probers).toEqual([]);
    expect(s.task).toBeUndefined();
    expect(s.frame).toBeUndefined();
    expect(s.thresholds.identify).toBe(0.65);
    const state = normalizeState({ snapshot: { phase: 'done' }, episodes: [{ id: 'e', status: 'completed', duration: 3_000_000_000 }] });
    expect(state.snapshot.phase).toBe('done');
    expect(state.episodes[0].duration).toBe(3_000_000_000);
  });

  it('falls back to the task frame when the snapshot has none', () => {
    const s = normalizeSnapshot({ task: { frame: { id: 3, width: 1920, height: 1080, pixelsProbed: 10, entropy: 0.5 } } });
    expect(s.frame?.id).toBe(3);
    expect(s.frame?.entropy).toBe(0.5);
  });

  it('normalizes graph responses', () => {
    const g = normalizeGraph({
      graph: { root: 'a', nodes: [{ id: 'a', name: 'A', kind: 'desktop' }, { id: 'b', name: 'B', kind: 'geometry' }], edges: [{ id: 'a|requires>b', from: 'a', to: 'b', relation: 'requires', p: 0.9, pEffective: 0.85, successes: 2 }] },
      detail: { concept: { id: 'a', name: 'A', kind: 'desktop' }, out: [], in: [], requirements: [{ id: 'r', from: 'a', to: 'b', relation: 'requires', p: 0.9, pEffective: 0.85 }], anchors: ['a'], instances: [] }
    });
    expect(g.graph.root).toBe('a');
    expect(g.graph.edges[0].pEffective).toBe(0.85);
    expect(g.detail?.requirements[0].to).toBe('b');
    expect(g.detail?.anchors).toEqual(['a']);
  });
});

describe('concept space helpers', () => {
  it('recognizes the engine name case-insensitively', () => {
    expect(isConceptSpaceEngine('Concept space')).toBe(true);
    expect(isConceptSpaceEngine(' concept SPACE ')).toBe(true);
    expect(isConceptSpaceEngine('Default')).toBe(false);
    expect(isConceptSpaceEngine(null)).toBe(false);
    expect(isConceptSpaceEngine(undefined)).toBe(false);
  });

  it('lays out the graph with the root in the centre and neighbours on rings', () => {
    const graph: CSGraph = {
      root: 'a',
      nodes: [
        { id: 'a', name: 'A', description: '', kind: 'desktop', prior: 0.5, falsePositive: 0.3 },
        { id: 'b', name: 'B', description: '', kind: 'geometry', prior: 0.5, falsePositive: 0.3 },
        { id: 'c', name: 'C', description: '', kind: 'desktop', prior: 0.5, falsePositive: 0.3 },
        { id: 'd', name: 'D', description: '', kind: 'relation', prior: 0.5, falsePositive: 0.3 }
      ],
      edges: [
        { id: 'a|requires>b', from: 'a', to: 'b', relation: 'requires', p: 1, pEffective: 1 },
        { id: 'a|requires>c', from: 'a', to: 'c', relation: 'requires', p: 1, pEffective: 1 },
        { id: 'c|located>d', from: 'c', to: 'd', relation: 'located', p: 1, pEffective: 1 }
      ]
    };
    const { nodes, edges } = layoutGraph(graph, 400, 300);
    const byId = Object.fromEntries(nodes.map(n => [n.id, n]));
    expect(byId.a.x).toBe(200);
    expect(byId.a.y).toBe(150);
    expect(byId.a.ring).toBe(0);
    expect(byId.b.ring).toBe(1);
    expect(byId.d.ring).toBe(2);
    expect(edges.length).toBe(3);
    // Selecting another concept re-roots the layout.
    const re = layoutGraph(graph, 400, 300, 'c');
    expect(re.nodes.find(n => n.id === 'c')?.ring).toBe(0);
    expect(re.nodes.find(n => n.id === 'a')?.ring).toBe(1);
  });

  it('scales rects and positions events on a time axis', () => {
    expect(scaleRect({ x0: 10, y0: 20, x1: 30, y1: 60 }, 0.5, 0.25)).toEqual({ x0: 5, y0: 5, x1: 15, y1: 15 });
    expect(scaleRect({ x0: 10, y0: 20, x1: 30, y1: 60 }, 1, 1, 100, 50)).toEqual({ x0: 110, y0: 70, x1: 130, y1: 110 });
    expect(timePosition(500, 1000)).toBe(0.5);
    expect(timePosition(2500, 1000)).toBe(1);
    expect(timePosition(-5, 1000)).toBe(0);
    expect(timelineAxisMs([], 2000)).toBe(2000);
    const events = normalizeSnapshot({ task: { timeline: [{ expectMaxMs: 4000 }, { actualMs: 4500 }] } }).task?.timeline ?? [];
    expect(timelineAxisMs(events)).toBeCloseTo(4950);
  });

  it('describes the ways a goal is reached', () => {
    expect(describePlan({ goal: 'act.open', primitive: 'act.click', p: 0.85 })).toBe('open by click · p 0.85');
    expect(describePlan({ goal: 'act.close', primitive: 'act.key', params: { key: 'esc' }, p: 0.9, scope: 'desktop.menu' })).toBe('close by key (key esc, for menu) · p 0.90');
    expect(describePlan({ goal: 'act.close', primitive: 'act.click', params: { target: 'desktop.window-button.close' }, p: 0.8 })).toBe('close by click (on close) · p 0.80');
    expect(describePlan({ goal: 'act.click', primitive: 'act.click', p: 1 })).toBe('click · p 1.00');
    expect(describePlan({ goal: 'act.open', primitive: 'act.double-click', target: 'desktop.icon', p: 0.55, scope: 'program' })).toBe('open by double-click (on icon, for program) · p 0.55');
  });

  it('formats durations, windows and concept ids', () => {
    expect(fmtMs(250)).toBe('250ms');
    expect(fmtMs(2507)).toBe('2.51s');
    expect(fmtMs(12345)).toBe('12.3s');
    expect(fmtWindow(150, 4000)).toBe('150ms – 4.00s');
    expect(shortConcept('desktop.applications-button')).toBe('applications button');
    expect(shortConcept('exist')).toBe('exist');
    expect(conceptColor('desktop')).toBe('#5fd3a0');
    expect(conceptColor('unknown-kind')).toBe('#b0b8c4');
  });

  it('sorts probers by pixel reads', () => {
    const probers = snapshot.probers;
    const sorted = sortProbersByReads(probers, snapshot.frame?.readsByProber);
    expect(sorted[0].id).toBe('pixel.regions');
  });
});
