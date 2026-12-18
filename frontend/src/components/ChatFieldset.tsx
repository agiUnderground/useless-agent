import React, { useState, useEffect, useRef } from 'react';
import { ExecutionEngineOption } from '../api';
import './ChatFieldset.css';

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
  model?: string;
  sessionId?: string;
  sessionIp?: string; // Store the IP directly to preserve session info
  sequenceNumber?: number;
  createdAt?: number;
  completedAt?: number; // Store when task was completed or cancelled
  timerInterval?: number;
  isPlaceholder?: boolean; // Flag to identify placeholder tasks
  originalMessage?: string; // Store original message to match with backend response
}

interface ChatFieldsetProps {
  selectedSessionIp: string | null;
  userAssistActive: boolean;
  onSendMessage: (message: string, isUserAssist: boolean) => Promise<boolean>;
  onToggleSettings: () => void;
  onToggleUserAssist: (taskId?: string, event?: React.MouseEvent) => void;
  serverOffline: boolean;
  selectedSessionId?: string | null;
  tasks?: Task[];
  onActivateUserAssist?: (taskId: string, event?: React.MouseEvent) => void;
  onDeactivateUserAssist?: () => void;
  availableModels?: ModelOption[];
  selectedModel?: string;
  onSelectModel?: (modelId: string, provider: string) => void;
  selectedThinkingLevel?: string;
  onSelectThinkingLevel?: (level: string) => void;
  availableEngines?: ExecutionEngineOption[];
  selectedEngineName?: string;
  selectedEngineVersion?: string;
  onSelectEngine?: (name: string, version: string) => void;
  /** "<provider>/<model id>" keys starred by the user; listed first in the picker. */
  starredModels?: string[];
  onToggleStarModel?: (key: string) => void;
}

const modelKey = (m: ModelOption): string => `${m.provider}/${m.id}`;

