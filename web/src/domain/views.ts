import type { Comment, LocalState, Project, RecurrenceRule, Section, SyncMutation, SyncPullResponse, Task, User } from './types';

export function todayISO(now: Date = new Date()): string {
  const y = now.getFullYear();
  const m = String(now.getMonth() + 1).padStart(2, '0');
  const d = String(now.getDate()).padStart(2, '0');
  return `${y}-${m}-${d}`;
}

export function addDaysISO(baseISO: string, days: number): string {
  const [y, m, d] = baseISO.split('-').map(Number);
  const dt = new Date(y, m - 1, d + days);
  return todayISO(dt);
}

export function nextSaturdayISO(baseISO: string): string {
  const [y, m, d] = baseISO.split('-').map(Number);
  const dt = new Date(y, m - 1, d);
  const dow = dt.getDay(); // 0=Sun..6=Sat
  const delta = dow === 6 ? 7 : 6 - dow;
  return addDaysISO(baseISO, delta);
}

export function formatDateDMY(isoDate: string): string {
  const parts = isoDate.split('-');
  if (parts.length !== 3) return isoDate;
  return `${parts[2]}-${parts[1]}-${parts[0]}`;
}

export function diffDaysISO(targetISO: string, baseISO: string): number | null {
  const tParts = targetISO.split('-').map(Number);
  const bParts = baseISO.split('-').map(Number);
  if (tParts.length !== 3 || bParts.length !== 3) return null;
  if (tParts.some(Number.isNaN) || bParts.some(Number.isNaN)) return null;
  const tUTC = Date.UTC(tParts[0], tParts[1] - 1, tParts[2]);
  const bUTC = Date.UTC(bParts[0], bParts[1] - 1, bParts[2]);
  return Math.round((tUTC - bUTC) / 86_400_000);
}

export function formatDueLabel(dueDate?: string, dueTime?: string, today: string = todayISO()): string {
  if (!dueDate) return '';
  const diff = diffDaysISO(dueDate, today);

  let dayPart = formatDateDMY(dueDate);
  if (diff === 0) {
    dayPart = 'Hoje';
  } else if (diff === 1) {
    dayPart = 'Amanhã';
  } else if (diff === -1) {
    dayPart = 'Ontem';
  } else if (diff !== null && diff >= 2 && diff <= 6) {
    dayPart = `Em ${diff} dias`;
  } else if (diff !== null && diff <= -2 && diff >= -6) {
    dayPart = `Há ${Math.abs(diff)} dias`;
  }

  return dueTime ? `${dayPart}, ${dueTime}` : dayPart;
}

const WEEKDAY_SHORT_PT = ['dom', 'seg', 'ter', 'qua', 'qui', 'sex', 'sáb'];

export function formatRecurrenceLabel(rule?: RecurrenceRule): string {
  if (!rule) return '';
  const prefix = rule.mode === 'after_completion' ? 'após concluir · ' : '';
  if (rule.unit === 'week' && rule.weekdays && rule.weekdays.length > 0) {
    const key = rule.weekdays.join(',');
    if (key === '1,2,3,4,5') return `${prefix}dias úteis`;
    if (key === '0,6') return `${prefix}fins de semana`;
    const names = rule.weekdays.map((d) => WEEKDAY_SHORT_PT[d] ?? String(d)).join(', ');
    return `${prefix}toda ${names}`;
  }
  if (rule.interval === 1) {
    switch (rule.unit) {
      case 'day':
        return `${prefix}todo dia`;
      case 'week':
        return `${prefix}toda semana`;
      case 'month':
        return rule.day_of_month ? `${prefix}todo dia ${rule.day_of_month}` : `${prefix}todo mês`;
      case 'year':
        return `${prefix}todo ano`;
    }
  }
  const plural = { day: 'dias', week: 'sem', month: 'meses', year: 'anos' }[rule.unit];
  return `${prefix}a cada ${rule.interval} ${plural}`;
}

export function isOverdue(task: Task, today: string = todayISO()): boolean {
  return !task.completed_at && Boolean(task.due_date && task.due_date < today);
}

