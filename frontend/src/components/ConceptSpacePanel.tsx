import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { CONFIG } from '../config';
import {
  CSChainItem,
  CSConceptDetail,
  CSEdge,
  CSEpisode,
  CSEpisodeRecord,
  CSExpectation,
  CSGraph,
  CSInstance,
  CSPlan,
  CSRect,
  CSProber,
  CSSnapshot,
  conceptColor,
  describePlan,
  fmtAge,
  fmtCount,
  fmtMs,
  fmtP,
  fmtRect,
  fmtWindow,
  layoutGraph,
  normalizeGraph,
  PHASE_LABELS,
  scaleRect,
  shortConcept,
  timelineAxisMs,
  timePosition
} from '../conceptSpace';
import './ConceptSpacePanel.css';

interface ConceptSpacePanelProps {
  sessionId?: string | null;
  sessionIp?: string | null;
  isOpen: boolean;
  snapshot: CSSnapshot | null;
  episodes: CSEpisodeRecord[];
  error?: string | null;
  busy: boolean;
  onObserve: (concept?: string) => void;
  /** Stores the pixel pattern of a rect of the last observation as a concept's example. Resolves with an error message or null. */
  onTeach?: (concept: string, rect: CSRect) => Promise<string | null>;
  /** Learns from the labeled examples in the samples directory. Resolves with an error message or null. */
  onImportExamples?: () => Promise<string | null>;
}

// Virtual size of the concept graph (scaled to the column by its viewBox).
const GRAPH_W = 480;
const GRAPH_H = 250;

const STATUS_CLASS: Record<string, string> = {
  satisfied: 'is-ok',
  assumed: 'is-neutral',
  failed: 'is-bad',
  skipped: 'is-muted',
  pending: 'is-muted',
  met: 'is-ok',
  missed: 'is-bad',
  waiting: 'is-waiting',
  completed: 'is-ok',
  broken: 'is-bad',
  canceled: 'is-muted'
};

const Section: React.FC<{ title: string; meta?: React.ReactNode; right?: React.ReactNode; defaultOpen?: boolean; children: React.ReactNode }> = ({ title, meta, right, defaultOpen = true, children }) => (
  <details className="cs-section" open={defaultOpen}>
    <summary>
      <div className="cs-section-title">
        <div className="cs-section-name">{title}</div>
        {meta && <div className="cs-section-meta">{meta}</div>}
      </div>
      {right && <div className="cs-section-right" onClick={e => e.stopPropagation()}>{right}</div>}
    </summary>
    <div className="cs-section-body">{children}</div>
  </details>
);

const ProbBar: React.FC<{ value: number; base?: number; title?: string }> = ({ value, base, title }) => (
  <div className="cs-prob" title={title ?? `${fmtP(value)}`}>
    <div className="cs-prob-track">
      {base != null && Number.isFinite(base) && <div className="cs-prob-base" style={{ width: `${Math.round(Math.max(0, Math.min(1, base)) * 100)}%` }} />}
      <div className="cs-prob-fill" style={{ width: `${Math.round(Math.max(0, Math.min(1, value)) * 100)}%` }} />
    </div>
    <span className="cs-prob-value">{fmtP(value)}</span>
  </div>
);

const ChainView: React.FC<{ chain: CSChainItem[]; compact?: boolean }> = ({ chain, compact }) => (
  <ol className={`cs-chain ${compact ? 'is-compact' : ''}`}>
    {chain.map(item => (
      <li key={`${item.order}:${item.edgeId}`} className={`cs-chain-item ${STATUS_CLASS[item.status] ?? ''}`}>
        <div className="cs-chain-order">{item.order}</div>
        <div className="cs-chain-main">
          <div className="cs-chain-head">
            <span className="cs-chain-relation">{item.relation}</span>
            <span className="cs-chain-concept">{item.conceptName || shortConcept(item.concept)}</span>
            <span className={`cs-tag ${STATUS_CLASS[item.status] ?? ''}`}>{item.status}</span>
            {item.optional && <span className="cs-tag is-muted">optional</span>}
          </div>
          {!compact && (
            <div className="cs-chain-nums">
              <span title="probability the requirement holds">p {fmtP(item.p)}{item.pBase !== item.p ? ` (base ${fmtP(item.pBase)})` : ''}</span>
              <span title="confidence from evidence">conf {fmtP(item.conf)}</span>
              <span title="log-odds contribution" className={item.contribution >= 0 ? 'is-pos' : 'is-neg'}>
                {item.contribution >= 0 ? '+' : ''}{item.contribution.toFixed(2)}
              </span>
              {item.note && <span className="cs-chain-note">{item.note}</span>}
            </div>
          )}
          {!compact && item.evidence && item.evidence.length > 0 && (
            <div className="cs-chain-evidence">
              {item.evidence.map(ev => (
                <span key={ev.id} className="cs-evidence" title={JSON.stringify(ev.details ?? {})}>
                  {ev.prober} · {fmtRect(ev.rect)} · {fmtP(ev.conf)}
                  {ev.details?.text ? ` · "${String(ev.details.text)}"` : ''}
                  {ev.details?.glyphs ? ` · ${String(ev.details.glyphs)} glyphs` : ''}
                  {ev.details?.ncc ? ` · ncc ${Number(ev.details.ncc).toFixed(2)}` : ''}
                </span>
              ))}
            </div>
          )}
        </div>
      </li>
    ))}
  </ol>
);

