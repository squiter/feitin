import { useCallback, useEffect, useMemo, useReducer, useRef, useState, type FormEvent } from 'react';
import type {
  AccountScope,
  ActiveView,
  APITokenInfo,
  AuthStatus,
  IncomingProjectInvite,
  LocalState,
  Project,
  ProjectSharesResponse,
  ProjectVisibility,
  RecurrenceRule,
  SyncMutation,
  Task,
  TaskPriority,
  ThemePreference,
  User,
} from './domain/types';
import { searchLocalData } from './domain/search';
import {
  findActiveHashTrigger,
  getHashSuggestions,
  parseQuickAdd,
  type HashSuggestion,
  type QuickAddIgnore,
} from './domain/quickAdd';
import {
  activeProjects,
  activeSectionsForProject,
  applyCommentMutation,
  commentsForTask,
  countCommentsByTask,
  pullSinceCursor,
  activeTasks,
  computeReorderedIds,
  formatDueLabel,
  formatRecurrenceLabel,
  groupUpcomingTasks,
  hasManualSort,
  isDueToday,
  isOverdue,
  mergePullIntoState,
  nextSortOrder,
  sortTasks,
  splitTodayView,
  todayISO,
} from './domain/views';
import { playCompletionDing } from './domain/sound';
import { api, ApiError } from './sync/api';
import { updateAppBadge } from './sync/badge';
import { isPasskeySupported, registerPasskey } from './sync/passkeys';
import {
  clearLocalState,
  EMPTY_LOCAL_STATE,
  loadCachedUser,
  loadLocalState,
  persistOutboxSync,
  saveCachedUser,
  saveLocalState,
} from './sync/idb';
import { AuthScreen } from './components/AuthScreen';
import { Icon } from './components/Icon';
import { QuickAddModal, type QuickAddModalPayload } from './components/QuickAddModal';
import { TaskContextMenu } from './components/TaskContextMenu';
import { TaskDrawer } from './components/TaskDrawer';
import { useTaskDrag, type DropTarget } from './components/useTaskDrag';
import {
  activateBrowserPush,
  getActiveBrowserSubscription,
  getPushSupportInfo,
  unsubscribeBrowserPush,
} from './sync/push';
import {
  parseTodoistBackupZip,
  parseTodoistCSV,
  type ImportedTodoistProject,
} from './domain/todoistImport';

function MCPSetupPrompt() {
  const [status, setStatus] = useState<'idle' | 'copied' | 'manual'>('idle');
  useEffect(() => {
    if (status !== 'copied') return;
    const timer = window.setTimeout(() => setStatus('idle'), 2000);
    return () => window.clearTimeout(timer);
  }, [status]);
  const prompt = `Configure o servidor MCP “feitin” via Streamable HTTP em ${window.location.origin}/api/v1/mcp. ` +
    'Use o segredo FEITIN_TOKEN no cabeçalho Authorization: Bearer <token>. ' +
    'Se faltar, oriente-me a configurá-lo sem pedir o valor no chat. Valide com tools/list, sem alterar tarefas.';

  async function copyPrompt() {
    try {
      await navigator.clipboard.writeText(prompt);
      setStatus('copied');
    } catch {
      setStatus('manual');
    }
  }

  return (
    <div className="settings-actions" style={{ marginBottom: 12 }}>
      <p className="auth-sub" style={{ margin: 0 }}>
        Salve o token como <code>FEITIN_TOKEN</code> nos segredos do agente. Cole no chat só o prompt.
      </p>
      <button type="button" className="btn-secondary" onClick={() => void copyPrompt()}>
        {status === 'copied' ? 'Prompt MCP copiado' : 'Copiar prompt MCP'}
      </button>
      {status === 'manual' && (
        <label className="settings-actions">
          Selecione e copie o prompt manualmente:
          <textarea className="invite-box" readOnly rows={5} value={prompt} onFocus={(e) => e.currentTarget.select()} />
        </label>
      )}
    </div>
  );
}

const THEME_STORAGE_KEY = 'feitin_theme';
const SOUND_STORAGE_KEY = 'feitin_sound';
const STORAGE_KEY_PUSH_DISMISSED = 'feitin_push_prompt_dismissed';

const PROJECT_COLORS = [
  { hex: '#a5ff90', label: 'Menta' },
  { hex: '#fad000', label: 'Ouro' },
  { hex: '#9effff', label: 'Ciano' },
  { hex: '#b362ff', label: 'Lavanda' },
  { hex: '#ff9d00', label: 'Âmbar' },
  { hex: '#ff628c', label: 'Coral' },
  { hex: '#7e8cff', label: 'Índigo' },
  { hex: '#f48fb1', label: 'Rosa' },
] as const;

function resolveTheme(pref: ThemePreference): 'dark' | 'light' {
  if (pref !== 'system') return pref;
  if (typeof window !== 'undefined' && window.matchMedia('(prefers-color-scheme: light)').matches) {
    return 'light';
  }
  return 'dark';
}

function newID(): string {
  if (typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function') {
    return crypto.randomUUID();
  }
  return `${Date.now()}-${Math.random().toString(36).slice(2, 10)}`;
}

