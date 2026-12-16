import React, { useState, useEffect, useRef, useCallback } from 'react';
import './App.css';
import './Shell.css';
import { CONFIG } from './config';
import {
  api,
  AuthData,
  WorkspaceData,
  InventoryServer,
  PersistedSession,
  PersistedTask,
  loadStoredAuth,
  saveStoredAuth,
  clearStoredAuth,
} from './api';
import LoginPage from './components/LoginPage';
import WorkspaceApp from './components/WorkspaceApp';
import InventoryView from './components/InventoryView';
import ExecutionEnginesView from './components/ExecutionEnginesView';
import { isActiveTaskStatus, runKillSwitch, KillSwitchReport } from './killSwitch';

type NavTab = 'workspaces' | 'inventory' | 'engines';

const App: React.FC = () => {
  const [auth, setAuth] = useState<AuthData | null>(() => loadStoredAuth());
  const [authChecking, setAuthChecking] = useState<boolean>(true);
  const [activeNav, setActiveNav] = useState<NavTab>('workspaces');
  const [workspaces, setWorkspaces] = useState<WorkspaceData[]>([]);
  const [activeWorkspaceId, setActiveWorkspaceId] = useState<string | null>(null);
  const [inventory, setInventory] = useState<InventoryServer[]>([]);
  const [disposableAvailable, setDisposableAvailable] = useState<boolean>(false);
  const [isExpanded, setIsExpanded] = useState<boolean>(false);
  const [settingsOpenByWorkspace, setSettingsOpenByWorkspace] = useState<Record<string, boolean>>({});
  const [settingsTabsByWorkspace, setSettingsTabsByWorkspace] = useState<Record<string, Record<string, string>>>({});
  const [userAssistTaskIdByWorkspace, setUserAssistTaskIdByWorkspace] = useState<Record<string, string | null>>({});
  const [modelSelectionByWorkspace, setModelSelectionByWorkspace] = useState<Record<
    string,
    { modelId: string; provider: string; thinkingLevel: string } | null
  >>({});
  const [engineSelectionByWorkspace, setEngineSelectionByWorkspace] = useState<Record<
    string,
    { name: string; version: string } | null
  >>({});

  // Global Alt+W toggle for zooming in/out of the active workspace
  useEffect(() => {
    if (!auth || activeNav !== 'workspaces') return;
    const handleAltW = (e: KeyboardEvent) => {
      if (e.altKey && (e.key === 'w' || e.key === 'W')) {
        e.preventDefault();
        setIsExpanded((prev) => !prev);
      }
    };
    window.addEventListener('keydown', handleAltW);
    return () => window.removeEventListener('keydown', handleAltW);
  }, [auth, activeNav]);

  // New workspace inline form state
  const [creatingWorkspace, setCreatingWorkspace] = useState(false);
  const [newWorkspaceName, setNewWorkspaceName] = useState('');
  const [workspaceToDelete, setWorkspaceToDelete] = useState<WorkspaceData | null>(null);
  const [deleteError, setDeleteError] = useState<string | null>(null);

  // Kill switch: cancels every task across every workspace.
  const [killSwitchOpen, setKillSwitchOpen] = useState(false);
  const [killSwitchBusy, setKillSwitchBusy] = useState(false);
  const [killSwitchReport, setKillSwitchReport] = useState<KillSwitchReport | null>(null);
  const [killSwitchError, setKillSwitchError] = useState<string | null>(null);

  // Escape closes the kill switch dialog (unless a cancellation is running).
  useEffect(() => {
    if (!killSwitchOpen || killSwitchBusy) return;
    const handleKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        setKillSwitchOpen(false);
        setKillSwitchReport(null);
        setKillSwitchError(null);
      }
    };
    window.addEventListener('keydown', handleKeyDown);
    return () => window.removeEventListener('keydown', handleKeyDown);
  }, [killSwitchOpen, killSwitchBusy]);

  // Dynamic scale calculation for the zoomed-out workspace preview
  const stageRef = useRef<HTMLDivElement>(null);
  const [previewSize, setPreviewSize] = useState<{ width: number; height: number; scale: number }>({
    width: 800,
    height: 500,
    scale: 0.6,
  });

  // Validate stored auth (or cookie) on mount for instant 7-day auto-login
  useEffect(() => {
    let cancelled = false;
    const stored = loadStoredAuth();
    const token = stored?.token || '';

    api
      .me(token)
      .then((res) => {
        if (cancelled) return;
        const nextAuth: AuthData = {
          token: token,
          expiresAt: res.expiresAt,
          user: res.user,
        };
        saveStoredAuth(nextAuth);
        setAuth(nextAuth);
      })
      .catch(() => {
        if (cancelled) return;
        clearStoredAuth();
        setAuth(null);
      })
      .finally(() => {
        if (!cancelled) setAuthChecking(false);
      });

    return () => {
      cancelled = true;
    };
  }, []);

  // Load workspaces & inventory whenever user is authenticated, and sync live tasks across all workspaces
  useEffect(() => {
    if (!auth) {
      setWorkspaces([]);
      setActiveWorkspaceId(null);
      setInventory([]);
      setDisposableAvailable(false);
      setIsExpanded(false);
      return;
    }

    let cancelled = false;
    const token = auth.token;

    // The disposable-container button is only offered when the backend runs
    // inside docker compose with a working container controller.
    api
      .getCapabilities(token)
      .then((caps) => {
        if (!cancelled) setDisposableAvailable(!!caps.disposableContainers);
      })
      .catch(() => {
        if (!cancelled) setDisposableAvailable(false);
      });

    Promise.all([api.listWorkspaces(token), api.listInventory(token)])
      .then(async ([wsRes, invRes]) => {
        if (cancelled) return;
        const list = wsRes.workspaces || [];
        setWorkspaces(list);
        // Restore the picker state saved for each workspace (model, engine).
        setModelSelectionByWorkspace((prev) => {
          const next = { ...prev };
          for (const ws of list) if (ws.selection?.model && !next[ws.id]) next[ws.id] = ws.selection.model;
          return next;
        });
        setEngineSelectionByWorkspace((prev) => {
          const next = { ...prev };
          for (const ws of list) if (ws.selection?.engine && !next[ws.id]) next[ws.id] = ws.selection.engine;
          return next;
        });
        setInventory(invRes.servers || []);

        const preferredWs =
          (auth.user.activeWorkspaceId && list.find((w) => w.id === auth.user.activeWorkspaceId)) ||
          list.find((w) => w.isDefault) ||
          list[0];
        if (preferredWs) {
          setActiveWorkspaceId((prev) =>
            prev && list.some((w) => w.id === prev) ? prev : preferredWs.id
          );
        }

        // Background runaway-task check: query /execution-state for every saved session across all workspaces
        const uniqueChecks: Array<{ wsId: string; sessionId: string; ip: string }> = [];
        for (const ws of list) {
          for (const s of ws.sessions) {
            uniqueChecks.push({ wsId: ws.id, sessionId: s.id, ip: s.ip });
          }
        }

        if (uniqueChecks.length > 0) {
          const results = await Promise.allSettled(
            uniqueChecks.map(async (item) => {
              const res = await fetch(CONFIG.getHttpUrl(item.ip, '/execution-state'), {
                signal: AbortSignal.timeout(4000),
              });
              if (!res.ok) return null;
              const data = await res.json();
              return { ...item, serverTasks: Array.isArray(data?.tasks) ? data.tasks : [] };
            })
          );

          if (cancelled) return;

          setWorkspaces((prevList) =>
            prevList.map((ws) => {
              const wsUpdates = results
                .filter((r): r is PromiseFulfilledResult<any> => r.status === 'fulfilled' && r.value && r.value.wsId === ws.id)
                .map((r) => r.value);
              if (wsUpdates.length === 0) return ws;

              const mergedTasks = [...ws.tasks];
              let maxSeq = mergedTasks.reduce((m, t) => Math.max(m, t.sequenceNumber || 0), 0);
              let changed = false;

              for (const upd of wsUpdates) {
                for (const st of upd.serverTasks) {
                  if (!st?.id) continue;
                  const idx = mergedTasks.findIndex((t) => t.id === st.id);
                  const isTerminal = st.status === 'completed' || st.status === 'canceled' || st.status === 'broken';
                  if (idx >= 0) {
                    if (
                      mergedTasks[idx].status !== st.status ||
                      (st.executionEngine && mergedTasks[idx].executionEngine !== st.executionEngine) ||
                      (st.executionEngineVersion && mergedTasks[idx].executionEngineVersion !== st.executionEngineVersion)
                    ) {
                      mergedTasks[idx] = {
                        ...mergedTasks[idx],
                        status: st.status,
                        model: st.model || mergedTasks[idx].model,
                        executionEngine: st.executionEngine || mergedTasks[idx].executionEngine,
                        executionEngineVersion: st.executionEngineVersion || mergedTasks[idx].executionEngineVersion,
                        completedAt: isTerminal ? mergedTasks[idx].completedAt || Date.now() : undefined,
                      };
                      changed = true;
                    }
                  } else {
                    // Do not resurrect finished tasks that were cleared from
                    // the workspace (the Default workspace drops them on login).
                    if (isTerminal) continue;
                    maxSeq += 1;
                    mergedTasks.push({
                      id: st.id,
                      sessionId: upd.sessionId,
                      sessionIp: upd.ip,
                      status: st.status,
                      message: st.message || '(Running task)',
                      model: st.model,
                      thinkingLevel: st.thinkingLevel,
                      executionEngine: st.executionEngine,
                      executionEngineVersion: st.executionEngineVersion,
                      sequenceNumber: maxSeq,
                      createdAt: typeof st.createdAt === 'number' ? st.createdAt : Date.now(),
                      completedAt: isTerminal ? Date.now() : undefined,
                    });
                    changed = true;
                  }
                }
              }

              return changed ? { ...ws, tasks: mergedTasks } : ws;
            })
          );
        }
      })
      .catch((err) => {
        console.error('Failed to load workspaces/inventory:', err);
        if (err?.status === 401) {
          clearStoredAuth();
          setAuth(null);
        }
      });

    return () => {
      cancelled = true;
    };
  }, [auth]);

  // Measure available stage area and compute exact scale so 100vw x 100vh fits cleanly
  useEffect(() => {
    const updateScale = () => {
      const el = stageRef.current;
      if (!el) return;
      const rect = el.getBoundingClientRect();
      const pad = 56; // 28px padding on each side
      const availW = Math.max(200, rect.width - pad);
      const availH = Math.max(150, rect.height - pad);
      const vpW = window.innerWidth || 1280;
      const vpH = window.innerHeight || 720;
      const scale = Math.min(availW / vpW, availH / vpH, 0.92);
      setPreviewSize({
        width: Math.floor(vpW * scale),
        height: Math.floor(vpH * scale),
        scale,
      });
    };

    updateScale();
    const observer = new ResizeObserver(updateScale);
    if (stageRef.current) observer.observe(stageRef.current);
    window.addEventListener('resize', updateScale);
    return () => {
      observer.disconnect();
      window.removeEventListener('resize', updateScale);
    };
  }, [activeNav, isExpanded, auth]);

  const handleAuthSuccess = (data: AuthData) => {
    saveStoredAuth(data);
    setAuth(data);
  };

  const handleLogout = async () => {
    if (auth) {
      try {
        await api.logout(auth.token);
      } catch {
        // ignore network errors on logout
      }
    }
    clearStoredAuth();
    setAuth(null);
  };

  const selectWorkspace = useCallback(
    (wsId: string) => {
      setActiveWorkspaceId(wsId);
      if (auth) {
        const updatedAuth: AuthData = {
          ...auth,
          user: { ...auth.user, activeWorkspaceId: wsId },
        };
        saveStoredAuth(updatedAuth);
        api.setActiveWorkspace(auth.token, wsId).catch((err) => {
          console.error('Failed to persist active workspace:', err);
        });
      }
    },
    [auth]
  );

  // Starred (favorite) models are a per-user preference persisted on the
  // backend; the model picker lists them first.
  const starredModels = auth?.user.starredModels ?? [];
  const toggleStarredModel = useCallback(
    (key: string) => {
      if (!auth) return;
      const current = auth.user.starredModels ?? [];
      const next = current.includes(key) ? current.filter((k) => k !== key) : [...current, key];
      const updatedAuth: AuthData = { ...auth, user: { ...auth.user, starredModels: next } };
      saveStoredAuth(updatedAuth);
      setAuth(updatedAuth);
      api.setStarredModels(auth.token, next).catch((err) => {
        console.error('Failed to persist starred models:', err);
      });
    },
    [auth]
  );

  const handleCreateWorkspace = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!auth) return;
    const trimmed = newWorkspaceName.trim();
    if (!trimmed) return;
    try {
      const created = await api.createWorkspace(auth.token, trimmed);
      setWorkspaces((prev) => [...prev, created]);
      selectWorkspace(created.id);
      setNewWorkspaceName('');
      setCreatingWorkspace(false);
    } catch (err) {
      console.error('Failed to create workspace:', err);
    }
  };

  const cancelWorkspaceTasks = async (wsId: string): Promise<void> => {
    const ws = workspaces.find((w) => w.id === wsId);
    if (!ws) return;

    const activeTasks = ws.tasks.filter(
      (task) => isActiveTaskStatus(task.status) && task.id && task.sessionIp
    );

    for (const task of activeTasks) {
      const response = await fetch(
        CONFIG.getHttpUrl(task.sessionIp as string, `/task-cancel?taskId=${encodeURIComponent(task.id)}`),
        { method: 'POST', headers: { 'Content-Type': 'application/json' } }
      );
      if (!response.ok) {
        throw new Error(
          `Failed to cancel task ${task.id} on server ${task.sessionIp}: ${response.statusText}`
        );
      }
    }
  };

  const closeKillSwitch = () => {
    if (killSwitchBusy) return;
    setKillSwitchOpen(false);
    setKillSwitchReport(null);
    setKillSwitchError(null);
  };

  const openKillSwitch = () => {
    setKillSwitchReport(null);
    setKillSwitchError(null);
    setKillSwitchOpen(true);
  };

  const handleKillSwitch = async () => {
    setKillSwitchBusy(true);
    setKillSwitchError(null);
    try {
      const report = await runKillSwitch(workspaces);

      const canceledIds = new Set(report.canceled.map((task) => task.taskId));
      const canceledAt = Date.now();
      // Tasks only discovered on the session servers (runaway tasks) are added
      // to their workspace as canceled so they stay visible after the kill.
      const discoveredByWorkspace = new Map<string, PersistedTask[]>();
      for (const task of report.canceled) {
        if (!task.workspaceId) continue;
        const list = discoveredByWorkspace.get(task.workspaceId) || [];
        list.push({
          id: task.taskId,
          sessionId: task.sessionId,
          sessionIp: task.sessionIp,
          status: 'canceled',
          message: task.message,
          model: task.model,
          thinkingLevel: task.thinkingLevel,
          createdAt: task.createdAt,
          completedAt: canceledAt,
        });
        discoveredByWorkspace.set(task.workspaceId, list);
      }

      setWorkspaces((prev) =>
        prev.map((ws) => {
          const discovered = (discoveredByWorkspace.get(ws.id) || []).filter(
            (task) => !ws.tasks.some((existing) => existing.id === task.id)
          );
          let changed = false;
          const tasks = ws.tasks.map((task) => {
            if (!canceledIds.has(task.id) || task.status === 'canceled') return task;
            changed = true;
            return { ...task, status: 'canceled', completedAt: task.completedAt || canceledAt };
          });
          for (const task of discovered) {
            tasks.push(task);
            changed = true;
          }
          return changed ? { ...ws, tasks } : ws;
        })
      );

      // Update the mounted workspace's task cards without remounting it.
      document.dispatchEvent(
        new CustomEvent('tasksCanceled', { detail: { taskIds: [...canceledIds] } })
      );

      setKillSwitchReport(report);
    } catch (err) {
      console.error('Kill switch failed:', err);
      setKillSwitchError(
        err instanceof Error ? err.message : 'Failed to cancel tasks across workspaces.'
      );
    } finally {
      setKillSwitchBusy(false);
    }
  };

  const handleDeleteWorkspace = async (wsId: string) => {
    if (!auth) return;
    try {
      // Cancel every queued/running/paused task of this workspace first.
      // The workspace is only deleted if all cancellations succeed.
      await cancelWorkspaceTasks(wsId);
      await api.deleteWorkspace(auth.token, wsId);
      setWorkspaces((prev) => {
        const remaining = prev.filter((w) => w.id !== wsId);
        if (activeWorkspaceId === wsId) {
          const fallback = remaining.find((w) => w.isDefault) || remaining[0];
          if (fallback) {
            selectWorkspace(fallback.id);
          } else {
            setActiveWorkspaceId(null);
          }
        }
        return remaining;
      });
      setWorkspaceToDelete(null);
      setDeleteError(null);
    } catch (err) {
      console.error('Failed to delete workspace:', err);
      setDeleteError(
        err instanceof Error
          ? `${err.message}. Workspace was not deleted.`
          : 'Failed to cancel workspace tasks. Workspace was not deleted.'
      );
    }
  };

  const handlePersistWorkspaceState = useCallback(
    (
      wsId: string,
      payload: {
        sessions: PersistedSession[];
        tasks: PersistedTask[];
        fps: number;
        tokenUsage: number;
        networkUsage: number;
      }
    ) => {
      if (!auth) return;
      setWorkspaces((prev) =>
        prev.map((w) =>
          w.id === wsId
            ? {
                ...w,
                sessions: payload.sessions,
                tasks: payload.tasks,
                fps: payload.fps,
                tokenUsage: payload.tokenUsage,
                networkUsage: payload.networkUsage,
                updatedAt: Date.now(),
              }
            : w
        )
      );
      api.saveWorkspaceState(auth.token, wsId, payload).catch((err) => {
        console.error('Failed to save workspace state:', err);
      });
    },
    [auth]
  );

  // Saves a finished session recording to the backend artifacts directory.
  const handleSaveRecording = useCallback(
    (payload: { sessionId: string; sessionIp: string; startedAt: number; blob: Blob }) => {
      if (!auth) {
        return Promise.reject(new Error('Not authenticated'));
      }
      return api.uploadRecording(auth.token, payload);
    },
    [auth]
  );

  // Inventory CRUD
  const handleAddServer = async (payload: { name: string; ip: string; description: string }) => {
    if (!auth) return;
    const created = await api.createInventoryServer(auth.token, payload);
    setInventory((prev) => [created, ...prev]);
  };

  const handleCreateDisposable = async (desktop: 'xfce' | 'kde' = 'xfce') => {
    if (!auth) return;
    const created = await api.createDisposableContainer(auth.token, desktop);
    setInventory((prev) => [created, ...prev]);
  };

  const handleUpdateServer = async (id: string, payload: { name: string; ip: string; description: string }) => {
    if (!auth) return;
    const updated = await api.updateInventoryServer(auth.token, id, payload);
    setInventory((prev) => prev.map((s) => (s.id === id ? updated : s)));
  };

  const handleDeleteServer = async (id: string) => {
    if (!auth) return;
    await api.deleteInventoryServer(auth.token, id);
    setInventory((prev) => prev.filter((s) => s.id !== id));
  };

  const handleConnectFromInventory = (ip: string) => {
    setActiveNav('workspaces');
    setIsExpanded(true);
    setTimeout(() => {
      document.dispatchEvent(new CustomEvent('connectSession', { detail: ip }));
    }, 60);
  };

  if (authChecking) {
    return <div className="shell-loading">Loading session...</div>;
  }

  if (!auth) {
    return <LoginPage onAuthSuccess={handleAuthSuccess} />;
  }

  const activeWorkspace =
    workspaces.find((w) => w.id === activeWorkspaceId) ||
    workspaces.find((w) => w.isDefault) ||
    workspaces[0] ||
    null;

  // Map of server IPs already connected in OTHER workspaces (ip -> workspace name)
  const occupiedSessionIps: Record<string, string> = {};
  if (activeWorkspace) {
    for (const ws of workspaces) {
      if (ws.id === activeWorkspace.id) continue;
      for (const s of ws.sessions) {
        if (s.ip && !occupiedSessionIps[s.ip]) {
          occupiedSessionIps[s.ip] = ws.name;
        }
      }
    }
  }

  // Active tasks shown on the kill switch button.
  const activeTaskCount = workspaces.reduce(
    (total, ws) => total + ws.tasks.filter((task) => isActiveTaskStatus(task.status)).length,
    0
  );

  return (
    <div className="app-shell">
      {/* Persistent Left Sidebar */}
      <aside className="shell-nav">
        <div className="shell-brand">
          <span className="shell-brand-mark" aria-hidden="true" />
          <span className="shell-brand-name">useless-agent</span>
        </div>

        <nav className="shell-nav-items" aria-label="Primary navigation">
          <button
            type="button"
            className={`shell-nav-btn ${activeNav === 'workspaces' ? 'active' : ''}`}
            title="Workspaces"
            aria-label={`Workspaces (${workspaces.length})`}
            onClick={() => {
              setActiveNav('workspaces');
              setIsExpanded(false);
            }}
          >
            <svg className="shell-nav-icon" viewBox="0 0 16 16" fill="none" aria-hidden="true">
              <rect x="2" y="2" width="5" height="5" rx="1.2" stroke="currentColor" strokeWidth="1.4" />
              <rect x="9" y="2" width="5" height="5" rx="1.2" stroke="currentColor" strokeWidth="1.4" />
              <rect x="2" y="9" width="5" height="5" rx="1.2" stroke="currentColor" strokeWidth="1.4" />
              <rect x="9" y="9" width="5" height="5" rx="1.2" stroke="currentColor" strokeWidth="1.4" />
            </svg>
            <span className="shell-nav-label">Workspaces</span>
            <span className="shell-nav-count">{workspaces.length}</span>
          </button>

          <button
            type="button"
            className={`shell-nav-btn ${activeNav === 'inventory' ? 'active' : ''}`}
            title="Inventory"
            aria-label={`Inventory (${inventory.length})`}
            onClick={() => {
              setActiveNav('inventory');
              setIsExpanded(false);
            }}
          >
            <svg className="shell-nav-icon" viewBox="0 0 16 16" fill="none" aria-hidden="true">
              <rect x="2" y="2.5" width="12" height="4.5" rx="1.2" stroke="currentColor" strokeWidth="1.4" />
              <rect x="2" y="9" width="12" height="4.5" rx="1.2" stroke="currentColor" strokeWidth="1.4" />
              <circle cx="4.5" cy="4.75" r="0.8" fill="currentColor" />
              <circle cx="4.5" cy="11.25" r="0.8" fill="currentColor" />
            </svg>
            <span className="shell-nav-label">Inventory</span>
            <span className="shell-nav-count">{inventory.length}</span>
          </button>

          <button
            type="button"
            className={`shell-nav-btn ${activeNav === 'engines' ? 'active' : ''}`}
            title="Execution engines"
            aria-label="Execution engines"
            onClick={() => {
              setActiveNav('engines');
              setIsExpanded(false);
            }}
          >
            <svg className="shell-nav-icon" viewBox="0 0 16 16" fill="none" aria-hidden="true">
              <circle cx="5" cy="5" r="2.1" stroke="currentColor" strokeWidth="1.4" />
              <circle cx="11.5" cy="11" r="2.1" stroke="currentColor" strokeWidth="1.4" />
              <circle cx="11.8" cy="4.2" r="1.5" stroke="currentColor" strokeWidth="1.4" />
              <path d="M6.6 6.6 9.9 9.6M6.8 4.9 10.5 4.3" stroke="currentColor" strokeWidth="1.4" />
            </svg>
            <span className="shell-nav-label">Execution engines</span>
          </button>
        </nav>


        <div className="shell-nav-footer">
          <div className="shell-user-info">
            <div className="shell-user-avatar">{auth.user.username.slice(0, 1)}</div>
            <span className="shell-username" title={auth.user.username}>
              {auth.user.username}
            </span>
          </div>
          <button type="button" className="shell-logout-btn" onClick={handleLogout} title="Sign out" aria-label="Sign out">
            <svg viewBox="0 0 16 16" fill="none" width="14" height="14" aria-hidden="true">
              <path d="M6 2.5H3.5A1.5 1.5 0 0 0 2 4v8a1.5 1.5 0 0 0 1.5 1.5H6" stroke="currentColor" strokeWidth="1.4" strokeLinecap="round" />
              <path d="M10.5 11L13.5 8L10.5 5" stroke="currentColor" strokeWidth="1.4" strokeLinecap="round" strokeLinejoin="round" />
              <path d="M13.5 8H6" stroke="currentColor" strokeWidth="1.4" strokeLinecap="round" />
            </svg>
          </button>
        </div>
      </aside>

      {/* Workspaces View */}
      {activeNav === 'workspaces' && (
        <>
          {/* Second Sidebar: Workspaces List */}
          <aside className="workspaces-sidebar">
            <div className="workspaces-sidebar-header">
              <div className="workspaces-sidebar-title-group">
                <span className="workspaces-sidebar-title">Workspaces</span>
                <span className="workspaces-sidebar-count">{workspaces.length}</span>
              </div>
              {!creatingWorkspace && (
                <button
                  type="button"
                  className="new-workspace-icon-btn"
                  onClick={() => setCreatingWorkspace(true)}
                  title="New workspace"
                  aria-label="New workspace"
                >
                  <svg viewBox="0 0 16 16" fill="none" width="14" height="14" aria-hidden="true">
                    <path d="M8 3.25v9.5M3.25 8h9.5" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" />
                  </svg>
                </button>
              )}
            </div>

            {creatingWorkspace && (
              <div className="workspaces-create-panel">
                <form className="new-workspace-form" onSubmit={handleCreateWorkspace}>
                  <input
                    type="text"
                    className="new-workspace-input"
                    placeholder="Workspace name..."
                    value={newWorkspaceName}
                    onChange={(e) => setNewWorkspaceName(e.target.value)}
                    onKeyDown={(e) => {
                      if (e.key === 'Escape') {
                        setCreatingWorkspace(false);
                        setNewWorkspaceName('');
                      }
                    }}
                    autoFocus
                  />
                  <div className="new-workspace-form-actions">
                    <button
                      type="button"
                      className="new-workspace-cancel"
                      onClick={() => {
                        setCreatingWorkspace(false);
                        setNewWorkspaceName('');
                      }}
                    >
                      Cancel
                    </button>
                    <button type="submit" className="new-workspace-confirm" disabled={!newWorkspaceName.trim()}>
                      Create
                    </button>
                  </div>
                </form>
              </div>
            )}

            <div className="workspaces-list">
              {workspaces.map((ws) => {
                const isSelected = activeWorkspace?.id === ws.id;
                const workspaceActiveTaskCount = ws.tasks.filter((t) =>
                  isActiveTaskStatus(t.status)
                ).length;

                return (
                  <div
                    key={ws.id}
                    className={`workspace-item ${isSelected ? 'active' : ''}`}
                    onClick={() => selectWorkspace(ws.id)}
                  >
                    <div className="workspace-item-header">
                      <span className="workspace-item-name" title={ws.name}>{ws.name}</span>
                      {!ws.isDefault && (
                        <button
                          type="button"
                          className="workspace-delete-btn"
                          title="Delete workspace"
                          aria-label={`Delete ${ws.name}`}
                          onClick={(e) => {
                            e.stopPropagation();
                            setDeleteError(null);
                            setWorkspaceToDelete(ws);
                          }}
                        >
                          <svg viewBox="0 0 16 16" fill="none" width="12" height="12" aria-hidden="true">
                            <path d="M4.5 4.5l7 7M11.5 4.5l-7 7" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" />
                          </svg>
                        </button>
                      )}
                    </div>
                    <div className="workspace-item-meta">
                      <span className="workspace-session-count">
                        {ws.sessions.length} {ws.sessions.length === 1 ? 'session' : 'sessions'}
                      </span>
                      {workspaceActiveTaskCount > 0 && (
                        <span className="workspace-active-badge">
                          <span className="workspace-active-dot" />
                          {workspaceActiveTaskCount} active
                        </span>
                      )}
                    </div>
                  </div>
                );
              })}
            </div>

            <div className="workspaces-sidebar-footer">
              <button
                type="button"
                className="kill-switch-btn"
                onClick={openKillSwitch}
                title="Cancel all tasks across all workspaces"
                aria-label="Kill switch: cancel all tasks"
                disabled={killSwitchBusy}
              >
                <svg
                  className="kill-switch-icon"
                  viewBox="0 0 16 16"
                  fill="none"
                  width="14"
                  height="14"
                  aria-hidden="true"
                >
                  <path d="M8 2.25v5.5" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" />
                  <path
                    d="M5.1 4.35a5.1 5.1 0 1 0 5.8 0"
                    stroke="currentColor"
                    strokeWidth="1.6"
                    strokeLinecap="round"
                  />
                </svg>
                <span className="kill-switch-label">Kill switch</span>
                {activeTaskCount > 0 && (
                  <span className="kill-switch-count">{activeTaskCount}</span>
                )}
              </button>
            </div>
          </aside>

          {/* Workspace Stage (keeps WorkspaceApp mounted seamlessly across zoom in/out) */}
          <main className="workspace-stage" ref={stageRef}>
            {activeWorkspace && (
              <div
                className={isExpanded ? 'workspace-expanded-root' : 'workspace-preview-frame'}
                style={
                  isExpanded
                    ? undefined
                    : {
                        width: `${previewSize.width}px`,
                        height: `${previewSize.height}px`,
                      }
                }
                onClick={(e) => {
                  if (!isExpanded && e.button === 0) {
                    setIsExpanded(true);
                  }
                }}
              >
                <div
                  className={isExpanded ? undefined : 'workspace-scaled-inner'}
                  style={
                    isExpanded
                      ? { width: '100%', height: '100%' }
                      : { transform: `scale(${previewSize.scale})` }
                  }
                >
                  <WorkspaceApp
                    key={activeWorkspace.id}
                    workspaceId={activeWorkspace.id}
                    workspaceName={activeWorkspace.name}
                    initialSessions={activeWorkspace.sessions}
                    initialTasks={activeWorkspace.tasks}
                    initialFps={activeWorkspace.fps || 5}
                    initialTokenUsage={activeWorkspace.tokenUsage || 0}
                    initialNetworkUsage={activeWorkspace.networkUsage || 0}
                    inventoryServers={inventory}
                    occupiedSessionIps={occupiedSessionIps}
                    isExpanded={isExpanded}
                    previewScale={previewSize.scale}
                    settingsOpen={!!settingsOpenByWorkspace[activeWorkspace.id]}
                    onToggleSettings={() =>
                      setSettingsOpenByWorkspace((prev) => ({
                        ...prev,
                        [activeWorkspace.id]: !prev[activeWorkspace.id],
                      }))
                    }
                    sessionSettingsTabs={settingsTabsByWorkspace[activeWorkspace.id] || {}}
                    onChangeSessionSettingsTab={(sessionId, tab) =>
                      setSettingsTabsByWorkspace((prev) => ({
                        ...prev,
                        [activeWorkspace.id]: {
                          ...(prev[activeWorkspace.id] || {}),
                          [sessionId]: tab,
                        },
                      }))
                    }
                    initialUserAssistTaskId={userAssistTaskIdByWorkspace[activeWorkspace.id] ?? null}
                    onUserAssistTaskIdChange={(taskId) =>
                      setUserAssistTaskIdByWorkspace((prev) => ({
                        ...prev,
                        [activeWorkspace.id]: taskId,
                      }))
                    }
                    initialModelSelection={modelSelectionByWorkspace[activeWorkspace.id] ?? null}
                    starredModels={starredModels}
                    onToggleStarModel={toggleStarredModel}
                    onModelSelectionChange={(selection) => {
                      const current = modelSelectionByWorkspace[activeWorkspace.id];
                      if (
                        current?.modelId === selection.modelId &&
                        current?.provider === selection.provider &&
                        current?.thinkingLevel === selection.thinkingLevel
                      ) {
                        return;
                      }
                      setModelSelectionByWorkspace((prev) => ({ ...prev, [activeWorkspace.id]: selection }));
                      if (auth) {
                        api
                          .setWorkspaceSelection(auth.token, activeWorkspace.id, {
                            model: selection,
                            engine: engineSelectionByWorkspace[activeWorkspace.id] ?? null,
                          })
                          .catch((err) => console.error('Failed to persist model selection:', err));
                      }
                    }}
                    initialEngineSelection={engineSelectionByWorkspace[activeWorkspace.id] ?? null}
                    onEngineSelectionChange={(selection) => {
                      const current = engineSelectionByWorkspace[activeWorkspace.id];
                      if (current?.name === selection.name && current?.version === selection.version) {
                        return;
                      }
                      setEngineSelectionByWorkspace((prev) => ({ ...prev, [activeWorkspace.id]: selection }));
                      if (auth) {
                        api
                          .setWorkspaceSelection(auth.token, activeWorkspace.id, {
                            model: modelSelectionByWorkspace[activeWorkspace.id] ?? null,
                            engine: selection,
                          })
                          .catch((err) => console.error('Failed to persist engine selection:', err));
                      }
                    }}
                    onZoomOut={() => setIsExpanded(false)}
                    onPersistState={handlePersistWorkspaceState}
                    onSaveRecording={handleSaveRecording}
                  />
                </div>
                {!isExpanded && (
                  <div className="workspace-preview-overlay">
                    <span className="workspace-preview-hint">
                      Click to enter {activeWorkspace.name}
                    </span>
                  </div>
                )}
              </div>
            )}
          </main>
        </>
      )}

      {/* Inventory View */}
      {activeNav === 'engines' && <ExecutionEnginesView />}

      {activeNav === 'inventory' && (
        <InventoryView
          servers={inventory}
          disposableAvailable={disposableAvailable}
          onCreateDisposable={handleCreateDisposable}
          onAddServer={handleAddServer}
          onUpdateServer={handleUpdateServer}
          onDeleteServer={handleDeleteServer}
          onConnectServer={handleConnectFromInventory}
        />
      )}

      {/* Delete Workspace Confirmation Dialog */}
      {workspaceToDelete && (
        <div
          className="shell-modal-backdrop"
          onClick={() => {
            setWorkspaceToDelete(null);
            setDeleteError(null);
          }}
        >
          <div className="shell-modal" onClick={(e) => e.stopPropagation()}>
            <div className="shell-modal-title">Delete Workspace</div>
            <p className="shell-modal-body">
              Delete workspace <strong>{workspaceToDelete.name}</strong>? All saved sessions and tasks in this workspace will be permanently removed.
            </p>
            {deleteError && (
              <p className="shell-modal-body" style={{ color: '#f87171' }}>{deleteError}</p>
            )}
            <div className="shell-modal-actions">
              <button
                type="button"
                className="shell-modal-cancel"
                onClick={() => {
                  setWorkspaceToDelete(null);
                  setDeleteError(null);
                }}
              >
                Cancel
              </button>
              <button
                type="button"
                className="shell-modal-danger"
                onClick={() => handleDeleteWorkspace(workspaceToDelete.id)}
              >
                Delete
              </button>
            </div>
          </div>
        </div>
      )}

      {/* Kill Switch Confirmation / Report Dialog */}
      {killSwitchOpen && (
        <div
          className="shell-modal-backdrop"
          onClick={() => {
            if (!killSwitchBusy) {
              setKillSwitchOpen(false);
              setKillSwitchReport(null);
              setKillSwitchError(null);
            }
          }}
        >
          <div
            className="shell-modal"
            role="dialog"
            aria-modal="true"
            aria-labelledby="kill-switch-dialog-title"
            onClick={(e) => e.stopPropagation()}
          >
            <div className="shell-modal-title" id="kill-switch-dialog-title">
              {killSwitchBusy
                ? 'Canceling all tasks…'
                : killSwitchReport
                  ? killSwitchReport.canceled.length > 0
                    ? `Canceled ${killSwitchReport.canceled.length} ${
                        killSwitchReport.canceled.length === 1 ? 'task' : 'tasks'
                      }`
                    : 'No tasks canceled'
                  : 'Cancel all tasks?'}
            </div>

            {killSwitchBusy ? (
              <p className="shell-modal-body kill-switch-progress">
                <span className="kill-switch-spinner" aria-hidden="true" />
                Canceling every queued, running, and paused task across all workspaces…
              </p>
            ) : killSwitchReport ? (
              <>
                <p className="shell-modal-body">
                  {killSwitchReport.canceled.length > 0
                    ? `Across ${killSwitchReport.workspaceCount} ${
                        killSwitchReport.workspaceCount === 1 ? 'workspace' : 'workspaces'
                      }.`
                    : `No queued, running, or paused tasks were found across ${workspaces.length} ${
                        workspaces.length === 1 ? 'workspace' : 'workspaces'
                      }.`}
                </p>
                {killSwitchReport.alreadyStopped > 0 && (
                  <p className="shell-modal-body">
                    {killSwitchReport.alreadyStopped}{' '}
                    {killSwitchReport.alreadyStopped === 1 ? 'task' : 'tasks'} had already stopped.
                  </p>
                )}
                {killSwitchReport.failed > 0 && (
                  <p className="shell-modal-body" style={{ color: '#f87171' }}>
                    {killSwitchReport.failed} {killSwitchReport.failed === 1 ? 'task' : 'tasks'}{' '}
                    could not be canceled (the server may be offline).
                  </p>
                )}
              </>
            ) : (
              <>
                <p className="shell-modal-body">
                  Cancel every queued, running, and paused task across all{' '}
                  <strong>
                    {workspaces.length} {workspaces.length === 1 ? 'workspace' : 'workspaces'}
                  </strong>
                  ? Tasks that are not visible in the lists are canceled too. This cannot be undone.
                </p>
                {killSwitchError && (
                  <p className="shell-modal-body" style={{ color: '#f87171' }}>
                    {killSwitchError}
                  </p>
                )}
              </>
            )}

            <div className="shell-modal-actions">
              {!killSwitchBusy &&
                (killSwitchReport ? (
                  <button
                    type="button"
                    className="shell-modal-cancel"
                    onClick={() => {
                      setKillSwitchOpen(false);
                      setKillSwitchReport(null);
                      setKillSwitchError(null);
                    }}
                    autoFocus
                  >
                    Close
                  </button>
                ) : (
                  <>
                    <button type="button" className="shell-modal-cancel" onClick={closeKillSwitch} autoFocus>
                      Cancel
                    </button>
                    <button
                      type="button"
                      className="shell-modal-danger"
                      onClick={handleKillSwitch}
                    >
                      Cancel all tasks
                    </button>
                  </>
                ))}
            </div>
          </div>
        </div>
      )}
    </div>
  );
};

export default App;
