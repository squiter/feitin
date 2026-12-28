import { useEffect, useLayoutEffect, useRef, useState, type KeyboardEvent, type ReactNode } from 'react';
import type { Project, Task, TaskPriority } from '../domain/types';
import { placeMenu, placeSubmenu, type Point } from '../domain/menuPosition';
import { addDaysISO, nextSaturdayISO, todayISO } from '../domain/views';

type Submenu = 'project' | 'priority';

const SUBMENU_HOVER_DELAY_MS = 140;
const PRIORITIES: TaskPriority[] = [1, 2, 3, 4];

interface TaskContextMenuProps {
  task: Task;
  position: Point;
  projects: Project[];
  onClose: () => void;
  /** Right-click outside the menu, so another task can take it over. */
  onContextMenuOutside: (position: Point) => void;
  onToggleComplete: () => void;
  onOpenDetails: () => void;
  onReschedule: (dueDate: string) => void;
  onClearDue: () => void;
  onMove: (projectId: string) => void;
  onSetPriority: (priority: TaskPriority) => void;
  onDelete: () => void;
}

/** Menu items of one level, without those of an open submenu. */
function itemsOf(menu: HTMLElement | null): HTMLElement[] {
  if (!menu) return [];
  return Array.from(menu.querySelectorAll<HTMLElement>('[role^="menuitem"]')).filter(
    (item) => item.closest('[role="menu"]') === menu,
  );
}