const ExpectationView: React.FC<{ exp: CSExpectation }> = ({ exp }) => (
  <div className={`cs-expectation ${STATUS_CLASS[exp.status] ?? ''}`}>
    <div className="cs-expectation-head">
      <span className={`cs-tag ${STATUS_CLASS[exp.status] ?? ''}`}>{exp.status}</span>
      <span className="cs-chain-concept">{exp.conceptName || shortConcept(exp.conceptId)}</span>
      <span className="cs-muted">{exp.gone ? 'must have disappeared' : exp.relation ? `${exp.relation.replace('rel.', '')} of the acted instance` : ''}</span>
    </div>
    <div className="cs-expectation-window" title={`expected within ${fmtWindow(exp.minMs, exp.maxMs)}`}>
      <div className="cs-window" style={{ left: `${timePosition(exp.minMs, exp.maxMs) * 100}%`, width: `${Math.max(2, (1 - timePosition(exp.minMs, exp.maxMs)) * 100)}%` }} />
      {exp.actualMs > 0 && <div className="cs-actual" style={{ left: `${timePosition(exp.actualMs, exp.maxMs) * 100}%` }} title={`actual ${fmtMs(exp.actualMs)}`} />}
    </div>
    <div className="cs-chain-nums">
      <span>expected {fmtWindow(exp.minMs, exp.maxMs)}</span>
      <span>actual {exp.actualMs > 0 ? fmtMs(exp.actualMs) : '—'}</span>
      {exp.posterior > 0 && <span>p {fmtP(exp.posterior)}</span>}
      {exp.polls > 0 && <span>{exp.polls} polls</span>}
      {exp.test && <span title="sequential test: samples, hits, log-likelihood ratio">test {exp.test.status} · {exp.test.hits}/{exp.test.n} · LLR {exp.test.llr.toFixed(1)}</span>}
    </div>
  </div>
);

