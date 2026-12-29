import { useEffect, useState, type FormEvent, type KeyboardEvent } from 'react';
import type { Comment, Project, RecurrenceMode, RecurrenceRule, RecurrenceUnit, Reminder, Section, Task, TaskPriority } from '../domain/types';
import { addDaysISO, nextSaturdayISO, todayISO } from '../domain/views';
import { api } from '../sync/api';
import { formatReminderDateTime } from '../sync/push';
import { DatePicker } from './DatePicker';

interface TaskDrawerProps {
  task: Task;
  projects: Project[];
  sections: Section[];
  onClose: () => void;
  onUpdate: (patch: {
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
  }) => void;
  onDelete: () => void;
  comments: Comment[];
  currentUserId: string;
  /** Creates a comment, or edits it when `commentId` is given. */
  onSaveComment: (body: string, commentId?: string) => void;
  onDeleteComment: (commentId: string) => void;
  onCopyCode: (code: string) => void;
}

type TaskCommentsProps = Pick<TaskDrawerProps, 'comments' | 'currentUserId' | 'onSaveComment' | 'onDeleteComment'>;

/** Enter submits the comment; Shift+Enter breaks the line. */
function submitOnEnter(e: KeyboardEvent<HTMLTextAreaElement>) {
  // Enter also confirms accents and IME text. Safari reports that one only as keyCode 229.
  if (e.key !== 'Enter' || e.shiftKey || e.nativeEvent.isComposing || e.keyCode === 229) return;
  e.preventDefault();
  e.currentTarget.form?.requestSubmit();
}

function TaskComments({ comments, currentUserId, onSaveComment, onDeleteComment }: TaskCommentsProps) {
  const [draft, setDraft] = useState('');
  const [editing, setEditing] = useState<{ id: string; body: string } | null>(null);

  function handleSubmit(e: FormEvent) {
    e.preventDefault();
    const body = draft.trim();
    if (!body) return;
    onSaveComment(body);
    setDraft('');
  }

  function handleSaveEdit(e: FormEvent, comment: Comment) {
    e.preventDefault();
    const body = editing?.body.trim();
    if (!body) return;
    if (body !== comment.body) onSaveComment(body, comment.id);
    setEditing(null);
  }

  return (
    <section className="comments" aria-labelledby="drawer-comments-title">
      <h3 id="drawer-comments-title">Comentários</h3>
      {comments.length > 0 && (
        <ul className="comment-list">
          {comments.map((c) => (
            <li key={c.id} className="comment">
              <div className="comment-head">
                <strong>{c.author_name}</strong>
                <span>
                  {formatReminderDateTime(c.created_at)}
                  {c.updated_at !== c.created_at ? ' · editado' : ''}
                </span>
              </div>
              {editing?.id === c.id ? (
                <form onSubmit={(e) => handleSaveEdit(e, c)}>
                  <textarea
                    className="comment-input"
                    rows={3}
                    maxLength={4000}
                    autoFocus
                    aria-label="Editar comentário"
                    value={editing.body}
                    onChange={(e) => setEditing({ id: c.id, body: e.target.value })}
                    onKeyDown={submitOnEnter}
                  />
                  <div className="comment-actions">
                    <button type="submit" disabled={!editing.body.trim()}>
                      Salvar
                    </button>
                    <button type="button" onClick={() => setEditing(null)}>
                      Cancelar
                    </button>
                  </div>
                </form>
              ) : (
                <>
                  <p className="comment-body">{c.body}</p>
                  {c.author_user_id === currentUserId && (
                    <div className="comment-actions">
                      <button type="button" onClick={() => setEditing({ id: c.id, body: c.body })}>
                        Editar
                      </button>
                      <button type="button" onClick={() => onDeleteComment(c.id)}>
                        Excluir
                      </button>
                    </div>
                  )}
                </>
              )}
            </li>
          ))}
        </ul>
      )}
      <form onSubmit={handleSubmit}>
        <textarea
          className="comment-input"
          rows={3}
          maxLength={4000}
          aria-label="Novo comentário"
          placeholder="Escreva um comentário..."
          value={draft}
          onChange={(e) => setDraft(e.target.value)}
          onKeyDown={submitOnEnter}
        />
        <button type="submit" className="btn-secondary" disabled={!draft.trim()}>
          Comentar
        </button>
      </form>
    </section>
  );
}

