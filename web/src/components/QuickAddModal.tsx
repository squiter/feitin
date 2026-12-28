import { FormEvent, useEffect, useMemo, useRef, useState } from 'react';
import {
  findActiveHashTrigger,
  getHashSuggestions,
  parseQuickAdd,
  type HashSuggestion,
  type QuickAddIgnore,
} from '../domain/quickAdd';
import type {
  Project,
  RecurrenceMode,
  RecurrenceRule,
  RecurrenceUnit,
  Section,
  TaskPriority,
} from '../domain/types';
import { addDaysISO, formatDueLabel, formatRecurrenceLabel, nextSaturdayISO, todayISO } from '../domain/views';
import { DatePicker } from './DatePicker';

export interface QuickAddModalPayload {
  title: string;
  description?: string;
  project_id?: string;
  section_id?: string;
  priority: TaskPriority;
  labels: string[];
  due_date?: string;
  due_time?: string;
  deadline_date?: string;
  recurrence?: RecurrenceRule;
}

export interface QuickAddModalDraft {
  rawTitle: string;
  description: string;
  projectId: string;
  projectEdited: boolean;
  sectionId: string;
  sectionEdited: boolean;
  priority: TaskPriority;
  priorityEdited: boolean;
  labels: string[];
  dueDate: string;
  dueEdited: boolean;
  dueTime: string;
  deadlineDate: string;
  recurrence?: RecurrenceRule;
  recurrenceEdited: boolean;
  ignore: QuickAddIgnore;
}

export function buildQuickAddModalPayload(
  draft: QuickAddModalDraft,
  projects: Project[],
  sections: Section[],
  now: Date = new Date(),
): QuickAddModalPayload | null {
  const parsed = parseQuickAdd(draft.rawTitle, projects, now, sections, draft.ignore);
  const title = parsed.title.trim();
  if (!title) return null;

  const projectId = draft.projectEdited
    ? draft.projectId || undefined
    : parsed.projectId ?? (draft.projectId || undefined);

  const rawSectionId = draft.sectionEdited
    ? draft.sectionId || undefined
    : parsed.sectionId ??
      (parsed.projectId && parsed.projectId !== draft.projectId ? undefined : draft.sectionId || undefined);

  const sectionId =
    rawSectionId && sections.some((s) => !s.deleted_at && s.id === rawSectionId && s.project_id === projectId)
      ? rawSectionId
      : undefined;

  const recurrence = draft.recurrenceEdited ? draft.recurrence : parsed.recurrence ?? draft.recurrence;
  const dueDate = draft.dueEdited
    ? draft.dueDate || undefined
    : parsed.dueDate ?? (draft.dueDate || undefined);
  const finalDueDate = dueDate ?? (recurrence ? todayISO(now) : undefined);
  const finalDueTime = finalDueDate ? (draft.dueTime || parsed.dueTime || undefined) : undefined;
  const priority: TaskPriority = draft.priorityEdited
    ? draft.priority
    : parsed.priority ?? draft.priority;

  const mergedLabels: string[] = [];
  for (const tag of [...draft.labels, ...(parsed.labels ?? [])]) {
    if (tag && !mergedLabels.includes(tag) && mergedLabels.length < 10) {
      mergedLabels.push(tag);
    }
  }

  const description = draft.description.trim() || undefined;
  const deadlineDate = draft.deadlineDate || undefined;

  return {
    title,
    ...(description ? { description } : {}),
    ...(projectId ? { project_id: projectId } : {}),
    ...(sectionId ? { section_id: sectionId } : {}),
    priority,
    labels: mergedLabels,
    ...(finalDueDate ? { due_date: finalDueDate } : {}),
    ...(finalDueTime ? { due_time: finalDueTime } : {}),
    ...(deadlineDate ? { deadline_date: deadlineDate } : {}),
    ...(recurrence ? { recurrence } : {}),
  };
}

interface QuickAddModalProps {
  projects: Project[];
  sections: Section[];
  defaultProjectId: string;
  defaultDueDate?: string;
  onClose: () => void;
  onCreate: (payload: QuickAddModalPayload) => void;
}