export function TaskContextMenu({
  task,
  position,
  projects,
  onClose,
  onContextMenuOutside,
  onToggleComplete,
  onOpenDetails,
  onReschedule,
  onClearDue,
  onMove,
  onSetPriority,
  onDelete,
}: TaskContextMenuProps) {
  const menuRef = useRef<HTMLDivElement | null>(null);
  const submenuRef = useRef<HTMLDivElement | null>(null);
  const triggerRefs = useRef<Record<Submenu, HTMLButtonElement | null>>({ project: null, priority: null });
  const hoverTimerRef = useRef<number | null>(null);
  const focusSubmenuRef = useRef(false);
  const [openSubmenu, setOpenSubmenu] = useState<Submenu | null>(null);

  const today = todayISO();
  const isDone = Boolean(task.completed_at);

  useLayoutEffect(() => {
    const menu = menuRef.current;
    if (!menu) return;
    const viewport = { width: window.innerWidth, height: window.innerHeight };
    const { x, y } = placeMenu(position, menu.getBoundingClientRect(), viewport);
    menu.style.left = `${x}px`;
    menu.style.top = `${y}px`;
  }, [position, isDone]);

  useLayoutEffect(() => {
    const submenu = submenuRef.current;
    const menu = menuRef.current;
    const trigger = openSubmenu ? triggerRefs.current[openSubmenu] : null;
    if (!submenu || !menu || !trigger) return;
    const { left, right } = menu.getBoundingClientRect();
    const { x, y } = placeSubmenu(
      { left, right, top: trigger.getBoundingClientRect().top },
      submenu.getBoundingClientRect(),
      { width: window.innerWidth, height: window.innerHeight },
    );
    submenu.style.left = `${x}px`;
    submenu.style.top = `${y}px`;
    if (focusSubmenuRef.current) {
      focusSubmenuRef.current = false;
      itemsOf(submenu)[0]?.focus();
    }
  }, [openSubmenu]);

  useEffect(() => {
    const previousFocus = document.activeElement as HTMLElement | null;
    menuRef.current?.focus({ preventScroll: true });
    return () => {
      if (hoverTimerRef.current !== null) window.clearTimeout(hoverTimerRef.current);
      previousFocus?.focus({ preventScroll: true });
    };
  }, []);

  useEffect(() => {
    window.addEventListener('resize', onClose);
    window.addEventListener('blur', onClose);
    return () => {
      window.removeEventListener('resize', onClose);
      window.removeEventListener('blur', onClose);
    };
  }, [onClose]);

  function cancelHover() {
    if (hoverTimerRef.current !== null) {
      window.clearTimeout(hoverTimerRef.current);
      hoverTimerRef.current = null;
    }
  }

  // The delay lets the pointer cross other items on its way to an open submenu.
  function hoverItem(submenu: Submenu | null) {
    cancelHover();
    hoverTimerRef.current = window.setTimeout(() => setOpenSubmenu(submenu), SUBMENU_HOVER_DELAY_MS);
  }

  function openWithKeyboard(submenu: Submenu) {
    cancelHover();
    if (openSubmenu === submenu) {
      itemsOf(submenuRef.current)[0]?.focus();
      return;
    }
    focusSubmenuRef.current = true;
    setOpenSubmenu(submenu);
  }

  function closeSubmenu() {
    if (!openSubmenu) return;
    cancelHover();
    triggerRefs.current[openSubmenu]?.focus();
    setOpenSubmenu(null);
  }

  function run(action: () => void) {
    onClose();
    action();
  }

  function handleKeyDown(e: KeyboardEvent<HTMLDivElement>) {
    if (e.metaKey || e.ctrlKey || e.altKey) {
      onClose();
      return;
    }
    // Global single-key shortcuts must not act on tasks behind the menu.
    e.stopPropagation();
    const active = document.activeElement as HTMLElement | null;
    const inSubmenu = Boolean(submenuRef.current?.contains(active));
    const items = itemsOf(inSubmenu ? submenuRef.current : menuRef.current);
    const index = active ? items.indexOf(active) : -1;
    const submenu = active?.dataset.submenu as Submenu | undefined;

    switch (e.key) {
      case 'ArrowDown':
        items[(index + 1) % items.length]?.focus();
        break;
      case 'ArrowUp':
        items[index <= 0 ? items.length - 1 : index - 1]?.focus();
        break;
      case 'Home':
        items[0]?.focus();
        break;
      case 'End':
        items[items.length - 1]?.focus();
        break;
      case 'ArrowRight':
        if (submenu) openWithKeyboard(submenu);
        break;
      case 'ArrowLeft':
        if (inSubmenu) closeSubmenu();
        break;
      case 'Enter':
      case ' ':
        if (submenu) openWithKeyboard(submenu);
        else if (index >= 0) active?.click();
        break;
      case 'Escape':
        if (inSubmenu) closeSubmenu();
        else onClose();
        break;
      case 'Tab':
        onClose();
        break;
      default:
        return;
    }
    e.preventDefault();
  }

  const item = (label: ReactNode, action: () => void, className = '') => (
    <button
      type="button"
      role="menuitem"
      tabIndex={-1}
      className={`context-menu-item ${className}`}
      onPointerEnter={(e) => {
        e.currentTarget.focus({ preventScroll: true });
        hoverItem(null);
      }}
      onClick={() => run(action)}
    >
      {label}
    </button>
  );

  const submenuTrigger = (submenu: Submenu, label: string) => (
    <button
      ref={(el) => {
        triggerRefs.current[submenu] = el;
      }}
      type="button"
      role="menuitem"
      tabIndex={-1}
      aria-haspopup="menu"
      aria-expanded={openSubmenu === submenu}
      data-submenu={submenu}
      className="context-menu-item"
      onPointerEnter={(e) => {
        e.currentTarget.focus({ preventScroll: true });
        hoverItem(submenu);
      }}
      onClick={() => {
        cancelHover();
        setOpenSubmenu(submenu);
      }}
    >
      {label}
      <span className="context-menu-end" aria-hidden="true">
        ›
      </span>
    </button>
  );

  const choice = (key: string | number, label: ReactNode, checked: boolean, action: () => void) => (
    <button
      key={key}
      type="button"
      role="menuitemradio"
      aria-checked={checked}
      tabIndex={-1}
      className="context-menu-item"
      onPointerEnter={(e) => e.currentTarget.focus({ preventScroll: true })}
      onClick={() => run(checked ? () => {} : action)}
    >
      {label}
      {checked && (
        <span className="context-menu-end" aria-hidden="true">
          ✓
        </span>
      )}
    </button>
  );

  return (
    <div
      className="context-menu-layer"
      onClick={(e) => {
        if (e.target === e.currentTarget) onClose();
      }}
      onContextMenu={(e) => {
        e.preventDefault();
        if (e.target === e.currentTarget) onContextMenuOutside({ x: e.clientX, y: e.clientY });
      }}
    >
      <div
        ref={menuRef}
        className="context-menu"
        role="menu"
        aria-label={`Ações de ${task.title}`}
        tabIndex={-1}
        onKeyDown={handleKeyDown}
      >
        {item(isDone ? 'Reabrir' : 'Concluir', onToggleComplete)}
        {item('Abrir detalhes', onOpenDetails)}
        {!isDone && (
          <>
            <div className="context-menu-separator" role="separator" />
            {item('Hoje', () => onReschedule(today))}
            {item('Amanhã', () => onReschedule(addDaysISO(today, 1)))}
            {item('Sábado', () => onReschedule(nextSaturdayISO(today)))}
            {item('Daqui a 1 semana', () => onReschedule(addDaysISO(today, 7)))}
            {task.due_date && item('Remover data', onClearDue)}
            <div className="context-menu-separator" role="separator" />
            {submenuTrigger('project', 'Mover para lista')}
            {submenuTrigger('priority', 'Prioridade')}
          </>
        )}
        <div className="context-menu-separator" role="separator" />
        {item('Excluir', onDelete, 'danger')}

        {openSubmenu && !isDone && (
          <div
            key={openSubmenu}
            ref={submenuRef}
            className="context-menu"
            role="menu"
            aria-label={openSubmenu === 'project' ? 'Mover para lista' : 'Prioridade'}
            onPointerEnter={cancelHover}
          >
            {openSubmenu === 'project'
              ? projects.map((p) =>
                  choice(
                    p.id,
                    <>
                      <span className="icon-dot" style={{ background: p.is_inbox ? 'var(--cyan)' : p.color || 'var(--purple)' }} />
                      <span className="context-menu-label">{p.is_inbox ? 'Caixa de Entrada' : p.name}</span>
                    </>,
                    p.id === task.project_id,
                    () => onMove(p.id),
                  ),
                )
              : PRIORITIES.map((p) =>
                  choice(
                    p,
                    p === 4 ? 'P4 (padrão)' : <span className={`prio-badge prio-${p}`}>P{p}</span>,
                    p === (task.priority ?? 4),
                    () => onSetPriority(p),
                  ),
                )}
          </div>
        )}
      </div>
    </div>
  );
}