export function isDueToday(task: Task, today: string = todayISO()): boolean {
  return !task.completed_at && task.due_date === today;
}

export function activeProjects(projects: Project[]): Project[] {
  return projects
    .filter((p) => !p.deleted_at)
    .sort((a, b) => Number(b.is_inbox) - Number(a.is_inbox) || a.sort_order - b.sort_order || a.name.localeCompare(b.name));
}

export function activeSectionsForProject(sections: Section[], projectId: string): Section[] {
  return sections
    .filter((s) => !s.deleted_at && s.project_id === projectId)
    .sort((a, b) => a.sort_order - b.sort_order || a.name.localeCompare(b.name));
}

export function activeTasks(tasks: Task[]): Task[] {
  return tasks.filter((t) => !t.deleted_at);
}

/**
 * Returns true if any task in the list has an explicit manual drag-and-drop sort_order (> 0).
 */
export function hasManualSort(tasks: Task[]): boolean {
  return tasks.some((t) => !t.deleted_at && !t.completed_at && t.sort_order > 0);
}

function compareAutoOrder(a: Task, b: Task): number {
  const aDue = a.due_date ?? '9999-12-31';
  const bDue = b.due_date ?? '9999-12-31';
  if (aDue !== bDue) return aDue.localeCompare(bDue);
  const aTime = a.due_time ?? '99:99';
  const bTime = b.due_time ?? '99:99';
  if (aTime !== bTime) return aTime.localeCompare(bTime);
  const aPrio = a.priority ?? 4;
  const bPrio = b.priority ?? 4;
  if (aPrio !== bPrio) return aPrio - bPrio;
  return a.created_at.localeCompare(b.created_at);
}

/**
 * Sorts tasks: manually reordered tasks (sort_order > 0) come first in their chosen order;
 * otherwise tasks are ordered automatically by scheduled date/time -> priority (P1..P4) -> created_at.
 */
export function sortTasks(tasks: Task[]): Task[] {
  return [...tasks].sort((a, b) => {
    const aManual = a.sort_order > 0;
    const bManual = b.sort_order > 0;
    if (aManual && bManual && a.sort_order !== b.sort_order) {
      return a.sort_order - b.sort_order;
    }
    if (aManual !== bManual) return aManual ? -1 : 1;
    return compareAutoOrder(a, b);
  });
}

export function sortTasksByDateThenOrder(tasks: Task[]): Task[] {
  return [...tasks].sort((a, b) => {
    const aDue = a.due_date ?? '9999-12-31';
    const bDue = b.due_date ?? '9999-12-31';
    if (aDue !== bDue) return aDue.localeCompare(bDue);
    const aManual = a.sort_order > 0;
    const bManual = b.sort_order > 0;
    if (aManual && bManual && a.sort_order !== b.sort_order) {
      return a.sort_order - b.sort_order;
    }
    if (aManual !== bManual) return aManual ? -1 : 1;
    return compareAutoOrder(a, b);
  });
}

export function nextSortOrder(tasks: Task[]): number {
  let max = -1;
  for (const t of tasks) {
    if (!t.deleted_at && t.sort_order > max) {
      max = t.sort_order;
    }
  }
  return max + 1;
}

export function computeReorderedIds(
  orderedIds: string[],
  draggedId: string,
  targetId: string,
  position: 'before' | 'after' = 'before',
): string[] {
  const without = orderedIds.filter((id) => id !== draggedId);
  const targetIdx = without.indexOf(targetId);
  if (targetIdx === -1) {
    return [...without, draggedId];
  }
  const insertIdx = position === 'after' ? targetIdx + 1 : targetIdx;
  const next = [...without];
  next.splice(insertIdx, 0, draggedId);
  return next;
}

export function splitTodayView(tasks: Task[], today: string = todayISO()): {
  overdue: Task[];
  todayTasks: Task[];
  completedToday: Task[];
} {
  const open = activeTasks(tasks).filter((t) => !t.completed_at);
  const completed = activeTasks(tasks).filter((t) => Boolean(t.completed_at && t.completed_at.startsWith(today)));
  return {
    overdue: sortTasksByDateThenOrder(open.filter((t) => Boolean(t.due_date && t.due_date < today))),
    todayTasks: sortTasks(open.filter((t) => t.due_date === today)),
    completedToday: sortTasks(completed),
  };
}

