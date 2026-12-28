import { afterEach, describe, expect, it, vi } from 'vitest';
import { activateBrowserPush, formatReminderDateTime, urlBase64ToUint8Array } from './push';

describe('Web Push activation', () => {
  afterEach(() => {
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });

  function browser(requestPermission: () => Promise<string>) {
    const payload = { endpoint: 'https://push.example.com/device', keys: { p256dh: 'public', auth: 'sample' } };
    const pushManager = { getSubscription: vi.fn(async () => ({ toJSON: () => payload })) };
    const serviceWorker = { getRegistration: async () => ({}), ready: Promise.resolve({ pushManager }) };
    vi.stubGlobal('window', globalThis);
    vi.stubGlobal('Notification', { permission: 'default', requestPermission });
    vi.stubGlobal('navigator', { userAgent: 'Android', serviceWorker });
    return { payload, serviceWorker, pushManager };
  }

  it('releases a silent permission request, retries and ignores late approval of the first tap', async () => {
    vi.useFakeTimers();
    let grant!: (result: string) => void;
    const pending = new Promise<string>((resolve) => { grant = resolve; });
    const request = vi.fn().mockReturnValueOnce(pending).mockResolvedValue('granted');
    const { payload, pushManager } = browser(request);
    const save = vi.fn().mockResolvedValue(undefined);
    const attempt = activateBrowserPush('SGVsbG8', save);
    expect(request).toHaveBeenCalledOnce();
    const result = expect(attempt).rejects.toThrow('Ajustes do Android');
    await vi.advanceTimersByTimeAsync(21000);
    await result;
    await activateBrowserPush('SGVsbG8', save);
    grant('granted');
    await vi.runAllTimersAsync();
    expect(pushManager.getSubscription).toHaveBeenCalledOnce();
    expect(save).toHaveBeenCalledOnce();
    expect(save).toHaveBeenCalledWith(payload, expect.any(AbortSignal));
  });

  it.each(['default', 'denied'])('explains how to recover from %s permission', async (permission) => {
    browser(async () => permission);
    const save = vi.fn();
    await expect(activateBrowserPush('SGVsbG8', save)).rejects.toThrow('Ajustes do Android');
    expect(save).not.toHaveBeenCalled();
  });

  it('stops waiting for an inactive worker even after permission is granted', async () => {
    vi.useFakeTimers();
    const { serviceWorker } = browser(async () => 'granted');
    serviceWorker.ready = new Promise(() => {});
    const result = expect(activateBrowserPush('SGVsbG8', vi.fn())).rejects.toThrow('não respondeu');
    await vi.advanceTimersByTimeAsync(21000);
    await result;
  });
});

describe('Web Push helpers', () => {
  it('decodes URL-safe base64 VAPID keys into Uint8Array', () => {
    // "Hello" in base64url is "SGVsbG8"
    const bytes = urlBase64ToUint8Array('SGVsbG8');
    expect(Array.from(bytes)).toEqual([72, 101, 108, 108, 111]);
  });

  it('formats RFC3339 timestamps as dd-mm-yyyy HH:MM', () => {
    const dt = new Date(2026, 11, 23, 17, 30, 0);
    expect(formatReminderDateTime(dt.toISOString())).toBe('23-12-2026 17:30');
  });
});
