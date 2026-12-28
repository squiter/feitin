import { useCallback, useEffect, useLayoutEffect, useRef, useState } from 'react';
import type { Task } from '../domain/types';

export type DropTarget =
  | { kind: 'task'; taskId: string; position: 'before' | 'after' }
  | { kind: 'section'; projectId: string; sectionId: string | undefined }
  | { kind: 'day'; date: string }
  | { kind: 'nav-today' }
  | { kind: 'nav-project'; projectId: string };

export interface ActiveDrag {
  task: Task;
  width: number;
}

interface PendingPointer {
  task: Task;
  pointerId: number;
  pointerType: string;
  fromHandle: boolean;
  startX: number;
  startY: number;
  offsetX: number;
  offsetY: number;
  width: number;
  started: boolean;
  longPressTimer: number | null;
}

interface UseTaskDragOptions {
  onDrop: (draggedTask: Task, target: DropTarget) => void;
}

const DRAG_THRESHOLD_PX = 5;
const TOUCH_SCROLL_CANCEL_PX = 8;
const TOUCH_LONG_PRESS_MS = 280;

function sameDropTarget(a: DropTarget | null, b: DropTarget | null): boolean {
  if (a === b) return true;
  if (!a || !b || a.kind !== b.kind) return false;
  switch (a.kind) {
    case 'task':
      return b.kind === 'task' && a.taskId === b.taskId && a.position === b.position;
    case 'section':
      return b.kind === 'section' && a.projectId === b.projectId && a.sectionId === b.sectionId;
    case 'day':
      return b.kind === 'day' && a.date === b.date;
    case 'nav-today':
      return true;
    case 'nav-project':
      return b.kind === 'nav-project' && a.projectId === b.projectId;
  }
}

function hitTestDropTarget(clientX: number, clientY: number, draggedTaskId: string): DropTarget | null {
  // 1. Sidebar navigation targets (highest priority when pointer is over sidebar)
  const navEls = document.querySelectorAll<HTMLElement>('[data-drop-nav]');
  for (const el of navEls) {
    const r = el.getBoundingClientRect();
    if (clientX >= r.left && clientX <= r.right && clientY >= r.top && clientY <= r.bottom) {
      const kind = el.dataset.dropNav;
      if (kind === 'today') return { kind: 'nav-today' };
      if (kind === 'project' && el.dataset.dropProjectId) {
        return { kind: 'nav-project', projectId: el.dataset.dropProjectId };
      }
    }
  }

  // 2. Direct / gap-tolerant task card hit-test
  const taskEls = Array.from(document.querySelectorAll<HTMLElement>('[data-drop-task-id]'));
  const candidateRects: Array<{ taskId: string; rect: DOMRect }> = [];
  let bestTask: { taskId: string; position: 'before' | 'after'; dist: number } | null = null;

  for (const el of taskEls) {
    const taskId = el.dataset.dropTaskId;
    if (!taskId || taskId === draggedTaskId) continue;
    const r = el.getBoundingClientRect();
    if (r.height === 0 || r.width === 0) continue;
    candidateRects.push({ taskId, rect: r });

    if (clientX < r.left - 24 || clientX > r.right + 24) continue;
    if (clientY >= r.top - 12 && clientY <= r.bottom + 12) {
      const midY = r.top + r.height / 2;
      const dist = Math.abs(clientY - midY);
      if (!bestTask || dist < bestTask.dist) {
        bestTask = {
          taskId,
          position: clientY < midY ? 'before' : 'after',
          dist,
        };
      }
    }
  }
  if (bestTask) {
    return { kind: 'task', taskId: bestTask.taskId, position: bestTask.position };
  }

  // 3. Project sections (including empty sections & unsectioned drop bar)
  const secEls = document.querySelectorAll<HTMLElement>('[data-drop-section]');
  for (const el of secEls) {
    const r = el.getBoundingClientRect();
    if (r.height === 0 || r.width === 0) continue;
    if (clientX >= r.left - 16 && clientX <= r.right + 16 && clientY >= r.top && clientY <= r.bottom) {
      const projectId = el.dataset.dropProjectId;
      if (!projectId) continue;
      const rawSec = el.dataset.dropSection;
      return {
        kind: 'section',
        projectId,
        sectionId: rawSec && rawSec !== '__none__' ? rawSec : undefined,
      };
    }
  }

  // 4. Upcoming day sections
  const dayEls = document.querySelectorAll<HTMLElement>('[data-drop-day]');
  for (const el of dayEls) {
    const r = el.getBoundingClientRect();
    if (r.height === 0 || r.width === 0) continue;
    if (clientX >= r.left - 16 && clientX <= r.right + 16 && clientY >= r.top && clientY <= r.bottom) {
      const date = el.dataset.dropDay;
      if (date) return { kind: 'day', date };
    }
  }

  // 5. Edge fallback inside the canvas scroll area: dropping slightly above the first card
  // or anywhere in empty space below the last card anchors to before-first / after-last.
  const canvas = document.querySelector<HTMLElement>('.canvas-scroll');
  if (canvas && candidateRects.length > 0) {
    const cr = canvas.getBoundingClientRect();
    if (clientX >= cr.left && clientX <= cr.right && clientY >= cr.top && clientY <= cr.bottom) {
      candidateRects.sort((a, b) => a.rect.top - b.rect.top);
      const first = candidateRects[0];
      const last = candidateRects[candidateRects.length - 1];
      if (clientY < first.rect.top) {
        return { kind: 'task', taskId: first.taskId, position: 'before' };
      }
      if (clientY > last.rect.bottom) {
        return { kind: 'task', taskId: last.taskId, position: 'after' };
      }
    }
  }

  return null;
}

