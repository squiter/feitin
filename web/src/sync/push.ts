export interface PushSupportInfo {
  supported: boolean;
  needsIOSInstall: boolean;
  permission: NotificationPermission | 'unsupported';
}

export function urlBase64ToUint8Array(base64String: string): Uint8Array<ArrayBuffer> {
  const padding = '='.repeat((4 - (base64String.length % 4)) % 4);
  const base64 = (base64String + padding).replace(/-/g, '+').replace(/_/g, '/');
  const rawData = atob(base64);
  const buffer = new ArrayBuffer(rawData.length);
  const outputArray = new Uint8Array(buffer);
  for (let i = 0; i < rawData.length; i++) {
    outputArray[i] = rawData.charCodeAt(i);
  }
  return outputArray;
}

export function getPushSupportInfo(): PushSupportInfo {
  if (typeof window === 'undefined' || typeof navigator === 'undefined') {
    return { supported: false, needsIOSInstall: false, permission: 'unsupported' };
  }

  const ua = navigator.userAgent || '';
  const isIOS = /iPad|iPhone|iPod/i.test(ua);
  const isStandalone =
    window.matchMedia?.('(display-mode: standalone)').matches ||
    (navigator as unknown as { standalone?: boolean }).standalone === true;

  if (isIOS && !isStandalone) {
    return { supported: false, needsIOSInstall: true, permission: 'unsupported' };
  }

  const supported = 'serviceWorker' in navigator && 'PushManager' in window && 'Notification' in window;
  return {
    supported,
    needsIOSInstall: false,
    permission: supported ? Notification.permission : 'unsupported',
  };
}

export async function getActiveBrowserSubscription(): Promise<PushSubscription | null> {
  if (!('serviceWorker' in navigator)) return null;
  const reg = await navigator.serviceWorker.getRegistration();
  if (!reg?.pushManager) return null;
  return reg.pushManager.getSubscription();
}

type PushRegistration = { endpoint: string; keys: { p256dh: string; auth: string } };

export async function activateBrowserPush(
  vapidPublicKey: string,
  save: (subscription: PushRegistration, signal: AbortSignal) => Promise<void>,
): Promise<void> {
  const controller = new AbortController();
  const { signal } = controller;
  const permissionHelp = /Android/i.test(navigator.userAgent)
    ? 'Permita notificações para este site no navegador e para o navegador em Ajustes do Android. Depois, tente novamente.'
    : 'Confira a permissão de notificações deste site e do navegador nos ajustes do aparelho. Depois, tente novamente.';
  let timeoutMessage = permissionHelp;
  let timer: number | undefined;
  const deadline = new Promise<never>((_, reject) => {
    timer = window.setTimeout(() => {
      reject(new Error(timeoutMessage));
      controller.abort();
    }, 20000);
  });

  async function activate() {
    // Keep the permission call in the tap handler, before any asynchronous work.
    const permission = Notification.permission === 'default'
      ? await Notification.requestPermission()
      : Notification.permission;
    if (permission !== 'granted') throw new Error(permissionHelp);
    signal.throwIfAborted();
    timeoutMessage = 'O serviço de notificações não respondeu. Confira sua conexão e tente novamente.';
    const registration = await navigator.serviceWorker.getRegistration();
    signal.throwIfAborted();
    if (!registration) await navigator.serviceWorker.register('/sw.js');
    const { pushManager } = await navigator.serviceWorker.ready;
    signal.throwIfAborted();
    const existing = await pushManager.getSubscription();
    signal.throwIfAborted();
    const sub = existing ?? await pushManager.subscribe({
      userVisibleOnly: true,
      applicationServerKey: urlBase64ToUint8Array(vapidPublicKey),
    });
    // Browser permission and PushManager promises cannot themselves be cancelled.
    signal.throwIfAborted();
    const { endpoint, keys } = sub.toJSON();
    if (!endpoint || !keys?.p256dh || !keys?.auth) {
      throw new Error('Inscrição de Web Push retornou chaves incompletas.');
    }
    await save({ endpoint, keys: { p256dh: keys.p256dh, auth: keys.auth } }, signal);
  }

  try {
    await Promise.race([activate(), deadline]);
  } catch (error) {
    if (error instanceof DOMException && error.name === 'NotAllowedError') throw new Error(permissionHelp);
    throw error;
  } finally {
    window.clearTimeout(timer);
  }
}

export async function unsubscribeBrowserPush(): Promise<string | null> {
  const sub = await getActiveBrowserSubscription();
  if (!sub) return null;
  const endpoint = sub.endpoint;
  await sub.unsubscribe();
  return endpoint;
}

export function formatReminderDateTime(isoRFC3339: string): string {
  const dt = new Date(isoRFC3339);
  if (Number.isNaN(dt.getTime())) return isoRFC3339;
  const dd = String(dt.getDate()).padStart(2, '0');
  const mm = String(dt.getMonth() + 1).padStart(2, '0');
  const yyyy = dt.getFullYear();
  const hh = String(dt.getHours()).padStart(2, '0');
  const min = String(dt.getMinutes()).padStart(2, '0');
  return `${dd}-${mm}-${yyyy} ${hh}:${min}`;
}
