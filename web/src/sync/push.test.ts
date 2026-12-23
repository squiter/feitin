import { describe, expect, it } from 'vitest';
import { formatReminderDateTime, urlBase64ToUint8Array } from './push';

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
