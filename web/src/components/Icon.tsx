/** Outlines on a 24x24 grid. One stroke width for all, so they look like one set. */
const ICON_PATHS = {
  today:
    'M8 12a4 4 0 1 0 8 0a4 4 0 1 0-8 0M12 2.5v2M12 19.5v2M2.5 12h2M19.5 12h2M5.3 5.3l1.4 1.4M17.3 17.3l1.4 1.4M5.3 18.7l1.4-1.4M17.3 6.7l1.4-1.4',
  lists: 'M4 6h16M4 12h16M4 18h16',
  plus: 'M12 5v14M5 12h14',
  close: 'M6 6l12 12M18 6L6 18',
  search: 'M4 10.5a6.5 6.5 0 1 0 13 0a6.5 6.5 0 1 0-13 0M15.3 15.3L20.5 20.5',
  share: 'M5 8a4 4 0 1 0 8 0a4 4 0 1 0-8 0M2 20.5V20a6 6 0 0 1 6-6h2a6 6 0 0 1 6 6v.5M19 8v6M16 11h6',
  edit: 'M4 20l1-4.5L16.5 4a2.1 2.1 0 0 1 3 0l.5.5a2.1 2.1 0 0 1 0 3L8.5 19 4 20ZM14.5 6l3.5 3.5',
  settings:
    'M10.4 5L10.4 2.1L13.6 2.1L13.6 5L15.8 5.9L17.9 3.9L20.1 6.1L18.1 8.2L19 10.4L21.9 10.4L21.9 13.6L19 13.6L18.1 15.8L20.1 17.9L17.9 20.1L15.8 18.1L13.6 19L13.6 21.9L10.4 21.9L10.4 19L8.2 18.1L6.1 20.1L3.9 17.9L5.9 15.8L5 13.6L2.1 13.6L2.1 10.4L5 10.4L5.9 8.2L3.9 6.1L6.1 3.9L8.2 5.9ZM9 12a3 3 0 1 0 6 0a3 3 0 1 0-6 0',
  calendar: 'M6 5h12a3 3 0 0 1 3 3v10a3 3 0 0 1-3 3H6a3 3 0 0 1-3-3V8a3 3 0 0 1 3-3ZM3 10h18M8 2.5v4M16 2.5v4',
};

/** Decorative: the button around it carries the accessible name. */
export function Icon({ name, size = 15 }: { name: keyof typeof ICON_PATHS; size?: number }) {
  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="2"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      <path d={ICON_PATHS[name]} />
    </svg>
  );
}
