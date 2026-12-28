export type TaskPriority = 1 | 2 | 3 | 4;

export type RecurrenceMode = 'fixed' | 'after_completion';
export type RecurrenceUnit = 'day' | 'week' | 'month' | 'year';

export interface RecurrenceRule {
  mode: RecurrenceMode;
  unit: RecurrenceUnit;
  interval: number;
  day_of_month?: number;
  weekdays?: number[];
}

export interface Project {
  id: string;
  owner_user_id?: string;
  name: string;
  visibility: 'personal' | 'shared';
  is_inbox: boolean;
  color: string;
  sort_order?: number;
  deleted_at?: string;
}

export interface Section {
  id: string;
  project_id: string;
  name: string;
  sort_order: number;
  deleted_at?: string;
}

export interface Task {
  id: string;
  project_id: string;
  section_id?: string;
  title: string;
  description?: string;
  priority: TaskPriority;
  labels: string[];
  due_date?: string;
  due_time?: string;
  deadline_date?: string;
  recurrence?: RecurrenceRule;
  completed_at?: string;
  sort_order?: number;
  created_at?: string;
  updated_at?: string;
}

export interface CreateTaskInput {
  title: string;
  description?: string;
  project_id?: string;
  section_id?: string;
  priority?: TaskPriority;
  labels?: string[];
  due_date?: string;
  due_time?: string;
  deadline_date?: string;
  recurrence?: RecurrenceRule;
}

export interface FeitinPreferences {
  serverUrl: string;
  apiToken: string;
}
