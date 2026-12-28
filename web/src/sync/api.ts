import type {
  AccountScope,
  APITokenInfo,
  AuthStatus,
  IncomingProjectInvite,
  ProjectSharesResponse,
  Reminder,
  ShareProjectResponse,
  SyncMutation,
  SyncPullResponse,
  SyncPushResponse,
  User,
  VAPIDKeyInfo,
} from '../domain/types';

export class ApiError extends Error {
  status: number;
  constructor(status: number, message: string) {
    super(message);
    this.status = status;
  }
}

async function requestJSON<T>(path: string, init: RequestInit = {}): Promise<T> {
  const res = await fetch(path, {
    credentials: 'include',
    headers: {
      ...(init.body ? { 'Content-Type': 'application/json' } : {}),
      ...(init.headers ?? {}),
    },
    ...init,
  });

  if (res.status === 204) {
    return undefined as T;
  }

  let data: Record<string, unknown> = {};
  try {
    data = (await res.json()) as Record<string, unknown>;
  } catch {
    // Non-JSON error body
  }

  if (!res.ok) {
    const msg = typeof data.error === 'string' ? data.error : `Erro HTTP ${res.status}`;
    throw new ApiError(res.status, msg);
  }
  return data as T;
}

export const api = {
  getAuthStatus(): Promise<AuthStatus> {
    return requestJSON<AuthStatus>('/api/v1/auth/status');
  },

  getMe(): Promise<{ user: User }> {
    return requestJSON<{ user: User }>('/api/v1/auth/me');
  },

  register(payload: { email: string; display_name: string; password: string; invite_token?: string }): Promise<{ user: User }> {
    return requestJSON<{ user: User }>('/api/v1/auth/register', {
      method: 'POST',
      body: JSON.stringify(payload),
    });
  },

  login(payload: { email: string; password: string }): Promise<{ user: User }> {
    return requestJSON<{ user: User }>('/api/v1/auth/login', {
      method: 'POST',
      body: JSON.stringify(payload),
    });
  },

  logout(): Promise<void> {
    return requestJSON<void>('/api/v1/auth/logout', { method: 'POST' });
  },

  createInvite(scope: AccountScope = 'household'): Promise<{ id: string; token: string; scope: AccountScope; expires_at: string }> {
    return requestJSON<{ id: string; token: string; scope: AccountScope; expires_at: string }>('/api/v1/auth/invites', {
      method: 'POST',
      body: JSON.stringify({ scope }),
    });
  },

  resetPassword(payload: { token: string; password: string }): Promise<{ user: User }> {
    return requestJSON<{ user: User }>('/api/v1/auth/reset-password', {
      method: 'POST',
      body: JSON.stringify(payload),
    });
  },

  listAdminUsers(): Promise<{ users: User[] }> {
    return requestJSON<{ users: User[] }>('/api/v1/admin/users');
  },

  listAdminBackups(): Promise<{ backups: Array<{ filename: string; size_bytes: number; created_at: string }> }> {
    return requestJSON<{ backups: Array<{ filename: string; size_bytes: number; created_at: string }> }>('/api/v1/admin/backups');
  },

  createAdminBackup(): Promise<{ backup: { filename: string; size_bytes: number; created_at: string } }> {
    return requestJSON<{ backup: { filename: string; size_bytes: number; created_at: string } }>('/api/v1/admin/backups', {
      method: 'POST',
    });
  },

  importAccountBackup(payload: unknown): Promise<{
    imported_projects: number;
    imported_sections: number;
    imported_tasks: number;
    skipped_projects: number;
    skipped_sections: number;
    skipped_tasks: number;
  }> {
    return requestJSON<{
      imported_projects: number;
      imported_sections: number;
      imported_tasks: number;
      skipped_projects: number;
      skipped_sections: number;
      skipped_tasks: number;
    }>('/api/v1/account/import', {
      method: 'POST',
      body: JSON.stringify(payload),
    });
  },

  getAdminVersion(): Promise<{
    current: string;
    latest: string;
    update_available: boolean;
    release_url: string;
  }> {
    return requestJSON<{
      current: string;
      latest: string;
      update_available: boolean;
      release_url: string;
    }>('/api/v1/admin/version');
  },

  deleteAdminUser(userId: string): Promise<void> {
    return requestJSON<void>(`/api/v1/admin/users/${encodeURIComponent(userId)}`, {
      method: 'DELETE',
    });
  },

  createPasswordResetLink(userId: string): Promise<{ id: string; token: string; expires_at: string }> {
    return requestJSON<{ id: string; token: string; expires_at: string }>(
      `/api/v1/admin/users/${encodeURIComponent(userId)}/reset-password`,
      { method: 'POST' },
    );
  },

  listAPITokens(): Promise<{ tokens: APITokenInfo[] }> {
    return requestJSON<{ tokens: APITokenInfo[] }>('/api/v1/auth/tokens');
  },

  createAPIToken(name: string): Promise<{ token: APITokenInfo; raw_token: string }> {
    return requestJSON<{ token: APITokenInfo; raw_token: string }>('/api/v1/auth/tokens', {
      method: 'POST',
      body: JSON.stringify({ name }),
    });
  },

  revokeAPIToken(tokenId: string): Promise<void> {
    return requestJSON<void>(`/api/v1/auth/tokens/${encodeURIComponent(tokenId)}`, {
      method: 'DELETE',
    });
  },

  listPasskeys(): Promise<{ passkeys: Array<{ id: string; name: string; created_at: string; last_used_at?: string }> }> {
    return requestJSON<{ passkeys: Array<{ id: string; name: string; created_at: string; last_used_at?: string }> }>('/api/v1/auth/passkeys');
  },

  beginPasskeyRegister(): Promise<{ challenge_id: string; options: unknown }> {
    return requestJSON<{ challenge_id: string; options: unknown }>('/api/v1/auth/passkeys/register/begin', {
      method: 'POST',
    });
  },

  finishPasskeyRegister(payload: {
    challenge_id: string;
    name: string;
    credential: unknown;
  }): Promise<{ passkey: { id: string; name: string; created_at: string } }> {
    return requestJSON<{ passkey: { id: string; name: string; created_at: string } }>('/api/v1/auth/passkeys/register/finish', {
      method: 'POST',
      body: JSON.stringify(payload),
    });
  },

  deletePasskey(passkeyId: string): Promise<void> {
    return requestJSON<void>(`/api/v1/auth/passkeys/${encodeURIComponent(passkeyId)}`, {
      method: 'DELETE',
    });
  },

  beginPasskeyLogin(): Promise<{ challenge_id: string; options: unknown }> {
    return requestJSON<{ challenge_id: string; options: unknown }>('/api/v1/auth/passkeys/login/begin', {
      method: 'POST',
    });
  },

  finishPasskeyLogin(payload: { challenge_id: string; credential: unknown }): Promise<{ user: User }> {
    return requestJSON<{ user: User }>('/api/v1/auth/passkeys/login/finish', {
      method: 'POST',
      body: JSON.stringify(payload),
    });
  },

  syncPull(since: number): Promise<SyncPullResponse> {
    return requestJSON<SyncPullResponse>(`/api/v1/sync/pull?since=${since}`);
  },

  syncPush(mutations: SyncMutation[]): Promise<SyncPushResponse> {
    return requestJSON<SyncPushResponse>('/api/v1/sync/push', {
      method: 'POST',
      body: JSON.stringify({ mutations }),
    });
  },

  getVAPIDPublicKey(): Promise<VAPIDKeyInfo> {
    return requestJSON<VAPIDKeyInfo>('/api/v1/push/vapid-public-key');
  },

  async hasPushSubscription(endpoint: string): Promise<boolean> {
    const data = await requestJSON<{ subscriptions: Array<{ endpoint: string }> }>('/api/v1/push/subscriptions');
    return data.subscriptions.some((sub) => sub.endpoint === endpoint);
  },

  subscribePush(payload: { endpoint: string; keys: { p256dh: string; auth: string } }, signal: AbortSignal): Promise<void> {
    return requestJSON<void>('/api/v1/push/subscriptions', {
      method: 'POST',
      signal,
      body: JSON.stringify(payload),
    });
  },

  unsubscribePush(endpoint: string): Promise<void> {
    return requestJSON<void>('/api/v1/push/subscriptions', {
      method: 'DELETE',
      body: JSON.stringify({ endpoint }),
    });
  },

  sendTestPush(): Promise<{ sent: number; pruned_endpoints: number; failed: number; last_error?: string }> {
    return requestJSON<{ sent: number; pruned_endpoints: number; failed: number; last_error?: string }>('/api/v1/push/test', {
      method: 'POST',
    });
  },

  getPushPreferences(): Promise<{ daily_digest_enabled: boolean; daily_digest_time: string }> {
    return requestJSON<{ daily_digest_enabled: boolean; daily_digest_time: string }>('/api/v1/push/preferences');
  },

  updatePushPreferences(payload: {
    daily_digest_enabled: boolean;
    daily_digest_time: string;
  }): Promise<{ daily_digest_enabled: boolean; daily_digest_time: string }> {
    return requestJSON<{ daily_digest_enabled: boolean; daily_digest_time: string }>('/api/v1/push/preferences', {
      method: 'PATCH',
      body: JSON.stringify(payload),
    });
  },

  listTaskReminders(taskId: string): Promise<{ reminders: Reminder[] }> {
    return requestJSON<{ reminders: Reminder[] }>(`/api/v1/tasks/${encodeURIComponent(taskId)}/reminders`);
  },

  createTaskReminder(taskId: string, remindAtRFC3339: string): Promise<{ reminder: Reminder }> {
    return requestJSON<{ reminder: Reminder }>(`/api/v1/tasks/${encodeURIComponent(taskId)}/reminders`, {
      method: 'POST',
      body: JSON.stringify({ remind_at: remindAtRFC3339 }),
    });
  },

  deleteReminder(reminderId: string): Promise<void> {
    return requestJSON<void>(`/api/v1/reminders/${encodeURIComponent(reminderId)}`, {
      method: 'DELETE',
    });
  },

  clearAccountData(): Promise<{ deleted_projects: number; deleted_sections: number; deleted_tasks: number }> {
    return requestJSON<{ deleted_projects: number; deleted_sections: number; deleted_tasks: number }>(
      '/api/v1/account/clear-data',
      { method: 'POST' },
    );
  },

  listProjectShares(projectId: string): Promise<ProjectSharesResponse> {
    return requestJSON<ProjectSharesResponse>(`/api/v1/projects/${encodeURIComponent(projectId)}/shares`);
  },

  shareProject(projectId: string, email: string): Promise<ShareProjectResponse> {
    return requestJSON<ShareProjectResponse>(`/api/v1/projects/${encodeURIComponent(projectId)}/shares`, {
      method: 'POST',
      body: JSON.stringify({ email }),
    });
  },

  removeProjectMember(projectId: string, userId: string): Promise<void> {
    return requestJSON<void>(`/api/v1/projects/${encodeURIComponent(projectId)}/shares/${encodeURIComponent(userId)}`, {
      method: 'DELETE',
    });
  },

  revokeProjectShareInvite(projectId: string, inviteId: string): Promise<void> {
    return requestJSON<void>(
      `/api/v1/projects/${encodeURIComponent(projectId)}/share-invites/${encodeURIComponent(inviteId)}`,
      { method: 'DELETE' },
    );
  },

  listPendingProjectInvites(): Promise<{ invites: IncomingProjectInvite[] }> {
    return requestJSON<{ invites: IncomingProjectInvite[] }>('/api/v1/project-invites');
  },

  acceptProjectShareInvite(inviteId: string): Promise<{ project_id: string }> {
    return requestJSON<{ project_id: string }>(
      `/api/v1/project-invites/${encodeURIComponent(inviteId)}/accept`,
      { method: 'POST' },
    );
  },

  declineProjectShareInvite(inviteId: string): Promise<void> {
    return requestJSON<void>(`/api/v1/project-invites/${encodeURIComponent(inviteId)}/decline`, {
      method: 'POST',
    });
  },
};