export function App() {
  const [booting, setBooting] = useState(true);
  const [authStatus, setAuthStatus] = useState<AuthStatus>({ needs_bootstrap: false, registration_mode: 'invite' });
  const [user, setUser] = useState<User | null>(null);
  const [localState, setLocalState] = useState<LocalState>(EMPTY_LOCAL_STATE);
  const [activeView, setActiveView] = useState<ActiveView>({ kind: 'today' });
  const [selectedTaskId, setSelectedTaskId] = useState<string | null>(null);
  const [quickTitle, setQuickTitle] = useState('');
  const [quickCaret, setQuickCaret] = useState(0);
  const [quickIgnore, setQuickIgnore] = useState<QuickAddIgnore>({});
  const [hashHighlightIdx, setHashHighlightIdx] = useState(0);
  const [hashMenuDismissed, setHashMenuDismissed] = useState(false);
  const quickInputRef = useRef<HTMLInputElement | null>(null);
  const [showCompleted, setShowCompleted] = useState(false);
  const [mobileListsOpen, setMobileListsOpen] = useState(false);
  const [isOnline, setIsOnline] = useState(typeof navigator === 'undefined' ? true : navigator.onLine);
  const [updateReady, setUpdateReady] = useState(false);
  const [syncing, setSyncing] = useState(false);

  const [themePref, setThemePref] = useState<ThemePreference>(
    () => (localStorage.getItem(THEME_STORAGE_KEY) as ThemePreference | null) ?? 'dark',
  );
  const [soundEnabled, setSoundEnabled] = useState<boolean>(
    () => localStorage.getItem(SOUND_STORAGE_KEY) !== 'false',
  );

  // Modals
  const [newProjectModal, setNewProjectModal] = useState(false);
  const [newProjName, setNewProjName] = useState('');
  const [newProjVis, setNewProjVis] = useState<ProjectVisibility>('shared');
  const [newProjColor, setNewProjColor] = useState('#a5ff90');
  const [inviteModal, setInviteModal] = useState<{ token: string; scope: AccountScope; expiresAt: string } | null>(null);
  const [resetLinkModal, setResetLinkModal] = useState<{ email: string; token: string; expiresAt: string } | null>(null);
  const [adminUsers, setAdminUsers] = useState<User[]>([]);
  const [adminUsersBusy, setAdminUsersBusy] = useState(false);
  const [adminBackups, setAdminBackups] = useState<Array<{ filename: string; size_bytes: number; created_at: string }>>([]);
  const [backupBusy, setBackupBusy] = useState(false);
  const [versionInfo, setVersionInfo] = useState<{
    current: string;
    latest: string;
    update_available: boolean;
    release_url: string;
  } | null>(null);
  const [apiTokens, setApiTokens] = useState<APITokenInfo[]>([]);
  const [newTokenName, setNewTokenName] = useState('');
  const [passkeys, setPasskeys] = useState<Array<{ id: string; name: string; created_at: string; last_used_at?: string }>>([]);
  const [newPasskeyName, setNewPasskeyName] = useState('');
  const [passkeyBusy, setPasskeyBusy] = useState(false);
  const [createdTokenModal, setCreatedTokenModal] = useState<{ name: string; rawToken: string } | null>(null);
  const [settingsOpen, setSettingsOpen] = useState(false);
  const [settingsTab, setSettingsTab] = useState<'general' | 'security' | 'data' | 'admin'>('general');
  const [pushVapidEnabled, setPushVapidEnabled] = useState(false);
  const [pushVapidKey, setPushVapidKey] = useState('');
  const [pushSubscribed, setPushSubscribed] = useState(false);
  const [pushBusy, setPushBusy] = useState(false);
  const [pushFeedback, setPushFeedback] = useState<string | null>(null);
  const [showPushPrompt, setShowPushPrompt] = useState(false);
  const [promptError, setPromptError] = useState<string | null>(null);
  const installingAndroid = window.location.pathname === '/android' || window.location.pathname === '/android/';
  const [dailyDigestEnabled, setDailyDigestEnabled] = useState(false);
  const [dailyDigestTime, setDailyDigestTime] = useState('08:00');
  const [importModalOpen, setImportModalOpen] = useState(false);
  const [importPreview, setImportPreview] = useState<ImportedTodoistProject[]>([]);
  const [importError, setImportError] = useState<string | null>(null);
  const [clearingAccount, setClearingAccount] = useState(false);
  const [searchOpen, setSearchOpen] = useState(false);
  const [searchQuery, setSearchQuery] = useState('');
  const [searchActiveIdx, setSearchActiveIdx] = useState(0);
  const [shortcutsOpen, setShortcutsOpen] = useState(false);
  const [quickAddModalOpen, setQuickAddModalOpen] = useState(false);
  const [focusedTaskId, setFocusedTaskId] = useState<string | null>(null);
  const [taskMenu, setTaskMenu] = useState<{ taskId: string; position: { x: number; y: number } } | null>(null);
  const closeTaskMenu = useCallback(() => setTaskMenu(null), []);
  const lastPointerTypeRef = useRef('');
  const lastGKeyRef = useRef<number>(0);
  const [newSectionName, setNewSectionName] = useState('');
  const [editingProject, setEditingProject] = useState<Project | null>(null);
  const [shareProjectModal, setShareProjectModal] = useState<Project | null>(null);
  const [shareDetails, setShareDetails] = useState<ProjectSharesResponse | null>(null);
  const [shareLoading, setShareLoading] = useState(false);
  const [shareError, setShareError] = useState<string | null>(null);
  const [shareEmail, setShareEmail] = useState('');
  const [shareSubmitting, setShareSubmitting] = useState(false);
  const [shareInviteUrl, setShareInviteUrl] = useState<string | null>(null);
  const [shareRemainingQuota, setShareRemainingQuota] = useState<number | null>(null);
  const [incomingProjectInvites, setIncomingProjectInvites] = useState<IncomingProjectInvite[]>([]);
  const [inviteActionBusyId, setInviteActionBusyId] = useState<string | null>(null);
  const [collapsedSections, setCollapsedSections] = useState<Record<string, boolean>>({});
  const [inlineSecAddId, setInlineSecAddId] = useState<string | null>(null);
  const [inlineSecTitle, setInlineSecTitle] = useState('');

  // Current visible task groups (keyed by task ID) so Pointer DnD resolves exact sibling order on drop.
  const visibleGroupByTaskIdRef = useRef<Map<string, Task[]>>(new Map());

  // Sync notice & Undo toast
  const [syncWarning, setSyncWarning] = useState<string | null>(null);
  const [toast, setToast] = useState<{ message: string; onUndo?: () => void } | null>(null);
  const toastTimerRef = useRef<number | null>(null);

  const stateRef = useRef<LocalState>(localState);
  const syncInFlightRef = useRef(false);
  const syncQueuedRef = useRef(false);

  const showToast = useCallback((message: string, onUndo?: () => void) => {
    if (toastTimerRef.current !== null) {
      window.clearTimeout(toastTimerRef.current);
    }
    setToast({ message, onUndo });
    toastTimerRef.current = window.setTimeout(() => {
      setToast(null);
      toastTimerRef.current = null;
    }, 6000);
  }, []);

  const initialInviteToken = useMemo(() => {
    const params = new URLSearchParams(window.location.search);
    return params.get('invite') ?? undefined;
  }, []);

  const initialResetToken = useMemo(() => {
    const params = new URLSearchParams(window.location.search);
    return params.get('reset') ?? undefined;
  }, []);

  // Apply theme to document root.
  useEffect(() => {
    const applied = resolveTheme(themePref);
    document.documentElement.setAttribute('data-theme', applied);
    localStorage.setItem(THEME_STORAGE_KEY, themePref);
  }, [themePref]);

  useEffect(() => {
    localStorage.setItem(SOUND_STORAGE_KEY, String(soundEnabled));
  }, [soundEnabled]);

  // Update ref and synchronous outbox mirror before scheduling React render so no rapid reload loses mutations.
  const updateState = useCallback((updater: (prev: LocalState) => LocalState) => {
    const next = updater(stateRef.current);
    stateRef.current = next;
    persistOutboxSync(next.outbox);
    setLocalState(next);
    void saveLocalState(next);
  }, []);

  // Serialized sync cycle: push outbox then pull deltas; isolates rejected mutations so the queue never jams.
  const runSync = useCallback(async () => {
    if (!navigator.onLine) {
      setIsOnline(false);
      return;
    }
    if (syncInFlightRef.current) {
      syncQueuedRef.current = true;
      return;
    }
    syncInFlightRef.current = true;
    setSyncing(true);
    try {
      let hadRejection = false;
      while (stateRef.current.outbox.length > 0) {
        const batch = stateRef.current.outbox.slice(0, 100);
        const pushed = await api.syncPush(batch);
        const settledIds = new Set(pushed.results.map((r) => r.mutation_id));
        const rejected = pushed.results.filter((r) => r.status === 'rejected');
        if (rejected.length > 0) {
          hadRejection = true;
          const reasons = rejected.map((r) => r.error || 'erro de validação').join('; ');
          setSyncWarning(`Algumas alterações foram rejeitadas pelo servidor: ${reasons}`);
        } else {
          setSyncWarning(null);
        }
        updateState((prev) => ({
          ...prev,
          outbox: prev.outbox.filter((m) => !settledIds.has(m.mutation_id)),
        }));
      }
      // On rejection, pull from cursor 0 to guarantee local state matches server truth cleanly.
      const prevCursor = stateRef.current.cursor;
      const pullSince = pullSinceCursor(stateRef.current, hadRejection);
      const delta = await api.syncPull(pullSince);
      if (delta.cursor < prevCursor) {
        // Server cursor regressed (new server or restored backup): discard stale local cache and full-pull.
        const fresh = await api.syncPull(0);
        updateState((prev) =>
          mergePullIntoState({ ...EMPTY_LOCAL_STATE, user_id: prev.user_id, outbox: prev.outbox }, fresh),
        );
      } else {
        updateState((prev) => mergePullIntoState(prev, delta));
      }
      try {
        const pendingInvites = await api.listPendingProjectInvites();
        setIncomingProjectInvites(pendingInvites.invites);
      } catch {
        // Non-fatal; keep existing list
      }
      setIsOnline(true);
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) {
        saveCachedUser(null);
        setUser(null);
      } else {
        setIsOnline(false);
      }
    } finally {
      syncInFlightRef.current = false;
      setSyncing(false);
      if (syncQueuedRef.current) {
        syncQueuedRef.current = false;
        void runSync();
      }
    }
  }, [updateState]);

  // Warn before closing tab if unsynced mutations are still pending in the outbox.
  useEffect(() => {
    const onBeforeUnload = (e: BeforeUnloadEvent) => {
      if (stateRef.current.outbox.length > 0) {
        e.preventDefault();
      }
    };
    window.addEventListener('beforeunload', onBeforeUnload);
    return () => window.removeEventListener('beforeunload', onBeforeUnload);
  }, []);

  // Check for Service Worker updates whenever the PWA returns to foreground, and surface a
  // non-intrusive "Nova versão disponível · Atualizar" banner when a new build takes control.
  useEffect(() => {
    if (!('serviceWorker' in navigator)) return;
    let hadController = Boolean(navigator.serviceWorker.controller);
    const onControllerChange = () => {
      if (hadController) {
        setUpdateReady(true);
      }
      hadController = true;
    };
    const checkUpdate = () => {
      if (document.visibilityState === 'visible') {
        void navigator.serviceWorker.getRegistration().then((reg) => reg?.update()).catch(() => {});
      }
    };
    const onSWMessage = (event: MessageEvent) => {
      const data = event.data as { type?: string; title?: string; body?: string } | null;
      if (data?.type === 'feitin:push') {
        const msg = data.body ? `🔔 ${data.title ?? 'Feitin'}: ${data.body}` : `🔔 ${data.title ?? 'Lembrete'}`;
        showToast(msg);
      }
    };
    navigator.serviceWorker.addEventListener('controllerchange', onControllerChange);
    navigator.serviceWorker.addEventListener('message', onSWMessage);
    document.addEventListener('visibilitychange', checkUpdate);
    return () => {
      navigator.serviceWorker.removeEventListener('controllerchange', onControllerChange);
      navigator.serviceWorker.removeEventListener('message', onSWMessage);
      document.removeEventListener('visibilitychange', checkUpdate);
    };
  }, []);

  // Global desktop keyboard shortcuts: Cmd/Ctrl+K, /, q/n, j/k, Enter/e, x, g+t/i/u, ?, Esc.
  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') {
        e.preventDefault();
        setSearchActiveIdx(0);
        setSearchOpen((open) => !open);
        return;
      }
      if (e.key === 'Escape') {
        if (quickAddModalOpen) setQuickAddModalOpen(false);
        else if (shortcutsOpen) setShortcutsOpen(false);
        else if (searchOpen) setSearchOpen(false);
        else if (newProjectModal) setNewProjectModal(false);
        else if (shareProjectModal) setShareProjectModal(null);
        else if (editingProject) setEditingProject(null);
        else if (settingsOpen) setSettingsOpen(false);
        else if (importModalOpen) setImportModalOpen(false);
        else if (inviteModal) setInviteModal(null);
        else if (inlineSecAddId) setInlineSecAddId(null);
        else if (selectedTaskId) setSelectedTaskId(null);
        else if (focusedTaskId) setFocusedTaskId(null);
        else if (document.activeElement === quickInputRef.current) {
          quickInputRef.current?.blur();
        }
        return;
      }

      // Skip single-key shortcuts while typing in any form control or when a modal is open.
      const tag = (e.target as HTMLElement | null)?.tagName?.toLowerCase();
      if (tag === 'input' || tag === 'textarea' || tag === 'select' || (e.target as HTMLElement | null)?.isContentEditable) {
        return;
      }
      if (e.metaKey || e.ctrlKey || e.altKey) return;
      if (
        quickAddModalOpen ||
        searchOpen ||
        settingsOpen ||
        newProjectModal ||
        editingProject ||
        shareProjectModal ||
        importModalOpen ||
        inviteModal ||
        shortcutsOpen
      ) {
        return;
      }

      const key = e.key;
      const keyLower = key.toLowerCase();
      const nowMs = Date.now();
      if (nowMs - lastGKeyRef.current < 800) {
        lastGKeyRef.current = 0;
        if (keyLower === 't') {
          e.preventDefault();
          setActiveView({ kind: 'today' });
          return;
        }
        if (keyLower === 'i') {
          e.preventDefault();
          setActiveView({ kind: 'inbox' });
          return;
        }
        if (keyLower === 'u') {
          e.preventDefault();
          setActiveView({ kind: 'upcoming' });
          return;
        }
      }

      if (keyLower === 'g') {
        lastGKeyRef.current = nowMs;
        return;
      }
      if (key === '?') {
        e.preventDefault();
        setShortcutsOpen(true);
        return;
      }
      if (key === '/') {
        e.preventDefault();
        setSearchActiveIdx(0);
        setSearchOpen(true);
        return;
      }
      if (keyLower === 'q' || keyLower === 'n') {
        e.preventDefault();
        setQuickAddModalOpen(true);
        return;
      }
      if (keyLower === 'j' || keyLower === 'k') {
        const cards = Array.from(document.querySelectorAll<HTMLElement>('.task-card[data-task-id]'));
        if (cards.length === 0) return;
        e.preventDefault();
        const curIdx = cards.findIndex((el) => el.dataset.taskId === focusedTaskId);
        const nextIdx =
          keyLower === 'j'
            ? curIdx < 0 ? 0 : (curIdx + 1) % cards.length
            : curIdx <= 0 ? cards.length - 1 : curIdx - 1;
        const nextId = cards[nextIdx].dataset.taskId ?? null;
        setFocusedTaskId(nextId);
        cards[nextIdx].scrollIntoView({ block: 'nearest' });
        return;
      }
      if ((key === 'Enter' || keyLower === 'e') && focusedTaskId) {
        e.preventDefault();
        setSelectedTaskId(focusedTaskId);
        return;
      }
      if (keyLower === 'x' && focusedTaskId) {
        const t = stateRef.current.tasks.find((item) => item.id === focusedTaskId);
        if (t) {
          e.preventDefault();
          handleToggleComplete(t);
        }
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [quickAddModalOpen, shortcutsOpen, searchOpen, newProjectModal, editingProject, shareProjectModal, settingsOpen, importModalOpen, inviteModal, inlineSecAddId, selectedTaskId, focusedTaskId]);

  // Prevent iOS Safari standalone PWA from leaving the outer window scrolled after closing drawers/modals or dismissing keyboard.
  useEffect(() => {
    const resetScroll = () => {
      if (window.scrollY !== 0 || window.scrollX !== 0) {
        window.scrollTo(0, 0);
      }
    };
    resetScroll();
    const vv = window.visualViewport;
    if (!vv) return;
    vv.addEventListener('resize', resetScroll);
    return () => vv.removeEventListener('resize', resetScroll);
  }, [selectedTaskId, settingsOpen, searchOpen, newProjectModal, editingProject, importModalOpen]);

  // Check once per authenticated session whether to show the friendly Web Push opt-in banner.
  useEffect(() => {
    if (!user || installingAndroid) {
      setShowPushPrompt(false);
      return;
    }
    const support = getPushSupportInfo();
    if (!support.supported || support.needsIOSInstall || support.permission !== 'default') return;
    try {
      if (localStorage.getItem(STORAGE_KEY_PUSH_DISMISSED) === '1') return;
    } catch {
      // Ignore storage access errors
    }
    let active = true;
    void api.getVAPIDPublicKey()
      .then((vapid) => {
        if (!active) return;
        setPushVapidEnabled(vapid.enabled);
        setPushVapidKey(vapid.public_key ?? '');
        if (vapid.enabled && vapid.public_key) {
          setShowPushPrompt(true);
        }
      })
      .catch(() => {});
    return () => {
      active = false;
    };
  }, [user, installingAndroid]);

  // Bootstrap auth + local IndexedDB cache on mount. Only 401 logs the user out; network drops stay usable offline.
  useEffect(() => {
    let active = true;
    (async () => {
      const cached = await loadLocalState();
      const cachedUser = loadCachedUser();
      if (active) {
        setLocalState(cached);
        stateRef.current = cached;
      }
      try {
        const status = await api.getAuthStatus();
        if (active) setAuthStatus(status);
      } catch {
        // Offline boot continues with cached state.
      }
      try {
        const me = await api.getMe();
        saveCachedUser(me.user);
        // Caches written by earlier versions lost their user_id on sync; the cached user identifies the owner.
        const cacheOwnerId = cached.user_id ?? cachedUser?.id;
        // If IndexedDB cache belongs to a different account/server (or legacy untagged cache), wipe it before syncing.
        if (
          cacheOwnerId !== me.user.id &&
          (cached.projects.length > 0 || cached.tasks.length > 0 || cached.cursor > 0)
        ) {
          await clearLocalState();
          const freshState: LocalState = { ...EMPTY_LOCAL_STATE, user_id: me.user.id };
          if (active) {
            setLocalState(freshState);
            stateRef.current = freshState;
          }
        } else if (!cached.user_id && active) {
          const tagged: LocalState = { ...cached, user_id: me.user.id };
          setLocalState(tagged);
          stateRef.current = tagged;
        }
        if (active) setUser(me.user);
      } catch (err) {
        if (err instanceof ApiError && err.status === 401) {
          saveCachedUser(null);
          if (active) setUser(null);
        } else if (cachedUser) {
          if (active) {
            setUser(cachedUser);
            setIsOnline(false);
          }
        } else if (active) {
          setUser(null);
        }
      } finally {
        if (active) setBooting(false);
      }
    })();
    return () => {
      active = false;
    };
  }, []);

  // Trigger initial sync, online listener, and SSE stream when authenticated.
  useEffect(() => {
    if (!user) return;
    void runSync();

    const onOnline = () => {
      setIsOnline(true);
      void runSync();
    };
    const onOffline = () => setIsOnline(false);
    window.addEventListener('online', onOnline);
    window.addEventListener('offline', onOffline);

    const es = new EventSource('/api/v1/sync/events');
    es.addEventListener('sync', () => {
      void runSync();
    });

    // Coordinate multiple tabs in the same browser so local cache stays fresh without overwriting each other.
    const bc = typeof BroadcastChannel !== 'undefined' ? new BroadcastChannel('feitin-sync-v1') : null;
    if (bc) {
      bc.onmessage = () => {
        void runSync();
      };
    }

    return () => {
      window.removeEventListener('online', onOnline);
      window.removeEventListener('offline', onOffline);
      es.close();
      bc?.close();
    };
  }, [user, runSync]);

  // Enqueue one or more offline-first mutations + optimistic local update.
  const enqueueMutations = useCallback(
    (mutations: SyncMutation[], optimistic: (prev: LocalState) => LocalState) => {
      updateState((prev) => {
        const next = optimistic(prev);
        return { ...next, outbox: [...next.outbox, ...mutations] };
      });
      void runSync();
    },
    [updateState, runSync],
  );

  const enqueueMutation = useCallback(
    (mutation: SyncMutation, optimistic: (prev: LocalState) => LocalState) => {
      enqueueMutations([mutation], optimistic);
    },
    [enqueueMutations],
  );

  const projects = useMemo(() => activeProjects(localState.projects), [localState.projects]);
  const inboxProject = useMemo(() => projects.find((p) => p.is_inbox) ?? null, [projects]);
  const sharedProjects = useMemo(() => projects.filter((p) => !p.is_inbox && p.visibility === 'shared'), [projects]);
  const personalProjects = useMemo(() => projects.filter((p) => !p.is_inbox && p.visibility === 'personal'), [projects]);
  const projectMap = useMemo(() => new Map<string, Project>(projects.map((p) => [p.id, p])), [projects]);

  // Another device or user can remove the open list. New tasks there would be rejected by the server.
  const openListIsGone = activeView.kind === 'project' && !projectMap.has(activeView.projectId);
  useEffect(() => {
    if (!openListIsGone) return;
    setActiveView({ kind: 'today' });
    showToast('Esta lista não está mais disponível.');
  }, [openListIsGone, showToast]);

  const today = todayISO();
  const [, refreshDay] = useReducer((n: number) => n + 1, 0);
  // Re-render when the day changes. Timers pause while the device sleeps, so also check on return.
  useEffect(() => {
    const now = new Date();
    const midnight = new Date(now.getFullYear(), now.getMonth(), now.getDate() + 1);
    // One second late, so an early timer cannot land on the previous day.
    const timer = window.setTimeout(refreshDay, midnight.getTime() - now.getTime() + 1000);
    const onReturn = () => {
      if (todayISO() !== today) refreshDay();
    };
    window.addEventListener('focus', onReturn);
    document.addEventListener('visibilitychange', onReturn);
    return () => {
      window.clearTimeout(timer);
      window.removeEventListener('focus', onReturn);
      document.removeEventListener('visibilitychange', onReturn);
    };
  }, [today]);
  const parsedQuickAdd = useMemo(
    () => parseQuickAdd(quickTitle, projects, new Date(), localState.sections, quickIgnore),
    [quickTitle, projects, localState.sections, quickIgnore],
  );
  const activeHashTrigger = useMemo(
    () => (hashMenuDismissed ? null : findActiveHashTrigger(quickTitle, quickCaret)),
    [quickTitle, quickCaret, hashMenuDismissed],
  );
  const hashSuggestions = useMemo(
    () =>
      activeHashTrigger
        ? getHashSuggestions(activeHashTrigger.query, projects, localState.sections)
        : [],
    [activeHashTrigger, projects, localState.sections],
  );

  function applyHashSuggestion(suggestion: HashSuggestion) {
    if (!activeHashTrigger) return;
    const before = quickTitle.slice(0, activeHashTrigger.start);
    const after = quickTitle.slice(activeHashTrigger.end).replace(/^\s*/, '');
    const inserted = `${suggestion.insertText} `;
    const nextText = `${before}${inserted}${after}`;
    const nextCaret = before.length + inserted.length;
    setQuickTitle(nextText);
    setQuickCaret(nextCaret);
    setHashMenuDismissed(true);
    setHashHighlightIdx(0);
    setQuickIgnore((prev) => ({ ...prev, project: false }));
    window.requestAnimationFrame(() => {
      const el = quickInputRef.current;
      if (el) {
        el.focus();
        el.setSelectionRange(nextCaret, nextCaret);
      }
    });
  }
  const todaySplit = useMemo(() => splitTodayView(localState.tasks, today), [localState.tasks, today]);
  const dueCount = todaySplit.overdue.length + todaySplit.todayTasks.length;
  useEffect(() => {
    if (!booting) updateAppBadge(user ? dueCount : 0);
  }, [booting, user, dueCount]);
  const upcomingGroups = useMemo(() => groupUpcomingTasks(localState.tasks, today), [localState.tasks, today]);
  const inboxTasks = useMemo(() => {
    if (!inboxProject) return [];
    return sortTasks(activeTasks(localState.tasks).filter((t) => t.project_id === inboxProject.id && !t.completed_at));
  }, [localState.tasks, inboxProject]);

  const selectedTask = useMemo(
    () => localState.tasks.find((t) => t.id === selectedTaskId && !t.deleted_at) ?? null,
    [localState.tasks, selectedTaskId],
  );
  const commentCounts = useMemo(() => countCommentsByTask(localState.comments), [localState.comments]);

  function countOpenTasksForProject(projectId: string): number {
    return activeTasks(localState.tasks).filter((t) => t.project_id === projectId && !t.completed_at).length;
  }

  function createTaskFromQuickText(rawText: string, overrideSectionId?: string, ignore: QuickAddIgnore = {}) {
    if (!user) return;
    const parsed = parseQuickAdd(rawText, projects, new Date(), localState.sections, ignore);
    if (!parsed.title) return;

    const targetProjectId =
      parsed.projectId ?? (activeView.kind === 'project' ? activeView.projectId : inboxProject?.id);
    const sectionId =
      parsed.sectionId ??
      (parsed.projectId && activeView.kind === 'project' && parsed.projectId !== activeView.projectId
        ? undefined
        : overrideSectionId);
    const dueDate = parsed.dueDate ?? (activeView.kind === 'today' ? today : undefined);
    const taskId = newID();
    const nowISO = new Date().toISOString();
    // 0 = automatic ordering (due date/time -> priority -> created_at); drag-and-drop sets > 0.
    const order = 0;

    const newTask: Task = {
      id: taskId,
      project_id: targetProjectId ?? '',
      section_id: sectionId,
      created_by_user_id: user.id,
      title: parsed.title,
      priority: parsed.priority ?? 4,
      labels: parsed.labels ?? [],
      due_date: dueDate,
      due_time: parsed.dueTime,
      recurrence: parsed.recurrence,
      sort_order: order,
      created_at: nowISO,
      updated_at: nowISO,
    };

    enqueueMutation(
      {
        mutation_id: newID(),
        type: 'task.upsert',
        entity_id: taskId,
        ...(targetProjectId ? { project_id: targetProjectId } : {}),
        ...(sectionId ? { section_id: sectionId } : {}),
        title: parsed.title,
        ...(parsed.priority ? { priority: parsed.priority } : {}),
        ...(parsed.labels && parsed.labels.length > 0 ? { labels: parsed.labels } : {}),
        ...(dueDate ? { due_date: dueDate } : {}),
        ...(parsed.dueTime ? { due_time: parsed.dueTime } : {}),
        ...(parsed.recurrence ? { recurrence: parsed.recurrence } : {}),
        sort_order: order,
      },
      (prev) => ({ ...prev, tasks: [...prev.tasks, newTask] }),
    );
  }

  function createTaskFromModal(payload: QuickAddModalPayload) {
    if (!user) return;
    const targetProjectId = payload.project_id ?? inboxProject?.id;
    const taskId = newID();
    const nowISO = new Date().toISOString();
    const order = 0;

    const newTask: Task = {
      id: taskId,
      project_id: targetProjectId ?? '',
      section_id: payload.section_id,
      created_by_user_id: user.id,
      title: payload.title,
      description: payload.description,
      priority: payload.priority,
      labels: payload.labels,
      due_date: payload.due_date,
      due_time: payload.due_time,
      deadline_date: payload.deadline_date,
      recurrence: payload.recurrence,
      sort_order: order,
      created_at: nowISO,
      updated_at: nowISO,
    };

    enqueueMutation(
      {
        mutation_id: newID(),
        type: 'task.upsert',
        entity_id: taskId,
        ...(targetProjectId ? { project_id: targetProjectId } : {}),
        ...(payload.section_id ? { section_id: payload.section_id } : {}),
        title: payload.title,
        ...(payload.description ? { description: payload.description } : {}),
        priority: payload.priority,
        ...(payload.labels.length > 0 ? { labels: payload.labels } : {}),
        ...(payload.due_date ? { due_date: payload.due_date } : {}),
        ...(payload.due_time ? { due_time: payload.due_time } : {}),
        ...(payload.deadline_date ? { deadline_date: payload.deadline_date } : {}),
        ...(payload.recurrence ? { recurrence: payload.recurrence } : {}),
        sort_order: order,
      },
      (prev) => ({ ...prev, tasks: [...prev.tasks, newTask] }),
    );
  }

  function handleQuickAdd(e: FormEvent) {
    e.preventDefault();
    if (!quickTitle.trim()) return;
    createTaskFromQuickText(quickTitle, undefined, quickIgnore);
    setQuickTitle('');
    setQuickCaret(0);
    setQuickIgnore({});
    setHashMenuDismissed(false);
  }

  function handleToggleComplete(task: Task) {
    const isDone = Boolean(task.completed_at);
    const nowISO = new Date().toISOString();
    if (!isDone) {
      playCompletionDing(soundEnabled);
    }

    enqueueMutation(
      {
        mutation_id: newID(),
        type: isDone ? 'task.reopen' : 'task.complete',
        entity_id: task.id,
      },
      (prev) => ({
        ...prev,
        tasks: prev.tasks.map((t) =>
          t.id === task.id
            ? {
                ...t,
                completed_at: isDone ? undefined : t.recurrence ? undefined : nowISO,
                updated_at: nowISO,
              }
            : t,
        ),
      }),
    );

    if (!isDone && !task.recurrence) {
      showToast(`"${task.title}" concluída`, () => {
        enqueueMutation(
          {
            mutation_id: newID(),
            type: 'task.reopen',
            entity_id: task.id,
          },
          (prev) => ({
            ...prev,
            tasks: prev.tasks.map((t) =>
              t.id === task.id ? { ...t, completed_at: undefined, updated_at: new Date().toISOString() } : t,
            ),
          }),
        );
      });
    }
  }

  function handleRescheduleOverdueToToday() {
    const nowISO = new Date().toISOString();
    for (const task of todaySplit.overdue) {
      enqueueMutation(
        {
          mutation_id: newID(),
          type: 'task.upsert',
          entity_id: task.id,
          due_date: today,
        },
        (prev) => ({
          ...prev,
          tasks: prev.tasks.map((t) => (t.id === task.id ? { ...t, due_date: today, updated_at: nowISO } : t)),
        }),
      );
    }
  }

  function handleUpdateTask(
    task: Task,
    patch: {
      title?: string;
      description?: string;
      priority?: TaskPriority;
      labels?: string[];
      project_id?: string;
      section_id?: string;
      clear_section?: boolean;
      due_date?: string;
      due_time?: string;
      clear_due?: boolean;
      deadline_date?: string;
      clear_deadline?: boolean;
      recurrence?: RecurrenceRule;
      clear_recurrence?: boolean;
    },
  ) {
    const nowISO = new Date().toISOString();
    enqueueMutation(
      {
        mutation_id: newID(),
        type: 'task.upsert',
        entity_id: task.id,
        ...patch,
      },
      (prev) => ({
        ...prev,
        tasks: prev.tasks.map((t) => {
          if (t.id !== task.id) return t;
          return {
            ...t,
            title: patch.title ?? t.title,
            description: patch.description !== undefined ? patch.description : t.description,
            priority: patch.priority ?? t.priority,
            labels: patch.labels ?? t.labels,
            deadline_date: patch.clear_deadline ? undefined : patch.deadline_date ?? t.deadline_date,
            project_id: patch.project_id ?? t.project_id,
            section_id: patch.clear_section ? undefined : patch.section_id ?? t.section_id,
            due_date: patch.clear_due ? undefined : patch.due_date ?? t.due_date,
            due_time: patch.clear_due ? undefined : patch.due_time ?? t.due_time,
            recurrence: patch.clear_recurrence ? undefined : patch.recurrence ?? t.recurrence,
            updated_at: nowISO,
          };
        }),
      }),
    );
  }

  function enqueueCommentMutation(mutation: SyncMutation) {
    if (!user) return;
    const nowISO = new Date().toISOString();
    enqueueMutation(mutation, (prev) => ({
      ...prev,
      comments: applyCommentMutation(prev.comments, mutation, user, nowISO),
    }));
  }

  function handleSaveComment(taskId: string, body: string, commentId: string = newID()) {
    enqueueCommentMutation({ mutation_id: newID(), type: 'comment.upsert', entity_id: commentId, task_id: taskId, body });
  }

  function handleDeleteComment(commentId: string) {
    if (!window.confirm('Excluir este comentário?')) return;
    enqueueCommentMutation({ mutation_id: newID(), type: 'comment.delete', entity_id: commentId });
  }

  async function handleCopyTaskCode(code: string) {
    try {
      await navigator.clipboard.writeText(code);
      showToast('Código copiado');
    } catch {
      showToast('Não foi possível copiar o código');
    }
  }

  function handleSaveProjectEdit(e: FormEvent) {
    e.preventDefault();
    if (!editingProject) return;
    const name = editingProject.name.trim();
    if (!name) return;
    const nowISO = new Date().toISOString();

    enqueueMutation(
      {
        mutation_id: newID(),
        type: 'project.upsert',
        entity_id: editingProject.id,
        name,
        visibility: editingProject.visibility,
        color: editingProject.color,
      },
      (prev) => ({
        ...prev,
        projects: prev.projects.map((p) =>
          p.id === editingProject.id
            ? { ...p, name, visibility: editingProject.visibility, color: editingProject.color, updated_at: nowISO }
            : p,
        ),
      }),
    );
    setEditingProject(null);
  }

  function handleDeleteProject(project: Project) {
    if (project.is_inbox) return;
    if (!window.confirm(`Excluir a lista "${project.name}" e todas as suas tarefas?`)) return;
    const nowISO = new Date().toISOString();
    enqueueMutation(
      {
        mutation_id: newID(),
        type: 'project.delete',
        entity_id: project.id,
      },
      (prev) => ({
        ...prev,
        projects: prev.projects.map((p) => (p.id === project.id ? { ...p, deleted_at: nowISO, updated_at: nowISO } : p)),
        sections: prev.sections.map((s) =>
          s.project_id === project.id ? { ...s, deleted_at: nowISO, updated_at: nowISO } : s,
        ),
        tasks: prev.tasks.map((t) =>
          t.project_id === project.id ? { ...t, deleted_at: nowISO, updated_at: nowISO } : t,
        ),
      }),
    );
    setEditingProject(null);
    setActiveView({ kind: 'today' });
  }

  const openShareProjectModal = async (project: Project) => {
    setShareProjectModal(project);
    setShareDetails(null);
    setShareError(null);
    setShareEmail('');
    setShareInviteUrl(null);
    setShareRemainingQuota(null);
    setShareLoading(true);
    try {
      const details = await api.listProjectShares(project.id);
      setShareDetails(details);
    } catch (err) {
      setShareError(err instanceof Error ? err.message : 'Erro ao carregar compartilhamentos');
    } finally {
      setShareLoading(false);
    }
  };

  const handleShareProjectSubmit = async (e: FormEvent) => {
    e.preventDefault();
    if (!shareProjectModal) return;
    const email = shareEmail.trim().toLowerCase();
    if (!email) return;
    setShareSubmitting(true);
    setShareError(null);
    setShareInviteUrl(null);
    try {
      const res = await api.shareProject(shareProjectModal.id, email);
      setShareEmail('');
      if (res.kind === 'account_invite') {
        setShareInviteUrl(res.invite_url);
        setShareRemainingQuota(res.remaining_quota);
        showToast('Link de convite criado');
      } else {
        showToast('Convite enviado');
      }
      const details = await api.listProjectShares(shareProjectModal.id);
      setShareDetails(details);
    } catch (err) {
      setShareError(err instanceof Error ? err.message : 'Erro ao compartilhar lista');
    } finally {
      setShareSubmitting(false);
    }
  };

  const handleRemoveProjectMember = async (projectId: string, userId: string) => {
    setShareError(null);
    try {
      await api.removeProjectMember(projectId, userId);
      const isSelf = user?.id === userId;
      if (isSelf) {
        setShareProjectModal(null);
        if (activeView.kind === 'project' && activeView.projectId === projectId) {
          setActiveView({ kind: 'today' });
        }
        await runSync();
        showToast('Você saiu da lista');
      } else {
        const details = await api.listProjectShares(projectId);
        setShareDetails(details);
        showToast('Membro removido');
      }
    } catch (err) {
      setShareError(err instanceof Error ? err.message : 'Erro ao remover membro');
    }
  };

  const handleRevokeProjectInvite = async (projectId: string, inviteId: string) => {
    setShareError(null);
    try {
      await api.revokeProjectShareInvite(projectId, inviteId);
      const details = await api.listProjectShares(projectId);
      setShareDetails(details);
      showToast('Convite revogado');
    } catch (err) {
      setShareError(err instanceof Error ? err.message : 'Erro ao revogar convite');
    }
  };

  const handleAcceptProjectInvite = async (invite: IncomingProjectInvite) => {
    setInviteActionBusyId(invite.id);
    try {
      await api.acceptProjectShareInvite(invite.id);
      setIncomingProjectInvites((prev) => prev.filter((i) => i.id !== invite.id));
      await runSync();
      showToast(`Lista "${invite.project_name}" adicionada`);
    } catch (err) {
      showToast(err instanceof Error ? err.message : 'Erro ao aceitar convite');
    } finally {
      setInviteActionBusyId(null);
    }
  };

  const handleDeclineProjectInvite = async (invite: IncomingProjectInvite) => {
    setInviteActionBusyId(invite.id);
    try {
      await api.declineProjectShareInvite(invite.id);
      setIncomingProjectInvites((prev) => prev.filter((i) => i.id !== invite.id));
      showToast('Convite recusado');
    } catch (err) {
      showToast(err instanceof Error ? err.message : 'Erro ao recusar convite');
    } finally {
      setInviteActionBusyId(null);
    }
  };

  function handleDeleteSection(sectionId: string, sectionName: string) {
    if (!window.confirm(`Excluir a seção "${sectionName}"? As tarefas continuarão na lista.`)) return;
    const nowISO = new Date().toISOString();
    enqueueMutation(
      {
        mutation_id: newID(),
        type: 'section.delete',
        entity_id: sectionId,
      },
      (prev) => ({
        ...prev,
        sections: prev.sections.map((s) => (s.id === sectionId ? { ...s, deleted_at: nowISO, updated_at: nowISO } : s)),
        tasks: prev.tasks.map((t) => (t.section_id === sectionId ? { ...t, section_id: undefined, updated_at: nowISO } : t)),
      }),
    );
  }

  function handleDeleteTask(taskId: string) {
    const original = stateRef.current.tasks.find((t) => t.id === taskId);
    const nowISO = new Date().toISOString();
    setSelectedTaskId(null);
    enqueueMutation(
      {
        mutation_id: newID(),
        type: 'task.delete',
        entity_id: taskId,
      },
      (prev) => ({
        ...prev,
        tasks: prev.tasks.map((t) => (t.id === taskId ? { ...t, deleted_at: nowISO, updated_at: nowISO } : t)),
      }),
    );

    if (original) {
      showToast(`"${original.title}" excluída`, () => {
        enqueueMutation({ mutation_id: newID(), type: 'task.restore', entity_id: taskId }, (prev) => ({
          ...prev,
          tasks: [...prev.tasks.filter((t) => t.id !== taskId), original],
        }));
      });
    }
  }

  function handleClearDue(task: Task) {
    handleUpdateTask(task, { clear_due: true });
    showToast(`Data removida de "${task.title}"`, () => {
      handleUpdateTask(task, { due_date: task.due_date, ...(task.due_time ? { due_time: task.due_time } : {}) });
    });
  }

  function handleSetPriority(task: Task, priority: TaskPriority) {
    handleUpdateTask(task, { priority });
    showToast(`Prioridade P${priority} em "${task.title}"`, () => {
      handleUpdateTask(task, { priority: task.priority ?? 4 });
    });
  }

  function openTaskMenuAt(position: { x: number; y: number }) {
    const card = document
      .elementsFromPoint(position.x, position.y)
      .map((el) => el.closest<HTMLElement>('.task-card[data-task-id]'))
      .find(Boolean);
    const taskId = card?.dataset.taskId;
    setTaskMenu(taskId ? { taskId, position } : null);
  }

  function handleDropTaskOnTask(
    draggedId: string,
    targetTask: Task,
    visibleGroup: Task[],
    position: 'before' | 'after',
  ) {
    if (draggedId === targetTask.id) return;
    const dragged = stateRef.current.tasks.find((t) => t.id === draggedId && !t.deleted_at);
    if (!dragged) return;

    const groupIds = visibleGroup.map((t) => t.id);
    const reorderedIds = computeReorderedIds(groupIds, draggedId, targetTask.id, position);
    const nowISO = new Date().toISOString();
    const sectionChanged =
      activeView.kind === 'project' &&
      dragged.project_id === targetTask.project_id &&
      dragged.section_id !== targetTask.section_id;
    const dueDateChanged =
      activeView.kind === 'upcoming' &&
      Boolean(targetTask.due_date) &&
      dragged.due_date !== targetTask.due_date;

    const orderMap = new Map<string, number>();
    reorderedIds.forEach((id, index) => orderMap.set(id, (index + 1) * 10));

    const mutations: SyncMutation[] = [];
    for (const [id, order] of orderMap.entries()) {
      const existing = stateRef.current.tasks.find((t) => t.id === id);
      if (!existing) continue;
      const isDragged = id === draggedId;
      if (!isDragged && existing.sort_order === order) continue;

      mutations.push({
        mutation_id: newID(),
        type: 'task.upsert',
        entity_id: id,
        sort_order: order,
        ...(isDragged && sectionChanged
          ? targetTask.section_id
            ? { section_id: targetTask.section_id }
            : { clear_section: true }
          : {}),
        ...(isDragged && dueDateChanged && targetTask.due_date ? { due_date: targetTask.due_date } : {}),
      });
    }

    if (mutations.length === 0) return;

    enqueueMutations(mutations, (prev) => ({
      ...prev,
      tasks: prev.tasks.map((t) => {
        const nextOrder = orderMap.get(t.id);
        if (nextOrder === undefined) return t;
        const isDragged = t.id === draggedId;
        return {
          ...t,
          sort_order: nextOrder,
          ...(isDragged && sectionChanged ? { section_id: targetTask.section_id } : {}),
          ...(isDragged && dueDateChanged && targetTask.due_date ? { due_date: targetTask.due_date } : {}),
          updated_at: nowISO,
        };
      }),
    }));
  }

  function handleResetSortOrder(tasksToReset: Task[]) {
    const manual = tasksToReset.filter((t) => !t.deleted_at && !t.completed_at && t.sort_order > 0);
    if (manual.length === 0) return;
    const nowISO = new Date().toISOString();
    const ids = new Set(manual.map((t) => t.id));
    const mutations: SyncMutation[] = manual.map((t) => ({
      mutation_id: newID(),
      type: 'task.upsert',
      entity_id: t.id,
      sort_order: 0,
    }));
    enqueueMutations(mutations, (prev) => ({
      ...prev,
      tasks: prev.tasks.map((t) => (ids.has(t.id) ? { ...t, sort_order: 0, updated_at: nowISO } : t)),
    }));
    showToast('Ordenação restaurada (data → prioridade → criação)');
  }

  function handleDropTaskOnSection(draggedId: string, projectId: string, sectionId: string | undefined) {
    const dragged = stateRef.current.tasks.find((t) => t.id === draggedId && !t.deleted_at);
    if (!dragged) return;
    if (dragged.project_id === projectId && dragged.section_id === sectionId) return;

    handleUpdateTask(dragged, {
      ...(dragged.project_id !== projectId ? { project_id: projectId } : {}),
      ...(sectionId ? { section_id: sectionId } : { clear_section: true }),
    });
  }

  function handleDropTaskOnDay(draggedId: string, targetISO: string) {
    const dragged = stateRef.current.tasks.find((t) => t.id === draggedId && !t.deleted_at);
    if (!dragged || dragged.due_date === targetISO) return;
    const prevDue = dragged.due_date;
    handleUpdateTask(dragged, { due_date: targetISO });
    showToast(`Reagendada para ${formatDueLabel(targetISO, undefined, today)}`, () => {
      handleUpdateTask(dragged, prevDue ? { due_date: prevDue } : { clear_due: true });
    });
  }

  function handleDropTaskOnSidebar(draggedId: string, target: { kind: 'today' } | { kind: 'project'; projectId: string }) {
    const dragged = stateRef.current.tasks.find((t) => t.id === draggedId && !t.deleted_at);
    if (!dragged) return;
    if (target.kind === 'today') {
      const prevDue = dragged.due_date;
      handleUpdateTask(dragged, { due_date: today });
      showToast(`"${dragged.title}" agendada para Hoje`, () => {
        handleUpdateTask(dragged, prevDue ? { due_date: prevDue } : { clear_due: true });
      });
      return;
    }
    if (dragged.project_id !== target.projectId) {
      const prevProjectId = dragged.project_id;
      const prevSectionId = dragged.section_id;
      const targetName = projectMap.get(target.projectId)?.name ?? 'outra lista';
      handleUpdateTask(dragged, { project_id: target.projectId, clear_section: true });
      showToast(`Movida para ${targetName}`, () => {
        handleUpdateTask(dragged, {
          project_id: prevProjectId,
          ...(prevSectionId ? { section_id: prevSectionId } : { clear_section: true }),
        });
      });
    }
  }

  function handlePointerDrop(draggedTask: Task, target: DropTarget) {
    switch (target.kind) {
      case 'task': {
        const targetTask = stateRef.current.tasks.find((t) => t.id === target.taskId && !t.deleted_at);
        if (!targetTask) return;
        const group = visibleGroupByTaskIdRef.current.get(targetTask.id) ?? [targetTask];
        handleDropTaskOnTask(draggedTask.id, targetTask, group, target.position);
        return;
      }
      case 'section':
        handleDropTaskOnSection(draggedTask.id, target.projectId, target.sectionId);
        return;
      case 'day':
        handleDropTaskOnDay(draggedTask.id, target.date);
        return;
      case 'nav-today':
        handleDropTaskOnSidebar(draggedTask.id, { kind: 'today' });
        return;
      case 'nav-project':
        handleDropTaskOnSidebar(draggedTask.id, { kind: 'project', projectId: target.projectId });
        return;
    }
  }

  const { activeDrag, dropTarget, overlayRef, startPointerDrag, consumeJustDragged } = useTaskDrag({
    onDrop: handlePointerDrop,
  });

  function handleCreateProject(e: FormEvent) {
    e.preventDefault();
    const name = newProjName.trim();
    if (!name || !user) return;
    const id = newID();
    const nowISO = new Date().toISOString();
    const vis: ProjectVisibility = canUseSharedLists ? newProjVis : 'personal';

    const proj: Project = {
      id,
      owner_user_id: user.id,
      name,
      visibility: vis,
      is_inbox: false,
      color: newProjColor,
      sort_order: projects.length,
      created_at: nowISO,
      updated_at: nowISO,
    };

    enqueueMutation(
      {
        mutation_id: newID(),
        type: 'project.upsert',
        entity_id: id,
        name,
        visibility: vis,
        color: newProjColor,
        sort_order: projects.length,
      },
      (prev) => ({ ...prev, projects: [...prev.projects, proj] }),
    );
    setNewProjName('');
    setNewProjectModal(false);
    setActiveView({ kind: 'project', projectId: id });
    setMobileListsOpen(false);
  }

  function handleCreateSection(e: FormEvent, projectId: string) {
    e.preventDefault();
    const name = newSectionName.trim();
    if (!name) return;
    const id = newID();
    const nowISO = new Date().toISOString();

    enqueueMutation(
      {
        mutation_id: newID(),
        type: 'section.upsert',
        entity_id: id,
        project_id: projectId,
        name,
      },
      (prev) => ({
        ...prev,
        sections: [
          ...prev.sections,
          { id, project_id: projectId, name, sort_order: prev.sections.length, created_at: nowISO, updated_at: nowISO },
        ],
      }),
    );
    setNewSectionName('');
  }

  const canUseSharedLists = (user?.scope ?? 'household') === 'household';

  async function handleCreateInvite(scope: AccountScope) {
    try {
      const inv = await api.createInvite(scope);
      setInviteModal({ token: inv.token, scope: inv.scope ?? scope, expiresAt: inv.expires_at });
    } catch {
      // Ignore error
    }
  }

  async function handleAdminDeleteUser(target: User) {
    if (!window.confirm(`Excluir permanentemente a conta de ${target.display_name} (${target.email}) e todos os seus dados?`)) {
      return;
    }
    try {
      await api.deleteAdminUser(target.id);
      setAdminUsers((prev) => prev.filter((u) => u.id !== target.id));
      showToast(`Usuário ${target.display_name} excluído`);
    } catch (err) {
      showToast(err instanceof ApiError ? err.message : 'Falha ao excluir usuário.');
    }
  }

  async function handleAdminResetPassword(target: User) {
    try {
      const res = await api.createPasswordResetLink(target.id);
      setSettingsOpen(false);
      setResetLinkModal({ email: target.email, token: res.token, expiresAt: res.expires_at });
    } catch (err) {
      showToast(err instanceof ApiError ? err.message : 'Falha ao gerar link de senha.');
    }
  }

  async function handleCreateAPIToken(e: FormEvent) {
    e.preventDefault();
    const name = newTokenName.trim();
    if (!name) return;
    try {
      const res = await api.createAPIToken(name);
      setApiTokens((prev) => [res.token, ...prev]);
      setNewTokenName('');
      setSettingsOpen(false);
      setCreatedTokenModal({ name: res.token.name, rawToken: res.raw_token });
    } catch (err) {
      showToast(err instanceof ApiError ? err.message : 'Falha ao criar token.');
    }
  }

  async function handleRegisterPasskey(e: FormEvent) {
    e.preventDefault();
    setPasskeyBusy(true);
    try {
      const res = await registerPasskey(newPasskeyName.trim() || 'Passkey');
      setPasskeys((prev) => [res.passkey, ...prev]);
      setNewPasskeyName('');
      showToast(`Passkey "${res.passkey.name}" registrada!`);
    } catch (err) {
      showToast(err instanceof Error ? err.message : 'Falha ao registrar passkey.');
    } finally {
      setPasskeyBusy(false);
    }
  }

  async function handleDeletePasskey(pk: { id: string; name: string }) {
    if (!window.confirm(`Remover a passkey "${pk.name}"?`)) return;
    try {
      await api.deletePasskey(pk.id);
      setPasskeys((prev) => prev.filter((p) => p.id !== pk.id));
      showToast(`Passkey "${pk.name}" removida`);
    } catch (err) {
      showToast(err instanceof ApiError ? err.message : 'Falha ao remover passkey.');
    }
  }

  async function handleRevokeAPIToken(tok: APITokenInfo) {
    if (!window.confirm(`Revogar o token "${tok.name}"? Qualquer CLI ou MCP usando este token perderá acesso.`)) {
      return;
    }
    try {
      await api.revokeAPIToken(tok.id);
      setApiTokens((prev) => prev.filter((t) => t.id !== tok.id));
      showToast(`Token "${tok.name}" revogado`);
    } catch (err) {
      showToast(err instanceof ApiError ? err.message : 'Falha ao revogar token.');
    }
  }

  async function openSettingsModal() {
    setPushFeedback(null);
    setSettingsOpen(true);
    void api
      .listAPITokens()
      .then((res) => setApiTokens(res.tokens))
      .catch(() => {});
    void api
      .listPasskeys()
      .then((res) => setPasskeys(res.passkeys))
      .catch(() => {});
    void api
      .getPushPreferences()
      .then((prefs) => {
        setDailyDigestEnabled(prefs.daily_digest_enabled);
        setDailyDigestTime(prefs.daily_digest_time || '08:00');
      })
      .catch(() => {});
    if (user?.role === 'admin') {
      setAdminUsersBusy(true);
      void api
        .listAdminUsers()
        .then((res) => setAdminUsers(res.users))
        .catch(() => {})
        .finally(() => setAdminUsersBusy(false));
      void api
        .getAdminVersion()
        .then((v) => setVersionInfo(v))
        .catch(() => {});
      void api
        .listAdminBackups()
        .then((res) => setAdminBackups(res.backups))
        .catch(() => {});
    }
    try {
      const vapid = await api.getVAPIDPublicKey();
      setPushVapidEnabled(vapid.enabled);
      setPushVapidKey(vapid.public_key ?? '');
      const browserSub = getPushSupportInfo().permission === 'granted' ? await getActiveBrowserSubscription() : null;
      setPushSubscribed(browserSub ? await api.hasPushSubscription(browserSub.endpoint) : false);
    } catch {
      setPushFeedback('Não foi possível consultar as notificações. Confira sua conexão e tente novamente.');
    }
  }

  async function handleEnablePush() {
    if (!pushVapidKey || pushBusy) return;
    setPushBusy(true);
    setPromptError(null);
    setPushFeedback(null);
    try {
      await activateBrowserPush(pushVapidKey, api.subscribePush);
      setPushSubscribed(true);
      setShowPushPrompt(false);
      setPushFeedback('Notificações ativadas neste aparelho!');
      if (!settingsOpen) showToast('Notificações ativadas neste navegador.');
    } catch (err) {
      const message = err instanceof Error ? err.message : 'Não foi possível ativar notificações.';
      setPromptError(message);
      setPushFeedback(message);
    } finally {
      setPushBusy(false);
    }
  }

  async function handleDisablePush() {
    setPushBusy(true);
    setPushFeedback(null);
    try {
      const endpoint = await unsubscribeBrowserPush();
      if (endpoint) {
        await api.unsubscribePush(endpoint);
      }
      setPushSubscribed(false);
      setPushFeedback('Notificações desativadas neste aparelho.');
    } catch (err) {
      setPushFeedback(err instanceof Error ? err.message : 'Erro ao desativar notificações.');
    } finally {
      setPushBusy(false);
    }
  }

  async function handleSaveDailyDigest(enabled: boolean, time: string) {
    setDailyDigestEnabled(enabled);
    setDailyDigestTime(time);
    try {
      const saved = await api.updatePushPreferences({
        daily_digest_enabled: enabled,
        daily_digest_time: time,
      });
      setDailyDigestEnabled(saved.daily_digest_enabled);
      setDailyDigestTime(saved.daily_digest_time);
      setPushFeedback(
        saved.daily_digest_enabled
          ? `Resumo diário ativado para ${saved.daily_digest_time}.`
          : 'Resumo diário desativado.',
      );
    } catch (err) {
      setPushFeedback(err instanceof ApiError ? err.message : 'Falha ao salvar resumo diário.');
    }
  }

  async function handleSendTestPush() {
    setPushBusy(true);
    setPushFeedback(null);
    try {
      const res = await api.sendTestPush();
      if (res.sent > 0) {
        setPushFeedback(
          `Push aceito pelo servidor (${res.sent}). Se o banner não aparecer, verifique as permissões de notificação do navegador/SO e o modo Foco.`,
        );
      } else if (res.last_error) {
        setPushFeedback(`Falha no envio: ${res.last_error}`);
      } else {
        setPushFeedback('Nenhum aparelho ativo recebeu a notificação (tente desativar e ativar novamente).');
      }
    } catch (err) {
      setPushFeedback(err instanceof ApiError ? err.message : 'Falha ao enviar teste.');
    } finally {
      setPushBusy(false);
    }
  }

  async function handleSelectTodoistFiles(files: FileList | null) {
    if (!files || files.length === 0) return;
    setImportError(null);
    const parsed: ImportedTodoistProject[] = [];
    try {
      for (const file of Array.from(files)) {
        if (/\.zip$/i.test(file.name) || file.type === 'application/zip') {
          const buf = new Uint8Array(await file.arrayBuffer());
          parsed.push(...parseTodoistBackupZip(buf));
        } else {
          const text = await file.text();
          const proj = parseTodoistCSV(text, file.name);
          if (proj.tasks.length > 0 || proj.sections.length > 0) {
            parsed.push(proj);
          }
        }
      }
      if (parsed.length === 0) {
        setImportError('Nenhuma tarefa ou seção válida encontrada nos arquivos selecionados.');
      }
      setImportPreview(parsed);
    } catch {
      setImportError('Não foi possível ler o arquivo. Envie o .zip de backup do Todoist ou arquivos .csv.');
      setImportPreview([]);
    }
  }

  function handleConfirmTodoistImport() {
    if (!user) return;
    const selected = importPreview.filter((p) => p.selected);
    if (selected.length === 0) return;

    const nowISO = new Date().toISOString();
    const mutations: SyncMutation[] = [];
    const newProjects: Project[] = [];
    const newSections: LocalState['sections'] = [];
    const newTasks: Task[] = [];
    const pendingReminders: Array<{ taskId: string; remindAt: string }> = [];
    let taskOrder = nextSortOrder(stateRef.current.tasks);
    let createdIdx = 0;

    for (const imp of selected) {
      const useExistingInbox = imp.isInbox && inboxProject !== null;
      const projId = useExistingInbox ? inboxProject!.id : newID();

      if (!useExistingInbox) {
        const color = PROJECT_COLORS[createdIdx % PROJECT_COLORS.length].hex;
        const sortOrder = projects.length + createdIdx;
        createdIdx++;

        newProjects.push({
          id: projId,
          owner_user_id: user.id,
          name: imp.name,
          visibility: imp.visibility,
          is_inbox: false,
          color,
          sort_order: sortOrder,
          created_at: nowISO,
          updated_at: nowISO,
        });
        mutations.push({
          mutation_id: newID(),
          type: 'project.upsert',
          entity_id: projId,
          name: imp.name,
          visibility: imp.visibility,
          color,
          sort_order: sortOrder,
        });
      }

      const secIdByName = new Map<string, string>();
      imp.sections.forEach((secName, si) => {
        const secId = newID();
        secIdByName.set(secName, secId);
        newSections.push({
          id: secId,
          project_id: projId,
          name: secName,
          sort_order: si,
          created_at: nowISO,
          updated_at: nowISO,
        });
        mutations.push({
          mutation_id: newID(),
          type: 'section.upsert',
          entity_id: secId,
          project_id: projId,
          name: secName,
          sort_order: si,
        });
      });

      for (const t of imp.tasks) {
        const taskId = newID();
        const sectionId = t.sectionName ? secIdByName.get(t.sectionName) : undefined;
        const order = taskOrder++;
        newTasks.push({
          id: taskId,
          project_id: projId,
          section_id: sectionId,
          created_by_user_id: user.id,
          title: t.title,
          ...(t.description ? { description: t.description } : {}),
          priority: t.priority ?? 4,
          labels: t.labels ?? [],
          due_date: t.dueDate,
          due_time: t.dueTime,
          ...(t.deadlineDate ? { deadline_date: t.deadlineDate } : {}),
          recurrence: t.recurrence,
          sort_order: order,
          created_at: nowISO,
          updated_at: nowISO,
        });
        mutations.push({
          mutation_id: newID(),
          type: 'task.upsert',
          entity_id: taskId,
          project_id: projId,
          ...(sectionId ? { section_id: sectionId } : {}),
          title: t.title,
          ...(t.description ? { description: t.description } : {}),
          ...(t.priority ? { priority: t.priority } : {}),
          ...(t.labels && t.labels.length > 0 ? { labels: t.labels } : {}),
          ...(t.dueDate ? { due_date: t.dueDate } : {}),
          ...(t.dueTime ? { due_time: t.dueTime } : {}),
          ...(t.deadlineDate ? { deadline_date: t.deadlineDate } : {}),
          ...(t.recurrence ? { recurrence: t.recurrence } : {}),
          sort_order: order,
        });
        if (t.reminders && t.reminders.length > 0) {
          for (const remindAt of t.reminders) {
            pendingReminders.push({ taskId, remindAt });
          }
        }
      }
    }

    enqueueMutations(mutations, (prev) => ({
      ...prev,
      projects: [...prev.projects, ...newProjects],
      sections: [...prev.sections, ...newSections],
      tasks: [...prev.tasks, ...newTasks],
    }));

    setImportPreview([]);
    setImportModalOpen(false);
    showToast(
      `Importadas ${newTasks.length} tarefas${pendingReminders.length > 0 ? ` e ${pendingReminders.length} lembrete(s)` : ''} em ${selected.length} lista(s)`,
    );
    if (newProjects[0]) {
      setActiveView({ kind: 'project', projectId: newProjects[0].id });
    }
    if (pendingReminders.length > 0) {
      void (async () => {
        await runSync();
        await Promise.allSettled(
          pendingReminders.map((r) => api.createTaskReminder(r.taskId, r.remindAt)),
        );
      })();
    }
  }

  async function handleClearAccountData() {
    const confirmText = window.prompt(
      'Isso vai apagar TODAS as listas, seções, tarefas e lembretes criados pela sua conta (sua conta e os dados de outros membros continuam intactos).\n\nDigite LIMPAR para confirmar:',
    );
    if (confirmText?.trim().toUpperCase() !== 'LIMPAR') return;

    setClearingAccount(true);
    try {
      // Flush or drop pending local mutations before resetting so old outbox items don't replay after reset.
      const res = await api.clearAccountData();
      updateState((prev) => ({ ...prev, outbox: [], cursor: 0, projects: [], sections: [], tasks: [], comments: [] }));
      setSelectedTaskId(null);
      setActiveView({ kind: 'today' });
      setSettingsOpen(false);
      await runSync();
      showToast(
        `Conta limpa: ${res.deleted_tasks} tarefa(s) e ${res.deleted_projects} lista(s) removidas.`,
      );
    } catch (err) {
      setSyncWarning(err instanceof ApiError ? err.message : 'Não foi possível limpar os dados da conta.');
    } finally {
      setClearingAccount(false);
    }
  }

  async function handleRestoreJSONBackup(file: File | null) {
    if (!file) return;
    setBackupBusy(true);
    try {
      const text = await file.text();
      const parsed = JSON.parse(text) as unknown;
      const res = await api.importAccountBackup(parsed);
      await runSync();
      setSettingsOpen(false);
      const skipped =
        res.skipped_projects + res.skipped_tasks > 0
          ? ` Já existiam: ${res.skipped_projects} lista(s), ${res.skipped_tasks} tarefa(s).`
          : '';
      showToast(`Restaurado: ${res.imported_projects} lista(s), ${res.imported_tasks} tarefa(s).${skipped}`);
    } catch (err) {
      showToast(err instanceof ApiError ? err.message : 'Falha ao restaurar backup JSON.');
    } finally {
      setBackupBusy(false);
    }
  }

  async function handleCreateAdminBackup() {
    setBackupBusy(true);
    try {
      const res = await api.createAdminBackup();
      setAdminBackups((prev) => [res.backup, ...prev]);
      showToast(`Backup SQLite criado (${Math.round(res.backup.size_bytes / 1024)} KB)`);
    } catch (err) {
      showToast(err instanceof ApiError ? err.message : 'Falha ao criar backup SQLite.');
    } finally {
      setBackupBusy(false);
    }
  }

  async function handleForceResync() {
    if (!user) return;
    setSettingsOpen(false);
    await clearLocalState();
    const freshState: LocalState = { ...EMPTY_LOCAL_STATE, user_id: user.id };
    stateRef.current = freshState;
    setLocalState(freshState);
    await runSync();
    showToast('Cache local limpo e ressincronizado com o servidor');
  }

  async function handleLogout() {
    if (stateRef.current.outbox.length > 0) {
      await runSync();
    }
    if (stateRef.current.outbox.length > 0) {
      const ok = window.confirm(
        `Ainda existem ${stateRef.current.outbox.length} alterações não sincronizadas. Sair agora vai descartar essas alterações locais. Deseja continuar?`,
      );
      if (!ok) return;
    }
    try {
      await api.logout();
    } catch {
      // Ignore offline logout error
    }
    await clearLocalState();
    stateRef.current = EMPTY_LOCAL_STATE;
    setLocalState(EMPTY_LOCAL_STATE);
    setSelectedTaskId(null);
    setUser(null);
  }


  if (booting) {
    return (
      <div className="auth-shell">
        <div style={{ color: '#fff', fontSize: 15 }}>Carregando Feitin...</div>
      </div>
    );
  }

  if (!user) {
    return (
      <AuthScreen
        status={authStatus}
        initialInviteToken={initialInviteToken}
        initialResetToken={initialResetToken}
        onAuthenticated={(u) => {
          saveCachedUser(u);
          if (stateRef.current.user_id !== u.id) {
            void clearLocalState();
            const freshState: LocalState = { ...EMPTY_LOCAL_STATE, user_id: u.id };
            stateRef.current = freshState;
            setLocalState(freshState);
          }
          setUser(u);
        }}
      />
    );
  }

  if (installingAndroid) {
    return (
      <main className="auth-shell android-install">
        <section className="auth-card">
          <div className="auth-brand">
            <div className="logo-mark" aria-hidden="true">✓</div>
            <h1>Instalar no Android</h1>
          </div>
          <p>Baixe a versão mais recente do Feitin para instalar ou atualizar o aplicativo.</p>
          {isOnline ? (
            <a className="btn-primary" href="/api/v1/android/download" download>Baixar APK</a>
          ) : <p role="status">Conecte-se à internet para baixar o aplicativo.</p>}
          <ol>
            <li>Abra <strong>Feitin.apk</strong> nos downloads e toque em <strong>Instalar</strong>.</li>
            <li>Toque em <strong>Abrir</strong> e entre na sua conta no aplicativo.</li>
            <li>Toque em <strong>Ativar agora</strong> e permita as notificações do Feitin.</li>
          </ol>
          <p className="auth-sub">Se a instalação estiver bloqueada, você pode usar a versão web. As permissões do navegador são separadas.</p>
          <a className="btn-secondary" href="/">Abrir versão web</a>
        </section>
      </main>
    );
  }

  const currentProject = activeView.kind === 'project' ? projectMap.get(activeView.projectId) ?? null : null;
  const headerTitle =
    activeView.kind === 'today'
      ? 'Hoje'
      : activeView.kind === 'inbox'
        ? 'Caixa de Entrada'
        : activeView.kind === 'upcoming'
          ? 'Em breve'
          : currentProject?.name ?? 'Lista';

  const headerSubtitle =
    activeView.kind === 'today'
      ? new Date().toLocaleDateString('pt-BR', { weekday: 'long', day: 'numeric', month: 'long' })
      : currentProject?.visibility === 'shared'
        ? 'Compartilhado · ao vivo'
        : '';

  const menuTask = taskMenu ? localState.tasks.find((t) => t.id === taskMenu.taskId && !t.deleted_at) : undefined;

  visibleGroupByTaskIdRef.current = new Map();

  const renderTaskCard = (task: Task, group: Task[]) => {
    visibleGroupByTaskIdRef.current.set(task.id, group);
    const overdue = isOverdue(task, today);
    const dueToday = isDueToday(task, today);
    const proj = projectMap.get(task.project_id);
    const dueLabel = formatDueLabel(task.due_date, task.due_time, today);
    const recLabel = formatRecurrenceLabel(task.recurrence);
    const isDraggingThis = activeDrag?.task.id === task.id;
    const commentCount = commentCounts.get(task.id) ?? 0;
    const listTag = activeView.kind !== 'project' && proj && !proj.is_inbox ? proj : undefined;
    const dropPos =
      dropTarget?.kind === 'task' && dropTarget.taskId === task.id ? dropTarget.position : undefined;

    return (
      <div
        key={task.id}
        data-task-id={task.id}
        data-drop-task-id={task.completed_at ? undefined : task.id}
        draggable={false}
        onDragStart={(e) => e.preventDefault()}
        onPointerDown={(e) => {
          lastPointerTypeRef.current = e.pointerType;
          startPointerDrag(e, task);
        }}
        onContextMenu={(e) => {
          // On touch screens a long press drags the task.
          if (activeDrag || (lastPointerTypeRef.current && lastPointerTypeRef.current !== 'mouse')) return;
          e.preventDefault();
          setTaskMenu({ taskId: task.id, position: { x: e.clientX, y: e.clientY } });
        }}
        className={`task-card ${task.code && !listTag ? 'reserves-code' : ''} ${selectedTaskId === task.id || focusedTaskId === task.id || taskMenu?.taskId === task.id ? 'selected' : ''} ${task.completed_at ? 'completed' : ''} ${isDraggingThis ? 'dragging' : ''} ${dropPos === 'before' ? 'drag-over-before' : ''} ${dropPos === 'after' ? 'drag-over-after' : ''}`}
        onClick={() => {
          if (consumeJustDragged()) return;
          setSelectedTaskId(task.id);
        }}
      >
        {!task.completed_at && (
          <span className="drag-handle" aria-hidden="true" title="Arraste para reordenar ou mover">
            ⋮⋮
          </span>
        )}
        <button
          type="button"
          className={`checkbox ${overdue ? 'overdue' : ''} ${task.priority && task.priority < 4 ? `prio-${task.priority}` : ''} ${task.completed_at ? 'done' : ''}`}
          aria-label={task.completed_at ? 'Reabrir tarefa' : 'Concluir tarefa'}
          onClick={(e) => {
            e.stopPropagation();
            handleToggleComplete(task);
          }}
        >
          {task.completed_at ? '✓' : ''}
        </button>

        <div className="task-main">
          <div className="task-title">{task.title}</div>
          {(dueLabel || recLabel || task.deadline_date || Boolean(task.description) || (task.priority && task.priority < 4) || (task.labels && task.labels.length > 0) || commentCount > 0) && (
            <div className="task-meta">
              {task.priority && task.priority < 4 && (
                <span className={`prio-badge prio-${task.priority}`}>P{task.priority}</span>
              )}
              {dueLabel && (
                <span className={overdue ? 'meta-overdue' : dueToday ? 'meta-today' : ''}>{dueLabel}</span>
              )}
              {task.deadline_date && (
                <span className={task.deadline_date < today ? 'meta-overdue' : ''}>
                  🎯 {formatDueLabel(task.deadline_date, undefined, today)}
                </span>
              )}
              {task.description && <span title="Possui descrição">📝</span>}
              {recLabel && <span>↻ {recLabel}</span>}
              {commentCount > 0 && <span className="comment-count">{commentCount === 1 ? '1 comentário' : `${commentCount} comentários`}</span>}
              {task.labels?.map((tag) => (
                <button
                  key={tag}
                  type="button"
                  className="task-label-chip"
                  onClick={(e) => {
                    e.stopPropagation();
                    setSearchQuery(`@${tag}`);
                    setSearchOpen(true);
                  }}
                >
                  @{tag}
                </button>
              ))}
            </div>
          )}
        </div>

        {listTag && (
          <span className="task-list-tag">
            <span className="icon-dot" style={{ width: 7, height: 7, borderRadius: '50%', background: listTag.color || 'var(--purple)' }} />
            {listTag.name}
          </span>
        )}
        {task.code && <span className="task-code">{task.code}</span>}
      </div>
    );
  };

  return (
    <div className={`app-shell ${selectedTask ? 'has-drawer' : ''}`}>
      <aside className={`sidebar ${mobileListsOpen ? 'mobile-open' : ''}`}>
        <div className="brand-row">
          <div className="brand-left">
            <div className="logo-mark" style={{ width: 30, height: 30, fontSize: 15 }}>
              ✓
            </div>
            <span className="brand-name">Feitin</span>
          </div>
          <button
            type="button"
            className="sync-pill"
            onClick={() => void runSync()}
            title="Clique para sincronizar agora"
          >
            <span className={`sync-dot ${!isOnline ? 'offline' : ''}`} />
            {!isOnline
              ? `Offline${localState.outbox.length > 0 ? ` (${localState.outbox.length})` : ''}`
              : syncing
                ? 'Sincronizando'
                : localState.outbox.length > 0
                  ? `Pendente (${localState.outbox.length})`
                  : 'Sincronizado'}
          </button>
        </div>

        <div className="sidebar-scroll">
        <div className="nav-group">
          <button
            type="button"
            data-drop-nav="today"
            className={`nav-item ${activeView.kind === 'today' ? 'active' : ''} ${dropTarget?.kind === 'nav-today' ? 'drag-over' : ''}`}
            onClick={() => {
              setActiveView({ kind: 'today' });
              setMobileListsOpen(false);
            }}
          >
            <span className="nav-left">
              <span className="icon-dot" style={{ background: 'var(--gold)' }} />
              Hoje
            </span>
            <span className="nav-count">{dueCount}</span>
          </button>

          <button
            type="button"
            data-drop-nav={inboxProject ? 'project' : undefined}
            data-drop-project-id={inboxProject?.id}
            className={`nav-item ${activeView.kind === 'inbox' ? 'active' : ''} ${dropTarget?.kind === 'nav-project' && inboxProject && dropTarget.projectId === inboxProject.id ? 'drag-over' : ''}`}
            onClick={() => {
              setActiveView({ kind: 'inbox' });
              setMobileListsOpen(false);
            }}
          >
            <span className="nav-left">
              <span className="icon-dot" style={{ background: 'var(--cyan)' }} />
              Caixa de Entrada
            </span>
            <span className="nav-count">{inboxTasks.length}</span>
          </button>

          <button
            type="button"
            className={`nav-item ${activeView.kind === 'upcoming' ? 'active' : ''}`}
            onClick={() => {
              setActiveView({ kind: 'upcoming' });
              setMobileListsOpen(false);
            }}
          >
            <span className="nav-left">
              <span className="icon-dot" style={{ background: 'var(--purple)' }} />
              Em breve
            </span>
            <span className="nav-count">
              {upcomingGroups.reduce((acc, g) => acc + g.tasks.length, 0)}
            </span>
          </button>
        </div>

        {canUseSharedLists && (
        <div className="nav-group">
          <div className="nav-label">Compartilhados</div>
          {sharedProjects.map((p) => (
            <button
              key={p.id}
              type="button"
              data-drop-nav="project"
              data-drop-project-id={p.id}
              className={`nav-item ${activeView.kind === 'project' && activeView.projectId === p.id ? 'active' : ''} ${dropTarget?.kind === 'nav-project' && dropTarget.projectId === p.id ? 'drag-over' : ''}`}
              onClick={() => {
                setActiveView({ kind: 'project', projectId: p.id });
                setMobileListsOpen(false);
              }}
            >
              <span className="nav-left">
                <span className="icon-dot" style={{ background: p.color || 'var(--mint)' }} />
                {p.name}
                <span className="shared-badge" title="Lista compartilhada com todos os membros">
                  👥
                </span>
              </span>
              <span className="nav-count">{countOpenTasksForProject(p.id)}</span>
            </button>
          ))}
        </div>
        )}

        <div className="nav-group">
          <div className="nav-label">Pessoais</div>
          {personalProjects.map((p) => (
            <button
              key={p.id}
              type="button"
              data-drop-nav="project"
              data-drop-project-id={p.id}
              className={`nav-item ${activeView.kind === 'project' && activeView.projectId === p.id ? 'active' : ''} ${dropTarget?.kind === 'nav-project' && dropTarget.projectId === p.id ? 'drag-over' : ''}`}
              onClick={() => {
                setActiveView({ kind: 'project', projectId: p.id });
                setMobileListsOpen(false);
              }}
            >
              <span className="nav-left">
                <span className="icon-dot" style={{ background: p.color || 'var(--purple)' }} />
                {p.name}
              </span>
              <span className="nav-count">{countOpenTasksForProject(p.id)}</span>
            </button>
          ))}
        </div>
        </div>

        <div className="sidebar-footer">
          <button type="button" className="new-list-btn" onClick={() => setNewProjectModal(true)}>
            <span>+</span> Nova lista
          </button>
          <button type="button" className="account-bar" onClick={() => void openSettingsModal()}>
            <span className="account-avatar" aria-hidden="true">
              {user.display_name.slice(0, 1).toUpperCase()}
            </span>
            <span className="account-info">
              <span className="account-name">{user.display_name}</span>
              <span className="account-sub">Configurações</span>
            </span>
            <span className="account-gear">
              <Icon name="settings" />
            </span>
          </button>
        </div>
      </aside>

      <main className="canvas">
        <svg className="backdrop-svg" viewBox="0 0 800 840" preserveAspectRatio="none" aria-hidden="true">
          <path d="M0 610 Q180 510 380 570 T800 520 L800 840 L0 840 Z" fill="var(--wave-1)" />
          <path d="M0 680 Q240 600 480 660 T800 630 L800 840 L0 840 Z" fill="var(--wave-2)" />
        </svg>

        <header className="canvas-header">
          <div className="header-title-wrap">
            <h1 className="header-title">{headerTitle}</h1>
            {headerSubtitle && <span className="header-date">{headerSubtitle}</span>}
          </div>
          <div className="header-actions">
            <button
              type="button"
              className="pill-btn"
              onClick={() => setQuickAddModalOpen(true)}
              title="Nova tarefa (q ou n)"
              aria-label="Nova tarefa"
            >
              <Icon name="plus" />
            </button>
            <button
              type="button"
              className="pill-btn"
              onClick={() => {
                setSearchQuery('');
                setSearchOpen(true);
              }}
              title="Buscar (⌘K)"
              aria-label="Buscar"
            >
              <Icon name="search" />
            </button>
            {currentProject && !currentProject.is_inbox && (
              <>
                <button
                  type="button"
                  className="pill-btn"
                  onClick={() => void openShareProjectModal(currentProject)}
                  title="Compartilhar lista"
                  aria-label="Compartilhar"
                >
                  <Icon name="share" />
                </button>
                {user && currentProject.owner_user_id === user.id && (
                  <button
                    type="button"
                    className="pill-btn"
                    onClick={() => setEditingProject({ ...currentProject })}
                    title="Editar lista"
                    aria-label="Editar lista"
                  >
                    <Icon name="edit" />
                  </button>
                )}
              </>
            )}
            <button
              type="button"
              className="pill-btn mobile-only-btn"
              onClick={() => void openSettingsModal()}
              title="Configurações"
              aria-label="Configurações"
            >
              <Icon name="settings" />
            </button>
          </div>
        </header>

        <div className="canvas-quick-add">
          {updateReady && (
            <div
              className="sync-warning-banner"
              style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 10 }}
            >
              <span>Nova versão do Feitin disponível.</span>
              <button
                type="button"
                className="seg-btn active"
                onClick={() => window.location.reload()}
              >
                Atualizar
              </button>
            </div>
          )}
          {incomingProjectInvites.map((invite) => (
            <div
              key={invite.id}
              className="sync-warning-banner"
              style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 10, flexWrap: 'wrap' }}
            >
              <span style={{ display: 'flex', alignItems: 'center', gap: 8, flexWrap: 'wrap' }}>
                <span
                  className="project-dot"
                  style={{ background: invite.project_color || '#8b5cf6', display: 'inline-block' }}
                />
                <span>
                  <strong>{invite.invited_by_name || invite.invited_by_email}</strong> quer compartilhar a lista{' '}
                  <strong>{invite.project_name}</strong> com você
                </span>
              </span>
              <div style={{ display: 'flex', gap: 6 }}>
                <button
                  type="button"
                  className="seg-btn active"
                  disabled={inviteActionBusyId === invite.id}
                  onClick={() => void handleAcceptProjectInvite(invite)}
                >
                  {inviteActionBusyId === invite.id ? 'Aceitando...' : 'Aceitar'}
                </button>
                <button
                  type="button"
                  className="seg-btn"
                  disabled={inviteActionBusyId === invite.id}
                  onClick={() => void handleDeclineProjectInvite(invite)}
                >
                  Recusar
                </button>
              </div>
            </div>
          ))}
          {showPushPrompt && (
            <div
              className="sync-warning-banner"
              style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 10, flexWrap: 'wrap' }}
            >
              <span role="status">{promptError ?? 'Ative as notificações neste navegador para receber lembretes das tarefas com horário.'}</span>
              <div style={{ display: 'flex', gap: 6 }}>
                <button
                  type="button"
                  className="seg-btn active"
                  disabled={pushBusy}
                  onClick={() => void handleEnablePush()}
                >
                  {pushBusy ? 'Ativando...' : promptError ? 'Tentar novamente' : 'Ativar agora'}
                </button>
                <button
                  type="button"
                  className="seg-btn"
                  onClick={() => {
                    setShowPushPrompt(false);
                    try {
                      localStorage.setItem(STORAGE_KEY_PUSH_DISMISSED, '1');
                    } catch {
                      // Ignore storage access errors
                    }
                  }}
                >
                  Agora não
                </button>
              </div>
            </div>
          )}
          {syncWarning && (
            <div className="error-banner" style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: 0 }}>
              <span>{syncWarning}</span>
              <button type="button" onClick={() => setSyncWarning(null)} style={{ fontWeight: 700, marginLeft: 12 }}>
                ✕
              </button>
            </div>
          )}

          <form className="quick-add-box" onSubmit={handleQuickAdd}>
            <div className="quick-add-row">
              <span className="qa-plus">+</span>
              <input
                ref={quickInputRef}
                type="text"
                value={quickTitle}
                onChange={(e) => {
                  const val = e.target.value;
                  setQuickTitle(val);
                  setQuickCaret(e.target.selectionStart ?? val.length);
                  setHashMenuDismissed(false);
                  setHashHighlightIdx(0);
                  if (!val.trim()) setQuickIgnore({});
                }}
                onClick={(e) => {
                  setQuickCaret(e.currentTarget.selectionStart ?? quickTitle.length);
                }}
                onKeyUp={(e) => {
                  if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp' && e.key !== 'Enter' && e.key !== 'Escape') {
                    setQuickCaret(e.currentTarget.selectionStart ?? quickTitle.length);
                  }
                }}
                onKeyDown={(e) => {
                  if (hashSuggestions.length === 0) return;
                  if (e.key === 'ArrowDown') {
                    e.preventDefault();
                    setHashHighlightIdx((i) => (i + 1) % hashSuggestions.length);
                  } else if (e.key === 'ArrowUp') {
                    e.preventDefault();
                    setHashHighlightIdx((i) => (i - 1 + hashSuggestions.length) % hashSuggestions.length);
                  } else if (e.key === 'Tab' || e.key === 'Enter') {
                    e.preventDefault();
                    const picked = hashSuggestions[Math.min(hashHighlightIdx, hashSuggestions.length - 1)];
                    if (picked) applyHashSuggestion(picked);
                  } else if (e.key === 'Escape') {
                    e.preventDefault();
                    setHashMenuDismissed(true);
                  }
                }}
                placeholder={`Adicionar em ${headerTitle}... (ex: Pagar luz todo dia 10 #Casa)`}
                aria-label="Adicionar tarefa"
                aria-expanded={hashSuggestions.length > 0}
                aria-autocomplete="list"
              />
              {quickTitle.trim() && (
                <button type="submit" className="qa-submit">
                  Adicionar
                </button>
              )}
            </div>

            {hashSuggestions.length > 0 && (
              <div className="hash-autocomplete" role="listbox" aria-label="Sugestões de listas e seções">
                {hashSuggestions.map((s, idx) => (
                  <button
                    key={s.key}
                    type="button"
                    role="option"
                    aria-selected={idx === hashHighlightIdx}
                    className={`hash-option ${idx === hashHighlightIdx ? 'active' : ''}`}
                    onMouseDown={(e) => {
                      e.preventDefault();
                      applyHashSuggestion(s);
                    }}
                  >
                    <span className="icon-dot" style={{ background: s.projectColor }} />
                    <span className="hash-option-label">
                      <strong>{s.projectName}</strong>
                      {s.sectionName && <span className="hash-option-sec"> / {s.sectionName}</span>}
                    </span>
                    {s.isShared && <span className="shared-badge">👥</span>}
                  </button>
                ))}
              </div>
            )}

            {quickTitle.trim() &&
              (parsedQuickAdd.dueDate ||
                parsedQuickAdd.recurrence ||
                parsedQuickAdd.projectName ||
                parsedQuickAdd.priority ||
                (parsedQuickAdd.labels && parsedQuickAdd.labels.length > 0)) && (
              <div className="qa-chips">
                {parsedQuickAdd.priority && (
                  <span className={`qa-chip prio-badge prio-${parsedQuickAdd.priority}`}>
                    P{parsedQuickAdd.priority}
                    <button
                      type="button"
                      onClick={() => setQuickIgnore((prev) => ({ ...prev, priority: true }))}
                      aria-label="Manter prioridade como texto"
                    >
                      ×
                    </button>
                  </span>
                )}
                {parsedQuickAdd.labels && parsedQuickAdd.labels.length > 0 && (
                  <span className="qa-chip">
                    {parsedQuickAdd.labels.map((l) => `@${l}`).join(' ')}
                    <button
                      type="button"
                      onClick={() => setQuickIgnore((prev) => ({ ...prev, labels: true }))}
                      aria-label="Manter etiquetas como texto"
                    >
                      ×
                    </button>
                  </span>
                )}
                {parsedQuickAdd.dueDate && (
                  <span className="qa-chip qa-chip-date">
                    📅 {formatDueLabel(parsedQuickAdd.dueDate, parsedQuickAdd.dueTime, today)}
                    <button
                      type="button"
                      className="qa-chip-dismiss"
                      aria-label="Ignorar data"
                      onClick={() => setQuickIgnore((prev) => ({ ...prev, date: true }))}
                    >
                      ×
                    </button>
                  </span>
                )}
                {parsedQuickAdd.recurrence && (
                  <span className="qa-chip qa-chip-rec">
                    ↻ {formatRecurrenceLabel(parsedQuickAdd.recurrence)}
                    <button
                      type="button"
                      className="qa-chip-dismiss"
                      aria-label="Ignorar recorrência"
                      onClick={() => setQuickIgnore((prev) => ({ ...prev, recurrence: true }))}
                    >
                      ×
                    </button>
                  </span>
                )}
                {parsedQuickAdd.projectName && (
                  <span className="qa-chip qa-chip-proj">
                    #{parsedQuickAdd.projectName}
                    {parsedQuickAdd.sectionName ? `/${parsedQuickAdd.sectionName}` : ''}
                    <button
                      type="button"
                      className="qa-chip-dismiss"
                      aria-label="Ignorar lista"
                      onClick={() => setQuickIgnore((prev) => ({ ...prev, project: true }))}
                    >
                      ×
                    </button>
                  </span>
                )}
              </div>
            )}
          </form>
        </div>

          <div className="canvas-scroll">
          {(() => {
            const visibleOpenTasks =
              activeView.kind === 'today'
                ? [...todaySplit.overdue, ...todaySplit.todayTasks]
                : activeView.kind === 'inbox'
                  ? inboxTasks
                  : activeView.kind === 'upcoming'
                    ? upcomingGroups.flatMap((g) => g.tasks)
                    : activeTasks(localState.tasks).filter(
                        (t) => t.project_id === activeView.projectId && !t.completed_at,
                      );
            if (!hasManualSort(visibleOpenTasks)) return null;
            return (
              <div style={{ display: 'flex', justifyContent: 'flex-end', margin: '-6px 0 -10px' }}>
                <button
                  type="button"
                  onClick={() => handleResetSortOrder(visibleOpenTasks)}
                  style={{
                    background: 'none',
                    border: 'none',
                    padding: '2px 4px',
                    color: 'var(--t3)',
                    fontSize: 12,
                    textDecoration: 'underline',
                    cursor: 'pointer',
                  }}
                >
                  Resetar ordenação
                </button>
              </div>
            );
          })()}
          {activeView.kind === 'today' && (
            <>
              {todaySplit.overdue.length > 0 && (
                <section>
                  <div className="section-head">
                    <span className="section-title overdue">Atrasadas · {todaySplit.overdue.length}</span>
                    <button type="button" className="reschedule-all" onClick={handleRescheduleOverdueToToday}>
                      Reagendar para hoje
                    </button>
                  </div>
                  <div className="card-stack">
                    {todaySplit.overdue.map((t) => renderTaskCard(t, todaySplit.overdue))}
                  </div>
                </section>
              )}

              <section>
                <div className="section-head">
                  <span className="section-title">Hoje · {todaySplit.todayTasks.length}</span>
                </div>
                {todaySplit.todayTasks.length === 0 ? (
                  <div className="empty-state">Tudo feitin por hoje!</div>
                ) : (
                  <div className="card-stack">
                    {todaySplit.todayTasks.map((t) => renderTaskCard(t, todaySplit.todayTasks))}
                  </div>
                )}
              </section>

              {todaySplit.completedToday.length > 0 && (
                <>
                  <button
                    type="button"
                    className="completed-pill"
                    onClick={() => setShowCompleted((v) => !v)}
                  >
                    ✓ {showCompleted ? 'Ocultar' : 'Mostrar'} {todaySplit.completedToday.length} concluídas hoje
                  </button>
                  {showCompleted && (
                    <div className="card-stack">
                      {todaySplit.completedToday.map((t) => renderTaskCard(t, todaySplit.completedToday))}
                    </div>
                  )}
                </>
              )}
            </>
          )}

          {activeView.kind === 'inbox' && (() => {
            const inboxCompleted = inboxProject
              ? sortTasks(
                  activeTasks(localState.tasks).filter((t) => t.project_id === inboxProject.id && Boolean(t.completed_at)),
                )
              : [];
            return (
              <>
                <section>
                  {inboxTasks.length === 0 ? (
                    <div className="empty-state">Caixa de Entrada limpa.</div>
                  ) : (
                    <div className="card-stack">{inboxTasks.map((t) => renderTaskCard(t, inboxTasks))}</div>
                  )}
                </section>
                {inboxCompleted.length > 0 && (
                  <>
                    <button type="button" className="completed-pill" onClick={() => setShowCompleted((v) => !v)}>
                      ✓ {showCompleted ? 'Ocultar' : 'Mostrar'} {inboxCompleted.length} concluídas
                    </button>
                    {showCompleted && (
                      <div className="card-stack">{inboxCompleted.map((t) => renderTaskCard(t, inboxCompleted))}</div>
                    )}
                  </>
                )}
              </>
            );
          })()}

          {activeView.kind === 'upcoming' && (
            <>
              {upcomingGroups.length === 0 ? (
                <div className="empty-state">Nenhuma tarefa agendada nos próximos dias.</div>
              ) : (
                upcomingGroups.map((group) => (
                  <section
                    key={group.date}
                    data-drop-day={group.date}
                    className={`drop-zone ${dropTarget?.kind === 'day' && dropTarget.date === group.date ? 'drag-over' : ''}`}
                  >
                    <div className="section-head">
                      <span className="section-title">{formatDueLabel(group.date, undefined, today)}</span>
                    </div>
                    <div className="card-stack">{group.tasks.map((t) => renderTaskCard(t, group.tasks))}</div>
                  </section>
                ))
              )}
            </>
          )}

          {activeView.kind === 'project' && currentProject && (() => {
            const projTasks = sortTasks(
              activeTasks(localState.tasks).filter((t) => t.project_id === currentProject.id && !t.completed_at),
            );
            const projCompleted = sortTasks(
              activeTasks(localState.tasks).filter((t) => t.project_id === currentProject.id && Boolean(t.completed_at)),
            );
            const sections = activeSectionsForProject(localState.sections, currentProject.id);
            const unsectioned = projTasks.filter((t) => !t.section_id);

            return (
              <>
                <section
                  data-drop-section="__none__"
                  data-drop-project-id={currentProject.id}
                  className={`drop-zone ${dropTarget?.kind === 'section' && dropTarget.projectId === currentProject.id && !dropTarget.sectionId ? 'drag-over' : ''}`}
                >
                  {unsectioned.length > 0 ? (
                    <div className="card-stack">{unsectioned.map((t) => renderTaskCard(t, unsectioned))}</div>
                  ) : (
                    activeDrag && sections.length > 0 && (
                      <div className="section-empty-drop">Solte aqui para remover da seção</div>
                    )
                  )}
                </section>
                {sections.map((sec) => {
                  const secTasks = projTasks.filter((t) => t.section_id === sec.id);
                  const isCollapsed = Boolean(collapsedSections[sec.id]);
                  return (
                    <section
                      key={sec.id}
                      data-drop-section={sec.id}
                      data-drop-project-id={currentProject.id}
                      className={`drop-zone ${dropTarget?.kind === 'section' && dropTarget.sectionId === sec.id ? 'drag-over' : ''}`}
                    >
                      <div className="section-head">
                        <button
                          type="button"
                          className="section-toggle"
                          onClick={() =>
                            setCollapsedSections((prev) => ({ ...prev, [sec.id]: !prev[sec.id] }))
                          }
                        >
                          <span className="section-chevron">{isCollapsed ? '▸' : '▾'}</span>
                          <span className="section-title">
                            {sec.name} · {secTasks.length}
                          </span>
                        </button>
                        <div className="section-actions">
                          <button
                            type="button"
                            className="section-mini-btn"
                            onClick={() => {
                              setCollapsedSections((prev) => ({ ...prev, [sec.id]: false }));
                              setInlineSecAddId(sec.id);
                              setInlineSecTitle('');
                            }}
                          >
                            <Icon name="plus" />
                            Tarefa
                          </button>
                          <button
                            type="button"
                            className="section-mini-btn danger"
                            onClick={() => handleDeleteSection(sec.id, sec.name)}
                            title="Excluir seção"
                            aria-label="Excluir seção"
                          >
                            <Icon name="close" />
                          </button>
                        </div>
                      </div>

                      {!isCollapsed && (
                        <>
                          {secTasks.length === 0 && inlineSecAddId !== sec.id ? (
                            <div className="section-empty-drop">Arraste tarefas para esta seção</div>
                          ) : (
                            <div className="card-stack">{secTasks.map((t) => renderTaskCard(t, secTasks))}</div>
                          )}

                          {inlineSecAddId === sec.id && (
                            <form
                              className="inline-sec-form"
                              onSubmit={(e) => {
                                e.preventDefault();
                                if (!inlineSecTitle.trim()) return;
                                createTaskFromQuickText(inlineSecTitle, sec.id);
                                setInlineSecTitle('');
                                setInlineSecAddId(null);
                              }}
                            >
                              <input
                                type="text"
                                autoFocus
                                value={inlineSecTitle}
                                onChange={(e) => setInlineSecTitle(e.target.value)}
                                placeholder={`Nova tarefa em ${sec.name}...`}
                              />
                              <button type="submit" className="qa-submit">
                                Salvar
                              </button>
                              <button
                                type="button"
                                className="btn-secondary"
                                onClick={() => setInlineSecAddId(null)}
                              >
                                Cancelar
                              </button>
                            </form>
                          )}
                        </>
                      )}
                    </section>
                  );
                })}
                {projTasks.length === 0 && sections.length === 0 && projCompleted.length === 0 && (
                  <div className="empty-state">Lista vazia. Adicione a primeira tarefa acima.</div>
                )}

                {projCompleted.length > 0 && (
                  <>
                    <button type="button" className="completed-pill" onClick={() => setShowCompleted((v) => !v)}>
                      ✓ {showCompleted ? 'Ocultar' : 'Mostrar'} {projCompleted.length} concluídas
                    </button>
                    {showCompleted && (
                      <div className="card-stack">{projCompleted.map((t) => renderTaskCard(t, projCompleted))}</div>
                    )}
                  </>
                )}

                <form
                  onSubmit={(e) => handleCreateSection(e, currentProject.id)}
                  style={{ display: 'flex', gap: 8, marginTop: 8 }}
                >
                  <input
                    type="text"
                    value={newSectionName}
                    onChange={(e) => setNewSectionName(e.target.value)}
                    placeholder="+ Nova seção (ex: Hortifrúti, Despensa)"
                    style={{
                      background: 'var(--bg-header)',
                      border: '1px solid rgba(255,255,255,0.18)',
                      borderRadius: 9,
                      padding: '8px 12px',
                      color: '#fff',
                      fontSize: 13,
                      flex: 1,
                    }}
                  />
                  {newSectionName.trim() && (
                    <button type="submit" className="qa-submit">
                      Criar seção
                    </button>
                  )}
                </form>
              </>
            );
          })()}
        </div>
      </main>

      {selectedTask && (
        <TaskDrawer
          task={selectedTask}
          projects={projects}
          sections={localState.sections}
          onClose={() => setSelectedTaskId(null)}
          onUpdate={(patch) => handleUpdateTask(selectedTask, patch)}
          onDelete={() => handleDeleteTask(selectedTask.id)}
          comments={commentsForTask(localState.comments, selectedTask.id)}
          currentUserId={user.id}
          onSaveComment={(body, commentId) => handleSaveComment(selectedTask.id, body, commentId)}
          onDeleteComment={handleDeleteComment}
          onCopyCode={(code) => void handleCopyTaskCode(code)}
        />
      )}

      {taskMenu && menuTask && (
        <TaskContextMenu
          key={`${taskMenu.taskId}:${taskMenu.position.x}:${taskMenu.position.y}`}
          task={menuTask}
          position={taskMenu.position}
          projects={projects}
          onClose={closeTaskMenu}
          onContextMenuOutside={openTaskMenuAt}
          onToggleComplete={() => handleToggleComplete(menuTask)}
          onOpenDetails={() => setSelectedTaskId(menuTask.id)}
          onReschedule={(dueDate) => handleDropTaskOnDay(menuTask.id, dueDate)}
          onClearDue={() => handleClearDue(menuTask)}
          onMove={(projectId) => handleDropTaskOnSidebar(menuTask.id, { kind: 'project', projectId })}
          onSetPriority={(priority) => handleSetPriority(menuTask, priority)}
          onDelete={() => handleDeleteTask(menuTask.id)}
        />
      )}

      <nav className="mobile-tabbar" aria-label="Navegação principal">
        <button
          type="button"
          className={`mobile-tab ${!mobileListsOpen && activeView.kind === 'today' ? 'active' : ''}`}
          onClick={() => {
            setMobileListsOpen(false);
            setActiveView({ kind: 'today' });
          }}
        >
          <Icon name="today" size={17} />
          Hoje
        </button>
        <button
          type="button"
          className={`mobile-tab ${!mobileListsOpen && activeView.kind === 'upcoming' ? 'active' : ''}`}
          onClick={() => {
            setMobileListsOpen(false);
            setActiveView({ kind: 'upcoming' });
          }}
        >
          <Icon name="calendar" size={17} />
          Em breve
        </button>
        <button
          type="button"
          className={`mobile-tab ${mobileListsOpen || activeView.kind === 'project' || activeView.kind === 'inbox' ? 'active' : ''}`}
          onClick={() => setMobileListsOpen((v) => !v)}
        >
          <Icon name="lists" size={17} />
          Listas
        </button>
      </nav>

      {newProjectModal && (
        <div className="modal-backdrop" onClick={() => setNewProjectModal(false)}>
          <div className="modal-card" onClick={(e) => e.stopPropagation()}>
            <h2>Nova lista</h2>
            <form onSubmit={handleCreateProject}>
              <div className="form-field">
                <label htmlFor="proj-name">Nome</label>
                <input
                  id="proj-name"
                  type="text"
                  required
                  autoFocus
                  value={newProjName}
                  onChange={(e) => setNewProjName(e.target.value)}
                  placeholder="Ex: Mercado, Casa, Trabalho"
                />
              </div>
              {canUseSharedLists && (
                <div className="form-field">
                  <label htmlFor="proj-vis">Visibilidade</label>
                  <select
                    id="proj-vis"
                    value={newProjVis}
                    onChange={(e) => setNewProjVis(e.target.value as ProjectVisibility)}
                  >
                    <option value="shared">Compartilhada (colaboradores)</option>
                    <option value="personal">Pessoal (só eu)</option>
                  </select>
                </div>
              )}
              <div className="form-field">
                <label>Cor</label>
                <div className="color-swatch-grid" role="radiogroup" aria-label="Cor da lista">
                  {PROJECT_COLORS.map((c) => (
                    <button
                      key={c.hex}
                      type="button"
                      role="radio"
                      aria-checked={newProjColor === c.hex}
                      className={`color-swatch-btn ${newProjColor === c.hex ? 'selected' : ''}`}
                      onClick={() => setNewProjColor(c.hex)}
                    >
                      <span className="color-swatch-dot" style={{ background: c.hex }} />
                      <span>{c.label}</span>
                    </button>
                  ))}
                </div>
              </div>
              <div className="modal-actions">
                <button type="button" className="btn-secondary" onClick={() => setNewProjectModal(false)}>
                  Cancelar
                </button>
                <button type="submit" className="btn-primary" style={{ width: 'auto', marginTop: 0 }}>
                  Criar lista
                </button>
              </div>
            </form>
          </div>
        </div>
      )}

      {activeDrag && (
        <div
          ref={overlayRef}
          className="drag-overlay-card"
          style={{ width: activeDrag.width }}
        >
          <span className="drag-handle" aria-hidden="true">
            ⋮⋮
          </span>
          <span className="checkbox" aria-hidden="true" />
          <div className="task-main">
            <div className="task-title">{activeDrag.task.title}</div>
            {activeDrag.task.due_date && (
              <div className="task-meta">
                <span>{formatDueLabel(activeDrag.task.due_date, activeDrag.task.due_time, today)}</span>
              </div>
            )}
          </div>
        </div>
      )}

      {toast && (
        <div className="undo-toast" role="status" aria-live="polite">
          <span>{toast.message}</span>
          {toast.onUndo && (
            <button
              type="button"
              className="undo-toast-btn"
              onClick={() => {
                const fn = toast.onUndo;
                setToast(null);
                fn?.();
              }}
            >
              Desfazer
            </button>
          )}
        </div>
      )}

      {shareProjectModal && (
        <div className="modal-backdrop" onClick={() => setShareProjectModal(null)}>
          <div className="modal-card" onClick={(e) => e.stopPropagation()}>
            <h2>Compartilhar "{shareProjectModal.name}"</h2>
            {shareError && <div className="auth-error">{shareError}</div>}
            {shareLoading && <p className="muted-copy">Carregando...</p>}
            {!shareLoading && shareDetails && (
              <>
                <div className="form-field">
                  <label>Dono da lista</label>
                  <div className="share-row">
                    <span>
                      <strong>{shareDetails.owner.display_name || shareDetails.owner.email}</strong>{' '}
                      <span className="muted-copy">({shareDetails.owner.email})</span>
                    </span>
                  </div>
                </div>

                {user && shareProjectModal.owner_user_id === user.id && (
                  <form onSubmit={handleShareProjectSubmit} style={{ marginBottom: 14 }}>
                    <div className="form-field">
                      <label htmlFor="share-project-email">Convidar por e-mail</label>
                      <div style={{ display: 'flex', gap: 8 }}>
                        <input
                          id="share-project-email"
                          type="email"
                          required
                          placeholder="pessoa@exemplo.com"
                          value={shareEmail}
                          onChange={(e) => setShareEmail(e.target.value)}
                          style={{ flex: 1 }}
                        />
                        <button
                          type="submit"
                          className="btn-primary"
                          style={{ width: 'auto', marginTop: 0 }}
                          disabled={shareSubmitting}
                        >
                          {shareSubmitting ? 'Enviando...' : 'Convidar'}
                        </button>
                      </div>
                    </div>
                  </form>
                )}

                {shareInviteUrl && (
                  <div className="form-field">
                    <label>Link de convite criado</label>
                    <p className="muted-copy" style={{ marginTop: 0 }}>
                      Este e-mail ainda não tem conta. Envie este link para a pessoa se cadastrar e entrar na lista
                      {shareRemainingQuota !== null && shareRemainingQuota >= 0
                        ? ` (${shareRemainingQuota} convite(s) restante(s)).`
                        : '.'}
                    </p>
                    <div style={{ display: 'flex', gap: 8 }}>
                      <input type="text" readOnly value={shareInviteUrl} style={{ flex: 1 }} />
                      <button
                        type="button"
                        className="btn-secondary"
                        onClick={() => {
                          void navigator.clipboard.writeText(shareInviteUrl);
                          showToast('Link copiado');
                        }}
                      >
                        Copiar
                      </button>
                    </div>
                  </div>
                )}

                <div className="form-field">
                  <label>Membros ({shareDetails.members.length})</label>
                  {shareDetails.members.length === 0 ? (
                    <p className="muted-copy" style={{ margin: '4px 0' }}>
                      Nenhum colaborador ainda.
                    </p>
                  ) : (
                    <div style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
                      {shareDetails.members.map((m) => (
                        <div
                          key={m.user_id}
                          style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 8 }}
                        >
                          <span>
                            {m.display_name || m.email}{' '}
                            <span className="muted-copy">({m.email})</span>
                          </span>
                          {user && shareProjectModal.owner_user_id === user.id && (
                            <button
                              type="button"
                              className="btn-secondary"
                              onClick={() => void handleRemoveProjectMember(shareProjectModal.id, m.user_id)}
                            >
                              Remover
                            </button>
                          )}
                        </div>
                      ))}
                    </div>
                  )}
                </div>

                {user && shareProjectModal.owner_user_id === user.id && shareDetails.pending_invites.length > 0 && (
                  <div className="form-field">
                    <label>Convites pendentes ({shareDetails.pending_invites.length})</label>
                    <div style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
                      {shareDetails.pending_invites.map((inv) => (
                        <div
                          key={inv.id}
                          style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 8 }}
                        >
                          <span>{inv.invitee_email}</span>
                          <button
                            type="button"
                            className="btn-secondary"
                            onClick={() => void handleRevokeProjectInvite(shareProjectModal.id, inv.id)}
                          >
                            Revogar
                          </button>
                        </div>
                      ))}
                    </div>
                  </div>
                )}
              </>
            )}
            <div className="modal-actions" style={{ justifyContent: 'space-between' }}>
              {user && shareProjectModal.owner_user_id !== user.id ? (
                <button
                  type="button"
                  className="danger-btn"
                  onClick={() => void handleRemoveProjectMember(shareProjectModal.id, user.id)}
                >
                  Sair da lista
                </button>
              ) : (
                <span />
              )}
              <button type="button" className="btn-secondary" onClick={() => setShareProjectModal(null)}>
                Fechar
              </button>
            </div>
          </div>
        </div>
      )}

      {editingProject && (
        <div className="modal-backdrop" onClick={() => setEditingProject(null)}>
          <div className="modal-card" onClick={(e) => e.stopPropagation()}>
            <h2>Editar lista</h2>
            <form onSubmit={handleSaveProjectEdit}>
              <div className="form-field">
                <label htmlFor="edit-proj-name">Nome</label>
                <input
                  id="edit-proj-name"
                  type="text"
                  required
                  autoFocus
                  value={editingProject.name}
                  onChange={(e) => setEditingProject({ ...editingProject, name: e.target.value })}
                />
              </div>
              <div className="form-field">
                <label htmlFor="edit-proj-vis">Visibilidade</label>
                <select
                  id="edit-proj-vis"
                  value={canUseSharedLists ? editingProject.visibility : 'personal'}
                  disabled={!canUseSharedLists}
                  onChange={(e) =>
                    setEditingProject({ ...editingProject, visibility: e.target.value as ProjectVisibility })
                  }
                >
                  {canUseSharedLists && <option value="shared">Compartilhada (colaboradores)</option>}
                  <option value="personal">Pessoal (só eu)</option>
                </select>
              </div>
              <div className="form-field">
                <label>Cor</label>
                <div className="color-swatch-grid" role="radiogroup" aria-label="Cor da lista">
                  {PROJECT_COLORS.map((c) => (
                    <button
                      key={c.hex}
                      type="button"
                      role="radio"
                      aria-checked={editingProject.color === c.hex}
                      className={`color-swatch-btn ${editingProject.color === c.hex ? 'selected' : ''}`}
                      onClick={() => setEditingProject({ ...editingProject, color: c.hex })}
                    >
                      <span className="color-swatch-dot" style={{ background: c.hex }} />
                      <span>{c.label}</span>
                    </button>
                  ))}
                </div>
              </div>
              <div className="modal-actions" style={{ justifyContent: 'space-between' }}>
                <button
                  type="button"
                  className="danger-btn"
                  onClick={() => handleDeleteProject(editingProject)}
                >
                  Excluir lista
                </button>
                <div style={{ display: 'flex', gap: 8 }}>
                  <button type="button" className="btn-secondary" onClick={() => setEditingProject(null)}>
                    Cancelar
                  </button>
                  <button type="submit" className="btn-primary" style={{ width: 'auto', marginTop: 0 }}>
                    Salvar
                  </button>
                </div>
              </div>
            </form>
          </div>
        </div>
      )}

      {quickAddModalOpen && (
        <QuickAddModal
          projects={projects}
          sections={localState.sections}
          defaultProjectId={
            activeView.kind === 'project'
              ? activeView.projectId
              : inboxProject?.id ?? projects[0]?.id ?? ''
          }
          defaultDueDate={activeView.kind === 'today' ? today : ''}
          onClose={() => setQuickAddModalOpen(false)}
          onCreate={createTaskFromModal}
        />
      )}

      {shortcutsOpen && (
        <div className="modal-backdrop" onClick={() => setShortcutsOpen(false)}>
          <div className="modal-card" onClick={(e) => e.stopPropagation()}>
            <h2>Atalhos de teclado</h2>
            <div className="admin-users-list" style={{ marginTop: 12 }}>
              {[
                ['q ou n', 'Abrir modal Nova tarefa'],
                ['⌘K ou /', 'Abrir Busca instantânea'],
                ['j / k', 'Navegar entre tarefas'],
                ['Enter ou e', 'Abrir detalhes da tarefa selecionada'],
                ['x', 'Concluir / reabrir tarefa selecionada'],
                ['g depois t', 'Ir para Hoje'],
                ['g depois i', 'Ir para Caixa de Entrada'],
                ['g depois u', 'Ir para Em breve'],
                ['?', 'Mostrar esta ajuda'],
                ['Esc', 'Fechar modal ou painel'],
              ].map(([k, desc]) => (
                <div key={k} className="admin-user-row">
                  <span style={{ fontSize: 13, color: 'var(--t1)' }}>{desc}</span>
                  <code style={{ fontSize: 12, color: 'var(--gold)' }}>{k}</code>
                </div>
              ))}
            </div>
            <div className="modal-actions">
              <button type="button" className="btn-primary" style={{ width: 'auto', marginTop: 0 }} onClick={() => setShortcutsOpen(false)}>
                Fechar
              </button>
            </div>
          </div>
        </div>
      )}

      {searchOpen && (() => {
        const results = searchLocalData(searchQuery, projects, localState.sections, localState.tasks);
        const flatActions: Array<() => void> = [
          ...results.projects.map((p) => () => {
            setActiveView({ kind: 'project', projectId: p.id });
            setMobileListsOpen(false);
            setSearchOpen(false);
          }),
          ...results.sections.map(({ project }) => () => {
            setActiveView({ kind: 'project', projectId: project.id });
            setMobileListsOpen(false);
            setSearchOpen(false);
          }),
          ...results.tasks.map(({ task, project }) => () => {
            if (project) {
              setActiveView(project.is_inbox ? { kind: 'inbox' } : { kind: 'project', projectId: project.id });
            }
            setMobileListsOpen(false);
            setSelectedTaskId(task.id);
            setSearchOpen(false);
          }),
        ];
        const totalHits = flatActions.length;
        const clampedIdx = totalHits > 0 ? Math.min(searchActiveIdx, totalHits - 1) : 0;
        let renderIdx = 0;

        return (
          <div className="modal-backdrop" onClick={() => setSearchOpen(false)}>
            <div className="modal-card search-modal" onClick={(e) => e.stopPropagation()}>
              <div className="search-header">
                <input
                  type="text"
                  autoFocus
                  placeholder="Buscar tarefas, listas, @etiqueta ou p1..p4..."
                  value={searchQuery}
                  onChange={(e) => {
                    setSearchQuery(e.target.value);
                    setSearchActiveIdx(0);
                  }}
                  onKeyDown={(e) => {
                    if (totalHits === 0) return;
                    if (e.key === 'ArrowDown') {
                      e.preventDefault();
                      setSearchActiveIdx((prev) => (prev + 1) % totalHits);
                    } else if (e.key === 'ArrowUp') {
                      e.preventDefault();
                      setSearchActiveIdx((prev) => (prev - 1 + totalHits) % totalHits);
                    } else if (e.key === 'Enter') {
                      e.preventDefault();
                      flatActions[clampedIdx]?.();
                    }
                  }}
                />
                <button type="button" className="btn-secondary" onClick={() => setSearchOpen(false)}>
                  Fechar
                </button>
              </div>
              {!searchQuery.trim() ? (
                <p className="search-hint">
                  Busca offline instantânea em tarefas abertas e concluídas, listas e seções. Use <code>↑</code>/<code>↓</code> e{' '}
                  <code>Enter</code> para abrir, ou filtre com <code>p1</code>–<code>p4</code> e <code>@etiqueta</code>.
                </p>
              ) : totalHits === 0 ? (
                <p className="search-hint">Nenhum resultado para &ldquo;{searchQuery.trim()}&rdquo;.</p>
              ) : (
                <div className="search-results">
                  {results.projects.length > 0 && (
                    <div className="search-group">
                      <div className="search-group-title">Listas</div>
                      {results.projects.map((p) => {
                        const idx = renderIdx++;
                        return (
                          <button
                            key={p.id}
                            type="button"
                            className={`search-result-row ${idx === clampedIdx ? 'active' : ''}`}
                            onMouseEnter={() => setSearchActiveIdx(idx)}
                            onClick={flatActions[idx]}
                          >
                            <span className="icon-dot" style={{ background: p.color || 'var(--purple)' }} />
                            <span>{p.name}</span>
                          </button>
                        );
                      })}
                    </div>
                  )}
                  {results.sections.length > 0 && (
                    <div className="search-group">
                      <div className="search-group-title">Seções</div>
                      {results.sections.map(({ section, project }) => {
                        const idx = renderIdx++;
                        return (
                          <button
                            key={section.id}
                            type="button"
                            className={`search-result-row ${idx === clampedIdx ? 'active' : ''}`}
                            onMouseEnter={() => setSearchActiveIdx(idx)}
                            onClick={flatActions[idx]}
                          >
                            <span>{section.name}</span>
                            <span className="search-result-sub">{project.name}</span>
                          </button>
                        );
                      })}
                    </div>
                  )}
                  {results.tasks.length > 0 && (
                    <div className="search-group">
                      <div className="search-group-title">Tarefas ({results.tasks.length})</div>
                      {results.tasks.map(({ task, project }) => {
                        const idx = renderIdx++;
                        return (
                          <button
                            key={task.id}
                            type="button"
                            className={`search-result-row ${idx === clampedIdx ? 'active' : ''} ${task.completed_at ? 'completed' : ''}`}
                            onMouseEnter={() => setSearchActiveIdx(idx)}
                            onClick={flatActions[idx]}
                          >
                            <span className="search-result-main">
                              {task.priority && task.priority < 4 && (
                                <span className={`prio-badge prio-${task.priority}`}>P{task.priority}</span>
                              )}
                              <span>{task.title}</span>
                            </span>
                            <span className="search-result-sub">
                              {task.completed_at ? 'Concluída' : project?.name ?? ''}
                            </span>
                          </button>
                        );
                      })}
                    </div>
                  )}
                </div>
              )}
            </div>
          </div>
        );
      })()}

      {settingsOpen && (() => {
        const support = getPushSupportInfo();
        const tabs: Array<{ id: 'general' | 'security' | 'data' | 'admin'; label: string }> = [
          { id: 'general', label: 'Geral' },
          { id: 'security', label: 'Segurança' },
          { id: 'data', label: 'Dados' },
          ...(user.role === 'admin' ? [{ id: 'admin' as const, label: 'Admin' }] : []),
        ];
        return (
          <div className="modal-backdrop" onClick={() => setSettingsOpen(false)}>
            <div className="modal-card settings-modal" onClick={(e) => e.stopPropagation()}>
              <div className="settings-modal-head">
                <h2>Configurações</h2>
                <button type="button" className="btn-secondary" onClick={() => setSettingsOpen(false)}>
                  Fechar
                </button>
              </div>

              <div className="settings-tabs" role="tablist" aria-label="Seções de configurações">
                {tabs.map((t) => (
                  <button
                    key={t.id}
                    type="button"
                    role="tab"
                    aria-selected={settingsTab === t.id}
                    className={`settings-tab-btn ${settingsTab === t.id ? 'active' : ''}`}
                    onClick={() => setSettingsTab(t.id)}
                  >
                    {t.label}
                  </button>
                ))}
              </div>

              {settingsTab === 'general' && (
              <>
              <div className="settings-section">
                <div className="settings-heading">Aparência & Som</div>
                <div className="settings-row">
                  <span>Tema</span>
                  <div className="segmented">
                    {(['dark', 'light', 'system'] as ThemePreference[]).map((pref) => (
                      <button
                        key={pref}
                        type="button"
                        className={`seg-btn ${themePref === pref ? 'active' : ''}`}
                        onClick={() => setThemePref(pref)}
                      >
                        {pref === 'dark' ? 'Lavanda' : pref === 'light' ? 'Ametista' : 'Sistema'}
                      </button>
                    ))}
                  </div>
                </div>
                <div className="settings-row">
                  <span>Som ao concluir tarefa</span>
                  <button
                    type="button"
                    className={`seg-btn ${soundEnabled ? 'active' : ''}`}
                    onClick={() => setSoundEnabled((v) => !v)}
                  >
                    {soundEnabled ? 'Ligado' : 'Mudo'}
                  </button>
                </div>
              </div>

              <div className="settings-section">
                <div className="settings-heading">Notificações Web Push</div>
                {support.needsIOSInstall ? (
                  <p className="auth-sub" style={{ marginBottom: 0 }}>
                    No iPhone, abra o Feitin no Safari, toque em <strong>Compartilhar → Adicionar à Tela de Início</strong> e abra pelo ícone instalado para ativar notificações.
                  </p>
                ) : !support.supported ? (
                  <p className="auth-sub" style={{ marginBottom: 0 }}>
                    Este navegador não suporta Web Push (requer HTTPS ou localhost).
                  </p>
                ) : !pushVapidEnabled ? (
                  <p className="auth-sub" style={{ marginBottom: 0 }}>
                    Chaves VAPID não configuradas no servidor. Gere com <code>feitin gen-vapid</code> e adicione ao <code>.env</code>.
                  </p>
                ) : (
                  <div className="settings-row">
                    <span>Status: <strong>{pushSubscribed ? 'Ativado' : 'Desativado'}</strong></span>
                    <div style={{ display: 'flex', gap: 6 }}>
                      {!pushSubscribed ? (
                        <button
                          type="button"
                          className="seg-btn active"
                          disabled={pushBusy}
                          onClick={() => void handleEnablePush()}
                        >
                          Ativar
                        </button>
                      ) : (
                        <>
                          <button
                            type="button"
                            className="seg-btn active"
                            disabled={pushBusy}
                            onClick={() => void handleSendTestPush()}
                          >
                            Testar
                          </button>
                          <button
                            type="button"
                            className="seg-btn"
                            disabled={pushBusy}
                            onClick={() => void handleDisablePush()}
                          >
                            Desativar
                          </button>
                        </>
                      )}
                    </div>
                  </div>
                )}
                <div
                  style={{
                    marginTop: 12,
                    paddingTop: 10,
                    borderTop: '1px solid var(--border)',
                    display: 'flex',
                    alignItems: 'center',
                    justifyContent: 'space-between',
                    gap: 8,
                    flexWrap: 'wrap',
                  }}
                >
                  <label style={{ display: 'inline-flex', alignItems: 'center', gap: 8, fontSize: 13, color: 'var(--t1)', cursor: 'pointer' }}>
                    <input
                      type="checkbox"
                      checked={dailyDigestEnabled}
                      onChange={(e) => void handleSaveDailyDigest(e.target.checked, dailyDigestTime)}
                    />
                    <span>Resumo diário (&ldquo;X tarefas para hoje&rdquo;)</span>
                  </label>
                  <input
                    type="time"
                    aria-label="Horário do resumo diário"
                    value={dailyDigestTime}
                    disabled={!dailyDigestEnabled}
                    onChange={(e) => void handleSaveDailyDigest(dailyDigestEnabled, e.target.value)}
                    style={{
                      background: 'var(--bg-input)',
                      border: '1px solid var(--border)',
                      borderRadius: 8,
                      padding: '4px 8px',
                      color: 'var(--t1)',
                      opacity: dailyDigestEnabled ? 1 : 0.5,
                    }}
                  />
                </div>
                {pushFeedback && <p className="auth-sub" style={{ marginTop: 8, marginBottom: 0, color: 'var(--cyan)' }}>{pushFeedback}</p>}
              </div>
              </>
              )}

              {settingsTab === 'security' && (
              <>
              {isPasskeySupported() && (
                <div className="settings-section">
                  <div className="settings-heading">Passkeys (Face ID / Touch ID / 1Password)</div>
                  <p className="auth-sub" style={{ fontSize: 12, marginBottom: 8 }}>
                    Passkeys transferíveis (sem lock-in): salve no 1Password, Bitwarden, iCloud Keychain ou chave física.
                  </p>
                  <form
                    onSubmit={(e) => void handleRegisterPasskey(e)}
                    style={{ display: 'flex', gap: 6, marginBottom: passkeys.length > 0 ? 8 : 0 }}
                  >
                    <input
                      type="text"
                      placeholder="Ex: 1Password, iPhone..."
                      value={newPasskeyName}
                      onChange={(e) => setNewPasskeyName(e.target.value)}
                      style={{
                        flex: 1,
                        background: 'var(--bg-input)',
                        border: '1px solid var(--border)',
                        borderRadius: 8,
                        padding: '7px 10px',
                        color: 'var(--t1)',
                        fontSize: 13,
                      }}
                    />
                    <button type="submit" className="seg-btn active" disabled={passkeyBusy}>
                      {passkeyBusy ? '...' : 'Adicionar'}
                    </button>
                  </form>
                  {passkeys.length > 0 && (
                    <div className="admin-users-list">
                      {passkeys.map((pk) => (
                        <div key={pk.id} className="admin-user-row">
                          <div className="admin-user-info">
                            <span className="admin-user-name">{pk.name}</span>
                            <span className="admin-user-email">
                              {pk.last_used_at ? `Último uso: ${pk.last_used_at.slice(0, 10)}` : 'Nunca usada'}
                            </span>
                          </div>
                          <button
                            type="button"
                            className="seg-btn danger-outline"
                            onClick={() => void handleDeletePasskey(pk)}
                          >
                            Remover
                          </button>
                        </div>
                      ))}
                    </div>
                  )}
                </div>
              )}

              <div className="settings-section">
                <div className="settings-heading">Tokens de API (CLI / MCP)</div>
                <MCPSetupPrompt />
                <form
                  onSubmit={(e) => void handleCreateAPIToken(e)}
                  style={{ display: 'flex', gap: 6, marginBottom: apiTokens.length > 0 ? 8 : 0 }}
                >
                  <input
                    type="text"
                    placeholder="Ex: MacBook CLI, OMP MCP..."
                    value={newTokenName}
                    onChange={(e) => setNewTokenName(e.target.value)}
                    style={{
                      flex: 1,
                      background: 'var(--bg-input)',
                      border: '1px solid var(--border)',
                      borderRadius: 8,
                      padding: '7px 10px',
                      color: 'var(--t1)',
                      fontSize: 13,
                    }}
                  />
                  <button type="submit" className="seg-btn active" disabled={!newTokenName.trim()}>
                    Gerar
                  </button>
                </form>
                {apiTokens.length > 0 && (
                  <div className="admin-users-list">
                    {apiTokens.map((tok) => (
                      <div key={tok.id} className="admin-user-row">
                        <div className="admin-user-info">
                          <span className="admin-user-name">{tok.name}</span>
                          <span className="admin-user-email">
                            {tok.last_used_at ? `Último uso: ${tok.last_used_at.slice(0, 10)}` : 'Nunca usado'}
                          </span>
                        </div>
                        <button
                          type="button"
                          className="seg-btn danger-outline"
                          onClick={() => void handleRevokeAPIToken(tok)}
                        >
                          Revogar
                        </button>
                      </div>
                    ))}
                  </div>
                )}
              </div>

              <div className="settings-section">
                <div className="settings-heading">Sessão</div>
                <div className="settings-actions">
                  <button
                    type="button"
                    className="btn-secondary"
                    onClick={() => {
                      setSettingsOpen(false);
                      void handleLogout();
                    }}
                  >
                    Sair da conta ({user.email})
                  </button>
                </div>
              </div>
              </>
              )}

              {settingsTab === 'data' && (
              <>
              <div className="settings-section">
                <div className="settings-heading">Backup & Importação</div>
                <div className="settings-actions">
                  <a
                    href="/api/v1/account/export"
                    download
                    className="btn-secondary"
                    style={{ textAlign: 'center', textDecoration: 'none' }}
                  >
                    Exportar meus dados (.json)
                  </a>
                  <label
                    className="btn-secondary"
                    style={{ textAlign: 'center', cursor: backupBusy ? 'wait' : 'pointer', display: 'block' }}
                  >
                    {backupBusy ? 'Restaurando...' : 'Restaurar de backup (.json)'}
                    <input
                      type="file"
                      accept=".json,application/json"
                      disabled={backupBusy}
                      style={{ display: 'none' }}
                      onChange={(e) => {
                        const f = e.target.files?.[0] ?? null;
                        e.target.value = '';
                        void handleRestoreJSONBackup(f);
                      }}
                    />
                  </label>
                  <button
                    type="button"
                    className="btn-secondary"
                    onClick={() => {
                      setSettingsOpen(false);
                      setImportPreview([]);
                      setImportError(null);
                      setImportModalOpen(true);
                    }}
                  >
                    Importar do Todoist (Backup .zip ou .csv)
                  </button>
                  <button
                    type="button"
                    className="btn-secondary"
                    onClick={() => void handleForceResync()}
                  >
                    Ressincronizar do servidor (limpar cache local)
                  </button>
                </div>
              </div>

              <div className="settings-section">
                <div className="settings-heading">Zona de perigo</div>
                <div className="settings-actions">
                  <button
                    type="button"
                    className="btn-secondary danger-outline"
                    disabled={clearingAccount}
                    onClick={() => void handleClearAccountData()}
                  >
                    {clearingAccount ? 'Limpando...' : 'Limpar minha conta (apagar listas e tarefas)'}
                  </button>
                </div>
              </div>
              </>
              )}

              {settingsTab === 'admin' && user.role === 'admin' && (
              <>
              <div className="settings-section">
                <div className="settings-heading">Convites</div>
                <div className="settings-actions">
                  <button
                    type="button"
                    className="btn-secondary"
                    onClick={() => {
                      setSettingsOpen(false);
                      void handleCreateInvite('isolated');
                    }}
                  >
                    Gerar link de convite (nova conta)
                  </button>
                </div>
              </div>

              <div className="settings-section">
                <div className="settings-heading">Usuários</div>
                {adminUsersBusy ? (
                  <p className="auth-sub" style={{ marginBottom: 0 }}>Carregando usuários...</p>
                ) : (
                  <div className="admin-users-list">
                    {adminUsers.map((u) => (
                      <div key={u.id} className="admin-user-row">
                        <div className="admin-user-info">
                          <span className="admin-user-name">
                            {u.display_name}{' '}
                            <span className="admin-user-badge">
                              {u.role === 'admin'
                                ? 'Admin'
                                : u.scope === 'isolated'
                                  ? 'Independente'
                                  : 'Colaborador'}
                            </span>
                          </span>
                          <span className="admin-user-email">{u.email}</span>
                        </div>
                        {u.id !== user.id && (
                          <div className="admin-user-actions">
                            <button
                              type="button"
                              className="seg-btn"
                              onClick={() => void handleAdminResetPassword(u)}
                            >
                              Resetar senha
                            </button>
                            <button
                              type="button"
                              className="seg-btn danger-outline"
                              onClick={() => void handleAdminDeleteUser(u)}
                            >
                              Excluir
                            </button>
                          </div>
                        )}
                      </div>
                    ))}
                  </div>
                )}
              </div>

              <div className="settings-section">
                <div className="settings-heading">Servidor & Backup SQLite</div>
                <div className="settings-actions">
                  <button
                    type="button"
                    className="btn-secondary"
                    disabled={backupBusy}
                    onClick={() => void handleCreateAdminBackup()}
                  >
                    Criar backup SQLite agora
                    {adminBackups[0]
                      ? ` (último: ${adminBackups[0].created_at.slice(0, 10)}, ${Math.max(1, Math.round(adminBackups[0].size_bytes / 1024))} KB)`
                      : ''}
                  </button>
                  <a
                    href="/api/v1/admin/backups/download"
                    download
                    className="btn-secondary"
                    style={{ textAlign: 'center', textDecoration: 'none' }}
                  >
                    Baixar snapshot SQLite (.db)
                  </a>
                </div>
                {versionInfo && (
                  <p className="auth-sub" style={{ marginTop: 10, marginBottom: 0, fontSize: 12 }}>
                    Servidor: <strong>{versionInfo.current}</strong>
                    {versionInfo.update_available && versionInfo.latest && (
                      <>
                        {' · '}
                        <a
                          href={versionInfo.release_url || 'https://github.com/squiter/feitin/releases'}
                          target="_blank"
                          rel="noreferrer"
                          style={{ color: 'var(--gold)', fontWeight: 600 }}
                        >
                          Nova versão {versionInfo.latest} disponível →
                        </a>
                      </>
                    )}
                  </p>
                )}
              </div>
              </>
              )}

            </div>
          </div>
        );
      })()}

      {importModalOpen && (
        <div className="modal-backdrop" onClick={() => setImportModalOpen(false)}>
          <div className="modal-card settings-modal" onClick={(e) => e.stopPropagation()}>
            <h2>Importar do Todoist (.zip ou .csv)</h2>
            <p className="auth-sub">
              No Todoist: <strong>Configurações → Backups → Baixar backup mais recente (.zip)</strong> para importar todas as listas de uma vez (ou selecione arquivos <code>.csv</code> individuais).
            </p>
            <p className="auth-sub" style={{ fontSize: 12, marginTop: -6 }}>
              Nota sobre o CSV do Todoist: tarefas recorrentes anuais salvas apenas como <code>every year</code> não incluem o dia/mês original no arquivo de backup oficial do Todoist — o Feitin mantém a recorrência e o horário, e você só ajusta a data depois.
            </p>
            {importError && <div className="error-banner">{importError}</div>}
            <div className="form-field">
              <label htmlFor="todoist-csv-files">Arquivo de backup (.zip) ou projetos (.csv)</label>
              <input
                id="todoist-csv-files"
                type="file"
                accept=".zip,.csv,application/zip,text/csv"
                multiple
                onChange={(e) => void handleSelectTodoistFiles(e.target.files)}
              />
            </div>
            {importPreview.some((p) => p.selected && p.tasks.some((t) => t.missingAnchorDate)) && (
              <p className="auth-sub" style={{ color: 'var(--orange)', marginBottom: 8 }}>
                Aviso:{' '}
                {importPreview
                  .filter((p) => p.selected)
                  .reduce((acc, p) => acc + p.tasks.filter((t) => t.missingAnchorDate).length, 0)}{' '}
                tarefa(s) recorrente(s) anual(is) vieram só como &ldquo;every year&rdquo; no CSV do Todoist (o backup CSV do Todoist não exporta o dia/mês original) — ajuste a data delas após importar.
              </p>
            )}
            {importPreview.length > 0 && (
              <div className="import-preview-list">
                {importPreview.map((p) => (
                  <div key={p.key} className="import-preview-row">
                    <label className="import-preview-check">
                      <input
                        type="checkbox"
                        checked={p.selected}
                        onChange={(e) =>
                          setImportPreview((prev) =>
                            prev.map((item) => (item.key === p.key ? { ...item, selected: e.target.checked } : item)),
                          )
                        }
                      />
                      <span>
                        <strong>{p.name}</strong>
                        <span className="import-preview-meta">
                          {' '}
                          · {p.tasks.length} tarefa(s){p.sections.length > 0 ? `, ${p.sections.length} seção(ões)` : ''}
                        </span>
                      </span>
                    </label>
                    {p.isInbox ? (
                      <span className="import-inbox-tag">→ Caixa de Entrada</span>
                    ) : (
                      <select
                        className="import-vis-select"
                        aria-label={`Visibilidade de ${p.name}`}
                        value={p.visibility}
                        onChange={(e) =>
                          setImportPreview((prev) =>
                            prev.map((item) =>
                              item.key === p.key
                                ? { ...item, visibility: e.target.value as ProjectVisibility }
                                : item,
                            ),
                          )
                        }
                      >
                        <option value="personal">Pessoal</option>
                        {canUseSharedLists && <option value="shared">Compart.</option>}
                      </select>
                    )}
                  </div>
                ))}
              </div>
            )}
            <div className="modal-actions">
              <button type="button" className="btn-secondary" onClick={() => setImportModalOpen(false)}>
                Cancelar
              </button>
              <button
                type="button"
                className="btn-primary"
                style={{ width: 'auto', marginTop: 0 }}
                disabled={importPreview.filter((p) => p.selected).length === 0}
                onClick={handleConfirmTodoistImport}
              >
                Importar ({importPreview.filter((p) => p.selected).reduce((acc, p) => acc + p.tasks.length, 0)})
              </button>
            </div>
          </div>
        </div>
      )}

      {createdTokenModal && (
        <div className="modal-backdrop" onClick={() => setCreatedTokenModal(null)}>
          <div className="modal-card" onClick={(e) => e.stopPropagation()}>
            <h2>Token de API gerado</h2>
            <p className="auth-sub">
              Copie o token <strong>{createdTokenModal.name}</strong> agora — ele <strong>não será exibido novamente</strong>:
            </p>
            <div className="invite-box">{createdTokenModal.rawToken}</div>
            <div className="modal-actions">
              <button
                type="button"
                className="btn-secondary"
                onClick={() => void navigator.clipboard?.writeText(createdTokenModal.rawToken)}
              >
                Copiar token
              </button>
              <button
                type="button"
                className="btn-primary"
                style={{ width: 'auto', marginTop: 0 }}
                onClick={() => setCreatedTokenModal(null)}
              >
                Fechar
              </button>
            </div>
          </div>
        </div>
      )}

      {resetLinkModal && (
        <div className="modal-backdrop" onClick={() => setResetLinkModal(null)}>
          <div className="modal-card" onClick={(e) => e.stopPropagation()}>
            <h2>Link para redefinir senha</h2>
            <p className="auth-sub">
              Envie este link de uso único (válido por 24h) para <strong>{resetLinkModal.email}</strong> definir uma nova senha:
            </p>
            <div className="invite-box">
              {`${window.location.origin}/?reset=${encodeURIComponent(resetLinkModal.token)}`}
            </div>
            <div className="modal-actions">
              <button
                type="button"
                className="btn-secondary"
                onClick={() =>
                  void navigator.clipboard?.writeText(
                    `${window.location.origin}/?reset=${encodeURIComponent(resetLinkModal.token)}`,
                  )
                }
              >
                Copiar link
              </button>
              <button
                type="button"
                className="btn-primary"
                style={{ width: 'auto', marginTop: 0 }}
                onClick={() => setResetLinkModal(null)}
              >
                Fechar
              </button>
            </div>
          </div>
        </div>
      )}

      {inviteModal && (
        <div className="modal-backdrop" onClick={() => setInviteModal(null)}>
          <div className="modal-card" onClick={(e) => e.stopPropagation()}>
            <h2>
              {inviteModal.scope === 'isolated'
                ? 'Convite — Novo usuário (independente)'
                : 'Convite — Colaborador'}
            </h2>
            <p className="auth-sub">
              {inviteModal.scope === 'isolated'
                ? 'Esta pessoa terá uma conta 100% isolada neste servidor e NÃO verá nenhuma das suas listas ou tarefas (nem as compartilhadas).'
                : 'Esta pessoa entrará como colaboradora e verá todas as suas listas marcadas como Compartilhadas.'}
            </p>
            <div className="invite-box">
              {`${window.location.origin}/?invite=${encodeURIComponent(inviteModal.token)}`}
            </div>
            <div className="modal-actions">
              <button
                type="button"
                className="btn-secondary"
                onClick={() =>
                  void navigator.clipboard?.writeText(
                    `${window.location.origin}/?invite=${encodeURIComponent(inviteModal.token)}`,
                  )
                }
              >
                Copiar link
              </button>
              <button
                type="button"
                className="btn-primary"
                style={{ width: 'auto', marginTop: 0 }}
                onClick={() => setInviteModal(null)}
              >
                Fechar
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