export function TaskDrawer({
  task,
  projects,
  sections,
  onClose,
  onUpdate,
  onDelete,
  comments,
  currentUserId,
  onSaveComment,
  onDeleteComment,
  onCopyCode,
}: TaskDrawerProps) {
  const [title, setTitle] = useState(task.title);
  const [description, setDescription] = useState(task.description ?? '');
  const [dueDate, setDueDate] = useState(task.due_date ?? '');
  const [dueTime, setDueTime] = useState(task.due_time ?? '');
  const [deadlineDate, setDeadlineDate] = useState(task.deadline_date ?? '');
  const [reminders, setReminders] = useState<Reminder[]>([]);
  const [remDate, setRemDate] = useState(task.due_date ?? todayISO());
  const [remTime, setRemTime] = useState(task.due_time ?? '09:00');
  const [remBusy, setRemBusy] = useState(false);
  const [newLabel, setNewLabel] = useState('');

  const taskPriority: TaskPriority = task.priority ?? 4;
  const taskLabels: string[] = task.labels ?? [];

  function handleAddLabel() {
    const clean = newLabel.trim().replace(/^@+/, '').replace(/\s+/g, '-').toLowerCase().slice(0, 32);
    if (!clean) return;
    if (!taskLabels.includes(clean) && taskLabels.length < 10) {
      onUpdate({ labels: [...taskLabels, clean] });
    }
    setNewLabel('');
  }

  function handleRemoveLabel(tag: string) {
    onUpdate({ labels: taskLabels.filter((l) => l !== tag) });
  }

  useEffect(() => {
    setTitle(task.title);
    setDescription(task.description ?? '');
    setDueDate(task.due_date ?? '');
    setDueTime(task.due_time ?? '');
    setDeadlineDate(task.deadline_date ?? '');
    setRemDate(task.due_date ?? todayISO());
    setRemTime(task.due_time ?? '09:00');
  }, [task.id, task.title, task.description, task.due_date, task.due_time, task.deadline_date]);

  useEffect(() => {
    let active = true;
    const load = () => {
      api
        .listTaskReminders(task.id)
        .then((res) => {
          if (active) setReminders(res.reminders);
        })
        .catch(() => {
          if (active) setReminders([]);
        });
    };
    load();
    // Refresh once shortly after due_date/due_time edits so server-created auto-reminders appear.
    const timer = window.setTimeout(load, 500);
    return () => {
      active = false;
      window.clearTimeout(timer);
    };
  }, [task.id, task.due_date, task.due_time]);

  async function handleAddReminder(dateISO: string, timeHHMM: string) {
    if (!dateISO || !timeHHMM) return;
    const [y, m, d] = dateISO.split('-').map(Number);
    const [hh, mm] = timeHHMM.split(':').map(Number);
    const localDt = new Date(y, m - 1, d, hh, mm, 0, 0);
    setRemBusy(true);
    try {
      const res = await api.createTaskReminder(task.id, localDt.toISOString());
      setReminders((prev) => [...prev, res.reminder].sort((a, b) => a.remind_at.localeCompare(b.remind_at)));
    } finally {
      setRemBusy(false);
    }
  }

  async function handleRemoveReminder(id: string) {
    setRemBusy(true);
    try {
      await api.deleteReminder(id);
      setReminders((prev) => prev.filter((r) => r.id !== id));
    } finally {
      setRemBusy(false);
    }
  }

  const projectSections = sections.filter((s) => !s.deleted_at && s.project_id === task.project_id);
  const today = todayISO();

  function commitTitle() {
    const trimmed = title.trim();
    if (trimmed && trimmed !== task.title) {
      onUpdate({ title: trimmed });
    }
  }

  function applyDue(nextDate: string, nextTime: string) {
    setDueDate(nextDate);
    setDueTime(nextTime);
    if (!nextDate) {
      onUpdate({ clear_due: true });
    } else {
      onUpdate({ due_date: nextDate, ...(nextTime ? { due_time: nextTime } : {}) });
    }
  }

  return (
    <aside className="drawer" aria-label="Detalhes da tarefa">
      <div className="drawer-header">
        <div className="drawer-heading">
          <span className="nav-label" style={{ padding: 0 }}>
            Detalhes
          </span>
          {task.code && (
            <button
              type="button"
              className="drawer-code"
              aria-label={`Copiar código ${task.code}`}
              title="Copiar código"
              onClick={() => onCopyCode(task.code!)}
            >
              {task.code}
            </button>
          )}
        </div>
        <button type="button" className="btn-secondary" onClick={onClose}>
          Fechar
        </button>
      </div>

      <div className="drawer-body">
      <input
        className="drawer-title-input"
        value={title}
        onChange={(e) => setTitle(e.target.value)}
        onBlur={commitTitle}
        onKeyDown={(e) => {
          if (e.key === 'Enter') {
            commitTitle();
            e.currentTarget.blur();
          }
        }}
        aria-label="Título da tarefa"
      />

      <div className="form-field">
        <label htmlFor="drawer-desc">Descrição</label>
        <textarea
          id="drawer-desc"
          rows={3}
          placeholder="Notas, links, detalhes..."
          value={description}
          onChange={(e) => setDescription(e.target.value)}
          onBlur={() => {
            const clean = description.trim();
            if (clean !== (task.description ?? '')) {
              onUpdate({ description: clean });
            }
          }}
          style={{
            width: '100%',
            background: 'var(--bg-input)',
            border: '1px solid var(--border)',
            borderRadius: 9,
            padding: '8px 10px',
            color: 'var(--t1)',
            fontFamily: 'inherit',
            fontSize: 13.5,
            resize: 'vertical',
            outline: 'none',
          }}
        />
      </div>

      <div className="form-field">
        <label>Prioridade</label>
        <div className="priority-picker">
          {([1, 2, 3, 4] as TaskPriority[]).map((p) => (
            <button
              key={p}
              type="button"
              className={`prio-btn prio-${p} ${taskPriority === p ? 'active' : ''}`}
              onClick={() => onUpdate({ priority: p })}
            >
              P{p}
            </button>
          ))}
        </div>
      </div>

      <div className="form-field">
        <label htmlFor="drawer-label-input">Etiquetas (@tags)</label>
        {taskLabels.length > 0 && (
          <div className="drawer-labels-list">
            {taskLabels.map((tag) => (
              <span key={tag} className="label-pill">
                @{tag}
                <button
                  type="button"
                  aria-label={`Remover etiqueta ${tag}`}
                  onClick={() => handleRemoveLabel(tag)}
                >
                  ×
                </button>
              </span>
            ))}
          </div>
        )}
        <div style={{ display: 'flex', gap: 6 }}>
          <input
            id="drawer-label-input"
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

      <div className="form-field">
        <label htmlFor="drawer-project">Lista</label>
        <select
          id="drawer-project"
          value={task.project_id}
          onChange={(e) => onUpdate({ project_id: e.target.value, clear_section: true })}
        >
          {projects.map((p) => (
            <option key={p.id} value={p.id}>
              {p.name} {p.visibility === 'shared' ? '(Compart.)' : ''}
            </option>
          ))}
        </select>
      </div>

      {projectSections.length > 0 && (
        <div className="form-field">
          <label htmlFor="drawer-section">Seção</label>
          <select
            id="drawer-section"
            value={task.section_id ?? ''}
            onChange={(e) =>
              e.target.value
                ? onUpdate({ section_id: e.target.value })
                : onUpdate({ clear_section: true })
            }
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

      <div className="form-field">
        <label>Vencimento</label>
        <DatePicker value={dueDate} onChange={(next) => applyDue(next, next ? dueTime : '')} />
      </div>

      <div className="form-field">
        <label htmlFor="drawer-deadline">Prazo final (Deadline)</label>
        <div style={{ display: 'flex', gap: 6 }}>
          <input
            id="drawer-deadline"
            type="date"
            value={deadlineDate}
            onChange={(e) => {
              const val = e.target.value;
              setDeadlineDate(val);
              if (val) {
                onUpdate({ deadline_date: val });
              } else {
                onUpdate({ clear_deadline: true });
              }
            }}
            style={{ flex: 1 }}
          />
          {deadlineDate && (
            <button
              type="button"
              className="btn-secondary"
              onClick={() => {
                setDeadlineDate('');
                onUpdate({ clear_deadline: true });
              }}
            >
              Limpar
            </button>
          )}
        </div>
      </div>

      {dueDate && (
        <div className="form-field">
          <label htmlFor="drawer-time">Horário</label>
          <input
            id="drawer-time"
            type="time"
            value={dueTime}
            onChange={(e) => applyDue(dueDate, e.target.value)}
          />
        </div>
      )}

      <div className="quick-reschedule">
        <button type="button" className="resched-btn" onClick={() => applyDue(today, dueTime)}>
          Hoje
        </button>
        <button type="button" className="resched-btn" onClick={() => applyDue(addDaysISO(today, 1), dueTime)}>
          Amanhã
        </button>
        <button type="button" className="resched-btn" onClick={() => applyDue(nextSaturdayISO(today), dueTime)}>
          Sábado
        </button>
        <button type="button" className="resched-btn" onClick={() => applyDue(addDaysISO(today, 7), dueTime)}>
          +1 sem
        </button>
      </div>

      <div className="form-field">
        <label htmlFor="drawer-rec-unit">Repetir</label>
        <select
          id="drawer-rec-unit"
          value={task.recurrence?.unit ?? ''}
          onChange={(e) => {
            const unit = e.target.value as RecurrenceUnit | '';
            if (!unit) {
              onUpdate({ clear_recurrence: true });
              return;
            }
            const nextRule: RecurrenceRule = {
              mode: task.recurrence?.mode ?? 'fixed',
              unit,
              interval: task.recurrence?.interval ?? 1,
            };
            onUpdate({
              recurrence: nextRule,
              ...(!dueDate ? { due_date: today } : {}),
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

      {task.recurrence && (
        <div className="rec-row">
          <div className="form-field" style={{ flex: 1, marginBottom: 0 }}>
            <label htmlFor="drawer-rec-interval">Intervalo</label>
            <input
              id="drawer-rec-interval"
              type="number"
              min={1}
              max={365}
              value={task.recurrence.interval}
              onChange={(e) => {
                const interval = Math.max(1, Math.min(365, Number(e.target.value) || 1));
                onUpdate({
                  recurrence: { ...task.recurrence!, interval },
                });
              }}
            />
          </div>
          <div className="form-field" style={{ flex: 2, marginBottom: 0 }}>
            <label htmlFor="drawer-rec-mode">Modo</label>
            <select
              id="drawer-rec-mode"
              value={task.recurrence.mode}
              onChange={(e) =>
                onUpdate({
                  recurrence: { ...task.recurrence!, mode: e.target.value as RecurrenceMode },
                })
              }
            >
              <option value="fixed">Data fixa (todo ...)</option>
              <option value="after_completion">Após concluir (todo! ...)</option>
            </select>
          </div>
        </div>
      )}

      <div className="form-field" style={{ marginTop: 4 }}>
        <label>Lembretes Push 🔔</label>
        {reminders.length > 0 && (
          <div className="reminder-list">
            {reminders.map((r) => (
              <div key={r.id} className="reminder-chip">
                <span>
                  {formatReminderDateTime(r.remind_at)}
                  {r.sent_at ? ' · enviado' : ''}
                </span>
                <button
                  type="button"
                  className="qa-chip-dismiss"
                  aria-label="Remover lembrete"
                  disabled={remBusy}
                  onClick={() => void handleRemoveReminder(r.id)}
                >
                  ×
                </button>
              </div>
            ))}
          </div>
        )}
        <div className="reminder-add-row">
          <div style={{ flex: 1 }}>
            <DatePicker value={remDate} onChange={(next) => setRemDate(next || today)} />
          </div>
          <input
            type="time"
            value={remTime}
            onChange={(e) => setRemTime(e.target.value)}
            aria-label="Horário do lembrete"
            style={{ width: 102 }}
          />
        </div>
        <button
          type="button"
          className="resched-btn"
          style={{ marginTop: 6 }}
          disabled={remBusy || !remDate || !remTime}
          onClick={() => void handleAddReminder(remDate, remTime)}
        >
          + Agendar lembrete
        </button>
      </div>

      <TaskComments
        key={task.id}
        comments={comments}
        currentUserId={currentUserId}
        onSaveComment={onSaveComment}
        onDeleteComment={onDeleteComment}
      />

      <div className="drawer-footer">
        <span style={{ color: 'var(--t4)' }}>Sincronizado</span>
        <button type="button" className="danger-btn" onClick={onDelete}>
          Excluir tarefa
        </button>
      </div>
      </div>
    </aside>
  );
}