export function useTaskDrag({ onDrop }: UseTaskDragOptions) {
  const [activeDrag, setActiveDrag] = useState<ActiveDrag | null>(null);
  const [dropTarget, setDropTarget] = useState<DropTarget | null>(null);

  const overlayRef = useRef<HTMLDivElement | null>(null);
  const pendingRef = useRef<PendingPointer | null>(null);
  const pointerPosRef = useRef<{ x: number; y: number; offsetX: number; offsetY: number }>({
    x: 0,
    y: 0,
    offsetX: 0,
    offsetY: 0,
  });
  const dropTargetRef = useRef<DropTarget | null>(null);
  const justDraggedRef = useRef(false);
  const onDropRef = useRef(onDrop);
  onDropRef.current = onDrop;

  const applyOverlayTransform = useCallback(() => {
    const el = overlayRef.current;
    if (!el) return;
    const { x, y, offsetX, offsetY } = pointerPosRef.current;
    el.style.transform = `translate3d(${x - offsetX}px, ${y - offsetY}px, 0) rotate(0.8deg)`;
  }, []);

  // Position overlay synchronously on mount and keep it pinned across React re-renders.
  useLayoutEffect(() => {
    if (activeDrag) {
      applyOverlayTransform();
    }
  }, [activeDrag, applyOverlayTransform]);

  const activateDrag = useCallback((p: PendingPointer) => {
    if (p.started) return;
    p.started = true;
    if (p.longPressTimer !== null) {
      window.clearTimeout(p.longPressTimer);
      p.longPressTimer = null;
    }
    window.getSelection?.()?.removeAllRanges();
    document.body.classList.add('is-dragging-task');
    setActiveDrag({
      task: p.task,
      width: p.width,
    });
    const initialTarget = hitTestDropTarget(
      pointerPosRef.current.x,
      pointerPosRef.current.y,
      p.task.id,
    );
    dropTargetRef.current = initialTarget;
    setDropTarget(initialTarget);
  }, []);

  const startPointerDrag = useCallback((e: React.PointerEvent<HTMLElement>, task: Task) => {
    // Ctrl+click opens the context menu on macOS.
    if ((e.pointerType === 'mouse' && (e.button !== 0 || e.ctrlKey)) || task.completed_at) return;
    const targetEl = e.target as HTMLElement | null;
    if (targetEl?.closest('button, input, select, a')) return;

    const fromHandle = Boolean(targetEl?.closest('.drag-handle'));
    const isTouch = e.pointerType !== 'mouse';

    // Only preventDefault on mouse or drag-handle touch; on touch card body we must let iOS
    // allow normal scrolling and tap-to-open until long-press activates.
    if (!isTouch || fromHandle) {
      e.preventDefault();
    }

    if (pendingRef.current?.longPressTimer != null) {
      window.clearTimeout(pendingRef.current.longPressTimer);
    }

    const cardEl = e.currentTarget;
    const rect = cardEl.getBoundingClientRect();
    const offsetX = e.clientX - rect.left;
    const offsetY = e.clientY - rect.top;

    pointerPosRef.current = { x: e.clientX, y: e.clientY, offsetX, offsetY };
    const pending: PendingPointer = {
      task,
      pointerId: e.pointerId,
      pointerType: e.pointerType,
      fromHandle,
      startX: e.clientX,
      startY: e.clientY,
      offsetX,
      offsetY,
      width: rect.width,
      started: false,
      longPressTimer: null,
    };

    if (isTouch && !fromHandle) {
      pending.longPressTimer = window.setTimeout(() => {
        if (pendingRef.current !== pending || pending.started) return;
        activateDrag(pending);
      }, TOUCH_LONG_PRESS_MS);
    }

    pendingRef.current = pending;
  }, [activateDrag]);

  const consumeJustDragged = useCallback((): boolean => {
    if (!justDraggedRef.current) return false;
    justDraggedRef.current = false;
    return true;
  }, []);

  useEffect(() => {
    function handlePointerMove(e: PointerEvent) {
      const p = pendingRef.current;
      if (!p || e.pointerId !== p.pointerId) return;

      pointerPosRef.current = {
        x: e.clientX,
        y: e.clientY,
        offsetX: p.offsetX,
        offsetY: p.offsetY,
      };

      if (!p.started) {
        const dx = e.clientX - p.startX;
        const dy = e.clientY - p.startY;
        const dist = Math.hypot(dx, dy);

        // Touch on card body: movement before long-press fires means the user is scrolling.
        if (p.pointerType !== 'mouse' && !p.fromHandle) {
          if (dist > TOUCH_SCROLL_CANCEL_PX) {
            if (p.longPressTimer !== null) {
              window.clearTimeout(p.longPressTimer);
            }
            pendingRef.current = null;
          }
          return;
        }

        if (dist < DRAG_THRESHOLD_PX) return;
        activateDrag(p);
      }

      e.preventDefault();
      applyOverlayTransform();

      // Gentle edge auto-scroll inside .canvas-scroll so touch users can drag across long lists.
      const canvas = document.querySelector<HTMLElement>('.canvas-scroll');
      if (canvas) {
        const cr = canvas.getBoundingClientRect();
        const edge = 64;
        if (e.clientY < cr.top + edge) {
          canvas.scrollTop -= Math.ceil(((cr.top + edge - e.clientY) / edge) * 14);
        } else if (e.clientY > cr.bottom - edge) {
          canvas.scrollTop += Math.ceil(((e.clientY - (cr.bottom - edge)) / edge) * 14);
        }
      }

      const nextTarget = hitTestDropTarget(e.clientX, e.clientY, p.task.id);
      if (!sameDropTarget(dropTargetRef.current, nextTarget)) {
        dropTargetRef.current = nextTarget;
        setDropTarget(nextTarget);
      }
    }

    function handleTouchMove(e: TouchEvent) {
      const p = pendingRef.current;
      if (p && (p.started || p.fromHandle)) {
        e.preventDefault();
      }
    }

    function handleContextMenu(e: MouseEvent) {
      if (pendingRef.current?.started || pendingRef.current?.fromHandle) {
        e.preventDefault();
      }
    }

    function finishDrag(e: PointerEvent, cancelled: boolean) {
      const p = pendingRef.current;
      if (!p || e.pointerId !== p.pointerId) return;

      if (p.longPressTimer !== null) {
        window.clearTimeout(p.longPressTimer);
      }

      const wasStarted = p.started;
      const draggedTask = p.task;
      const finalTarget = cancelled ? null : hitTestDropTarget(e.clientX, e.clientY, p.task.id) ?? dropTargetRef.current;

      pendingRef.current = null;
      dropTargetRef.current = null;
      document.body.classList.remove('is-dragging-task');

      if (wasStarted) {
        justDraggedRef.current = true;
        window.setTimeout(() => {
          justDraggedRef.current = false;
        }, 180);
        setActiveDrag(null);
        setDropTarget(null);
        if (finalTarget) {
          onDropRef.current(draggedTask, finalTarget);
        }
      }
    }

    const onUp = (e: PointerEvent) => finishDrag(e, false);
    const onCancel = (e: PointerEvent) => finishDrag(e, true);

    window.addEventListener('pointermove', handlePointerMove, { passive: false });
    window.addEventListener('touchmove', handleTouchMove, { passive: false });
    window.addEventListener('contextmenu', handleContextMenu);
    window.addEventListener('pointerup', onUp);
    window.addEventListener('pointercancel', onCancel);
    return () => {
      if (pendingRef.current?.longPressTimer != null) {
        window.clearTimeout(pendingRef.current.longPressTimer);
      }
      window.removeEventListener('pointermove', handlePointerMove);
      window.removeEventListener('touchmove', handleTouchMove);
      window.removeEventListener('contextmenu', handleContextMenu);
      window.removeEventListener('pointerup', onUp);
      window.removeEventListener('pointercancel', onCancel);
      document.body.classList.remove('is-dragging-task');
    };
  }, [activateDrag, applyOverlayTransform]);

  return {
    activeDrag,
    dropTarget,
    overlayRef,
    startPointerDrag,
    consumeJustDragged,
  };
}
