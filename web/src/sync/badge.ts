/** Shows `count` on the installed app's icon; zero clears it. Browsers without the Badging API ignore it. */
export function updateAppBadge(count: number): void {
  if (!('setAppBadge' in navigator)) return;
  const update = count > 0 ? navigator.setAppBadge(count) : navigator.clearAppBadge();
  // Rejects when the platform cannot show a badge, e.g. without notification permission.
  update.catch(() => {});
}