export function QuickAddModal({
  projects,
  sections,
  defaultProjectId,
  defaultDueDate = '',
  onClose,
  onCreate,
}: QuickAddModalProps) {
  const today = todayISO();
  const titleInputRef = useRef<HTMLInputElement | null>(null);

  const [rawTitle, setRawTitle] = useState('');
  const [titleCaret, setTitleCaret] = useState(0);
  const [hashDismissed, setHashDismissed] = useState(false);
  const [hashIdx, setHashIdx] = useState(0);
  const [ignore, setIgnore] = useState<QuickAddIgnore>({});

  const [description, setDescription] = useState('');
  const [projectId, setProjectId] = useState(defaultProjectId);
  const [projectEdited, setProjectEdited] = useState(false);
  const [sectionId, setSectionId] = useState('');
  const [sectionEdited, setSectionEdited] = useState(false);
  const [priority, setPriority] = useState<TaskPriority>(4);
  const [priorityEdited, setPriorityEdited] = useState(false);
  const [labels, setLabels] = useState<string[]>([]);
  const [newLabel, setNewLabel] = useState('');
  const [dueDate, setDueDate] = useState(defaultDueDate);
  const [dueEdited, setDueEdited] = useState(false);
  const [dueTime, setDueTime] = useState('');
  const [deadlineDate, setDeadlineDate] = useState('');
  const [recurrence, setRecurrence] = useState<RecurrenceRule | undefined>(undefined);
  const [recurrenceEdited, setRecurrenceEdited] = useState(false);

  useEffect(() => {
    titleInputRef.current?.focus();
  }, []);

  const parsed = useMemo(
    () => parseQuickAdd(rawTitle, projects, new Date(), sections, ignore),
    [rawTitle, projects, sections, ignore],
  );

  const activeHashTrigger = useMemo(
    () => (hashDismissed ? null : findActiveHashTrigger(rawTitle, titleCaret)),
    [rawTitle, titleCaret, hashDismissed],
  );

  const hashSuggestions = useMemo(
    () => (activeHashTrigger ? getHashSuggestions(activeHashTrigger.query, projects, sections) : []),
    [activeHashTrigger, projects, sections],
  );

  const effectiveProjectId = projectEdited ? projectId : parsed.projectId ?? projectId;
  const projectSections = useMemo(
    () => sections.filter((s) => !s.deleted_at && s.project_id === effectiveProjectId),
    [sections, effectiveProjectId],
  );
  const effectiveDueDate = dueEdited ? dueDate : parsed.dueDate ?? dueDate;
  const effectivePriority: TaskPriority = priorityEdited ? priority : parsed.priority ?? priority;
  const effectiveRecurrence = recurrenceEdited ? recurrence : parsed.recurrence ?? recurrence;

  function applyHashSuggestion(s: HashSuggestion) {
    if (!activeHashTrigger) return;
    const before = rawTitle.slice(0, activeHashTrigger.start);
    const after = rawTitle.slice(activeHashTrigger.end).replace(/^\s*/, '');
    const inserted = `${s.insertText} `;
    const nextText = `${before}${inserted}${after}`;
    const nextCaret = before.length + inserted.length;
    setRawTitle(nextText);
    setTitleCaret(nextCaret);
    setHashDismissed(true);
    setHashIdx(0);
    setProjectEdited(false);
    setSectionEdited(false);
    setIgnore((prev) => ({ ...prev, project: false }));
    requestAnimationFrame(() => {
      const el = titleInputRef.current;
      if (el) {
        el.focus();
        el.setSelectionRange(nextCaret, nextCaret);
      }
    });
  }

  function handleAddLabel() {
    const clean = newLabel.trim().replace(/^@+/, '').replace(/\s+/g, '-').toLowerCase().slice(0, 32);
    if (!clean) return;
    if (!labels.includes(clean) && labels.length < 10) {
      setLabels((prev) => [...prev, clean]);
    }
    setNewLabel('');
  }

  function submit() {
    const payload = buildQuickAddModalPayload(
      {
        rawTitle,
        description,
        projectId,
        projectEdited,
        sectionId,
        sectionEdited,
        priority,
        priorityEdited,
        labels,
        dueDate,
        dueEdited,
        dueTime,
        deadlineDate,
        recurrence,
        recurrenceEdited,
        ignore,
      },
      projects,
      sections,
    );
    if (!payload) return;
    onCreate(payload);
    onClose();
  }

  function handleSubmit(e: FormEvent) {
    e.preventDefault();
    submit();
  }

  const hasPreviewChips =
    rawTitle.trim().length > 0 &&
    Boolean(
      parsed.dueDate ||
        parsed.recurrence ||
        parsed.projectName ||
        parsed.priority ||
        (parsed.labels && parsed.labels.length > 0),
    );

  return (
    <div
      className="modal-backdrop"
      onClick={onClose}
      onKeyDown={(e) => {
        if ((e.metaKey || e.ctrlKey) && e.key === 'Enter') {
          e.preventDefault();
          submit();
        }
      }}
    >
      <div
        className="modal-card modal-card-wide"
        role="dialog"
        aria-modal="true"
        aria-labelledby="quick-add-modal-title"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="quick-modal-header">
          <h2 id="quick-add-modal-title" style={{ marginBottom: 0 }}>
            Nova tarefa
          </h2>
          <span className="quick-modal-hint">
            <kbd className="kbd-hint">q</kbd> / <kbd className="kbd-hint">n</kbd>
          </span>
        </div>

        <form onSubmit={handleSubmit}>
          <div className="form-field" style={{ position: 'relative' }}>
            <label htmlFor="qam-title">Tarefa</label>
            <input
              ref={titleInputRef}
              id="qam-title"
              type="text"
              required
              value={rawTitle}
              onChange={(e) => {
                const val = e.target.value;
                setRawTitle(val);
                setTitleCaret(e.target.selectionStart ?? val.length);
                setHashDismissed(false);
                setHashIdx(0);
                if (!val.trim()) setIgnore({});
              }}
              onClick={(e) => setTitleCaret(e.currentTarget.selectionStart ?? rawTitle.length)}
              onKeyUp={(e) => {
                if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp' && e.key !== 'Enter' && e.key !== 'Escape') {
                  setTitleCaret(e.currentTarget.selectionStart ?? rawTitle.length);
                }
              }}
              onKeyDown={(e) => {
                if (hashSuggestions.length === 0) return;
                if (e.key === 'ArrowDown') {
                  e.preventDefault();
                  setHashIdx((i) => (i + 1) % hashSuggestions.length);
                } else if (e.key === 'ArrowUp') {
                  e.preventDefault();
                  setHashIdx((i) => (i - 1 + hashSuggestions.length) % hashSuggestions.length);
                } else if (e.key === 'Tab' || e.key === 'Enter') {
                  e.preventDefault();
                  const picked = hashSuggestions[Math.min(hashIdx, hashSuggestions.length - 1)];
                  if (picked) applyHashSuggestion(picked);
                } else if (e.key === 'Escape') {
                  e.preventDefault();
                  e.stopPropagation();
                  setHashDismissed(true);
                }
              }}
              placeholder="Ex: Pagar internet todo dia 10 09:00 p1 #Casa"
              aria-expanded={hashSuggestions.length > 0}
              aria-autocomplete="list"
            />
            {hashSuggestions.length > 0 && (
              <div className="hash-autocomplete" role="listbox" aria-label="Sugestões de listas e seções">
                {hashSuggestions.map((s, idx) => (
                  <button
                    key={s.key}
                    type="button"
                    role="option"
                    aria-selected={idx === hashIdx}
                    className={`hash-option ${idx === hashIdx ? 'active' : ''}`}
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
            {hasPreviewChips && (
              <div className="qa-chips" style={{ paddingLeft: 0, marginTop: 8 }}>
                {parsed.priority && !priorityEdited && (
                  <span className={`qa-chip prio-badge prio-${parsed.priority}`}>
                    P{parsed.priority}
                    <button
                      type="button"
                      onClick={() => setIgnore((prev) => ({ ...prev, priority: true }))}
                      aria-label="Manter prioridade como texto"
                    >
                      ×
                    </button>
                  </span>
                )}
                {parsed.dueDate && !dueEdited && (
                  <span className="qa-chip">
                    📅 {formatDueLabel(parsed.dueDate, parsed.dueTime, today)}
                    <button
                      type="button"
                      onClick={() => setIgnore((prev) => ({ ...prev, date: true }))}
                      aria-label="Manter data como texto"
                    >
                      ×
                    </button>
                  </span>
                )}
                {parsed.recurrence && !recurrenceEdited && (
                  <span className="qa-chip">
                    ↻ {formatRecurrenceLabel(parsed.recurrence)}
                    <button
                      type="button"
                      onClick={() => setIgnore((prev) => ({ ...prev, recurrence: true }))}
                      aria-label="Manter recorrência como texto"
                    >
                      ×
                    </button>
                  </span>
                )}
                {parsed.projectName && !projectEdited && (
                  <span className="qa-chip">
                    #{parsed.projectName}
                    {parsed.sectionName ? ` / ${parsed.sectionName}` : ''}
                    <button
                      type="button"
                      onClick={() => setIgnore((prev) => ({ ...prev, project: true }))}
                      aria-label="Manter lista como texto"
                    >
                      ×
                    </button>
                  </span>
                )}
                {(parsed.labels ?? []).map((tag) => (
                  <span key={tag} className="qa-chip label-pill">
                    @{tag}
                    <button
                      type="button"
                      onClick={() => setIgnore((prev) => ({ ...prev, labels: true }))}
                      aria-label={`Manter etiqueta @${tag} como texto`}
                    >
                      ×
                    </button>
                  </span>
                ))}
              </div>
            )}
          </div>

          <div className="form-field">
            <label htmlFor="qam-desc">Descrição</label>
            <textarea
              id="qam-desc"
              rows={2}
              value={description}
              onChange={(e) => setDescription(e.target.value)}
              placeholder="Notas, links, contexto... (opcional)"
              className="qam-textarea"
            />
          </div>

          <div className="qam-grid">
            <div className="form-field" style={{ marginBottom: 0 }}>
              <label htmlFor="qam-project">Lista</label>
              <select
                id="qam-project"
                value={effectiveProjectId}
                onChange={(e) => {
                  setProjectId(e.target.value);
                  setProjectEdited(true);
                  setSectionId('');
                  setSectionEdited(true);
                }}
              >
                {projects.map((p) => (
                  <option key={p.id} value={p.id}>
                    {p.name} {p.visibility === 'shared' ? '(Compart.)' : ''}
                  </option>
                ))}
              </select>
            </div>

            {projectSections.length > 0 && (
              <div className="form-field" style={{ marginBottom: 0 }}>
                <label htmlFor="qam-section">Seção</label>
                <select
                  id="qam-section"
                  value={sectionEdited ? sectionId : parsed.sectionId ?? sectionId}
                  onChange={(e) => {
                    setSectionId(e.target.value);
                    setSectionEdited(true);
                  }}
                >
                  <option value="">Sem seção</option>
                  {projectSections.map((s) => (
                    <option key={s.id} value={s.id}>
                      {s.name}
                    </option>
                  ))}
                </select>
              </div>
            )}
          </div>

          <div className="qam-grid" style={{ marginTop: 12 }}>
            <div className="form-field" style={{ marginBottom: 0 }}>
              <label>Vencimento</label>
              <DatePicker
                value={effectiveDueDate}
                onChange={(next) => {
                  setDueDate(next);
                  setDueEdited(true);
                  if (!next) setDueTime('');
                }}
              />
            </div>

            <div className="form-field" style={{ marginBottom: 0 }}>
              <label htmlFor="qam-time">Horário</label>
              <input
                id="qam-time"
                type="time"
                value={dueTime || (!dueEdited ? parsed.dueTime ?? '' : '')}
                disabled={!effectiveDueDate}
                onChange={(e) => setDueTime(e.target.value)}
              />
            </div>
          </div>

          <div className="quick-reschedule" style={{ marginTop: 8, marginBottom: 12 }}>
            <button
              type="button"
              className="resched-btn"
              onClick={() => {
                setDueDate(today);
                setDueEdited(true);
              }}
            >
              Hoje
            </button>
            <button
              type="button"
              className="resched-btn"
              onClick={() => {
                setDueDate(addDaysISO(today, 1));
                setDueEdited(true);
              }}
            >
              Amanhã
            </button>
            <button
              type="button"
              className="resched-btn"
              onClick={() => {
                setDueDate(nextSaturdayISO(today));
                setDueEdited(true);
              }}
            >
              Sábado
            </button>
            <button
              type="button"
              className="resched-btn"
              onClick={() => {
                setDueDate('');
                setDueTime('');
                setDueEdited(true);
              }}
            >
              Sem data
            </button>
          </div>

          <div className="qam-grid">
            <div className="form-field" style={{ marginBottom: 0 }}>
              <label>Prioridade</label>
              <div className="priority-picker">
                {([1, 2, 3, 4] as TaskPriority[]).map((p) => (
                  <button
                    key={p}
                    type="button"
                    className={`prio-btn prio-${p} ${effectivePriority === p ? 'active' : ''}`}
                    onClick={() => {
                      setPriority(p);
                      setPriorityEdited(true);
                    }}
                  >
                    P{p}
                  </button>
                ))}
              </div>
            </div>

            <div className="form-field" style={{ marginBottom: 0 }}>
              <label>Prazo final (Deadline)</label>
              <DatePicker value={deadlineDate} onChange={setDeadlineDate} />
            </div>
          </div>

          <div className="qam-grid" style={{ marginTop: 12 }}>
            <div className="form-field" style={{ marginBottom: 0 }}>
              <label htmlFor="qam-rec-unit">Repetir</label>
              <select
                id="qam-rec-unit"
                value={effectiveRecurrence?.unit ?? ''}
                onChange={(e) => {
                  const unit = e.target.value as RecurrenceUnit | '';
                  setRecurrenceEdited(true);
                  if (!unit) {
                    setRecurrence(undefined);
                    return;
                  }
                  setRecurrence({
                    mode: effectiveRecurrence?.mode ?? 'fixed',
                    unit,
                    interval: effectiveRecurrence?.interval ?? 1,
                  });
                }}
              >
                <option value="">Não repetir</option>
                <option value="day">A cada dia(s)</option>
                <option value="week">A cada semana(s)</option>
                <option value="month">A cada mês(es)</option>
                <option value="year">A cada ano(s)</option>
              </select>
            </div>

            {effectiveRecurrence && (
              <div className="rec-row" style={{ marginBottom: 0 }}>
                <div className="form-field" style={{ flex: 1, marginBottom: 0 }}>
                  <label htmlFor="qam-rec-interval">Intervalo</label>
                  <input
                    id="qam-rec-interval"
                    type="number"
                    min={1}
                    max={365}
                    value={effectiveRecurrence.interval}
                    onChange={(e) => {
                      const interval = Math.max(1, Math.min(365, Number(e.target.value) || 1));
                      setRecurrenceEdited(true);
                      setRecurrence({ ...effectiveRecurrence, interval });
                    }}
                  />
                </div>
                <div className="form-field" style={{ flex: 1.4, marginBottom: 0 }}>
                  <label htmlFor="qam-rec-mode">Modo</label>
                  <select
                    id="qam-rec-mode"
                    value={effectiveRecurrence.mode}
                    onChange={(e) => {
                      setRecurrenceEdited(true);
                      setRecurrence({
                        ...effectiveRecurrence,
                        mode: e.target.value as RecurrenceMode,
                      });
                    }}
                  >
                    <option value="fixed">Data fixa</option>
                    <option value="after_completion">Após concluir</option>
                  </select>
                </div>
              </div>
            )}
          </div>

          <div className="form-field" style={{ marginTop: 12, marginBottom: 0 }}>
            <label htmlFor="qam-label-input">Etiquetas (@tags)</label>
            {labels.length > 0 && (
              <div className="drawer-labels-list">
                {labels.map((tag) => (
                  <span key={tag} className="label-pill">
                    @{tag}
                    <button
                      type="button"
                      aria-label={`Remover etiqueta ${tag}`}
                      onClick={() => setLabels((prev) => prev.filter((l) => l !== tag))}
                    >
                      ×
                    </button>
                  </span>
                ))}
              </div>
            )}
            <div style={{ display: 'flex', gap: 6 }}>
              <input
                id="qam-label-input"
                type="text"
                placeholder="Adicionar @etiqueta..."
                value={newLabel}
                onChange={(e) => setNewLabel(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === 'Enter' || e.key === ',') {
                    e.preventDefault();
                    handleAddLabel();
                  }
                }}
              />
              <button type="button" className="btn-secondary" onClick={handleAddLabel} disabled={!newLabel.trim()}>
                +
              </button>
            </div>
          </div>

          <div className="modal-actions quick-modal-footer">
            <span className="quick-modal-footer-hint">Enter ou ⌘Enter para criar</span>
            <div style={{ display: 'flex', gap: 8 }}>
              <button type="button" className="btn-secondary" onClick={onClose}>
                Cancelar
              </button>
              <button
                type="submit"
                className="btn-primary"
                style={{ width: 'auto', marginTop: 0 }}
                disabled={!parsed.title.trim()}
              >
                Criar tarefa
              </button>
            </div>
          </div>
        </form>
      </div>
    </div>
  );
}
