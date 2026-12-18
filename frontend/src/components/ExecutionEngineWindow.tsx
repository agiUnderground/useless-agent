import React, { useCallback, useEffect, useRef, useState } from 'react';
import { CONFIG } from '../config';
import ConceptSpacePanel from './ConceptSpacePanel';
import { CSSnapshot, CSEpisodeRecord, CSRect, normalizeState } from '../conceptSpace';

/**
 * The Execution engine tab on its own page: the same panel as in Settings,
 * fed from the backend's state endpoint, so a second screen (or a full
 * screen) can be dedicated to watching what the engine sees and decides.
 * Opened with `?popout=execution-engine&host=<backend host>`.
 */
export default function ExecutionEngineWindow() {
  const params = new URLSearchParams(window.location.search);
  const host = params.get('host') || new URL(CONFIG.BACKEND_URL).hostname;
  const [snapshot, setSnapshot] = useState<CSSnapshot | null>(null);
  const [episodes, setEpisodes] = useState<CSEpisodeRecord[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [follow, setFollow] = useState(true);
  const timer = useRef<number | null>(null);
  const inFlight = useRef(false);

  const load = useCallback(async (signal?: AbortSignal) => {
    if (inFlight.current) return;
    inFlight.current = true;
    try {
      const response = await fetch(CONFIG.getHttpUrl(host, '/concept-space/state'), { signal });
      if (!response.ok) throw new Error(`HTTP ${response.status}`);
      const state = normalizeState(await response.json());
      setSnapshot(prev => (prev && prev.updatedAt >= state.snapshot.updatedAt ? prev : state.snapshot));
      setEpisodes(state.episodes);
      setError(null);
    } catch (e) {
      if ((e as Error)?.name === 'AbortError') return;
      setError((e as Error)?.message ?? 'concept space unavailable');
    } finally {
      inFlight.current = false;
    }
  }, [host]);

  useEffect(() => {
    const controller = new AbortController();
    void load(controller.signal);
    // The page is watched, not edited: a steady refresh keeps it current
    // without a websocket of its own.
    timer.current = window.setInterval(() => void load(), follow ? 1000 : 3000);
    return () => {
      controller.abort();
      if (timer.current) window.clearInterval(timer.current);
    };
  }, [load, follow]);

  const onObserve = useCallback(async (concept?: string) => {
    setBusy(true);
    try {
      const response = await fetch(CONFIG.getHttpUrl(host, `/concept-space/observe${concept ? `?concept=${encodeURIComponent(concept)}` : ''}`), { method: 'POST' });
      const data = await response.json().catch(() => null);
      if (data?.snapshot?.engine) setSnapshot(normalizeState(data).snapshot);
      await load();
    } catch (e) {
      setError((e as Error)?.message ?? 'observe failed');
    } finally {
      setBusy(false);
    }
  }, [host, load]);

  const onTeach = useCallback(async (concept: string, rect: CSRect): Promise<string | null> => {
    try {
      const response = await fetch(CONFIG.getHttpUrl(host, '/concept-space/teach'), {
        method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ concept, rect })
      });
      const text = await response.text();
      if (!response.ok) return text || `HTTP ${response.status}`;
      await load();
      return null;
    } catch (e) {
      return (e as Error)?.message ?? 'teach failed';
    }
  }, [host, load]);

  const onImportExamples = useCallback(async (): Promise<string | null> => {
    try {
      const response = await fetch(CONFIG.getHttpUrl(host, '/concept-space/teach/import'), { method: 'POST' });
      const text = await response.text();
      return response.ok ? null : (text || `HTTP ${response.status}`);
    } catch (e) {
      return (e as Error)?.message ?? 'import failed';
    }
  }, [host]);

  return (
    <div style={{ position: 'fixed', inset: 0, display: 'flex', flexDirection: 'column', background: 'var(--background, #111)', color: 'var(--foreground, #eee)' }}>
      <div style={{ display: 'flex', alignItems: 'center', gap: 12, padding: '6px 12px', borderBottom: '1px solid var(--border, #333)', fontSize: 12, flex: '0 0 auto' }}>
        <span style={{ opacity: 0.7 }}>Execution engine — pop-out</span>
        <span style={{ opacity: error ? 1 : 0.6, color: error ? '#e66' : 'inherit' }}>{error ?? `${episodes.length} episodes`}</span>
        <span style={{ flex: 1 }} />
        <label style={{ display: 'flex', gap: 6, alignItems: 'center', cursor: 'pointer' }}>
          <input type="checkbox" checked={follow} onChange={e => setFollow(e.target.checked)} /> live (1 s)
        </label>
        <button onClick={() => window.close()} style={{ fontSize: 12 }}>close</button>
      </div>
      <div style={{ flex: 1, minHeight: 0, overflow: 'auto' }}>
        <ConceptSpacePanel
          sessionId={host}
          sessionIp={host}
          isOpen
          snapshot={snapshot}
          episodes={episodes}
          error={error}
          busy={busy}
          onObserve={onObserve}
          onTeach={onTeach}
          onImportExamples={onImportExamples}
        />
      </div>
    </div>
  );
}
