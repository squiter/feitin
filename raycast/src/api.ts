import { parseQuickAdd } from './quickAdd';
import type { CreateTaskInput, FeitinPreferences, Project, RecurrenceRule, Section, Task, TaskPriority } from './types';
import { dateToISO, todayISO } from './views';

export function normalizeBaseUrl(rawUrl: string): string {
  const trimmed = rawUrl.trim().replace(/\/+$/, '');
  if (!trimmed) {
    throw new Error('Configure your Feitin Server URL in extension preferences.');
  }
  if (!/^https?:\/\//i.test(trimmed)) {
    throw new Error('Feitin Server URL must start with http:// or https://.');
  }
  return trimmed;
}

export function normalizeDueTime(raw: string): string | undefined {
  const trimmed = raw.trim();
  if (!trimmed) return undefined;
  const match = trimmed.match(/^(\d{1,2}):(\d{2})$/);
  if (!match) {
    throw new Error('Due time must use 24h HH:MM format (e.g. 09:30 or 14:00).');
  }
  const hour = Number(match[1]);
  const minute = Number(match[2]);
  if (hour < 0 || hour > 23 || minute < 0 || minute > 59) {
    throw new Error('Due time must be between 00:00 and 23:59.');
  }
  return `${String(hour).padStart(2, '0')}:${String(minute).padStart(2, '0')}`;
}

export function parseLabelsText(raw: string): string[] {
  const out: string[] = [];
  for (const part of raw.split(/[\s,]+/)) {
    const clean = part.trim().replace(/^@+/, '').toLowerCase().slice(0, 32);
    if (clean && !out.includes(clean) && out.length < 10) {
      out.push(clean);
    }
  }
  return out;
}

export interface CreateTaskFormValues {
  rawTitle: string;
  description?: string;
  projectId?: string;
  sectionId?: string;
  priority?: TaskPriority;
  priorityEdited?: boolean;
  dueDate?: Date | null;
  dueTime?: string;
  deadlineDate?: Date | null;
  recurrence?: RecurrenceRule;
  labelsText?: string;
}

export function buildCreateTaskInput(
  values: CreateTaskFormValues,
  projects: Project[],
  sections: Section[],
  now: Date = new Date(),
): CreateTaskInput {
  const parsed = parseQuickAdd(values.rawTitle, projects, now, sections);
  const title = parsed.title.trim();
  if (!title) {
    throw new Error('Task title is required.');
  }

  const explicitProjectId = values.projectId?.trim() || undefined;
  const projectId = explicitProjectId ?? parsed.projectId;

  const rawSectionId =
    values.sectionId?.trim() ||
    (parsed.sectionId && (!explicitProjectId || parsed.projectId === explicitProjectId) ? parsed.sectionId : undefined);
  const sectionId =
    rawSectionId && sections.some((s) => !s.deleted_at && s.id === rawSectionId && s.project_id === projectId)
      ? rawSectionId
      : undefined;

  const recurrence = values.recurrence ?? parsed.recurrence;
  const explicitDueDate = values.dueDate ? dateToISO(values.dueDate) : undefined;
  const dueDate = explicitDueDate ?? parsed.dueDate ?? (recurrence ? todayISO(now) : undefined);

  const explicitDueTime = values.dueTime ? normalizeDueTime(values.dueTime) : undefined;
  const dueTime = dueDate ? (explicitDueTime ?? parsed.dueTime) : undefined;
  if (explicitDueTime && !dueDate) {
    throw new Error('Set a due date when specifying a due time.');
  }

  const deadlineDate = values.deadlineDate ? dateToISO(values.deadlineDate) : undefined;
  const priority: TaskPriority = values.priorityEdited
    ? (values.priority ?? 4)
    : (parsed.priority ?? values.priority ?? 4);

  const labels: string[] = [];
  for (const tag of [...parseLabelsText(values.labelsText ?? ''), ...(parsed.labels ?? [])]) {
    if (tag && !labels.includes(tag) && labels.length < 10) {
      labels.push(tag);
    }
  }

  const description = values.description?.trim() || undefined;

  return {
    title,
    ...(description ? { description } : {}),
    ...(projectId ? { project_id: projectId } : {}),
    ...(sectionId ? { section_id: sectionId } : {}),
    priority,
    ...(labels.length > 0 ? { labels } : {}),
    ...(dueDate ? { due_date: dueDate } : {}),
    ...(dueTime ? { due_time: dueTime } : {}),
    ...(deadlineDate ? { deadline_date: deadlineDate } : {}),
    ...(recurrence ? { recurrence } : {}),
  };
}

export class FeitinClient {
  readonly baseUrl: string;
  private readonly token: string;
  private readonly fetchImpl: typeof fetch;

  constructor(prefs: FeitinPreferences, fetchImpl: typeof fetch = fetch) {
    this.baseUrl = normalizeBaseUrl(prefs.serverUrl);
    this.token = prefs.apiToken.trim();
    if (!this.token) {
      throw new Error('Configure your Feitin API Token (ftn_...) in extension preferences.');
    }
    this.fetchImpl = fetchImpl;
  }

  private async request<T>(method: string, path: string, body?: unknown): Promise<T> {
    const res = await this.fetchImpl(`${this.baseUrl}${path}`, {
      method,
      headers: {
        Authorization: `Bearer ${this.token}`,
        ...(body !== undefined ? { 'Content-Type': 'application/json' } : {}),
      },
      body: body !== undefined ? JSON.stringify(body) : undefined,
    });

    if (!res.ok) {
      let message = `HTTP ${res.status}`;
      try {
        const data = (await res.json()) as { error?: string };
        if (data?.error) message = data.error;
      } catch {
        const text = await res.text().catch(() => '');
        if (text.trim()) message = text.trim();
      }
      if (res.status === 401) {
        throw new Error(`Authentication failed (${message}). Check your Feitin API Token in preferences.`);
      }
      throw new Error(`Feitin API error (${res.status}): ${message}`);
    }

    if (res.status === 204) {
      return undefined as T;
    }
    return (await res.json()) as T;
  }

  async listProjects(): Promise<Project[]> {
    const data = await this.request<{ projects?: Project[] }>('GET', '/api/v1/projects');
    return data.projects ?? [];
  }

  async listSections(projectId: string): Promise<Section[]> {
    const data = await this.request<{ sections?: Section[] }>(
      'GET',
      `/api/v1/projects/${encodeURIComponent(projectId)}/sections`,
    );
    return data.sections ?? [];
  }

  async listAllSections(projects: Project[]): Promise<Section[]> {
    const results = await Promise.all(projects.map((p) => this.listSections(p.id).catch(() => [])));
    return results.flat();
  }

  async listTasks(view?: 'today' | 'inbox' | 'upcoming'): Promise<Task[]> {
    const query = view ? `?view=${encodeURIComponent(view)}` : '';
    const data = await this.request<{ tasks?: Task[] }>('GET', `/api/v1/tasks${query}`);
    return data.tasks ?? [];
  }

  async createTask(input: CreateTaskInput): Promise<Task> {
    const data = await this.request<{ task: Task }>('POST', '/api/v1/tasks', input);
    return data.task;
  }

  async completeTask(taskId: string): Promise<Task> {
    const data = await this.request<{ task: Task }>('POST', `/api/v1/tasks/${encodeURIComponent(taskId)}/complete`);
    return data.task;
  }
}
