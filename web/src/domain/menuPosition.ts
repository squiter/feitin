export interface Size {
  width: number;
  height: number;
}

export interface Point {
  x: number;
  y: number;
}

const EDGE_MARGIN = 8;

function clamp(value: number, size: number, viewportSize: number): number {
  return Math.max(EDGE_MARGIN, Math.min(value, viewportSize - size - EDGE_MARGIN));
}

/** Places a menu at the pointer, shifted just enough to stay inside the viewport. */
export function placeMenu(pointer: Point, menu: Size, viewport: Size): Point {
  return {
    x: clamp(pointer.x, menu.width, viewport.width),
    y: clamp(pointer.y, menu.height, viewport.height),
  };
}

/** Places a submenu to the right of its menu, or to the left when the right side has no room. */
export function placeSubmenu(
  parent: { left: number; right: number; top: number },
  submenu: Size,
  viewport: Size,
): Point {
  const fitsRight = parent.right + submenu.width + EDGE_MARGIN <= viewport.width;
  return {
    x: clamp(fitsRight ? parent.right : parent.left - submenu.width, submenu.width, viewport.width),
    y: clamp(parent.top, submenu.height, viewport.height),
  };
}
