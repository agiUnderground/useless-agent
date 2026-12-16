import React, { useState, useEffect, useRef, useCallback } from 'react';
import '../App.css';
import { CONFIG } from '../config';
import { PersistedSession, PersistedTask, InventoryServer, ExecutionEngineOption } from '../api';
import SessionContainer from './SessionContainer';
import Toolbar from './Toolbar';
import SettingsPanel from './SettingsPanel';
import ConnectionOverlay from './ConnectionOverlay';
import { computeSessionGrid, gridStyle } from '../sessionLayout';
import TasksSection from './TasksSection';

interface Session {
  id: string;
  ip: string;
  name: string;
  selected: boolean;
  userAssistSelected: boolean;
  maximized: boolean;
  screenshot?: string;
  isConnected: boolean;
  ws?: WebSocket;
  videoInterval?: number;
  pingInterval?: number;
  connectErrorNotified?: boolean;
}

interface ModelOption {
  id: string;
  provider: string;
  hasCredentials: boolean;
  free?: boolean;
  thinkingLevels?: string[];
  defaultThinkingLevel?: string;
}

interface Task {
  id: string;
  status: string;
  message: string;
  detail?: string; // terminal status reason/summary; the message stays the user's prompt
  model?: string;
  thinkingLevel?: string;
  executionEngine?: string;
  executionEngineVersion?: string;
  sessionId?: string;
  sessionIp?: string; // Store the IP directly to preserve session info
  sequenceNumber?: number;
  createdAt?: number;
  completedAt?: number; // Store when task was completed or cancelled
  timerInterval?: number;
  isPlaceholder?: boolean; // Flag to identify placeholder tasks
  originalMessage?: string; // Store original message to match with backend response
}

export interface WorkspaceAppProps {
  workspaceId: string;
  workspaceName: string;
  initialSessions: PersistedSession[];
  initialTasks: PersistedTask[];
  initialFps: number;
  initialTokenUsage: number;
  initialNetworkUsage: number;
  inventoryServers: InventoryServer[];
  occupiedSessionIps?: Record<string, string>;
  isExpanded: boolean;
  previewScale: number;
  settingsOpen: boolean;
  onToggleSettings: () => void;
  sessionSettingsTabs: Record<string, string>;
  onChangeSessionSettingsTab: (sessionId: string, tab: string) => void;
  initialUserAssistTaskId?: string | null;
  onUserAssistTaskIdChange?: (taskId: string | null) => void;
  initialModelSelection?: {
    modelId: string;
    provider: string;
    thinkingLevel: string;
  } | null;
  onModelSelectionChange?: (selection: {
    modelId: string;
    provider: string;
    thinkingLevel: string;
  }) => void;
  initialEngineSelection?: {
    name: string;
    version: string;
  } | null;
  onEngineSelectionChange?: (selection: {
    name: string;
    version: string;
  }) => void;
  /** "<provider>/<model id>" keys starred by the user; listed first in the picker. */
  starredModels?: string[];
  onToggleStarModel?: (key: string) => void;
  onZoomOut: () => void;
  /** Saves a finished session recording on the backend. */
  onSaveRecording?: (payload: {
    sessionId: string;
    sessionIp: string;
    startedAt: number;
    blob: Blob;
  }) => Promise<unknown>;
  onPersistState: (
    workspaceId: string,
    payload: {
      sessions: PersistedSession[];
      tasks: PersistedTask[];
      fps: number;
      tokenUsage: number;
      networkUsage: number;
    }
  ) => void;
}