const ChatFieldset: React.FC<ChatFieldsetProps> = ({
  selectedSessionIp,
  userAssistActive,
  onSendMessage,
  onToggleSettings,
  onToggleUserAssist,
  serverOffline,
  selectedSessionId,
  tasks = [],
  onActivateUserAssist,
  onDeactivateUserAssist,
  availableModels = [],
  selectedModel = '',
  onSelectModel,
  selectedThinkingLevel = '',
  onSelectThinkingLevel,
  availableEngines = [],
  selectedEngineName = '',
  selectedEngineVersion = '',
  onSelectEngine,
  starredModels = [],
  onToggleStarModel
}) => {
  const [message, setMessage] = useState('');
  const [modelMenuOpen, setModelMenuOpen] = useState(false);
  const [engineMenuOpen, setEngineMenuOpen] = useState(false);
  const textareaRef = useRef<HTMLTextAreaElement>(null);
  const modelSelectorRef = useRef<HTMLDivElement>(null);
  const engineSelectorRef = useRef<HTMLDivElement>(null);

  // Close model/engine dropdowns when clicking outside or pressing Escape
  useEffect(() => {
    if (!modelMenuOpen && !engineMenuOpen) return;
    const handleClickOutside = (e: MouseEvent) => {
      if (modelSelectorRef.current && !modelSelectorRef.current.contains(e.target as Node)) {
        setModelMenuOpen(false);
      }
      if (engineSelectorRef.current && !engineSelectorRef.current.contains(e.target as Node)) {
        setEngineMenuOpen(false);
      }
    };
    const handleEsc = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        setModelMenuOpen(false);
        setEngineMenuOpen(false);
      }
    };
    document.addEventListener('mousedown', handleClickOutside);
    document.addEventListener('keydown', handleEsc);
    return () => {
      document.removeEventListener('mousedown', handleClickOutside);
      document.removeEventListener('keydown', handleEsc);
    };
  }, [modelMenuOpen, engineMenuOpen]);

  // Voice input: the browser's speech recognizer transcribes live; every
  // finished sentence is sent as its own task at once (the execution engine
  // decides what to do with each sentence, in order), while the words still
  // being said are shown in the field.
  const [listening, setListening] = useState(false);
  const [speechSupported] = useState(() => typeof window !== 'undefined' && Boolean((window as any).SpeechRecognition || (window as any).webkitSpeechRecognition));
  const recognizerRef = useRef<any>(null);
  const restartTimerRef = useRef<number | null>(null);
  const committedRef = useRef('');
  const listeningRef = useRef(false);
  const messageRef = useRef(message);
  messageRef.current = message;
  const onSendMessageRef = useRef(onSendMessage);
  onSendMessageRef.current = onSendMessage;
  const userAssistActiveRef = useRef(userAssistActive);
  userAssistActiveRef.current = userAssistActive;

  const stopListening = () => {
    listeningRef.current = false;
    setListening(false);
    if (restartTimerRef.current !== null) {
      window.clearTimeout(restartTimerRef.current);
      restartTimerRef.current = null;
    }
    try {
      recognizerRef.current?.stop();
    } catch {
      /* not running */
    }
    recognizerRef.current = null;
    committedRef.current = '';
  };

  const startListening = async () => {
    const SR = (window as any).SpeechRecognition || (window as any).webkitSpeechRecognition;
    if (!SR) return;
    // The browser asks for the microphone here (once), before speech starts.
    // It only can on a secure page; and a block stored for this site is not
    // asked about again — both are said plainly instead of "denied".
    if (typeof window.isSecureContext === 'undefined' || !window.isSecureContext || !navigator.mediaDevices) {
      alert('Voice input needs a secure page: open this app over HTTPS or from http://localhost (the browser gives microphone access to no other page).');
      return;
    }
    try {
      const stream = await navigator.mediaDevices.getUserMedia({ audio: true });
      stream.getTracks().forEach((t) => t.stop());
    } catch (e) {
      const blocked = e instanceof DOMException && (e.name === 'NotAllowedError' || e.name === 'SecurityError');
      const noDevice = e instanceof DOMException && e.name === 'NotFoundError';
      alert(
        noDevice
          ? 'The browser finds no microphone on this machine (Linux browsers need PulseAudio/PipeWire and an input device): check about:support → Media, or use a browser on a machine that has a microphone.'
          : blocked
          ? 'Microphone access is blocked for this site and the browser will not ask again: click the permissions icon at the left of the address bar, allow the microphone, and reload.'
          : 'Microphone access failed: ' + (e instanceof Error ? e.message : String(e)),
      );
      return;
    }
    const rec = new SR();
    rec.continuous = true;
    rec.interimResults = true;
    rec.lang = navigator.language || 'en-US';
    committedRef.current = messageRef.current ? messageRef.current.trim() : '';
    rec.onresult = (event: any) => {
      let interim = '';
      for (let i = event.resultIndex; i < event.results.length; i++) {
        const res = event.results[i];
        const transcript = (res[0]?.transcript ?? '').trim();
        if (!transcript) continue;
        if (res.isFinal) {
          // SpeechRecognition marks a result final after the speaker finishes
          // an utterance (even short commands like "open file manager" without
          // punctuation). Send immediately via fresh refs and clear the buffer.
          const full = [committedRef.current, transcript].filter(Boolean).join(' ').replace(/\s+/g, ' ').trim();
          if (full) {
            committedRef.current = '';
            setMessage('');
            void onSendMessageRef.current(full, userAssistActiveRef.current);
          }
        } else {
          interim = interim ? `${interim} ${transcript}` : transcript;
        }
      }
      if (interim || committedRef.current) {
        setMessage([committedRef.current, interim].filter(Boolean).join(' ').replace(/\s+/g, ' ').trim());
      }
    };
    rec.onerror = (event: any) => {
      const code = String(event?.error ?? '');
      if (code === 'no-speech' || code === 'aborted') {
        return;
      }
      listeningRef.current = false;
      setListening(false);
      if (code === 'not-allowed' || code === 'service-not-allowed') {
        alert('Microphone or speech recognition permission was denied by the browser.');
      } else if (code === 'audio-capture') {
        alert('No microphone audio could be captured. Check that a microphone is connected and selected.');
      } else if (code === 'network') {
        alert('Browser speech recognition requires network access to the browser speech service.');
      }
    };
    rec.onend = () => {
      // The recognizer stops after a pause; keep listening until stopped, with
      // a short delay so transient errors never spin in a tight restart loop.
      if (listeningRef.current && recognizerRef.current === rec) {
        restartTimerRef.current = window.setTimeout(() => {
          restartTimerRef.current = null;
          if (!listeningRef.current || recognizerRef.current !== rec) return;
          try {
            rec.start();
          } catch {
            /* already started */
          }
        }, 250);
      }
    };
    recognizerRef.current = rec;
    listeningRef.current = true;
    setListening(true);
    try {
      rec.start();
    } catch {
      /* already started */
    }
  };

  useEffect(() => () => stopListening(), []);

  // Handle message submission
  const handleSubmit = async (e?: React.FormEvent) => {
    if (e) {
      e.preventDefault();
    }
    
    if (message.trim()) {
      // Only clear the message if sending was successful
      const wasSuccessful = await onSendMessage(message, userAssistActive);
      if (wasSuccessful) {
        committedRef.current = '';
        setMessage('');
      }
    }
  };

  // Function for smart scrolling based on task position
  const smartScrollToTask = (taskCardElement: HTMLElement, tasksContainerElement: HTMLElement) => {
    const taskCards = Array.from(tasksContainerElement.querySelectorAll('.task-card'));
    const taskIndex = taskCards.indexOf(taskCardElement);
    const totalTasks = taskCards.length;
    
    if (taskIndex === 0) {
      // First task - scroll to top
      tasksContainerElement.scrollTo({ top: 0, behavior: 'smooth' });
    } else if (taskIndex === totalTasks - 1) {
      // Last task - scroll to bottom
      tasksContainerElement.scrollTo({ top: tasksContainerElement.scrollHeight, behavior: 'smooth' });
    } else {
      // Middle task - scroll to center
      const taskRect = taskCardElement.getBoundingClientRect();
      const containerRect = tasksContainerElement.getBoundingClientRect();
      const containerCenter = containerRect.height / 2;
      const taskCenter = taskRect.top - containerRect.top + taskRect.height / 2;
      const scrollOffset = taskCenter - containerCenter;
      
      tasksContainerElement.scrollBy({ top: scrollOffset, behavior: 'smooth' });
    }
  };

  // Handle keyboard shortcuts
  const handleKeyDown = (e: React.KeyboardEvent) => {
    if (e.key === 'Enter' && !e.shiftKey) {
      e.preventDefault();
      handleSubmit();
    } else if (e.key === 'Escape' && userAssistActive) {
      e.preventDefault();
      onToggleUserAssist();
    } else if (e.ctrlKey && e.key === 'u') {
      e.preventDefault();
      
      if (userAssistActive) {
        // User-assist is active, deactivate it
        if (onDeactivateUserAssist) {
          onDeactivateUserAssist();
        }
      } else {
        // User-assist is not active, try to activate it for current session's in-progress task
        if (selectedSessionId && onActivateUserAssist) {
          const inProgressTask = tasks.find(task =>
            task.status === 'in-progress' && task.sessionId === selectedSessionId
          );
          
          if (inProgressTask) {
            // Scroll to the task before activating user-assist
            const taskCardElement = document.querySelector(`[data-task-id="${inProgressTask.id}"]`) as HTMLElement;
            const tasksContainerElement = document.getElementById('tasksContainer') as HTMLElement;
            
            if (tasksContainerElement && taskCardElement) {
              // Smart scroll based on task position
              smartScrollToTask(taskCardElement, tasksContainerElement);
              
              // Show tasks section if it's not visible
              const tasksSectionElement = document.getElementById('tasksSection');
              if (tasksSectionElement) {
                tasksSectionElement.classList.add('visible');
              }
              
              // Activate user-assist after a small delay to allow scrolling to complete
              setTimeout(() => {
                onActivateUserAssist(inProgressTask.id);
              }, 300);
            } else {
              // Fallback if elements not found
              onActivateUserAssist(inProgressTask.id);
            }
          }
        }
      }
    } else if (e.ctrlKey && (e.key === 'l' || e.key === 'L')) {
      e.preventDefault();
      setMessage('');
    }
  };

  // Focus textarea when user-assist is activated
  useEffect(() => {
    if (userAssistActive && textareaRef.current) {
      textareaRef.current.focus();
    }
  }, [userAssistActive]);

  return (
    <fieldset
      id="chatFieldset"
      className={`chat-fieldset ${serverOffline ? 'server-offline' : ''} ${userAssistActive ? 'user-assist-active' : ''}`}
    >
      <legend>
        Chat
        {userAssistActive && (
          <span className="chat-assist-badge" id="chatAssistBadge">
            User Assist
          </span>
        )}
      </legend>
      
      {/* Chat header with settings button and session IP */}
      <div className="chat-header">
        <button
          className="settings-button"
          id="settingsBtn"
          onClick={onToggleSettings}
        >
          Settings
        </button>
        
        <div
          id="selectedSessionIp"
          className="selected-session-ip"
          style={{ display: selectedSessionIp ? 'block' : 'none' }}
        >
          Session: <span id="selectedIpText">{selectedSessionIp}</span>
        </div>
      </div>

      {/* Execution engine + model selectors positioned below Settings and Session */}
      <div className="chat-selectors">
        {/* Execution engine selector, placed left of the model selector */}
        <div className="engine-selector-wrapper" ref={engineSelectorRef}>
          <button
            type="button"
            className="model-selector-button engine-selector-button"
            id="executionEngineSelectorBtn"
            onClick={() => setEngineMenuOpen(prev => !prev)}
            title={
              selectedEngineName
                ? `Selected execution engine: ${selectedEngineName} v${selectedEngineVersion}`
                : 'Select execution engine'
            }
          >
            <span className="model-selector-label">
              {selectedEngineName
                ? `${selectedEngineName} · v${selectedEngineVersion}`
                : 'Engine'}
            </span>
            <span className="model-selector-caret">{engineMenuOpen ? '▲' : '▼'}</span>
          </button>

          {engineMenuOpen && (
            <div className="model-dropdown-menu engine-dropdown-menu" role="listbox" aria-label="Available execution engines">
              <div className="model-dropdown-list">
                {availableEngines.length === 0 ? (
                  <div className="model-dropdown-empty">No engines available</div>
                ) : (
                  availableEngines.map(engine => {
                    const isSelected =
                      engine.name === selectedEngineName &&
                      (!selectedEngineVersion || engine.version === selectedEngineVersion);
                    return (
                      <button
                        key={`${engine.name}:${engine.version}`}
                        type="button"
                        role="option"
                        aria-selected={isSelected}
                        className={`model-dropdown-item ${isSelected ? 'selected' : ''}`}
                        title={engine.description || `${engine.name} v${engine.version}`}
                        onClick={() => {
                          if (onSelectEngine) {
                            onSelectEngine(engine.name, engine.version);
                          }
                          setEngineMenuOpen(false);
                        }}
                      >
                        <span className="model-item-main">
                          <span className="model-item-name">{engine.name}</span>
                          <span className="model-item-provider">v{engine.version}</span>
                        </span>
                      </button>
                    );
                  })
                )}
              </div>
            </div>
          )}
        </div>

        {/* Model selector */}
        <div className="model-selector-wrapper" ref={modelSelectorRef}>
        {(() => {
          const currentModelObj = availableModels.find(m => m.id === selectedModel);
          const thinkingLevels = currentModelObj?.thinkingLevels || [];
          // Starred models always come first; then models with credentials,
          // then free models (Array.prototype.sort is stable).
          const starredSet = new Set(starredModels);
          const sortedModels = [...availableModels].sort(
            (a, b) =>
              Number(starredSet.has(modelKey(b))) - Number(starredSet.has(modelKey(a))) ||
              Number(b.hasCredentials) - Number(a.hasCredentials) ||
              Number(b.free ?? false) - Number(a.free ?? false)
          );
          const activeThinkingLevel =
            selectedThinkingLevel ||
            currentModelObj?.defaultThinkingLevel ||
            thinkingLevels[0] ||
            '';

          return (
            <>
              <button
                type="button"
                className="model-selector-button"
                id="modelSelectorBtn"
                onClick={() => setModelMenuOpen(prev => !prev)}
                title={
                  selectedModel
                    ? `Selected model: ${selectedModel}${activeThinkingLevel ? ` (${activeThinkingLevel})` : ''}`
                    : 'Select model'
                }
              >
                <span className="model-selector-label">
                  {selectedModel
                    ? `${selectedModel}${activeThinkingLevel ? ` · ${activeThinkingLevel}` : ''}`
                    : 'Model'}
                </span>
                {currentModelObj?.free && <span className="model-free-badge">FREE</span>}
                <span className="model-selector-caret">{modelMenuOpen ? '▲' : '▼'}</span>
              </button>

              {modelMenuOpen && (
                <div className="model-dropdown-menu" role="listbox" aria-label="Available models">
                  <div className="model-dropdown-list">
                    {availableModels.length === 0 ? (
                      <div className="model-dropdown-empty">No models available</div>
                    ) : (
                      sortedModels.map(m => {
                          const isSelected = m.id === selectedModel;
                          const starred = starredSet.has(modelKey(m));
                          return (
                            <button
                              key={`${m.provider}:${m.id}`}
                              type="button"
                              role="option"
                              aria-selected={isSelected}
                              disabled={!m.hasCredentials}
                              className={`model-dropdown-item ${isSelected ? 'selected' : ''} ${!m.hasCredentials ? 'no-creds' : ''} ${starred ? 'starred' : ''}`}
                              title={
                                m.hasCredentials
                                  ? `${m.provider} / ${m.id}`
                                  : `No API credentials configured for ${m.provider}`
                              }
                              onClick={() => {
                                if (!m.hasCredentials) return;
                                if (onSelectModel) {
                                  onSelectModel(m.id, m.provider);
                                }
                                if (!m.thinkingLevels || m.thinkingLevels.length === 0) {
                                  setModelMenuOpen(false);
                                }
                              }}
                            >
                              <span
                                role="button"
                                tabIndex={0}
                                className={`model-star-btn ${starred ? 'active' : ''}`}
                                aria-pressed={starred}
                                aria-label={starred ? `Unstar ${m.id}` : `Star ${m.id}`}
                                title={starred ? 'Remove from favorites' : 'Add to favorites (always at the top)'}
                                onClick={e => {
                                  // The row is itself a button: toggling the star must not select the model.
                                  e.stopPropagation();
                                  if (onToggleStarModel) onToggleStarModel(modelKey(m));
                                }}
                                onKeyDown={e => {
                                  if (e.key === 'Enter' || e.key === ' ') {
                                    e.preventDefault();
                                    e.stopPropagation();
                                    if (onToggleStarModel) onToggleStarModel(modelKey(m));
                                  }
                                }}
                              >
                                <svg viewBox="0 0 24 24" aria-hidden="true" focusable="false">
                                  <path d="M12 2l3.09 6.26L22 9.27l-5 4.87 1.18 6.88L12 17.77l-6.18 3.25L7 14.14 2 9.27l6.91-1.01L12 2z" />
                                </svg>
                              </span>
                              <span className="model-item-main">
                                <span className="model-item-name">{m.id}</span>
                                <span className="model-item-provider">{m.provider}</span>
                              </span>
                              {m.free && <span className="model-free-badge">FREE</span>}
                              {!m.hasCredentials && (
                                <span className="model-no-creds-badge">no creds</span>
                              )}
                            </button>
                          );
                        })
                    )}
                  </div>

                  {thinkingLevels.length > 0 && (
                    <div className="model-thinking-bar">
                      <span className="model-thinking-label">Thinking</span>
                      <div className="model-thinking-buttons">
                        {thinkingLevels.map(level => (
                          <button
                            key={level}
                            type="button"
                            className={`model-thinking-btn ${activeThinkingLevel === level ? 'active' : ''}`}
                            onClick={() => {
                              if (onSelectThinkingLevel) {
                                onSelectThinkingLevel(level);
                              }
                              setModelMenuOpen(false);
                            }}
                          >
                            {level}
                          </button>
                        ))}
                      </div>
                    </div>
                  )}
                </div>
              )}
            </>
          );
        })()}
        </div>
      </div>
      
      {/* Message textarea */}
      <textarea
        ref={textareaRef}
        id="llmChatInput"
        className={`dark-textarea ${userAssistActive ? 'user-assist-active' : ''}`}
        placeholder="Type a message..."
        spellCheck="false"
        autoCorrect="off"
        autoCapitalize="off"
        autoComplete="off"
        style={{ userSelect: 'none' }}
        value={message}
        onChange={(e) => setMessage(e.target.value)}
        onKeyDown={handleKeyDown}
      />
      
      {/* Voice input and Send, side by side: the microphone sits left of Send */}
      <div className={`chat-send-row ${userAssistActive ? 'user-assist-active' : ''}`}>
      {/* Voice input: speak instead of type (left of Send) */}
        {speechSupported && (
        <button
          type="button"
          className={`control-button mic-button ${listening ? 'is-listening' : ''} ${userAssistActive ? 'user-assist-active' : ''}`}
          id="llmMicButton"
          onClick={listening ? stopListening : startListening}
          title={listening ? 'Stop listening' : 'Speak: each finished sentence is sent as a task while you talk'}
          aria-pressed={listening}
        >
          {listening ? <span className="mic-dot" aria-hidden="true" /> : '🎙'}
        </button>
        )}

      {/* Send button */}
        <button
          className={`control-button ${userAssistActive ? 'user-assist-active' : ''}`}
        id="llmSendButton"
          onClick={() => handleSubmit()}
        >
          Send
        </button>
      </div>
    </fieldset>
  );
};

export default ChatFieldset;
