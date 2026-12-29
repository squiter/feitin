export type UserRole = 'admin' | 'member';
export type AccountScope = 'household' | 'isolated';
export type ProjectVisibility = 'personal' | 'shared';
export type RecurrenceMode = 'fixed' | 'after_completion';
export type RecurrenceUnit = 'day' | 'week' | 'month' | 'year';
export type ThemePreference = 'dark' | 'light' | 'system';
export type TaskPriority = 1 | 2 | 3 | 4;

export interface User {
  id: string;
  email: string;
  display_name: string;
  role: UserRole;
  scope?: AccountScope;
  created_at: string;
}

export interface AuthStatus {
  needs_bootstrap: boolean;
  registration_mode: 'invite' | 'closed';
}

export interface Reminder {
  id: string;
  task_id: string;
  remind_at: string;
  sent_at?: string;
  created_at: string;
}

export interface VAPIDKeyInfo {
  enabled: boolean;
  public_key?: string;
}

export interface APITokenInfo {
  id: string;
  name: string;
  created_at: string;
  last_used_at?: string;
}

export interface RecurrenceRule {
  mode: RecurrenceMode;
  unit: RecurrenceUnit;
  interval: number;
  day_of_month?: number;
  weekdays?: number[];
}

export interface Project {
  id: string;
  owner_user_id: string;
  name: string;
  visibility: ProjectVisibility;
  is_inbox: boolean;
  color: string;
  sort_order: number;
  created_at: string;
  updated_at: string;
  deleted_at?: string;
}

export interface Section {
  id: string;
  project_id: string;
  name: string;
  sort_order: number;
  created_at: string;
  updated_at: string;
  deleted_at?: string;
}

export interface Task {
  id: string;
  project_id: string;
  section_id?: string;
  created_by_user_id: string;
  title: string;
  code?: string; // Server-assigned short code (e.g. "FED-01"); immutable, never sent by clients.
  description?: string;
  priority?: TaskPriority; // 1 (P1 highest) .. 4 (P4 default)
  labels?: string[];
  due_date?: string; // YYYY-MM-DD
  due_time?: string; // HH:MM
  deadline_date?: string; // YYYY-MM-DD hard deadline
  recurrence?: RecurrenceRule;
  completed_at?: string;
  sort_order: number;
  created_at: string;
  updated_at: string;
  deleted_at?: string;
}

export interface Comment {
  id: string;
  task_id: string;
  author_user_id?: string | null;
  author_name: string;
  body: string;
  created_at: string;
  updated_at: string;
  deleted_at?: string | null;
}

export type SyncMutationType =
  | 'project.upsert'
  | 'project.delete'
  | 'section.upsert'
  | 'section.delete'
  | 'task.upsert'
  | 'task.complete'
  | 'task.reopen'
  | 'task.delete'
  | 'task.restore'
  | 'comment.upsert'
  | 'comment.delete';

export interface SyncMutation {
  mutation_id: string;
  type: SyncMutationType;
  entity_id: string;
  name?: string;
  visibility?: ProjectVisibility;
  color?: string;
  project_id?: string;
  section_id?: string;
  clear_section?: boolean;
  title?: string;
  description?: string;
  priority?: TaskPriority;
  labels?: string[];
  due_date?: string;
  due_time?: string;
  clear_due?: boolean;
  deadline_date?: string;
  clear_deadline?: boolean;
  recurrence?: RecurrenceRule;
  clear_recurrence?: boolean;
  sort_order?: number;
  task_id?: string;
  body?: string;
}

export interface SyncPullResponse {
  cursor: number;
  projects: Project[];
  sections: Section[];
  tasks: Task[];
  comments?: Comment[]; // Omitted by servers that predate task comments.
  revoked_project_ids?: string[];
}

export interface SyncPushResponse {
  cursor: number;
  results: Array<{
    mutation_id: string;
    status: 'applied' | 'already_applied' | 'rejected';
    sync_seq: number;
    error?: string;
  }>;
}

export interface LocalState {
  user_id?: string;
  cursor: number;
  projects: Project[];
  sections: Section[];
  tasks: Task[];
  comments: Comment[];
  /** Set once a server response carried comments; until then every pull starts from cursor 0. */
  comments_loaded?: boolean;
  outbox: SyncMutation[];
}

export type ActiveView =
  | { kind: 'today' }
  | { kind: 'inbox' }
  | { kind: 'upcoming' }
  | { kind: 'project'; projectId: string };

export interface ProjectShareOwner {
  user_id: string;
  email: string;
  display_name: string;
}

export interface ProjectShareMember {
  user_id: string;
  email: string;
  display_name: string;
  role: string;
  created_at: string;
}

export interface ProjectSharePendingInvite {
  id: string;
  invitee_email: string;
  status: string;
  created_at: string;
}

export interface ProjectSharesResponse {
  owner: ProjectShareOwner;
  members: ProjectShareMember[];
  pending_invites: ProjectSharePendingInvite[];
}

export type ShareProjectResponse =
  | {
      kind: 'project_invite';
      invite: ProjectSharePendingInvite;
    }
  | {
      kind: 'account_invite';
      invite_url: string;
      token: string;
      expires_at: string;
      remaining_quota: number;
    };

export interface IncomingProjectInvite {
  id: string;
  project_id: string;
  project_name: string;
  project_color: string;
  invited_by_name: string;
  invited_by_email: string;
  created_at: string;
}