const WorkspaceApp: React.FC<WorkspaceAppProps> = ({
  workspaceId,
  workspaceName,
  initialSessions,
  initialTasks,
  initialFps,
  initialTokenUsage,
  initialNetworkUsage,
  inventoryServers,
  occupiedSessionIps = {},
  isExpanded,
  previewScale,
  settingsOpen,
  onToggleSettings,
  sessionSettingsTabs,
  onChangeSessionSettingsTab,
  initialUserAssistTaskId = null,
  onUserAssistTaskIdChange,
  initialModelSelection = null,
  onModelSelectionChange,
  initialEngineSelection = null,
  onEngineSelectionChange,
  starredModels,
  onToggleStarModel,
  onZoomOut,
  onSaveRecording,
  onPersistState,
}) => {
  const [sessions, setSessions] = useState<Session[]>(() =>
    initialSessions.map((s) => ({
      id: s.id,
      ip: s.ip,
      name: s.name,
      selected: s.selected,
      userAssistSelected: false,
      maximized: s.maximized,
      isConnected: false,
    }))
  );
  const [selectedSessionId, setSelectedSessionId] = useState<string | null>(() => {
    const sel = initialSessions.find((s) => s.selected) || initialSessions[0];
    return sel ? sel.id : null;
  });
  const [userAssistActive, setUserAssistActive] = useState<boolean>(() => Boolean(initialUserAssistTaskId));
  const [userAssistTaskId, setUserAssistTaskId] = useState<string | null>(() => initialUserAssistTaskId);
  const [userAssistTaskCard, setUserAssistTaskCard] = useState<Task | null>(() => {
    if (!initialUserAssistTaskId) return null;
    const found = initialTasks.find((t) => t.id === initialUserAssistTaskId);
    return found ? { ...found, completedAt: found.completedAt || undefined } : null;
  });

  useEffect(() => {
    if (onUserAssistTaskIdChange) {
      onUserAssistTaskIdChange(userAssistActive ? userAssistTaskId : null);
    }
  }, [userAssistActive, userAssistTaskId, onUserAssistTaskIdChange]);

  const [tasks, setTasks] = useState<Task[]>(() =>
    initialTasks.map((t) => ({
      id: t.id,
      status: t.status,
      message: t.message,
      model: t.model,
      thinkingLevel: t.thinkingLevel,
      executionEngine: t.executionEngine,
      executionEngineVersion: t.executionEngineVersion,
      sessionId: t.sessionId,
      sessionIp: t.sessionIp,
      sequenceNumber: t.sequenceNumber,
      createdAt: t.createdAt,
      completedAt: t.completedAt || undefined,
    }))
  );

  // Restore the highlighted user-assist card when its task arrives after remount
  // (workspace switches reload/sync tasks asynchronously).
  useEffect(() => {
    if (!userAssistActive || !userAssistTaskId) return;
    const activeTask = tasks.find(t => t.id === userAssistTaskId);
    if (activeTask) {
      setUserAssistTaskCard(prev => (prev?.id === activeTask.id ? prev : { ...activeTask }));
    }
  }, [tasks, userAssistActive, userAssistTaskId]);

  // The global kill switch (App shell) cancels tasks across every workspace.
  // Reflect it here without remounting so task cards stop their timers at once.
  useEffect(() => {
    const handleTasksCanceled = (event: Event) => {
      const detail = (event as CustomEvent<{ taskIds?: string[] }>).detail;
      const canceledIds = new Set(detail?.taskIds || []);
      if (canceledIds.size === 0) return;
      const completedAt = Date.now();
      setTasks((prevTasks) =>
        prevTasks.map((task) =>
          canceledIds.has(task.id) && task.status !== 'canceled'
            ? { ...task, status: 'canceled', completedAt: task.completedAt || completedAt }
            : task
        )
      );
    };
    document.addEventListener('tasksCanceled', handleTasksCanceled);
    return () => document.removeEventListener('tasksCanceled', handleTasksCanceled);
  }, []);

  const [sessionLogs, setSessionLogs] = useState<Record<string, string[]>>({});
  const [tokenUsage, setTokenUsage] = useState<number>(initialTokenUsage || 0);
  const lastServerTokenTotalRef = useRef<Record<string, number>>({});
  const [networkUsage, setNetworkUsage] = useState<number>(initialNetworkUsage || 0);
  const [serverOffline, setServerOffline] = useState(false);
  const [tasksMaximized, setTasksMaximized] = useState(false);
  const [selectedFps, setSelectedFps] = useState<number>(initialFps > 0 ? initialFps : 5);
  const [taskSequenceNumber, setTaskSequenceNumber] = useState(() => {
    const maxSeq = initialTasks.reduce((max, t) => Math.max(max, t.sequenceNumber || 0), 0);
    return maxSeq + 1;
  });
  const [availableModels, setAvailableModels] = useState<ModelOption[]>([]);
  const [selectedModel, setSelectedModel] = useState<string>(initialModelSelection?.modelId || '');
  const [selectedProvider, setSelectedProvider] = useState<string>(initialModelSelection?.provider || '');
  const [selectedThinkingLevel, setSelectedThinkingLevel] = useState<string>(initialModelSelection?.thinkingLevel || '');
  const [availableEngines, setAvailableEngines] = useState<ExecutionEngineOption[]>([]);
  const [selectedEngine, setSelectedEngine] = useState<{ name: string; version: string }>(
    initialEngineSelection ? { ...initialEngineSelection } : { name: 'Default', version: '1' }
  );
  const selectedEngineName = selectedEngine.name;
  const selectedEngineVersion = selectedEngine.version;

  // Keep the selected LLM model per workspace so it survives WorkspaceApp remounts.
  useEffect(() => {
    if (onModelSelectionChange && selectedModel) {
      onModelSelectionChange({
        modelId: selectedModel,
        provider: selectedProvider,
        thinkingLevel: selectedThinkingLevel,
      });
    }
  }, [onModelSelectionChange, selectedModel, selectedProvider, selectedThinkingLevel]);

  // Keep the selected execution engine per workspace so it survives remounts.
  useEffect(() => {
    if (onEngineSelectionChange && selectedEngineName) {
      onEngineSelectionChange({ name: selectedEngineName, version: selectedEngineVersion });
    }
  }, [onEngineSelectionChange, selectedEngine, selectedEngineName, selectedEngineVersion]);

  const mainContentRef = useRef<HTMLDivElement>(null);
  const spaceKeyPressedRef = useRef<boolean>(false);
  const sessionsRef = useRef<Session[]>(sessions);
  sessionsRef.current = sessions;
  const hasHydratedRef = useRef(false);
  const persistPayloadRef = useRef<{
    sessions: PersistedSession[];
    tasks: PersistedTask[];
    fps: number;
    tokenUsage: number;
    networkUsage: number;
  } | null>(null);
  const onPersistStateRef = useRef(onPersistState);
  onPersistStateRef.current = onPersistState;

  // Sync live tasks from a session's backend (/execution-state) so no runaway task is ever hidden
  const syncSessionTasks = useCallback(async (sessionId: string, sessionIp: string) => {
    try {
      const res = await fetch(CONFIG.getHttpUrl(sessionIp, '/execution-state'), {
        signal: AbortSignal.timeout(5000),
      });
      if (!res.ok) return;
      const state = await res.json();
      const serverTasks: Array<{
        id: string;
        status: string;
        message: string;
        model?: string;
        thinkingLevel?: string;
        executionEngine?: string;
        executionEngineVersion?: string;
        sessionId?: string;
        createdAt?: string | number;
      }> = Array.isArray(state?.tasks) ? state.tasks : [];

      if (serverTasks.length === 0) return;

      setTasks((prevTasks) => {
        const next = [...prevTasks];
        let maxSeq = next.reduce((m, t) => Math.max(m, t.sequenceNumber || 0), 0);
        let changed = false;

        for (const st of serverTasks) {
          if (!st?.id) continue;
          const idx = next.findIndex((t) => t.id === st.id);
          const isTerminal = st.status === 'completed' || st.status === 'canceled' || st.status === 'broken';
          const parsedCreated =
            typeof st.createdAt === 'number'
              ? st.createdAt
              : st.createdAt
              ? Date.parse(st.createdAt) || Date.now()
              : Date.now();

          if (idx >= 0) {
            const existing = next[idx];
            if (
              existing.status !== st.status ||
              (st.model && existing.model !== st.model) ||
              (st.thinkingLevel && existing.thinkingLevel !== st.thinkingLevel) ||
              (st.executionEngine && existing.executionEngine !== st.executionEngine) ||
              (st.executionEngineVersion && existing.executionEngineVersion !== st.executionEngineVersion)
            ) {
              next[idx] = {
                ...existing,
                status: st.status,
                model: st.model || existing.model,
                thinkingLevel: st.thinkingLevel || existing.thinkingLevel,
                executionEngine: st.executionEngine || existing.executionEngine,
                executionEngineVersion: st.executionEngineVersion || existing.executionEngineVersion,
                completedAt: isTerminal ? existing.completedAt || Date.now() : undefined,
              };
              changed = true;
            }
          } else {
            maxSeq += 1;
            next.push({
              id: st.id,
              status: st.status,
              message: st.message || '(Running task)',
              model: st.model,
              thinkingLevel: st.thinkingLevel,
              executionEngine: st.executionEngine,
              executionEngineVersion: st.executionEngineVersion,
              sessionId: sessionId,
              sessionIp: sessionIp,
              sequenceNumber: maxSeq,
              createdAt: parsedCreated,
              completedAt: isTerminal ? Date.now() : undefined,
            });
            changed = true;
          }
        }

        if (changed) {
          // Keep the stack in creation order: tasks re-fetched from a session
          // server must land where they happened, not after the ones that were
          // persisted (an in-progress task must not jump to the top on reload).
          next.sort((a, b) => {
            const ta = typeof a.createdAt === 'number' && a.createdAt > 0 ? a.createdAt : NaN;
            const tb = typeof b.createdAt === 'number' && b.createdAt > 0 ? b.createdAt : NaN;
            return Number.isNaN(ta) || Number.isNaN(tb) ? 0 : ta - tb;
          });
          const ordered = next.map((t, i) => ({ ...t, sequenceNumber: i + 1 }));
          setTaskSequenceNumber((prev) => Math.max(prev, maxSeq + 1));
          return ordered;
        }
        return prevTasks;
      });
    } catch {
      // Server may be offline; WebSocket/ping will retry
    }
  }, []);

  // On mount: connect WebSockets and sync live tasks for all persisted sessions
  useEffect(() => {
    const initial = sessionsRef.current;
    initial.forEach((sess) => {
      setupSessionWebSocket(sess);
      syncSessionTasks(sess.id, sess.ip);
    });

    return () => {
      sessionsRef.current.forEach((s) => {
        if (s.ws) {
          s.ws.onclose = null;
          s.ws.onerror = null;
          s.ws.close();
        }
        if (s.videoInterval) clearInterval(s.videoInterval);
        if (s.pingInterval) clearInterval(s.pingInterval);
      });
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  // Keep latest persistable state in a ref and flush immediately on unmount
  useEffect(() => {
    const serializedSessions: PersistedSession[] = sessions.map((s) => ({
      id: s.id,
      ip: s.ip,
      name: s.name,
      selected: s.id === selectedSessionId,
      maximized: s.maximized,
    }));
    const serializedTasks: PersistedTask[] = tasks
      .filter((t) => !t.isPlaceholder)
      .map((t) => ({
        id: t.id,
        sessionId: t.sessionId,
        sessionIp: t.sessionIp,
        status: t.status,
        message: t.message,
        model: t.model,
        thinkingLevel: t.thinkingLevel,
        executionEngine: t.executionEngine,
        executionEngineVersion: t.executionEngineVersion,
        sequenceNumber: t.sequenceNumber,
        createdAt: t.createdAt,
        completedAt: t.completedAt,
      }));
    persistPayloadRef.current = {
      sessions: serializedSessions,
      tasks: serializedTasks,
      fps: selectedFps,
      tokenUsage,
      networkUsage,
    };
  }, [sessions, tasks, selectedSessionId, selectedFps, tokenUsage, networkUsage]);

  // Persist structural changes (sessions, tasks, fps) immediately with short debounce
  useEffect(() => {
    if (!hasHydratedRef.current) {
      hasHydratedRef.current = true;
      return;
    }
    const timer = setTimeout(() => {
      if (persistPayloadRef.current) {
        onPersistStateRef.current(workspaceId, persistPayloadRef.current);
      }
    }, 300);
    return () => clearTimeout(timer);
  }, [sessions, tasks, selectedSessionId, selectedFps, tokenUsage, workspaceId]);

  // Periodically persist network/token usage every 2s (so high-FPS video doesn't starve debounce)
  // and flush immediately on unmount when switching workspaces
  useEffect(() => {
    const interval = setInterval(() => {
      if (persistPayloadRef.current) {
        onPersistStateRef.current(workspaceId, persistPayloadRef.current);
      }
    }, 2000);
    return () => {
      clearInterval(interval);
      if (persistPayloadRef.current) {
        onPersistStateRef.current(workspaceId, persistPayloadRef.current);
      }
    };
  }, [workspaceId]);

  // Fetch available models from the currently selected connected session
  useEffect(() => {
    const selectedSession = sessions.find(s => s.id === selectedSessionId);
    if (!selectedSession || !selectedSession.isConnected) {
      return;
    }

    let cancelled = false;
    fetch(CONFIG.getHttpUrl(selectedSession.ip, '/models'))
      .then(res => {
        if (!res.ok) throw new Error(`Failed to fetch models: ${res.statusText}`);
        return res.json();
      })
      .then(data => {
        if (cancelled) return;
        const models: ModelOption[] = Array.isArray(data.models) ? data.models : [];
        setAvailableModels(models);

        setSelectedModel(prev => {
          // Keep current selection if still valid and has credentials
          if (prev && models.some(m => m.id === prev && m.hasCredentials)) {
            return prev;
          }
          // Prefer backend defaultModel if it has credentials
          if (data.defaultModel && models.some(m => m.id === data.defaultModel && m.hasCredentials)) {
            const def = models.find(m => m.id === data.defaultModel);
            if (def) {
              setSelectedProvider(def.provider);
              setSelectedThinkingLevel(def.defaultThinkingLevel || def.thinkingLevels?.[0] || '');
            }
            return data.defaultModel;
          }
          // Otherwise pick first model with credentials
          const firstValid = models.find(m => m.hasCredentials);
          if (firstValid) {
            setSelectedProvider(firstValid.provider);
            setSelectedThinkingLevel(firstValid.defaultThinkingLevel || firstValid.thinkingLevels?.[0] || '');
            return firstValid.id;
          }
          setSelectedProvider('');
          setSelectedThinkingLevel('');
          return '';
        });
      })
      .catch(err => {
        console.error('Error fetching available models:', err);
      });

    return () => {
      cancelled = true;
    };
  }, [selectedSessionId, sessions]);

  // Fetch available execution engines from the currently selected connected session
  useEffect(() => {
    const selectedSession = sessions.find(s => s.id === selectedSessionId);
    if (!selectedSession || !selectedSession.isConnected) {
      return;
    }

    let cancelled = false;
    fetch(CONFIG.getHttpUrl(selectedSession.ip, '/execution-engines'))
      .then(res => {
        if (!res.ok) throw new Error(`Failed to fetch execution engines: ${res.statusText}`);
        return res.json();
      })
      .then(data => {
        if (cancelled) return;
        const engines: ExecutionEngineOption[] = Array.isArray(data.engines) ? data.engines : [];
        if (engines.length === 0) return;
        setAvailableEngines(engines);

        setSelectedEngine(prev => {
          const exact = engines.find(e => e.name === prev.name && e.version === prev.version);
          if (exact) {
            return prev;
          }
          const sameName = engines.find(e => e.name === prev.name);
          if (sameName) {
            return { name: prev.name, version: sameName.version };
          }
          const def =
            engines.find(e => e.isDefault) ||
            engines.find(e => e.name === data.defaultEngine) ||
            engines[0];
          if (def) {
            return { name: def.name, version: def.version };
          }
          return prev;
        });
      })
      .catch(err => {
        console.error('Error fetching execution engines:', err);
      });

    return () => {
      cancelled = true;
    };
  }, [selectedSessionId, sessions]);

  const handleSelectModel = (modelId: string, provider: string) => {
    setSelectedModel(modelId);
    setSelectedProvider(provider);
    const modelObj = availableModels.find(m => m.id === modelId && m.provider === provider);
    setSelectedThinkingLevel(modelObj?.defaultThinkingLevel || modelObj?.thinkingLevels?.[0] || '');
  };

  const handleSelectThinkingLevel = (level: string) => {
    setSelectedThinkingLevel(level);
  };

  const handleSelectEngine = (name: string, version: string) => {
    setSelectedEngine({ name, version });
  };
  
  // Monitor task status changes to deactivate user-assist
  useEffect(() => {
    if (userAssistActive && userAssistTaskId) {
      const activeTask = tasks.find(t => t.id === userAssistTaskId);
      if (activeTask && activeTask.status !== 'in-progress') {
        console.log('DEACTIVATING USER-ASSIST - active task status is no longer in-progress:', activeTask.status);
        handleDeactivateUserAssist();
      }
    }
  }, [tasks, userAssistActive, userAssistTaskId]);

  // Update session count attribute on main content
  useEffect(() => {
    if (mainContentRef.current) {
      mainContentRef.current.setAttribute('data-session-count', sessions.length.toString());
    }
  }, [sessions.length]);

  // Track the size of the session stage; the grid is chosen from its shape.
  const [stageSize, setStageSize] = useState({ width: 0, height: 0 });
  useEffect(() => {
    const el = mainContentRef.current;
    if (!el) return;
    const update = () => setStageSize({ width: el.clientWidth, height: el.clientHeight });
    update();
    const observer = new ResizeObserver(update);
    observer.observe(el);
    return () => observer.disconnect();
  }, []);

  // Sessions fill the stage completely: rows of equal height, and an
  // incomplete last row is widened (5 sessions = 3 + 2, not 3 + 1 + 1).
  const sessionGrid = computeSessionGrid(sessions.length, stageSize.width, stageSize.height);
  const anySessionMaximized = sessions.some((s) => s.maximized);

  // Handle session selection
  const handleSessionSelect = (sessionId: string) => {
    // Only update if selecting a different session than the current one
    if (selectedSessionId !== sessionId) {
      setSelectedSessionId(sessionId);
      
    // Ensure this session has a settings tab (default to 'execution' if not set)
    if (!sessionSettingsTabs[sessionId]) {
      onChangeSessionSettingsTab(sessionId, 'execution');
    }
      
      // If user-assist is active and clicking on a different session, deactivate user-assist
      if (userAssistActive) {
        // Find the session associated with the current user-assist task
        const userAssistSessionId = userAssistTaskId ?
          tasks.find(t => t.id === userAssistTaskId)?.sessionId : null;
        
        // If clicking on a different session than the one associated with user-assist, deactivate user-assist
        if (userAssistSessionId && userAssistSessionId !== sessionId) {
          handleDeactivateUserAssist();
        }
      }
      
      // Update sessions
      setSessions(prevSessions =>
        prevSessions.map(session =>
          session.id === sessionId
            ? { ...session, selected: true }
            : { ...session, selected: false }
        )
      );
    }
    // If clicking on the same session that's already selected, do nothing to preserve user-assist mode
  };

  // Handle session close
  const handleSessionClose = (sessionId: string) => {
    const wasSelected = selectedSessionId === sessionId;
    const remainingSessions = sessions.filter(session => session.id !== sessionId);
    
    // Check if this session is associated with active user-assist
    if (userAssistActive && userAssistTaskId) {
      const userAssistTask = tasks.find(t => t.id === userAssistTaskId);
      if (userAssistTask && userAssistTask.sessionId === sessionId) {
        // This session is associated with active user-assist, deactivate user-assist
        console.log('Deactivating user-assist because its session window was closed');
        handleDeactivateUserAssist();
      }
    }
    
    setSessions(remainingSessions);
    
    // If this was the selected session, select another one
    if (wasSelected) {
      if (remainingSessions.length > 0) {
        // Try to find the previously selected session (if any)
        const previousSelectedSession = remainingSessions.find(session => session.selected);
        
        // If found, select it; otherwise select the first available session
        const newSelectedSessionId = previousSelectedSession ?
          previousSelectedSession.id : remainingSessions[0].id;
        
        setSelectedSessionId(newSelectedSessionId);
        
        // Update sessions to reflect new selection
        setSessions(prevRemainingSessions =>
          prevRemainingSessions.map(session =>
            session.id === newSelectedSessionId
              ? { ...session, selected: true }
              : { ...session, selected: false }
          )
        );
      } else {
        // No sessions left
        setSelectedSessionId(null);
      }
    }
  };

  // Handle session maximize
  const handleSessionMaximize = (sessionId: string) => {
    setSessions(prevSessions =>
      prevSessions.map(session =>
        session.id === sessionId
          ? { ...session, maximized: !session.maximized }
          : { ...session, maximized: false }
      )
    );
  };

  // Handle user assist activation
  const handleActivateUserAssist = (taskId: string, event?: React.MouseEvent) => {
    // Find the task that was clicked
    const clickedTask = tasks.find(task => task.id === taskId);
    
    if (clickedTask) {
      // Smart scroll based on task position
      const tasksContainerElement = document.getElementById('tasksContainer') as HTMLElement;
      if (tasksContainerElement) {
        // Note: We can't use event here since it's not passed to this function
        // The scrolling will be handled by the TasksSection component instead
        console.log('User-assist activation requested for task:', clickedTask.id);
      }
      
      // Toggle user-assist only for in-progress tasks
      if (clickedTask.status === 'in-progress') {
        // Check if the session window is open
        if (clickedTask.sessionId) {
          const sessionExists = sessions.find(s => s.id === clickedTask.sessionId);
          
          if (!sessionExists && clickedTask.sessionIp) {
            // Session window is not open, try to open it first
            console.log('Session window not open, attempting to open session for task:', clickedTask.id);
            if (clickedTask.sessionId && clickedTask.sessionIp) {
              // The handleOpenSessionWindow will now handle activating user-assist when the session connects
              handleOpenSessionWindow(clickedTask.sessionId, clickedTask.sessionIp, true, clickedTask.id);
            }
          } else {
            // Session window is already open, proceed with user-assist activation
            setUserAssistActive(true);
            setUserAssistTaskId(clickedTask.id);
            setUserAssistTaskCard(clickedTask);
            
            // If task has a different session ID than currently selected session, update selection
            if (clickedTask.sessionId !== selectedSessionId) {
              if (clickedTask.sessionId) {
                setSelectedSessionId(clickedTask.sessionId);
              }
              
              // Update sessions to reflect new selection and deselect all others
              setSessions(prevSessions =>
                prevSessions.map(session =>
                  session.id === clickedTask.sessionId
                    ? { ...session, selected: true }
                    : { ...session, selected: false }
                )
              );
            }
            
            // Debug log to verify user-assist activation
            console.log('User-assist activated for task:', clickedTask.id, 'Task card:', clickedTask);
          }
        }
      } else if (userAssistActive) {
        // If user-assist is already active and clicking on a non-in-progress task, deactivate it
        handleDeactivateUserAssist();
      }
    }
  };

  // Handle user assist deactivation
  const handleDeactivateUserAssist = () => {
    setUserAssistActive(false);
    setUserAssistTaskId(null);
    setUserAssistTaskCard(null);
  };

  // Handle network update
  const handleNetworkUpdate = (bytes: number) => {
    setNetworkUsage(prev => prev + bytes);
  };

  // Handle FPS change
  const handleFpsChange = (fps: number) => {
    setSelectedFps(fps);
    
    // Restart video streams for all connected sessions with new FPS
    setSessions(prevSessions =>
      prevSessions.map(session => {
        if (session.isConnected && session.videoInterval) {
          // Clear existing interval
          clearInterval(session.videoInterval);
          
          // Start new interval with updated FPS and network tracking
          const newInterval = setInterval(async () => {
            try {
              const response = await fetch(CONFIG.getHttpUrl(session.ip, '/screenshot'));
              if (!response.ok) throw new Error(`Failed to fetch screenshot from ${session.ip}`);

              const blob = await response.blob();
              const imageUrl = URL.createObjectURL(blob);
              
              // Track network usage for this fetch
              handleNetworkUpdate(blob.size);
              
              const imgElement = document.querySelector(`[data-session-id="${session.id}"] .screenshot-img`) as HTMLImageElement;
              if (imgElement) {
                imgElement.src = imageUrl;
              }
            } catch (error) {
              console.error(`Error streaming from ${session.ip}:`, error);
            }
          }, 1000 / fps) as unknown as number;
          
          return { ...session, videoInterval: newInterval };
        }
        return session;
      })
    );
  };

  // Toast notification function
  const showToast = (message: string, type: 'error' | 'success' | 'info' = 'error') => {
    const toastContainer = document.getElementById('toastContainer');
    if (!toastContainer) return;
    
    const toast = document.createElement('div');
    toast.className = `toast ${type}`;
    toast.textContent = message;
    
    toastContainer.appendChild(toast);
    
    // Auto remove after 3 seconds
    setTimeout(() => {
      toast.classList.add('fade-out');
      setTimeout(() => {
        if (toast.parentNode) {
          toast.parentNode.removeChild(toast);
        }
      }, 300);
    }, 3000);
  };

  // Handle message send
  const handleSendMessage = async (message: string, isUserAssist: boolean): Promise<boolean> => {
    // This would be connected to the backend
    console.log('Sending message:', message, 'User assist:', isUserAssist);
    
    // Handle user-assist messages
    if (isUserAssist && message.trim()) {
      // Handle user-assist messages
      if (!userAssistTaskId) {
        console.error('No active user-assist task. Cannot send message.');
        showToast('No active user-assist task. Please activate user-assist for a task first.', 'error');
        return false;
      }
      
      const userAssistTask = tasks.find(t => t.id === userAssistTaskId);
      if (!userAssistTask || !userAssistTask.sessionIp) {
        console.error('Cannot find session IP for user-assist task.');
        showToast('Cannot find session for user-assist task.', 'error');
        return false;
      }
      
      try {
        // Send user-assist message to backend
        const response = await fetch(CONFIG.getHttpUrl(userAssistTask.sessionIp, '/user-assist'), {
          method: 'POST',
          headers: {
            'Content-Type': 'application/json',
          },
          body: JSON.stringify({
            taskId: userAssistTaskId,
            message: message
          })
        });
        
        if (!response.ok) {
          throw new Error(`Failed to send user-assist message: ${response.statusText}`);
        }
        
        const responseData = await response.json();
        console.log('User-assist message sent successfully:', responseData);
        
        return true; // Return true to indicate success
      } catch (error) {
        console.error('Error sending user-assist message to backend:', error);
        const errorMessage = error instanceof Error ? error.message : 'Unknown error';
        showToast(`Failed to send user-assist message: ${errorMessage}`, 'error');
        return false; // Return false to indicate failure
      }
    }
    
    // For non-user-assist messages, create a new task
    if (!isUserAssist && message.trim()) {
      // Check if a session is selected and connected
      if (!selectedSessionId) {
        console.error('No session selected. Cannot create task.');
        showToast('Please select a session before creating a task.', 'error');
        return false; // Return false to indicate failure
      }
      
      const selectedSession = sessions.find(s => s.id === selectedSessionId);
      if (!selectedSession || !selectedSession.isConnected) {
        console.error('Selected session is not connected. Cannot create task.');
        showToast('Selected session is not connected. Please connect to the session before creating a task.', 'error');
        return false; // Return false to indicate failure
      }
      
      // Create a placeholder task with temporary ID
      const tempId = `temp-${Date.now()}`;
      const placeholderTask: Task = {
        id: tempId,
        status: 'in-the-queue',
        message: message,
        model: selectedModel || undefined,
        thinkingLevel: selectedThinkingLevel || undefined,
        executionEngine: selectedEngineName || undefined,
        executionEngineVersion: selectedEngineVersion || undefined,
        sessionId: selectedSessionId,
        sessionIp: selectedSession?.ip, // Store the IP directly
        createdAt: Date.now(),
        sequenceNumber: taskSequenceNumber, // Assign current sequence number
        isPlaceholder: true, // Mark as placeholder
        originalMessage: message // Store original message for matching
      };
      
      // Increment task sequence counter
      setTaskSequenceNumber(prev => prev + 1);
      
      // Add placeholder task immediately
      setTasks(prevTasks => [...prevTasks, placeholderTask]);
      
      // Show tasks section
      const tasksSectionElement = document.getElementById('tasksSection');
      if (tasksSectionElement) {
        tasksSectionElement.classList.add('visible');
      }
      
      try {
        // Send the message to the backend to create a task
        const response = await fetch(CONFIG.getHttpUrl(selectedSession.ip, '/llm-input'), {
          method: 'POST',
          headers: {
            'Content-Type': 'application/json',
          },
          body: JSON.stringify({
            text: message,
            sessionId: selectedSessionId,
            model: selectedModel || undefined,
            provider: selectedProvider || undefined,
            thinkingLevel: selectedThinkingLevel || undefined,
            executionEngine: selectedEngineName || undefined,
            executionEngineVersion: selectedEngineVersion || undefined
          })
        });
        
        if (!response.ok) {
          const errText = await response.text().catch(() => response.statusText);
          throw new Error(errText || `Failed to send message to backend: ${response.statusText}`);
        }
        
        const responseData = await response.json();
        console.log('Task created successfully on backend:', responseData);
        const firstEntry = Array.isArray(responseData) ? responseData[0] : responseData;
        
        // Update placeholder task with real task ID and resolved model from backend response
        if (firstEntry?.taskId) {
          setTasks(prevTasks =>
            prevTasks.map(task =>
              task.id === tempId
                ? {
                    ...task,
                    id: firstEntry.taskId,
                    model: firstEntry.model || task.model,
                    thinkingLevel: firstEntry.thinkingLevel || task.thinkingLevel,
                    executionEngine: firstEntry.executionEngine || task.executionEngine,
                    executionEngineVersion: firstEntry.executionEngineVersion || task.executionEngineVersion,
                    isPlaceholder: false
                  }
                : task
            )
          );
        }
        
        // The backend will also send a WebSocket message with the task details
        // which will be handled by the WebSocket onmessage handler
        
        return true; // Return true to indicate success
      } catch (error) {
        console.error('Error sending message to backend:', error);
        const errorMessage = error instanceof Error ? error.message : 'Unknown error';
        showToast(`Failed to send message to backend: ${errorMessage}`, 'error');
        
        // Update placeholder task to show error state
        setTasks(prevTasks =>
          prevTasks.map(task => {
            if (task.id === tempId) {
              // Check if this is the active user-assist task and its status is changing from in-progress
              const wasInProgress = task.status === 'in-progress';
              const isNoLongerInProgress = true; // Since we're changing to 'broken' status
              
              // SIMPLIFIED CHECK: If this is the active user-assist task and new status is not in-progress, deactivate it
              if (userAssistActive && userAssistTaskId === tempId) {
                console.log('DEACTIVATING USER-ASSIST - active task status changed from in-progress to: broken');
                // Deactivate user-assist after state update
                setTimeout(() => handleDeactivateUserAssist(), 0);
              }
              
              return { ...task, status: 'broken', message: `Failed to send: ${errorMessage}`, isPlaceholder: false };
            }
            return task;
          })
        );
        
        return false; // Return false to indicate backend failure
      }
    }
    
    // For empty messages or other cases, return true
    return true;
  };

  // Handle task cancellation
  const handleCancelTask = async (taskId: string) => {
    // Find the task to get its session information
    const taskToCancel = tasks.find(task => task.id === taskId);
    
    if (taskToCancel && taskToCancel.sessionIp) {
      try {
        // Send cancellation request to backend
        const response = await fetch(CONFIG.getHttpUrl(taskToCancel.sessionIp, `/task-cancel?taskId=${taskId}`), {
          method: 'POST',
          headers: {
            'Content-Type': 'application/json',
          }
        });
        
        if (!response.ok) {
          throw new Error(`Failed to cancel task: ${response.statusText}`);
        }
        
        console.log('Task cancellation sent to backend successfully');
      } catch (error) {
        console.error('Error cancelling task on backend:', error);
        const errorMessage = error instanceof Error ? error.message : 'Unknown error';
        showToast(`Failed to cancel task on backend: ${errorMessage}`, 'error');
      }
    }
    
    // Update local task state with completion time
    setTasks(prevTasks =>
      prevTasks.map(task => {
        if (task.id === taskId) {
          // Check if this is the active user-assist task and its status is changing from in-progress
          const wasInProgress = task.status === 'in-progress';
          const isNoLongerInProgress = true; // Since we're changing to 'canceled' status
          
          // SIMPLIFIED CHECK: If this is the active user-assist task and new status is not in-progress, deactivate it
          if (userAssistActive && userAssistTaskId === taskId) {
            console.log('DEACTIVATING USER-ASSIST - active task status changed from in-progress to: canceled');
            // Deactivate user-assist after state update
            setTimeout(() => handleDeactivateUserAssist(), 0);
          }
          
          return { ...task, status: 'canceled', completedAt: Date.now() };
        }
        return task;
      })
    );
  };

  // Handle settings toggle (state is lifted to App so it persists across workspace switches)
  const handleToggleSettings = () => {
    onToggleSettings();
    
    // When opening settings, ensure the selected session has a tab set
    if (!settingsOpen && selectedSessionId && !sessionSettingsTabs[selectedSessionId]) {
      onChangeSessionSettingsTab(selectedSessionId, 'execution');
    }
  };

  // Handle settings tab navigation
  const handleSettingsTabNavigation = (direction: 'left' | 'right') => {
    if (!settingsOpen || !selectedSessionId) return;
    
    const tabs = ['execution', 'logs', 'notifications'];
    const currentTab = sessionSettingsTabs[selectedSessionId] || 'execution';
    const currentIndex = tabs.indexOf(currentTab);
    let newIndex: number;
    
    if (direction === 'left') {
      // Prevent rollover - stop at leftmost tab
      newIndex = currentIndex > 0 ? currentIndex - 1 : 0;
    } else {
      // Prevent rollover - stop at rightmost tab
      newIndex = currentIndex < tabs.length - 1 ? currentIndex + 1 : tabs.length - 1;
    }
    
    onChangeSessionSettingsTab(selectedSessionId, tabs[newIndex]);
  };

  // Handle tasks maximize toggle
  const handleToggleTasksMaximize = () => {
    setTasksMaximized(!tasksMaximized);
    
    // Toggle classes on toolbar fieldsets
    const connectionFieldset = document.querySelector('.connection-fieldset') as HTMLElement;
    const statusFieldset = document.querySelector('.status-fieldset') as HTMLElement;
    const chatFieldset = document.getElementById('chatFieldset') as HTMLElement;
    const tasksSection = document.getElementById('tasksSection') as HTMLElement;
    
    if (connectionFieldset && statusFieldset && chatFieldset && tasksSection) {
      if (!tasksMaximized) {
        // Going to maximized state
        connectionFieldset.classList.add('connection-hidden');
        statusFieldset.classList.add('status-hidden');
        chatFieldset.classList.add('shrunk');
        tasksSection.classList.add('maximized');
      } else {
        // Going back to normal state
        connectionFieldset.classList.remove('connection-hidden');
        statusFieldset.classList.remove('status-hidden');
        chatFieldset.classList.remove('shrunk');
        tasksSection.classList.remove('maximized');
      }
    }
  };

  // Setup WebSocket connection for a session
  const setupSessionWebSocket = (session: Session) => {
    // Clear any existing ping interval
    if (session.pingInterval) {
      clearInterval(session.pingInterval);
    }
    
    // Close existing WebSocket if any
    if (session.ws) {
      session.ws.close();
    }
    
    // Track whether this WebSocket ever opened successfully, so we only
    // notify once per session about a failed initial connection.
    let hasConnected = false;
    let hasNotifiedConnectError = session.connectErrorNotified ?? false;

    // Create new WebSocket
    const ws = new WebSocket(CONFIG.getWsUrl(session.ip, '/ws'));
    
    ws.onopen = () => {
      console.log(`Connected to server ${session.ip}`);
      hasConnected = true;
      setSessions(prevSessions =>
        prevSessions.map(s =>
          s.id === session.id
            ? { ...s, isConnected: true, ws, connectErrorNotified: false }
            : s
        )
      );
      syncSessionTasks(session.id, session.ip);
    };
    
    ws.onmessage = (event) => {
      const message = event.data.trim();
      
      // Check if message is a time string (format: "2006-01-02 15:04:05")
      if (/^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}$/.test(message)) {
        // This is a time string, ignore it or handle it as needed
        console.log('Received time message:', message);
        return;
      }
      
      // Try to parse as JSON
      try {
        const data = JSON.parse(message);
        
        if (data.type === 'taskUpdate') {
          // Handle task updates
          // Check if the task data is nested or flat
          const taskData = data.data || data;
          const taskId = taskData.taskId || data.taskId;
          const taskStatus = taskData.status || data.status;
          const taskMessage = taskData.message || data.message;
          const taskDetail = taskData.detail || data.detail;
          const taskModel = taskData.model || data.model;
          const taskThinkingLevel = taskData.thinkingLevel || data.thinkingLevel;
          const taskExecutionEngine = taskData.executionEngine || data.executionEngine;
          const taskExecutionEngineVersion = taskData.executionEngineVersion || data.executionEngineVersion;
          
          if (!taskId || !taskStatus) {
            console.error('Invalid task update received:', data);
            return;
          }
          
          setTasks(prevTasks => {
            const existingTask = prevTasks.find(t => t.id === taskId);
            if (existingTask) {
              // Update existing task - preserve original message
              console.log(`Updating existing task ${taskId} to status: ${taskStatus}`);
              
              // If task is being marked as completed or canceled, store completion time
              const isCompleted = taskStatus === 'completed' || taskStatus === 'canceled' || taskStatus === 'broken';
              const completionTime = isCompleted ? Date.now() : existingTask.completedAt;
              
              // Check if this is the active user-assist task and its status is changing from in-progress
              const wasInProgress = existingTask.status === 'in-progress';
              const isNoLongerInProgress = taskStatus !== 'in-progress';
              
              console.log('Task update check:', {
                taskId,
                userAssistActive,
                userAssistTaskId,
                wasInProgress,
                isNoLongerInProgress,
                currentStatus: existingTask.status,
                newStatus: taskStatus
              });
              
              const updatedTasks = prevTasks.map(t =>
                t.id === taskId
                  ? {
                      ...t,
                      status: taskStatus,
                      completedAt: completionTime,
                      detail: taskDetail || t.detail,
                      model: taskModel || t.model,
                      thinkingLevel: taskThinkingLevel || t.thinkingLevel,
                      executionEngine: taskExecutionEngine || t.executionEngine,
                      executionEngineVersion: taskExecutionEngineVersion || t.executionEngineVersion,
                    }
                  : t
              );
              
              // SIMPLIFIED CHECK: If this is the active user-assist task and new status is not in-progress, deactivate it
              if (userAssistActive && userAssistTaskId === taskId && taskStatus !== 'in-progress') {
                console.log('DEACTIVATING USER-ASSIST - active task status changed from in-progress to:', taskStatus);
                // Deactivate user-assist immediately after state update
                handleDeactivateUserAssist();
              }
              
              return updatedTasks;
            } else {
              // Check if there's a placeholder task with the same message
              const placeholderTask = prevTasks.find(t =>
                t.isPlaceholder && t.originalMessage === taskMessage
              );
              
              if (placeholderTask) {
                // Update placeholder task with real ID and status
                console.log(`Updating placeholder task ${placeholderTask.id} to real ID ${taskId}`);
                return prevTasks.map(t =>
                  t.id === placeholderTask.id
                    ? {
                        ...t,
                        id: taskId,
                        status: taskStatus,
                        model: taskModel || t.model,
                        thinkingLevel: taskThinkingLevel || t.thinkingLevel,
                        executionEngine: taskExecutionEngine || t.executionEngine,
                        executionEngineVersion: taskExecutionEngineVersion || t.executionEngineVersion,
                        isPlaceholder: false,
                      }
                    : t
                );
              } else {
                // New task - assign next sequence number
                console.log(`Creating new task ${taskId} with status: ${taskStatus}`);
                const newTask: Task = {
                  id: taskId,
                  status: taskStatus,
                  message: taskMessage,
                  model: taskModel,
                  thinkingLevel: taskThinkingLevel,
                  executionEngine: taskExecutionEngine,
                  executionEngineVersion: taskExecutionEngineVersion,
                  sessionId: session.id,
                  sessionIp: session.ip, // Store the IP directly
                  createdAt: Date.now(),
                  completedAt: (taskStatus === 'completed' || taskStatus === 'canceled' || taskStatus === 'broken') ? Date.now() : undefined,
                  sequenceNumber: taskSequenceNumber // Assign current sequence number
                };
                
                // Increment task sequence counter for next task
                setTaskSequenceNumber(prev => prev + 1);
                
                return [...prevTasks, newTask];
              }
            }
          });
        } else if (data.type === 'log') {
          // Handle log messages
          setSessionLogs(prevLogs => ({
            ...prevLogs,
            [session.id]: [...(prevLogs[session.id] || []), data.data]
          }));
        } else if (data.type === 'tokenUpdate') {
          // Accumulate per-workspace token delta so workspaces never share or overwrite each other's usage
          const incomingTotal = typeof data.total === 'number' ? data.total : 0;
          const prevTotal = lastServerTokenTotalRef.current[session.ip];
          lastServerTokenTotalRef.current[session.ip] = incomingTotal;
          const delta = prevTotal === undefined ? incomingTotal : Math.max(0, incomingTotal - prevTotal);
          if (delta > 0) {
            setTokenUsage(prev => prev + delta);
          }
        }

        // Forward execution engine updates with the owning session id so the
        // SettingsPanel can scope them to the currently selected session.
        if ((window as any).handleExecutionEngineUpdate && typeof (window as any).handleExecutionEngineUpdate === 'function') {
          (window as any).handleExecutionEngineUpdate(data, session.id);
        }
      } catch (error) {
        console.error('Error parsing WebSocket message:', message, error);
      }
    };
    
    ws.onclose = () => {
      console.log(`Disconnected from server ${session.ip}`);
      setSessions(prevSessions =>
        prevSessions.map(s =>
          s.id === session.id
            ? { ...s, isConnected: false, ws: undefined }
            : s
        )
      );
      
      // Start ping mechanism to check when server comes back online
      startServerPing(session);
    };
    
    ws.onerror = (error) => {
      console.error(`WebSocket error for ${session.ip}:`, error);
      setServerOffline(true);
      setTimeout(() => setServerOffline(false), 1000);

      if (!hasConnected && !hasNotifiedConnectError) {
        hasNotifiedConnectError = true;
        setSessions(prevSessions =>
          prevSessions.map(s =>
            s.id === session.id
              ? { ...s, connectErrorNotified: true }
              : s
          )
        );
        showToast(`Cannot connect to ${session.ip}. Check that the backend is running and reachable.`, 'error');
      }
    };
    
    return ws;
  };

  // Start server ping when disconnected
  const startServerPing = (session: Session) => {
    const pingInterval = setInterval(async () => {
      try {
        const response = await fetch(CONFIG.getHttpUrl(session.ip, '/ping'), {
          method: 'GET',
          signal: AbortSignal.timeout(3000)
        });
        
        if (response.ok) {
          console.log(`Server ${session.ip} is back online, attempting to reconnect...`);
          clearInterval(pingInterval);
          setupSessionWebSocket(session);
        }
      } catch (error) {
        // Server still offline
      }
    }, 1000) as unknown as number;
    
    setSessions(prevSessions =>
      prevSessions.map(s =>
        s.id === session.id
          ? { ...s, pingInterval }
          : s
      )
    );
  };

  // Handle IP connection
  const handleConnectSession = (ip: string) => {
    const trimmedIp = ip.trim();
    if (!trimmedIp) return;

    // Prevent connecting to a server that is already connected in another workspace
    const otherWorkspaceName = occupiedSessionIps[trimmedIp];
    if (otherWorkspaceName) {
      showToast(`Server ${trimmedIp} is already connected in workspace "${otherWorkspaceName}".`, 'error');
      return;
    }
    
    // Check if session with this IP already exists
    const existingSession = sessions.find(session => session.ip === trimmedIp);
    
    if (existingSession) {
      // Select existing session
      handleSessionSelect(existingSession.id);
    } else {
      // Create new session
      const newSession: Session = {
        id: Date.now().toString(),
        ip: ip,
        name: `Session: ${ip}`, // Use IP instead of random number
        selected: true,
        userAssistSelected: false,
        maximized: false,
        isConnected: false
      };
      
      setSessions(prevSessions => [...prevSessions, newSession]);
      setSelectedSessionId(newSession.id);
      
      // Setup WebSocket connection
      setupSessionWebSocket(newSession);
    }
  };

  // Handle opening session window from task card
  const handleOpenSessionWindow = (sessionId: string, sessionIp: string, activateUserAssist: boolean = false, userAssistTaskId?: string) => {
    // Check if session already exists
    const existingSession = sessions.find(session => session.id === sessionId);
    
    if (existingSession) {
      // Session exists, just select it
      handleSessionSelect(sessionId);
      
      // If user-assist should be activated, do it now
      if (activateUserAssist && userAssistTaskId) {
        setUserAssistActive(true);
        setUserAssistTaskId(userAssistTaskId);
        const userAssistTask = tasks.find(t => t.id === userAssistTaskId);
        if (userAssistTask) {
          setUserAssistTaskCard(userAssistTask);
        }
        console.log('User-assist activated for task:', userAssistTaskId, 'after selecting existing session');
      }
    } else {
      // Session doesn't exist, create a new one
      const newSession: Session = {
        id: sessionId,
        ip: sessionIp,
        name: `Session: ${sessionIp}`,
        selected: true,
        userAssistSelected: false,
        maximized: false,
        isConnected: false
      };
      
      // Add the new session and select it
      setSessions(prevSessions => [...prevSessions, newSession]);
      setSelectedSessionId(sessionId);
      
      // Setup WebSocket connection with a callback to activate user-assist when connected
      const ws = new WebSocket(CONFIG.getWsUrl(sessionIp, '/ws'));
      let wsHasConnected = false;
      
      ws.onopen = () => {
        console.log(`Connected to server ${sessionIp}`);
        wsHasConnected = true;
        
        // Update session state to connected
        setSessions(prevSessions =>
          prevSessions.map(s =>
            s.id === sessionId
              ? { ...s, isConnected: true, ws }
              : s
          )
        );
        
        // Now that the session is connected, activate user-assist if requested
        if (activateUserAssist && userAssistTaskId) {
          setUserAssistActive(true);
          setUserAssistTaskId(userAssistTaskId);
          const userAssistTask = tasks.find(t => t.id === userAssistTaskId);
          if (userAssistTask) {
            setUserAssistTaskCard(userAssistTask);
          }
          console.log('User-assist activated for task:', userAssistTaskId, 'after session connected');
        }
      };
      
      ws.onmessage = (event) => {
        const message = event.data.trim();
        
        // Check if message is a time string (format: "2006-01-02 15:04:05")
        if (/^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}$/.test(message)) {
          // This is a time string, ignore it or handle it as needed
          console.log('Received time message:', message);
          return;
        }
        
        // Try to parse as JSON
        try {
          const data = JSON.parse(message);
          
          if (data.type === 'taskUpdate') {
            // Handle task updates
            // Check if the task data is nested or flat
            const taskData = data.data || data;
            const taskId = taskData.taskId || data.taskId;
            const taskStatus = taskData.status || data.status;
            const taskMessage = taskData.message || data.message;
          const taskDetail = taskData.detail || data.detail;

          if (!taskId || !taskStatus) {
              console.error('Invalid task update received:', data);
              return;
            }
            
            setTasks(prevTasks => {
              const existingTask = prevTasks.find(t => t.id === taskId);
              if (existingTask) {
                // Update existing task - preserve original message
                console.log(`Updating existing task ${taskId} to status: ${taskStatus}`);
                
                // If task is being marked as completed or canceled, store completion time
                const isCompleted = taskStatus === 'completed' || taskStatus === 'canceled' || taskStatus === 'broken';
                const completionTime = isCompleted ? Date.now() : existingTask.completedAt;
                
                // Check if this is the active user-assist task and its status is changing from in-progress
                const wasInProgress = existingTask.status === 'in-progress';
                const isNoLongerInProgress = taskStatus !== 'in-progress';
                
                console.log('Task update check (handleOpenSessionWindow):', {
                  taskId,
                  userAssistActive,
                  userAssistTaskId,
                  wasInProgress,
                  isNoLongerInProgress,
                  currentStatus: existingTask.status,
                  newStatus: taskStatus
                });
                
                const updatedTasks = prevTasks.map(t =>
                  t.id === taskId
                    ? { ...t, status: taskStatus, completedAt: completionTime, detail: taskDetail || t.detail }
                    : t
                );
                
                // SIMPLIFIED CHECK: If this is the active user-assist task and new status is not in-progress, deactivate it
                if (userAssistActive && userAssistTaskId === taskId && taskStatus !== 'in-progress') {
                  console.log('DEACTIVATING USER-ASSIST - active task status changed from in-progress to:', taskStatus);
                  // Deactivate user-assist immediately after state update
                  handleDeactivateUserAssist();
                }
                
                return updatedTasks;
              } else {
                // Check if there's a placeholder task with the same message
                const placeholderTask = prevTasks.find(t =>
                  t.isPlaceholder && t.originalMessage === taskMessage
                );
                
                if (placeholderTask) {
                  // Update placeholder task with real ID and status
                  console.log(`Updating placeholder task ${placeholderTask.id} to real ID ${taskId}`);
                  return prevTasks.map(t =>
                    t.id === placeholderTask.id
                      ? { ...t, id: taskId, status: taskStatus, isPlaceholder: false }
                      : t
                  );
                } else {
                  // New task - assign next sequence number
                  console.log(`Creating new task ${taskId} with status: ${taskStatus}`);
                  const newTask: Task = {
                    id: taskId,
                    status: taskStatus,
                    message: taskMessage,
                    sessionId: sessionId,
                    sessionIp: sessionIp, // Store the IP directly
                    createdAt: Date.now(),
                    completedAt: (taskStatus === 'completed' || taskStatus === 'canceled' || taskStatus === 'broken') ? Date.now() : undefined,
                    sequenceNumber: taskSequenceNumber // Assign current sequence number
                  };
                  
                  // Increment task sequence counter for next task
                  setTaskSequenceNumber(prev => prev + 1);
                  
                  return [...prevTasks, newTask];
                }
              }
            });
          } else if (data.type === 'log') {
            // Handle log messages
            setSessionLogs(prevLogs => ({
              ...prevLogs,
              [sessionId]: [...(prevLogs[sessionId] || []), data.data]
            }));
          } else if (data.type === 'tokenUpdate') {
            // Accumulate per-workspace token delta
            const incomingTotal = typeof data.total === 'number' ? data.total : 0;
            const prevTotal = lastServerTokenTotalRef.current[sessionIp];
            lastServerTokenTotalRef.current[sessionIp] = incomingTotal;
            const delta = prevTotal === undefined ? incomingTotal : Math.max(0, incomingTotal - prevTotal);
            if (delta > 0) {
              setTokenUsage(prev => prev + delta);
            }
          }

          // Forward execution engine updates with the owning session id so the
          // SettingsPanel can scope them to the currently selected session.
          if ((window as any).handleExecutionEngineUpdate && typeof (window as any).handleExecutionEngineUpdate === 'function') {
            (window as any).handleExecutionEngineUpdate(data, sessionId);
          }
        } catch (error) {
          console.error('Error parsing WebSocket message:', message, error);
        }
      };
      
      ws.onclose = () => {
        console.log(`Disconnected from server ${sessionIp}`);
        setSessions(prevSessions =>
          prevSessions.map(s =>
            s.id === sessionId
              ? { ...s, isConnected: false, ws: undefined }
              : s
          )
        );
        
        // Start ping mechanism to check when server comes back online
        startServerPing(newSession);
      };
      
      ws.onerror = (error) => {
        console.error(`WebSocket error for ${sessionIp}:`, error);
        setServerOffline(true);
        setTimeout(() => setServerOffline(false), 1000);

        if (!wsHasConnected && !newSession.connectErrorNotified) {
          newSession.connectErrorNotified = true;
          showToast(`Cannot connect to ${sessionIp}. Check that the backend is running and reachable.`, 'error');
        }
      };
      
      // Store the WebSocket in the session
      newSession.ws = ws;
      
      // Start server ping mechanism
      startServerPing(newSession);
    }
  };

  // Get selected session IP
  const getSelectedSessionIp = () => {
    const selectedSession = sessions.find(session => session.id === selectedSessionId);
    return selectedSession ? selectedSession.ip : null;
  };

  // Get in-progress task for selected session
  const getInProgressTaskForSelectedSession = () => {
    return tasks.find(task => 
      task.status === 'in-progress' && task.sessionId === selectedSessionId
    );
  };

  // Listen for events from Toolbar
  useEffect(() => {
    const handleConnectSessionEvent = (event: any) => {
      handleConnectSession(event.detail);
    };

    const handleTakeScreenshotEvent = (event: any) => {
      const selectedSession = sessions.find(s => s.id === selectedSessionId);
      if (selectedSession) {
        // Trigger screenshot for selected session
        const imgElement = document.querySelector(`[data-session-id="${selectedSession.id}"] .screenshot-img`) as HTMLImageElement;
        if (imgElement) {
          fetch(CONFIG.getHttpUrl(selectedSession.ip, '/screenshot'))
            .then(response => response.blob())
            .then(blob => {
              const imageUrl = URL.createObjectURL(blob);
              imgElement.src = imageUrl;
            })
            .catch(error => console.error('Error taking screenshot:', error));
        }
      }
    };

    const handleToggleVideoEvent = (event: any) => {
      const selectedSession = sessions.find(s => s.id === selectedSessionId);
      if (selectedSession) {
        if (selectedSession.videoInterval) {
          // Stop video
          clearInterval(selectedSession.videoInterval);
          selectedSession.videoInterval = undefined;
        } else {
          // Start video streaming
          const interval = setInterval(async () => {
            try {
              const response = await fetch(CONFIG.getHttpUrl(selectedSession.ip, '/screenshot'));
              if (!response.ok) throw new Error(`Failed to fetch screenshot from ${selectedSession.ip}`);

              const blob = await response.blob();
              const imageUrl = URL.createObjectURL(blob);
              
              const imgElement = document.querySelector(`[data-session-id="${selectedSession.id}"] .screenshot-img`) as HTMLImageElement;
              if (imgElement) {
                imgElement.src = imageUrl;
              }
            } catch (error) {
              console.error(`Error streaming from ${selectedSession.ip}:`, error);
            }
          }, 1000 / 10) as unknown as number; // 10 FPS default

          selectedSession.videoInterval = interval;
        }
      }
    };

    const handleMouseMoveEvent = (event: any) => {
      console.log('Mouse move event received:', event.detail);
      const selectedSession = sessions.find(s => s.id === selectedSessionId);
      
      if (!selectedSession) {
        console.error('Cannot send mouse move: No session selected');
        showToast('Please select a session before using mouse controls', 'error');
        return;
      }
      
      if (!selectedSession.isConnected) {
        console.error('Cannot send mouse move: Session is not connected');
        showToast('Selected session is not connected. Please wait for connection.', 'error');
        return;
      }
      
      // Use HTTP request instead of WebSocket (matching original JavaScript)
      fetch(CONFIG.getHttpUrl(selectedSession.ip, `/mouse-input?x=${event.detail.x}&y=${event.detail.y}`))
        .then(response => {
          if (!response.ok) {
            throw new Error(`Failed to send mouse move to ${selectedSession.ip}`);
          }
          console.log(`Successfully sent mouse move to ${selectedSession.ip}: x=${event.detail.x}, y=${event.detail.y}`);
        })
        .catch(error => {
          console.error(`Error sending mouse move to ${selectedSession.ip}:`, error);
          showToast(`Failed to send mouse move: ${error.message}`, 'error');
        });
    };

    const handleMouseClickEvent = (event: any) => {
      console.log('Mouse click event received:', event.detail);
      const selectedSession = sessions.find(s => s.id === selectedSessionId);
      
      if (!selectedSession) {
        console.error('Cannot send mouse click: No session selected');
        showToast('Please select a session before using mouse controls', 'error');
        return;
      }
      
      if (!selectedSession.isConnected) {
        console.error('Cannot send mouse click: Session is not connected');
        showToast('Selected session is not connected. Please wait for connection.', 'error');
        return;
      }
      
      // Use HTTP request instead of WebSocket (matching original JavaScript)
      fetch(CONFIG.getHttpUrl(selectedSession.ip, '/mouse-click'))
        .then(response => {
          if (!response.ok) {
            throw new Error(`Failed to send mouse click to ${selectedSession.ip}`);
          }
          console.log(`Successfully sent mouse click to ${selectedSession.ip}`);
        })
        .catch(error => {
          console.error(`Error sending mouse click to ${selectedSession.ip}:`, error);
          showToast(`Failed to send mouse click: ${error.message}`, 'error');
        });
    };

    document.addEventListener('connectSession', handleConnectSessionEvent);
    document.addEventListener('takeScreenshot', handleTakeScreenshotEvent);
    document.addEventListener('toggleVideo', handleToggleVideoEvent);
    document.addEventListener('mouseMove', handleMouseMoveEvent);
    document.addEventListener('mouseClick', handleMouseClickEvent);
    
    return () => {
      document.removeEventListener('connectSession', handleConnectSessionEvent);
      document.removeEventListener('takeScreenshot', handleTakeScreenshotEvent);
      document.removeEventListener('toggleVideo', handleToggleVideoEvent);
      document.removeEventListener('mouseMove', handleMouseMoveEvent);
      document.removeEventListener('mouseClick', handleMouseClickEvent);
    };
  }, [sessions, selectedSessionId]);

  // Function to navigate between sessions
  const navigateSession = (direction: string) => {
    // If no session is currently selected, select first one
    if (!selectedSessionId && sessions.length > 0) {
      const firstSessionId = sessions[0].id;
      handleSessionSelect(firstSessionId);
      return;
    }
    
    // Find currently selected session
    const currentSession = sessions.find((s: Session) => s.id === selectedSessionId);
    if (!currentSession) return;
    
    // Get all visible session elements
    const sessionElements = Array.from(document.querySelectorAll('.session-container:not([style*="display: none"])')) as HTMLElement[];
    if (sessionElements.length === 0) return;
    
    // Find index of current session in visible sessions
    const currentIndex = sessionElements.findIndex((el: HTMLElement) => el.dataset.sessionId === selectedSessionId);
    if (currentIndex === -1) return;
    
    // Use the same grid the sessions are laid out in, so arrow keys follow
    // what is on screen (a widened last row still counts as one row).
    const stageElement = mainContentRef.current;
    const grid = computeSessionGrid(
      sessionElements.length,
      stageElement?.clientWidth ?? 0,
      stageElement?.clientHeight ?? 0,
    );
    const cols = grid.cols;
    const rows = grid.rows;
    
    // Calculate target position based on direction
    let targetIndex = currentIndex;
    
    // Check if we're in mobile mode (sessions stacked vertically)
    const isMobileMode = window.innerWidth < 1100 || settingsOpen;
    
    // In mobile mode, simply move up/down through the stack
    if (isMobileMode) {
      if (direction === 'up') {
        targetIndex = Math.max(0, currentIndex - 1);
      } else if (direction === 'down') {
        targetIndex = Math.min(sessionElements.length - 1, currentIndex + 1);
      }
    } else {
      // Desktop mode - use grid navigation
      let targetRow = Math.floor(currentIndex / cols);
      let targetCol = currentIndex % cols;
      
      switch(direction) {
        case 'up':
          targetRow = Math.max(0, targetRow - 1);
          break;
        case 'down':
          targetRow = Math.min(rows - 1, targetRow + 1);
          break;
        case 'left':
          targetCol = Math.max(0, targetCol - 1);
          break;
        case 'right':
          targetCol = Math.min(cols - 1, targetCol + 1);
          break;
      }
      
      // Calculate new index. A widened last row has fewer items than columns:
      // going down from the right column lands on that row's (widened) last item.
      targetIndex = targetRow * cols + targetCol;
      const targetRowEnd = Math.min(targetRow * cols + cols, sessionElements.length) - 1;
      if (targetIndex > targetRowEnd) targetIndex = targetRowEnd;
    }
    
    // Make sure target index is valid
    if (targetIndex >= 0 && targetIndex < sessionElements.length) {
      const targetSessionId = sessionElements[targetIndex].dataset.sessionId;
      if (targetSessionId) {
        handleSessionSelect(targetSessionId);
        
        // Scroll selected session into view if needed
        const targetElement = sessionElements[targetIndex];
        targetElement.scrollIntoView({
          behavior: 'smooth',
          block: 'nearest',
          inline: 'nearest'
        });
        
        // In mobile mode, also ensure session is fully visible
        const isMobileMode = window.innerWidth < 1100 || settingsOpen;
        if (isMobileMode) {
          // Check if session is partially visible
          const targetRect = targetElement.getBoundingClientRect();
          const mainContentRect = mainContentRef.current?.getBoundingClientRect();
          
          if (mainContentRect && targetRect) {
            // If any part of the session is outside the visible viewport, scroll more
            const isVisible = (
              targetRect.top >= mainContentRect.top &&
              targetRect.bottom <= mainContentRect.top + mainContentRect.height
            );
            
            if (!isVisible) {
              // Add a small delay to ensure DOM has updated after selection
              setTimeout(() => {
                targetElement.scrollIntoView({
                  behavior: 'smooth',
                  block: 'center',
                  inline: 'nearest'
                });
              }, 100);
            }
          }
        }
      }
    }
  };

  // Global keyboard shortcuts (only active when workspace is expanded; Alt+W toggle is handled in App.tsx)
  useEffect(() => {
    if (!isExpanded) return;
    const handleKeyDown = (event: KeyboardEvent) => {
      // Check if any input, textarea, select, or contentEditable element is focused
      const activeEl = document.activeElement as HTMLElement | null;
      const activeTag = activeEl?.tagName;
      const isChatInputFocused = activeEl === document.getElementById('llmChatInput');
      const isAnyInputFocused =
        activeTag === 'INPUT' ||
        activeTag === 'TEXTAREA' ||
        activeTag === 'SELECT' ||
        Boolean(activeEl?.isContentEditable);
      
      // Handle ESC key to blur input fields
      if (event.key === 'Escape') {
        if (isAnyInputFocused && activeEl) {
          event.preventDefault();
          activeEl.blur();
          return;
        }
      }
      
      // Track space key for Space+H/L combination
      if (event.code === 'Space') {
        if (!event.repeat) {
          spaceKeyPressedRef.current = true;
        }
        // Prevent default space bar behavior (scrolling) when settings is open and chat input is NOT focused
        if (settingsOpen && !isChatInputFocused) {
          event.preventDefault();
        }
        return;
      }
      
      // Handle Space+H/L for settings tab navigation (without releasing space)
      // Only allow these shortcuts when settings is open and chat input is NOT focused
      if (spaceKeyPressedRef.current && settingsOpen && !isChatInputFocused) {
        if (event.key === 'h' || event.key === 'H') {
          event.preventDefault();
          handleSettingsTabNavigation('left');
          return;
        } else if (event.key === 'l' || event.key === 'L') {
          event.preventDefault();
          handleSettingsTabNavigation('right');
          return;
        }
      }
      
      // Allow session navigation hotkeys even when settings is open (but not when input fields are focused)
      if (!isAnyInputFocused) {
        // Fullscreen shortcut (F key)
        if (event.key === 'f' || event.key === 'F') {
          event.preventDefault(); // Prevent default browser behavior
          
          // Check if we're already in fullscreen mode
          const isFullscreen = !!(document.fullscreenElement ||
                                (document as any).webkitFullscreenElement ||
                                (document as any).mozFullScreenElement ||
                                (document as any).msFullscreenElement);
          
          if (isFullscreen) {
            // Exit fullscreen mode
            if (document.exitFullscreen) {
              document.exitFullscreen();
            } else if ((document as any).webkitExitFullscreen) {
              (document as any).webkitExitFullscreen();
            } else if ((document as any).mozCancelFullScreen) {
              (document as any).mozCancelFullScreen();
            } else if ((document as any).msExitFullscreen) {
              (document as any).msExitFullscreen();
            }
          } else {
            // Enter fullscreen mode for selected session
            const selectedSession = sessions.find((s: Session) => s.id === selectedSessionId);
            if (selectedSession) {
              const sessionElement = document.querySelector(`[data-session-id="${selectedSession.id}"]`) as HTMLElement;
              if (sessionElement) {
                const screenshotContainer = sessionElement.querySelector('.screenshot-container') as HTMLElement;
                if (screenshotContainer) {
                  if (screenshotContainer.requestFullscreen) {
                    screenshotContainer.requestFullscreen();
                  } else if ((screenshotContainer as any).webkitRequestFullscreen) {
                    (screenshotContainer as any).webkitRequestFullscreen();
                  } else if ((screenshotContainer as any).mozRequestFullScreen) {
                    (screenshotContainer as any).mozRequestFullScreen();
                  } else if ((screenshotContainer as any).msRequestFullscreen) {
                    (screenshotContainer as any).msRequestFullscreen();
                  }
                }
              }
            }
          }
        }
        
        // Maximize shortcut (M key)
        if (event.key === 'm' || event.key === 'M') {
          event.preventDefault(); // Prevent default browser behavior
          
          // Blur any potentially focused elements to prevent outline on settings button
          if (document.activeElement) {
            (document.activeElement as HTMLElement).blur();
          }
          
          // Maximize selected session
          const selectedSession = sessions.find((s: Session) => s.id === selectedSessionId);
          if (selectedSession) {
            handleSessionMaximize(selectedSession.id);
            console.log(`Maximized session: ${selectedSession.id}`);
          } else {
            console.log('No session selected to maximize');
          }
        }
        
        // Settings shortcut (S key)
        if (event.key === 's' || event.key === 'S') {
          event.preventDefault(); // Prevent default browser behavior
          event.stopPropagation(); // Stop event propagation
          console.log('S key pressed, toggling settings'); // Add debug log
          handleToggleSettings();
        }
        
        // Chat input focus shortcut (C key)
        if (event.key === 'c' || event.key === 'C') {
          event.preventDefault(); // Prevent default browser behavior
          
          // Focus on the chat input textarea
          const chatInput = document.getElementById('llmChatInput') as HTMLTextAreaElement;
          if (chatInput) {
            chatInput.focus();
          }
        }
        
        // Tasks maximize toggle (T key)
        if (event.key === 't' || event.key === 'T') {
          event.preventDefault(); // Prevent default browser behavior
          handleToggleTasksMaximize();
        }
        
        // User-assist toggle (Ctrl+U)
        if (event.ctrlKey && (event.key === 'u' || event.key === 'U')) {
          event.preventDefault();
          event.stopPropagation();
          
          if (userAssistActive) {
            // User-assist is active, deactivate it
            console.log('✓ User-assist is active, deactivating...');
            handleDeactivateUserAssist();
          } else {
            // User-assist is not active, try to activate it for current session's in-progress task
            const selectedSession = sessions.find((s: Session) => s.id === selectedSessionId);
            if (selectedSession) {
              const inProgressTask = tasks.find((task: Task) =>
                task.status === 'in-progress' && task.sessionId === selectedSessionId
              );
              
              if (inProgressTask) {
                console.log('✓ Found in-progress task, activating user-assist:', inProgressTask.id);
                handleActivateUserAssist(inProgressTask.id);
              } else {
                console.log('✗ No in-progress task found for selected session');
              }
            } else {
              console.log('✗ No session selected');
            }
          }
        }
        
        // Clear chat with Ctrl+L
        if (event.ctrlKey && (event.key === 'l' || event.key === 'L')) {
          event.preventDefault();
          event.stopPropagation();
          
          // Clear the chat input
          const chatInput = document.getElementById('llmChatInput') as HTMLTextAreaElement;
          if (chatInput) {
            chatInput.value = '';
            // Trigger onChange event to update React state
            const changeEvent = new Event('input', { bubbles: true });
            chatInput.dispatchEvent(changeEvent);
          }
        }
        
        // Vim-style session navigation with Ctrl+hjkl
        if (event.ctrlKey && !isAnyInputFocused) {
          let direction: string | null = null;
          
          // Check if we're in mobile mode (sessions stacked vertically)
          const isMobileMode = window.innerWidth < 1100 || settingsOpen;
          
          // Map vim keys to directions based on layout mode
          switch(event.key.toLowerCase()) {
            case 'h':
              direction = isMobileMode ? 'up' : 'left'; // In mobile mode, H goes up (previous session)
              break;
            case 'j':
              direction = 'down'; // J always goes down (next session)
              break;
            case 'k':
              direction = 'up'; // K always goes up (previous session)
              break;
            case 'l':
              direction = isMobileMode ? 'down' : 'right'; // In mobile mode, L goes down (next session)
              break;
          }
          
          // Allow vim navigation in mobile mode even when settings is open, but not in desktop mode
          if (direction && (isMobileMode || !settingsOpen)) {
            event.preventDefault();
            navigateSession(direction);
          }
        }
      }
    };
    
    const handleKeyUp = (event: KeyboardEvent) => {
      if (event.code === 'Space') {
        spaceKeyPressedRef.current = false;
      }
    };
    
    document.addEventListener('keydown', handleKeyDown);
    document.addEventListener('keyup', handleKeyUp);
    
    return () => {
      document.removeEventListener('keydown', handleKeyDown);
      document.removeEventListener('keyup', handleKeyUp);
    };
  }, [sessions, selectedSessionId, userAssistActive, tasks, settingsOpen, sessionSettingsTabs, isExpanded, onZoomOut]);

  return (
    <div className={`main-wrapper ${settingsOpen ? 'settings-open' : ''}`}>
      {isExpanded && (
        <button
          type="button"
          className="workspace-zoom-out-btn"
          onClick={onZoomOut}
          title="Zoom out to Workspaces (Alt+W)"
        >
          <span>⤢ {workspaceName}</span>
          <span className="workspace-zoom-out-kbd">Alt+W</span>
        </button>
      )}
      <div className="left-sidebar">
        <Toolbar
          selectedSessionIp={getSelectedSessionIp()}
          userAssistActive={userAssistActive}
          onSendMessage={handleSendMessage}
          onToggleSettings={handleToggleSettings}
          onToggleUserAssist={handleDeactivateUserAssist}
          serverOffline={serverOffline}
          tasks={tasks}
          onCancelTask={handleCancelTask}
          onActivateUserAssist={handleActivateUserAssist}
          onOpenSessionWindow={handleOpenSessionWindow}
          userAssistTaskCard={userAssistTaskCard}
          onDeactivateUserAssist={handleDeactivateUserAssist}
          networkUsage={networkUsage}
          tokenUsage={tokenUsage}
          selectedFps={selectedFps}
          onFpsChange={handleFpsChange}
          sessions={sessions}
          selectedSessionId={selectedSessionId}
          availableModels={availableModels}
          selectedModel={selectedModel}
          onSelectModel={handleSelectModel}
          selectedThinkingLevel={selectedThinkingLevel}
          onSelectThinkingLevel={handleSelectThinkingLevel}
          availableEngines={availableEngines}
          selectedEngineName={selectedEngineName}
          selectedEngineVersion={selectedEngineVersion}
          onSelectEngine={handleSelectEngine}
          starredModels={starredModels}
          onToggleStarModel={onToggleStarModel}
          inventoryServers={inventoryServers}
          workspaceId={workspaceId}
        />
      </div>
      
      <div
        ref={mainContentRef}
        className={`main-content ${settingsOpen ? 'mobile-mode' : ''}`}
        id="mainContent"
        data-session-count={sessions.length.toString()}
        // A maximized session is laid out by CSS (:has(.maximized)).
        style={anySessionMaximized ? undefined : gridStyle(sessionGrid)}
      >
        {sessions.map((session, sessionIndex) => {
          // Check if this session should have golden border when user-assist is active
          // Find the task associated with user-assist
          const userAssistTask = userAssistTaskId ? tasks.find(t => t.id === userAssistTaskId) : null;
          // Find the session associated with that task
          const userAssistSessionId = userAssistTask?.sessionId;
          // Check if current session matches the user-assist session
          const shouldHaveGoldenBorder = userAssistActive && userAssistSessionId === session.id;
          
          return (
            <SessionContainer
              key={session.id}
              session={session}
              isSelected={session.id === selectedSessionId}
              isUserAssistSelected={shouldHaveGoldenBorder}
              userAssistActive={userAssistActive}
              onSelect={handleSessionSelect}
              onClose={handleSessionClose}
              onToggleMaximize={handleSessionMaximize}
              onActivateUserAssist={handleActivateUserAssist}
              onNetworkUpdate={handleNetworkUpdate}
              inProgressTask={getInProgressTaskForSelectedSession()}
              selectedFps={selectedFps}
              gridSpan={sessionGrid.spans[sessionIndex]}
              onSaveRecording={onSaveRecording}
            />
          );
        })}
      </div>
      
      <ConnectionOverlay
        selectedSessionId={selectedSessionId}
        userAssistActive={userAssistActive}
        userAssistTaskId={userAssistTaskId}
        sessions={sessions}
        settingsOpen={settingsOpen}
        tasks={tasks}
        isExpanded={isExpanded}
        previewScale={previewScale}
        layoutVersion={`${stageSize.width}x${stageSize.height}:${sessionGrid.gridCols}:${sessionGrid.spans.join('.')}`}
      />
      
      <SettingsPanel
        isOpen={settingsOpen}
        onClose={handleToggleSettings}
        logs={selectedSessionId ? (sessionLogs[selectedSessionId] || []) : []}
        tokenUsage={tokenUsage}
        activeTab={selectedSessionId ? (sessionSettingsTabs[selectedSessionId] || 'execution') : 'execution'}
        onTabChange={(tab) => {
          if (selectedSessionId) {
            onChangeSessionSettingsTab(selectedSessionId, tab);
          }
        }}
        selectedSessionId={selectedSessionId}
        selectedSessionIp={selectedSessionId ? (sessions.find(s => s.id === selectedSessionId)?.ip || null) : null}
        tasks={tasks}
        selectedEngineName={selectedEngineName}
      />
      
      {/* Toast notification container */}
      <div className="toast-container" id="toastContainer"></div>
    </div>
  );
};

export default WorkspaceApp;