const ConceptSpacePanel: React.FC<ConceptSpacePanelProps> = ({ sessionId, sessionIp, isOpen, snapshot, episodes, error, busy, onObserve, onTeach, onImportExamples }) => {
  // Teaching: pick a concept, drag a box over the observation.
  const [teachConcept, setTeachConcept] = useState('');
  const [teachDrag, setTeachDrag] = useState<CSRect | null>(null);
  const [teachStart, setTeachStart] = useState<{ x: number; y: number } | null>(null);
  const [teachMessage, setTeachMessage] = useState<string | null>(null);
  const [teaching, setTeaching] = useState(false);
  const [selectedConcept, setSelectedConcept] = useState<string | null>(null);
  const [graph, setGraph] = useState<CSGraph | null>(null);
  const [detail, setDetail] = useState<CSConceptDetail | null>(null);
  const [graphError, setGraphError] = useState<string | null>(null);
  // The frame image is preloaded before it replaces the visible one so the
  // panel's layout never collapses and shifts while the engine is running.
  const [shownFrameUrl, setShownFrameUrl] = useState<string | null>(null);

  const targetHost = sessionIp || sessionId || null;
  const frame = snapshot?.frame;
  const frameUrl = useMemo(() => {
    if (!targetHost || !frame || !frame.id) return null;
    return `${CONFIG.getHttpUrl(targetHost, '/concept-space/frame')}?id=${frame.id}`;
  }, [targetHost, frame?.id]);

  useEffect(() => {
    if (!frameUrl) return;
    let cancelled = false;
    const image = new Image();
    image.onload = () => {
      if (!cancelled) setShownFrameUrl(frameUrl);
    };
    image.onerror = () => {
      // Ignore transient frame fetch errors without blocking future updates.
    };
    image.src = frameUrl;
    return () => {
      cancelled = true;
      image.onload = null;
      image.onerror = null;
      image.src = '';
    };
  }, [frameUrl]);

  // Reset per-session state when the session changes.
  useEffect(() => {
    setSelectedConcept(null);
    setGraph(null);
    setDetail(null);
    setShownFrameUrl(null);
    setTeachConcept('');
    setTeachDrag(null);
    setTeachMessage(null);
  }, [sessionId, sessionIp]);

  // After a task failed because nothing on screen was known to be its
  // target, teaching that target is the next step: preselect it and say so.
  const unknownRepresentative = useMemo(() => {
    const t = snapshot?.task;
    if (!t || t.outcome !== 'broken' || !t.target?.conceptId) return false;
    return /known to be the|open it once yourself/i.test(t.summary ?? '');
  }, [snapshot?.task]);
  useEffect(() => {
    if (unknownRepresentative && snapshot?.task?.target?.conceptId) {
      setTeachConcept(snapshot.task.target.conceptId);
      setTeachMessage(null);
    }
  }, [unknownRepresentative, snapshot?.task?.target?.conceptId]);

  // Concepts that can be taught: the things a request can be about.
  const teachable = useMemo(() => {
    const fromGraph = (graph?.nodes ?? []).filter(n => n.taskable).map(n => ({ id: n.id, name: n.name }));
    if (fromGraph.length > 0) return fromGraph;
    // Before the graph is loaded: the concepts the snapshot names.
    const seen = new Map<string, string>();
    const add = (id?: string, name?: string) => { if (id && !seen.has(id)) seen.set(id, name || shortConcept(id)); };
    add(snapshot?.task?.target?.conceptId, snapshot?.task?.target?.conceptName);
    (snapshot?.onScreen ?? []).forEach(i => add(i.concept, i.conceptName));
    return [...seen].map(([id, name]) => ({ id, name }));
  }, [graph, snapshot]);
  useEffect(() => {
    if (!teachConcept && teachable.length > 0) setTeachConcept(teachable[0].id);
  }, [teachable, teachConcept]);

  // Pointer position in frame coordinates (the overlay's viewBox is the frame).
  const framePoint = (e: React.PointerEvent): { x: number; y: number } | null => {
    const svg = e.currentTarget as SVGSVGElement;
    if (!frame) return null;
    const box = svg.getBoundingClientRect();
    if (box.width === 0 || box.height === 0) return null;
    return {
      x: Math.round(((e.clientX - box.left) / box.width) * frame.width),
      y: Math.round(((e.clientY - box.top) / box.height) * frame.height)
    };
  };
  const onTeachPointerDown = (e: React.PointerEvent) => {
    if (!onTeach || !teachConcept) return;
    const p = framePoint(e);
    if (!p) return;
    e.currentTarget.setPointerCapture(e.pointerId);
    setTeachStart(p);
    setTeachDrag({ x0: p.x, y0: p.y, x1: p.x, y1: p.y });
    setTeachMessage(null);
  };
  const onTeachPointerMove = (e: React.PointerEvent) => {
    if (!teachStart) return;
    const p = framePoint(e);
    if (!p) return;
    setTeachDrag(d => d ? { x0: d.x0, y0: d.y0, x1: p.x, y1: p.y } : d);
  };
  const onTeachPointerUp = async () => {
    const start = teachStart;
    const d = teachDrag;
    setTeachStart(null);
    setTeachDrag(null);
    if (!start || !d || !onTeach || !teachConcept) return;
    const rect: CSRect = { x0: Math.min(d.x0, d.x1), y0: Math.min(d.y0, d.y1), x1: Math.max(d.x0, d.x1), y1: Math.max(d.y0, d.y1) };
    if (rect.x1 - rect.x0 < 4 || rect.y1 - rect.y0 < 4) return;
    setTeaching(true);
    const err = await onTeach(teachConcept, rect);
    setTeaching(false);
    const name = teachable.find(t => t.id === teachConcept)?.name ?? teachConcept;
    setTeachMessage(err ? err : `Taught: this is the ${name} (${rect.x1 - rect.x0}×${rect.y1 - rect.y0} px). It is now recognized by its pixels.`);
  };

  const rootConcept = selectedConcept ?? snapshot?.task?.target?.conceptId ?? null;

  // Fetch the concept neighborhood + state with proper abort cleanup so
  // rapid phase changes or session switches never stack overlapping fetches.
  const loadGraph = useCallback(async (signal: AbortSignal) => {
    if (!targetHost) return;
    try {
      const res = await fetch(`${CONFIG.getHttpUrl(targetHost, '/concept-space/graph')}?concept=${encodeURIComponent(rootConcept ?? '')}&depth=2`, { signal });
      if (!res.ok) throw new Error(`graph fetch failed: ${res.status}`);
      const data = normalizeGraph(await res.json());
      if (signal.aborted) return;
      setGraph(data.graph);
      setDetail(data.detail ?? null);
      setGraphError(null);
    } catch (err) {
      if (signal.aborted || (err as Error)?.name === 'AbortError') return;
      setGraphError((err as Error)?.message ?? 'graph unavailable');
    }
  }, [targetHost, rootConcept]);

  useEffect(() => {
    if (!isOpen) return;
    const controller = new AbortController();
    void loadGraph(controller.signal);
    return () => controller.abort();
  }, [isOpen, loadGraph, snapshot?.task?.outcome]);

  // The graph is laid out once in a fixed virtual box; the SVG viewBox
  // scales it to the column width, so no size observation (and no layout
  // feedback loop) is needed.
  const layout = useMemo(() => graph ? layoutGraph(graph, GRAPH_W, GRAPH_H, selectedConcept) : null, [graph, selectedConcept]);

  const onScreen = snapshot?.onScreen ?? [];
  const task = snapshot?.task;
  const chain = task?.chain ?? [];
  const instances = task?.instances ?? [];
  const probers = snapshot?.probers ?? [];
  const beliefs = snapshot?.beliefs ?? [];
  const entropy = snapshot?.entropy;
  const timeline = task?.timeline ?? [];
  const axisMax = timelineAxisMs(timeline, Math.max(3000, task?.expectations?.[0]?.maxMs ?? 3000));

  const conceptKind = useMemo(() => {
    const m = new Map<string, string>();
    graph?.nodes.forEach(n => m.set(n.id, n.kind));
    return m;
  }, [graph]);

  // The overlay is drawn in frame coordinates (viewBox = frame size), so no
  // measured scaling is needed either.
  const overlayRects = useMemo(() => onScreen.map(inst => ({ inst, rect: inst.rect })), [onScreen]);
  const entropyCells = useMemo(() => (entropy ? entropy.cells.map(c => ({ cell: c, rect: c.rect })) : []), [entropy]);

  // Reset per-session state when the session changes.
  useEffect(() => {
    setSelectedConcept(null);
    setGraph(null);
    setDetail(null);
  }, [sessionId, sessionIp]);

  if (!sessionId && !sessionIp) {
    return <div className="execution-empty">NO SESSION SELECTED</div>;
  }

  return (
    <div className="cs-root">
      <div className="cs-header">
        <div>
          <div className="cs-title">{snapshot?.engine.fullName ?? 'Probabilistic concept space'} <span className="cs-muted">v{snapshot?.engine.version ?? '1'}</span></div>
          <div className="cs-subtitle">
            <span>env <b>{snapshot?.env || '—'}</b></span>
            <span>phase <b className={snapshot?.phase && snapshot.phase !== 'idle' && snapshot.phase !== 'done' ? 'is-live' : ''}>{PHASE_LABELS[snapshot?.phase ?? 'idle'] ?? snapshot?.phase}</b></span>
            <span>{snapshot ? `${snapshot.concepts} concepts` : ''}</span>
            <span>{snapshot ? `${snapshot.edges} relations` : ''}</span>
            <span>{snapshot ? `${probers.length} probers` : ''}</span>
            <span>{snapshot ? `${snapshot.prototypes ?? 0} pixel patterns` : ''}</span>
            <span>identify ≥ {fmtP(snapshot?.thresholds.identify ?? 0.65)}</span>
            <span>hard ≥ {fmtP(snapshot?.thresholds.hard ?? 0.5)}</span>
          </div>
        </div>
        <button type="button" className="cs-btn" disabled={busy || !targetHost} onClick={() => onObserve()} title="Capture the screen once and recognize every salient concept (no action)">
          {busy ? 'OBSERVING…' : 'OBSERVE NOW'}
        </button>
      </div>
      {(error || graphError) && <div className="cs-error">{error || graphError}</div>}

      <div className="cs-columns">
        <div className="cs-col">
          {/* ---- Task ------------------------------------------------------ */}
          <Section title="Task" meta={task ? `${task.request} · ${PHASE_LABELS[task.phase] ?? task.phase}` : 'no task yet for this session'} defaultOpen>
            {task?.target ? (
              <>
                <div className="cs-resolution">
                  <div className="cs-res-step"><div className="cs-label">request</div><div className="cs-request">{task.request}</div></div>
                  <div className="cs-res-arrow">→</div>
                  <div className="cs-res-step"><div className="cs-label">object</div><div className="cs-res-value">{task.target.conceptName}</div><div className="cs-muted">{task.target.conceptId}</div></div>
                  <div className="cs-res-arrow">→</div>
                  <div className="cs-res-step"><div className="cs-label">goal</div><div className="cs-res-value">{task.target.actionName}</div><div className="cs-muted">{task.target.actionId}</div></div>
                  <div className="cs-res-step"><div className="cs-label">resolved by</div><div className="cs-res-value">{task.target.by}</div><div className="cs-muted">p {fmtP(task.target.confidence)}</div></div>
                  {task.target.actOn && task.target.actOn !== task.target.conceptId && (
                    <div className="cs-res-step"><div className="cs-label">done on</div><div className="cs-res-value">{detail?.concept?.id === task.target.actOn ? detail.concept.name : shortConcept(task.target.actOn)}</div><div className="cs-muted">{task.target.conceptName} is what should appear</div></div>
                  )}
                  {task.target.params?.key != null && (
                    <div className="cs-res-step"><div className="cs-label">key</div><div className="cs-res-value">{[...(Array.isArray(task.target.params.mods) ? (task.target.params.mods as string[]) : []), String(task.target.params.key)].join('+')}</div></div>
                  )}
                  {task.target.params?.text != null && (
                    <div className="cs-res-step"><div className="cs-label">text</div><div className="cs-res-value">“{String(task.target.params.text)}”</div></div>
                  )}
                  {task.target.params?.name != null && (
                    <div className="cs-res-step"><div className="cs-label">name</div><div className="cs-res-value">{String(task.target.params.name)}</div></div>
                  )}
                  {task.target.params?.count != null && (
                    <div className="cs-res-step"><div className="cs-label">count</div><div className="cs-res-value">{String(task.target.params.count)}</div></div>
                  )}
                  {task.target.params?.query != null && (
                    <div className="cs-res-step"><div className="cs-label">query</div><div className="cs-res-value">“{String(task.target.params.query)}”</div></div>
                  )}
                  {task.target.params?.path != null && (
                    <div className="cs-res-step"><div className="cs-label">path</div><div className="cs-res-value">{String(task.target.params.path)}</div></div>
                  )}
                </div>
                {task.plans && task.plans.length > 0 && (
                  <div className="cs-plans">
                    <div className="cs-label">ways to reach the goal (from the concept graph, most probable first)</div>
                    {task.plans.map((pl: CSPlan, i) => <div key={`${pl.goal}:${pl.primitive}:${pl.scope ?? ''}:${i}`} className="cs-plan">{describePlan(pl)}{pl.requires ? <span className="cs-muted"> — needs {shortConcept(pl.requires)} on screen</span> : null}</div>)}
                  </div>
                )}
                {task.target.tokens && task.target.tokens.length > 0 && (
                  <div className="cs-tokens">{task.target.tokens.map((t, i) => <span key={`${t}:${i}`} className="cs-token">{t}</span>)}</div>
                )}
              </>
            ) : (
              <div className="cs-muted">Send a task with the Concept space engine selected, e.g. “open applications menu”. The request is tokenized locally into an object concept and a goal (action); no LLM is needed.</div>
            )}
            {task && task.outcome && <div className={`cs-outcome ${STATUS_CLASS[task.outcome] ?? ''}`}>{task.outcome}: {task.summary}</div>}
            {unknownRepresentative && (
              <div className="cs-teach-cta">
                Nothing on screen is known to be the <b>{task?.target?.conceptName}</b> yet. Either drag a box around it on the observation below (“this is a → {task?.target?.conceptName}” is preselected), or open it once yourself — the engine is watching for two minutes and will learn which one it is.
              </div>
            )}
            {task?.attempts && task.attempts.length > 0 && (
              <div className="cs-attempts">
                <div className="cs-label">attempts (successful and failed branches are kept)</div>
                {task.attempts.map(a => (
                  <details key={a.index} className={`cs-attempt ${STATUS_CLASS[a.outcome] ?? ''}`}>
                    <summary>
                      <span className={`cs-tag ${STATUS_CLASS[a.outcome] ?? ''}`}>{a.outcome}</span>
                      <span>#{a.index} · {fmtRect(a.rect)}</span>
                      <span>p {fmtP(a.posterior)}</span>
                      <span>{a.actionId}</span>
                      {a.latencyMs ? <span>confirmed after {fmtMs(a.latencyMs)}</span> : null}
                      {a.note && <span className="cs-muted">{a.note}</span>}
                    </summary>
                    {a.chain && a.chain.length > 0 && <ChainView chain={a.chain} />}
                  </details>
                ))}
              </div>
            )}
            {task?.expectations && task.expectations.length > 0 && (
              <div className="cs-expectations">
                <div className="cs-label">expected consequences over time</div>
                {task.expectations.map((e, i) => <ExpectationView key={`${e.conceptId}:${i}`} exp={e} />)}
              </div>
            )}
            {task && task.llmRequests > 0 && <div className="cs-muted">{task.llmRequests} LLM request(s): the local tokenizer could not map the request, so the model chose the concept and goal once.</div>}
            {task?.plans && task.plans.some(pl => pl.requires) && (
              <div className="cs-muted">Ways marked with a requirement need that concept on screen; ways marked "on …" act on something that represents the target (an icon or a launcher known by its pixel pattern).</div>
            )}
          </Section>

          {/* ---- Concepts on screen --------------------------------------- */}
          <Section title="Concepts existing on screen now" meta={`${onScreen.filter(i => i.identified).length} identified · ${onScreen.length} candidates`}>
            {onScreen.length === 0 ? <div className="cs-muted">Nothing recognized yet. Use “Observe now” or run a task.</div> : (
              <table className="cs-table">
                <thead><tr><th>concept</th><th>p</th><th>where</th><th>exists since</th><th>confirmed</th></tr></thead>
                <tbody>
                  {onScreen.map(inst => (
                    <tr key={`${inst.id}:${inst.concept}`} className={inst.identified ? '' : 'is-muted'} onClick={() => setSelectedConcept(inst.concept)}>
                      <td><span className="cs-dot" style={{ background: conceptColor(conceptKind.get(inst.concept)) }} /> {inst.conceptName}</td>
                      <td><ProbBar value={inst.posterior} base={inst.prior} /></td>
                      <td className="cs-num">{fmtRect(inst.rect)}</td>
                      <td className="cs-num">{inst.firstSeen ? `${fmtAge(inst.firstSeen)} ago` : '—'}</td>
                      <td className="cs-num">{inst.confirmations > 0 ? `${inst.confirmations}×` : '—'}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            )}
            {instances.length > 1 && (
              <div className="cs-candidates">
                <div className="cs-label">all candidates for the target ({instances.length})</div>
                {instances.map(inst => (
                  <div key={inst.id} className={`cs-candidate ${inst.identified ? 'is-identified' : ''} ${inst.rejected ? 'is-rejected' : ''}`}>
                    <span>{inst.id}</span><span className="cs-num">{fmtRect(inst.rect)}</span>
                    <ProbBar value={inst.posterior} base={inst.prior} />
                    <span className={`cs-tag ${inst.identified ? 'is-ok' : inst.rejected ? 'is-bad' : 'is-muted'}`}>{inst.identified ? 'identified' : inst.rejected ? 'rejected' : 'below threshold'}</span>
                    {inst.rejectReason && <span className="cs-muted">{inst.rejectReason}</span>}
                  </div>
                ))}
              </div>
            )}
          </Section>

          {/* ---- Expected concepts / chain -------------------------------- */}
          <Section title="Expected concepts and the recognition chain" meta={task?.target ? `target: ${task.target.conceptName} · ordered by probability, hard requirements first` : 'no target'}>
            {chain.length === 0 ? <div className="cs-muted">The chain appears once a target concept is recognized: each requirement with its probability, whether it is hard or optional, the evidence that confirmed it and its contribution to the final probability.</div> : (
              <>
                <div className="cs-chain-summary">
                  <span>best candidate <b>{instances[0] ? fmtRect(instances[0].rect) : '—'}</b></span>
                  <span>prior {fmtP(instances[0]?.prior ?? 0)}</span>
                  <span>log-odds {(instances[0]?.logOdds ?? 0).toFixed(2)}</span>
                  <span>posterior <b>{fmtP(instances[0]?.posterior ?? 0)}</b></span>
                  <span className={`cs-tag ${instances[0]?.identified ? 'is-ok' : 'is-bad'}`}>{instances[0]?.identified ? 'identified' : instances[0]?.rejectReason || 'not identified'}</span>
                </div>
                <ChainView chain={chain} />
              </>
            )}
          </Section>

          {/* ---- Timeline -------------------------------------------------- */}
          <Section title="Timeline and time expectations" meta={`${timeline.length} events`} defaultOpen={false}>
            {timeline.length === 0 ? <div className="cs-muted">No events yet.</div> : (
              <div className="cs-timeline">
                {timeline.map(e => (
                  <div key={e.seq} className={`cs-tl-row cs-tl-${e.type}`}>
                    <span className="cs-tl-time">{fmtMs(e.offsetMs)}</span>
                    <span className={`cs-tl-type ${e.type}`}>{e.type}</span>
                    <span className="cs-tl-concept">{e.concept ? shortConcept(e.concept) : ''}</span>
                    {e.expectMaxMs ? (
                      <span className="cs-tl-window" title={`expected within ${fmtWindow(e.expectMinMs ?? 0, e.expectMaxMs)}`}>
                        <span className="cs-window" style={{ left: `${timePosition(e.expectMinMs ?? 0, axisMax) * 100}%`, width: `${Math.max(1, (timePosition(e.expectMaxMs, axisMax) - timePosition(e.expectMinMs ?? 0, axisMax)) * 100)}%` }} />
                        {e.actualMs != null && <span className="cs-actual" style={{ left: `${timePosition(e.actualMs, axisMax) * 100}%` }} />}
                      </span>
                    ) : <span className="cs-tl-window" />}
                    <span className="cs-tl-note">{e.note}</span>
                  </div>
                ))}
              </div>
            )}
          </Section>
        </div>

        <div className="cs-col">
          {/* ---- Frame ----------------------------------------------------- */}
          <Section title="Last observation" meta={frame ? `${frame.width}×${frame.height} · ${fmtCount(frame.pixelsProbed)} of ${fmtCount(frame.pixelsTotal)} px probed (${(frame.probedShare * 100).toFixed(2)}%) · entropy ${frame.entropy.toFixed(3)} · ${frame.evidence} evidence` : 'no frame yet'}>
            <div className="cs-frame">
              {shownFrameUrl ? (
                <img src={shownFrameUrl} alt="Observed screen" />
              ) : <div className="cs-muted">no frame</div>}
              {frame && (
                <svg
                  className={`cs-overlay ${onTeach && teachConcept ? 'is-teachable' : ''}`}
                  viewBox={`0 0 ${frame.width} ${frame.height}`}
                  preserveAspectRatio="none"
                  onPointerDown={onTeachPointerDown}
                  onPointerMove={onTeachPointerMove}
                  onPointerUp={onTeachPointerUp}
                  onPointerCancel={() => { setTeachStart(null); setTeachDrag(null); }}
                >
                  {entropyCells.map(({ cell, rect }) => (
                    <rect key={cell.index} x={rect.x0} y={rect.y0} width={Math.max(1, rect.x1 - rect.x0)} height={Math.max(1, rect.y1 - rect.y0)}
                      className={`cs-entropy-cell ${cell.spike ? 'is-spike' : ''}`} opacity={Math.min(0.75, 0.08 + cell.changed)} />
                  ))}
                  {teachDrag && (
                    <rect className="cs-teach-box" x={Math.min(teachDrag.x0, teachDrag.x1)} y={Math.min(teachDrag.y0, teachDrag.y1)} width={Math.abs(teachDrag.x1 - teachDrag.x0)} height={Math.abs(teachDrag.y1 - teachDrag.y0)} />
                  )}
                  {overlayRects.map(({ inst, rect }) => (
                    <g key={`${inst.id}:${inst.concept}`} className={`cs-box ${inst.identified ? 'is-identified' : ''}`} onClick={() => setSelectedConcept(inst.concept)}>
                      <rect x={rect.x0} y={rect.y0} width={Math.max(1, rect.x1 - rect.x0)} height={Math.max(1, rect.y1 - rect.y0)} style={{ stroke: conceptColor(conceptKind.get(inst.concept)) }} />
                      <text x={rect.x0 + 3} y={Math.max(10, rect.y0 - 3)} style={{ fill: conceptColor(conceptKind.get(inst.concept)) }}>{inst.conceptName} {fmtP(inst.posterior)}</text>
                    </g>
                  ))}
                </svg>
              )}
            </div>
            {entropy && (
              <div className="cs-entropy">
                <span>sentinel grid {entropy.cells.length ? `${Math.sqrt(entropy.cells.length * (16 / 9)) | 0}×${Math.sqrt(entropy.cells.length * (9 / 16)) | 0}` : ''}</span>
                <span>mean {entropy.mean.toFixed(3)}</span>
                <span>max {entropy.max.toFixed(3)}</span>
                <span>{entropy.spikes} spike{entropy.spikes === 1 ? '' : 's'}</span>
                <span>interval {fmtMs(entropy.interval / 1e6)} → {fmtMs(entropy.next / 1e6)}</span>
                <span>{fmtCount(entropy.pixels)} px sampled</span>
              </div>
            )}
            {onTeach && (
              <div className="cs-teach">
                <div className="cs-label">teach a pixel pattern — the engine learns a concept from an example</div>
                <div className="cs-teach-row">
                  <span>this is a</span>
                  <select className="cs-select" value={teachConcept} onChange={e => setTeachConcept(e.target.value)} aria-label="Concept to teach">
                    {teachable.map(t => <option key={t.id} value={t.id}>{t.name}</option>)}
                  </select>
                  <span>— drag a box around it on the observation{teaching ? '…' : ''}</span>
                  {onImportExamples && <button type="button" className="cs-btn" onClick={async () => { const err = await onImportExamples(); setTeachMessage(err ?? 'Learned from the examples in the samples directory.'); }}>LEARN FROM EXAMPLES</button>}
                </div>
                {teachMessage && <div className={`cs-teach-message ${/^(Taught|Learned|No new)/.test(teachMessage) ? 'is-ok' : 'is-bad'}`}>{teachMessage}</div>}
              </div>
            )}
            <div className="cs-reads">
              {frame?.readsByProber && Object.entries(frame.readsByProber).sort((a, b) => b[1] - a[1]).map(([id, n]) => (
                <span key={id} className="cs-read"><span className="cs-muted">{id}</span> {fmtCount(n)} px</span>
              ))}
            </div>
            {snapshot?.foci && snapshot.foci.length > 0 && (
              <div className="cs-entropy">{snapshot.foci.map(f => <span key={f.name}>watch {f.name} every {fmtMs(f.interval / 1e6)} at {fmtRect(f.rect)}</span>)}</div>
            )}
          </Section>

          {/* ---- Probers --------------------------------------------------- */}
          <Section title="Probers" meta={`${probers.length} pixel mechanisms · runtime hits and benchmark scores`}>
            <table className="cs-table cs-table-probers">
              <thead><tr><th>prober</th><th>px read</th><th>runs</th><th>latency</th><th>runtime</th><th>benchmark</th></tr></thead>
              <tbody>
                {probers.map(p => (
                  <tr key={p.id} title={p.description}>
                    <td><div className="cs-prober-id">{p.id} <span className="cs-kind">{p.kind}</span></div><div className="cs-muted cs-desc">{p.description}</div></td>
                    <td className="cs-num">{frame?.readsByProber?.[p.id] != null ? fmtCount(frame.readsByProber[p.id]) : '—'}</td>
                    <td className="cs-num">{p.runs}</td>
                    <td className="cs-num">{p.avgLatencyMs ? `${p.avgLatencyMs.toFixed(1)}ms` : '—'}</td>
                    <td className="cs-num">{p.runtime ? `${p.runtime.tp}✓ ${p.runtime.fp}✗ F1 ${p.runtime.f1.toFixed(2)}` : '—'}</td>
                    <td className="cs-num">{p.benchmark ? `P ${p.benchmark.precision.toFixed(2)} R ${p.benchmark.recall.toFixed(2)} F1 ${p.benchmark.f1.toFixed(2)}` : '—'}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </Section>

          {/* ---- Beliefs --------------------------------------------------- */}
          <Section title="Fluid configuration" meta={`${beliefs.length} learned probabilities and environment statistics`}>
            {beliefs.length === 0 ? <div className="cs-muted">Probabilities shift with every observation and outcome (panel positions, common shapes, which evidence led to success). Nothing learned yet in this environment.</div> : (
              <table className="cs-table">
                <thead><tr><th>belief</th><th>base → effective</th><th>outcomes</th></tr></thead>
                <tbody>
                  {beliefs.slice(0, 24).map(b => (
                    <tr key={b.key}>
                      <td>
                        {b.kind === 'edge' ? (
                          <span className="cs-clickable" onClick={() => setSelectedConcept(b.from ?? null)}>{b.fromName || shortConcept(b.from ?? '')} <span className="cs-muted">{b.relation}</span> {b.toName || shortConcept(b.to ?? '')}</span>
                        ) : (
                          <span className="cs-clickable" onClick={() => setSelectedConcept(b.from ?? null)}>{b.fromName || b.toName || shortConcept(b.from || b.to || b.key)}{b.from && b.to ? <span className="cs-muted"> {b.relation} {b.toName || shortConcept(b.to)}</span> : null}{!b.from && !b.to ? <span className="cs-muted"> {b.key}</span> : null}</span>
                        )}
                      </td>
                      <td><ProbBar value={b.p} base={b.pBase || undefined} /></td>
                      <td className="cs-num">{b.successes != null ? `${b.successes}✓ ${b.failures ?? 0}✗` : 'observed'}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            )}
          </Section>

          {/* ---- Connections ------------------------------------------------- */}
          <Section title="Connections between concepts" meta={rootConcept ? `around ${shortConcept(rootConcept)} · click a concept to inspect it` : 'neighborhood of the target'}>
            <svg className="cs-graph" viewBox={`0 0 ${GRAPH_W} ${GRAPH_H}`} preserveAspectRatio="xMidYMid meet" role="img" aria-label="Concept graph">
              {layout && (
                <>
                  {layout.edges.map(e => (
                    <g key={e.edge.id} className={`cs-gedge ${e.edge.pEffective >= 0.7 ? 'is-strong' : e.edge.pEffective >= 0.3 ? 'is-mid' : 'is-weak'}`} onClick={() => setSelectedConcept(e.edge.from)}>
                      <line x1={e.x1} y1={e.y1} x2={e.x2} y2={e.y2} />
                      <text x={e.mx} y={e.my - 2}>{e.edge.relation} {fmtP(e.edge.pEffective)}</text>
                    </g>
                  ))}
                  {layout.nodes.map(n => (
                    <g key={n.id} className={`cs-gnode ${n.id === rootConcept ? 'is-root' : ''}`} transform={`translate(${n.x},${n.y})`} onClick={() => setSelectedConcept(n.id)}>
                      <circle r={n.id === rootConcept ? 13 : 8} style={{ fill: conceptColor(n.concept.kind) }} />
                      <text y={n.id === rootConcept ? 26 : 19}>{n.concept.name}</text>
                    </g>
                  ))}
                </>
              )}
            </svg>
          </Section>

          {/* ---- Concept state ---------------------------------------------- */}
          <Section title="Concept state" meta={detail ? `${detail.concept.name} (${detail.concept.kind})` : rootConcept ? shortConcept(rootConcept) : 'select a concept in the graph or tables'}>
            {detail ? (
              <div className="cs-detail">
                <div className="cs-detail-head">
                  <span className="cs-dot" style={{ background: conceptColor(detail.concept.kind) }} />
                  <b>{detail.concept.name}</b> <span className="cs-muted">{detail.concept.id}</span>
                  <span className="cs-kind">{detail.concept.kind}</span>
                  {detail.concept.salient && <span className="cs-kind">salient</span>}
                  {detail.concept.taskable && <span className="cs-kind">taskable</span>}
                </div>
                <div className="cs-detail-desc">{detail.concept.description}</div>
                <div className="cs-chain-nums">
                  <span>prior {fmtP(detail.concept.prior)}</span>
                  <span>false-positive rate {fmtP(detail.concept.falsePositive)}</span>
                  {detail.concept.probers && detail.concept.probers.length > 0 && <span>probers {detail.concept.probers.join(', ')}</span>}
                  {detail.anchors.length > 0 && <span>instances proposed by {detail.anchors.map(shortConcept).join(', ')}</span>}
                  {detail.concept.aliases && detail.concept.aliases.length > 0 && <span>aliases: {detail.concept.aliases.join(', ')}</span>}
                </div>
                {detail.requirements.length > 0 && (
                  <>
                    <div className="cs-label">requirements (probability chain)</div>
                    <ul className="cs-edges">
                      {detail.requirements.map(e => (
                        <li key={`req:${e.id}`}>
                          <span className="cs-muted">{e.relation}</span> <span className="cs-clickable" onClick={() => setSelectedConcept(e.to)}>{shortConcept(e.to)}</span>
                          <ProbBar value={e.pEffective} base={e.p} />
                          {e.optional ? <span className="cs-tag is-muted">optional</span> : <span className="cs-tag is-hard">hard</span>}
                          {(e.successes != null || e.failures != null) && <span className="cs-muted">{e.successes ?? 0}✓ {e.failures ?? 0}✗</span>}
                        </li>
                      ))}
                    </ul>
                  </>
                )}
                <EdgeList label="outgoing relations" edges={detail.out} pick={setSelectedConcept} dir="to" />
                <EdgeList label="incoming relations" edges={detail.in} pick={setSelectedConcept} dir="from" />
                {detail.instances.length > 0 && (
                  <>
                    <div className="cs-label">instances on screen</div>
                    {detail.instances.map(inst => (
                      <div key={inst.id} className="cs-candidate">
                        <span className="cs-num">{fmtRect(inst.rect)}</span>
                        <ProbBar value={inst.posterior} base={inst.prior} />
                        <span className={`cs-tag ${inst.identified ? 'is-ok' : 'is-muted'}`}>{inst.identified ? 'identified' : 'candidate'}</span>
                        {inst.anchor && <span className="cs-muted">{inst.anchor.prober} · {fmtP(inst.anchor.conf)}</span>}
                      </div>
                    ))}
                  </>
                )}
              </div>
            ) : (
              <div className="cs-muted">Full state of the selected concept: description, kind, prior, false-positive rate, its relations with seeded and learned probabilities, hard/optional requirements and its current instances.</div>
            )}
          </Section>

          {/* ---- Working Concept Memory & World Timeline -------------------- */}
          <Section
            title="Concept memory & timeline"
            meta={snapshot?.memory ? `${snapshot.memory.entities.filter(e => e.state === 'present').length} present · ${snapshot.memory.facts.length} facts · ${snapshot.memory.timeline.length} events` : 'empty'}
            defaultOpen={false}
          >
            {!snapshot?.memory || (snapshot.memory.entities.length === 0 && snapshot.memory.facts.length === 0 && snapshot.memory.timeline.length === 0) ? (
              <div className="cs-muted">Tracked symbolic concepts, session facts (installed apps, opened programs, created folders, search results), and causally-linked screen transitions appear here without storing full images.</div>
            ) : (
              <>
                {snapshot.memory.entities.length > 0 && (
                  <>
                    <div className="cs-label">tracked concepts ({snapshot.memory.entities.length})</div>
                    <table className="cs-table">
                      <thead><tr><th>state</th><th>concept</th><th>bounds</th><th>seen</th></tr></thead>
                      <tbody>
                        {snapshot.memory.entities.slice(0, 12).map(ent => (
                          <tr key={ent.id}>
                            <td><span className={`cs-tag ${ent.state === 'present' ? 'is-ok' : 'is-muted'}`}>{ent.state}</span></td>
                            <td className="cs-clickable" onClick={() => setSelectedConcept(ent.conceptId)}>{ent.conceptName}</td>
                            <td className="cs-num">{fmtRect(ent.rect)}</td>
                            <td className="cs-num">{ent.seenCount}×</td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  </>
                )}
                {snapshot.memory.facts.length > 0 && (
                  <>
                    <div className="cs-label">session facts ({snapshot.memory.facts.length})</div>
                    <ul className="cs-edges">
                      {snapshot.memory.facts.slice(0, 12).map(f => (
                        <li key={f.key}>
                          <b>{f.key}</b> <span className="cs-muted">=</span> <span>{Array.isArray(f.value) ? `${f.value.length} item(s)` : String(f.value)}</span>
                          <span className="cs-muted"> ({f.source})</span>
                        </li>
                      ))}
                    </ul>
                  </>
                )}
                {snapshot.memory.timeline.length > 0 && (
                  <>
                    <div className="cs-label">world timeline (latest {Math.min(16, snapshot.memory.timeline.length)})</div>
                    <ul className="cs-edges">
                      {snapshot.memory.timeline.slice(-16).reverse().map(ev => (
                        <li key={ev.seq}>
                          <span className="cs-muted">#{ev.seq}</span>{' '}
                          <span className={`cs-tag ${ev.kind === 'goal-met' || ev.kind === 'appeared' ? 'is-ok' : ev.kind === 'goal-missed' ? 'is-bad' : 'is-muted'}`}>{ev.kind}</span>{' '}
                          <span>{ev.summary}</span>
                          {ev.causeSeq ? <span className="cs-muted"> ← #{ev.causeSeq}</span> : null}
                        </li>
                      ))}
                    </ul>
                  </>
                )}
              </>
            )}
          </Section>

          {/* ---- History ---------------------------------------------------- */}
          <Section title="Episode history" meta={`${episodes.length} recorded runs`} defaultOpen={false}>
            {episodes.length === 0 ? <div className="cs-muted">Every run (request → recognized concept → actions → outcome) is recorded and reused for learning.</div> : (
              <table className="cs-table">
                <thead><tr><th>status</th><th>target</th><th>action</th><th>tries</th><th>duration</th></tr></thead>
                <tbody>
                  {episodes.slice(0, 12).map(e => (
                    <tr key={e.id} className={STATUS_CLASS[e.status] ?? ''}>
                      <td><span className={`cs-tag ${STATUS_CLASS[e.status] ?? ''}`}>{e.status}</span></td>
                      <td className="cs-clickable" onClick={() => setSelectedConcept(e.target)}>{shortConcept(e.target)}</td>
                      <td>{e.action.replace('act.', '')}</td>
                      <td className="cs-num">{e.attempts}</td>
                      <td className="cs-num">{fmtMs(e.duration / 1e6)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            )}
          </Section>
        </div>
      </div>
    </div>
  );
};

const EdgeList: React.FC<{ label: string; edges: CSEdge[]; pick: (id: string) => void; dir: 'to' | 'from' }> = ({ label, edges, pick, dir }) =>
  edges.length === 0 ? null : (
    <>
      <div className="cs-label">{label}</div>
      <ul className="cs-edges">
        {edges.map(e => (
          <li key={`${dir}:${e.id}`}>
            <span className="cs-muted">{e.relation}</span> <span className="cs-clickable" onClick={() => pick(dir === 'to' ? e.to : e.from)}>{shortConcept(dir === 'to' ? e.to : e.from)}</span>
            <ProbBar value={e.pEffective} base={e.p} />
            {e.optional ? <span className="cs-tag is-muted">optional</span> : null}
            {(e.successes != null || e.failures != null) && <span className="cs-muted">{e.successes ?? 0}✓ {e.failures ?? 0}✗</span>}
          </li>
        ))}
      </ul>
    </>
  );

export default ConceptSpacePanel;