export function groupUpcomingTasks(tasks: Task[], today: string = todayISO()): Array<{ date: string; tasks: Task[] }> {
  const scheduled = sortTasksByDateThenOrder(
    activeTasks(tasks).filter((t) => !t.completed_at && Boolean(t.due_date && t.due_date >= today)),
  );
  const map = new Map<string, Task[]>();
  for (const t of scheduled) {
    const key = t.due_date!;
    const list = map.get(key) ?? [];
    list.push(t);
    map.set(key, list);
  }
  return Array.from(map.entries()).map(([date, list]) => ({ date, tasks: list }));
}

export function commentsForTask(comments: Comment[], taskId: string): Comment[] {
  return comments
    .filter((c) => c.task_id === taskId && !c.deleted_at)
    .sort((a, b) => Date.parse(a.created_at) - Date.parse(b.created_at) || a.id.localeCompare(b.id));
}

export function countCommentsByTask(comments: Comment[]): Map<string, number> {
  const counts = new Map<string, number>();
  for (const c of comments) {
    if (!c.deleted_at) counts.set(c.task_id, (counts.get(c.task_id) ?? 0) + 1);
  }
  return counts;
}

/** Optimistic local effect of a `comment.upsert` / `comment.delete` mutation. */
export function applyCommentMutation(
  comments: Comment[],
  mutation: SyncMutation,
  author: Pick<User, 'id' | 'display_name'>,
  nowISO: string,
): Comment[] {
  const id = mutation.entity_id;
  if (mutation.type === 'comment.delete') {
    return comments.map((c) => (c.id === id ? { ...c, deleted_at: nowISO, updated_at: nowISO } : c));
  }
  const body = mutation.body!;
  if (comments.some((c) => c.id === id)) {
    return comments.map((c) => (c.id === id ? { ...c, body, updated_at: nowISO } : c));
  }
  return [
    ...comments,
    {
      id,
      task_id: mutation.task_id!,
      author_user_id: author.id,
      author_name: author.display_name,
      body,
      created_at: nowISO,
      updated_at: nowISO,
    },
  ];
}

/** Full pull after a rejection, or while the cache has never received comments from the server. */
export function pullSinceCursor(state: LocalState, hadRejection: boolean): number {
  return hadRejection || !state.comments_loaded ? 0 : state.cursor;
}

export function mergePullIntoState(state: LocalState, delta: SyncPullResponse): LocalState {
  const pendingEntityIds = new Set(state.outbox.map((m) => m.entity_id));
  const revokedSet = new Set(delta.revoked_project_ids ?? []);

  const mergeById = <T extends { id: string }>(existing: T[], incoming: T[]): T[] => {
    const map = new Map<string, T>();
    for (const item of existing) map.set(item.id, item);
    for (const item of incoming) {
      // Never clobber local optimistic edits that still have unsent mutations in the outbox.
      if (pendingEntityIds.has(item.id) && map.has(item.id)) continue;
      map.set(item.id, item);
    }
    return Array.from(map.values());
  };

  const projects = mergeById(state.projects, delta.projects).filter((p) => !revokedSet.has(p.id));
  const sections = mergeById(state.sections, delta.sections).filter((s) => !revokedSet.has(s.project_id));
  const allTasks = mergeById(state.tasks, delta.tasks);
  const tasks = allTasks.filter((t) => !revokedSet.has(t.project_id));
  const revokedTaskIds = new Set(allTasks.filter((t) => revokedSet.has(t.project_id)).map((t) => t.id));
  const comments = mergeById(state.comments, delta.comments ?? []).filter((c) => !revokedTaskIds.has(c.task_id));

  return {
    ...state,
    cursor: Math.max(state.cursor, delta.cursor),
    projects,
    sections,
    tasks,
    comments,
    comments_loaded: state.comments_loaded || delta.comments !== undefined,
  };
}
