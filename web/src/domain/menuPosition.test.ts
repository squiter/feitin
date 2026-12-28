import { describe, expect, it } from 'vitest';
import { placeMenu, placeSubmenu } from './menuPosition';

const viewport = { width: 1000, height: 700 };
const menu = { width: 220, height: 340 };

describe('placeMenu', () => {
  it('opens at the pointer when there is room', () => {
    expect(placeMenu({ x: 300, y: 100 }, menu, viewport)).toEqual({ x: 300, y: 100 });
  });

  it('stays inside the viewport near the bottom-right corner', () => {
    expect(placeMenu({ x: 990, y: 690 }, menu, viewport)).toEqual({ x: 772, y: 352 });
  });

  it('keeps the top of the menu visible in a viewport shorter than the menu', () => {
    expect(placeMenu({ x: 300, y: 100 }, menu, { width: 1000, height: 200 }).y).toBe(8);
  });
});

describe('placeSubmenu', () => {
  const submenu = { width: 200, height: 160 };

  it('opens to the right of the menu', () => {
    expect(placeSubmenu({ left: 300, right: 520, top: 200 }, submenu, viewport)).toEqual({ x: 520, y: 200 });
  });

  it('flips to the left when the right side has no room', () => {
    expect(placeSubmenu({ left: 772, right: 992, top: 200 }, submenu, viewport)).toEqual({ x: 572, y: 200 });
  });

  it('moves up instead of leaving the bottom of the viewport', () => {
    expect(placeSubmenu({ left: 300, right: 520, top: 650 }, submenu, viewport).y).toBe(532);
  });
});
