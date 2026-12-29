import { describe, expect, it } from 'vitest';
import {
  addDaysISO,
  applyCommentMutation,
  commentsForTask,
  pullSinceCursor,
  computeReorderedIds,
  formatDateDMY,
  formatDueLabel,
  formatRecurrenceLabel,
  groupUpcomingTasks,
  hasManualSort,
  mergePullIntoState,
  nextSaturdayISO,
  nextSortOrder,
  sortTasks,
  splitTodayView,
} from './views';
import { buildCalendarDays } from '../components/DatePicker';
import { EMPTY_LOCAL_STATE, mergeOutboxes } from '../sync/idb';
import type { Comment, LocalState, SyncMutation, Task } from './types';

function makeTask(overrides: Partial<Task>): Task {
  return {
    id: 't-1',
    project_id: 'p-1',
    created_by_user_id: 'u-1',
    title: 'Sample task',
    sort_order: 0,
    created_at: '2026-06-15T10:00:00Z',
    updated_at: '2026-06-15T10:00:00Z',
    ...overrides,
  };
}

describe('date & label helpers', () => {
  it('computes relative dates and next Saturday accurately', () => {
    expect(addDaysISO('2026-06-15', 1)).toBe('2026-06-16');
    expect(addDaysISO('2026-06-30', 1)).toBe('2026-07-01');
    // 2026-06-15 is Monday -> Saturday is 2026-06-20
    expect(nextSaturdayISO('2026-06-15')).toBe('2026-06-20');
    // On Saturday itself, jumps to next Saturday (+7)
    expect(nextSaturdayISO('2026-06-20')).toBe('2026-06-27');
  });

  it('formats Portuguese due labels (dd-mm-yyyy) and recurrence descriptions', () => {
    expect(formatDateDMY('2026-12-23')).toBe('23-12-2026');
    expect(formatDueLabel('2026-06-15', '18:00', '2026-06-15')).toBe('Hoje, 18:00');
    expect(formatDueLabel('2026-06-16', undefined, '2026-06-15')).toBe('Amanhã');
    expect(formatDueLabel('2026-06-14', undefined, '2026-06-15')).toBe('Ontem');
    expect(formatDueLabel('2026-12-25', '09:00', '2026-12-23')).toBe('Em 2 dias, 09:00');
    expect(formatDueLabel('2026-12-29', undefined, '2026-12-23')).toBe('Em 6 dias');
    expect(formatDueLabel('2026-12-20', undefined, '2026-12-23')).toBe('Há 3 dias');
    expect(formatDueLabel('2026-12-30', undefined, '2026-12-23')).toBe('30-12-2026');
    expect(formatDueLabel('2026-12-16', undefined, '2026-12-23')).toBe('16-12-2026');

    expect(formatRecurrenceLabel({ mode: 'fixed', unit: 'month', interval: 1, day_of_month: 10 })).toBe('todo dia 10');
    expect(formatRecurrenceLabel({ mode: 'after_completion', unit: 'week', interval: 2 })).toBe(
      'após concluir · a cada 2 sem',
    );
  });

  it('builds aligned 7-column calendar grids and reorders dragged task IDs', () => {
    // December 2026 has 31 days; grid must be a multiple of 7 and contain 2026-12-23 inMonth.
    const cells = buildCalendarDays(2026, 11);
    expect(cells.length % 7).toBe(0);
    expect(cells.find((c) => c.iso === '2026-12-23')?.inMonth).toBe(true);
    expect(cells.filter((c) => c.inMonth)).toHaveLength(31);

    expect(computeReorderedIds(['a', 'b', 'c'], 'c', 'a', 'before')).toEqual(['c', 'a', 'b']);
    expect(computeReorderedIds(['a', 'b', 'c'], 'a', 'c', 'after')).toEqual(['b', 'c', 'a']);
    expect(computeReorderedIds(['a', 'b'], 'a', 'b', 'after')).toEqual(['b', 'a']);
    expect(computeReorderedIds(['a', 'b'], 'b', 'a', 'before')).toEqual(['b', 'a']);
  });

  it('sorts automatically by scheduled date/time -> priority (P1..P4) -> created_at when sort_order is 0', () => {
    const tasks: Task[] = [
      makeTask({ id: 'p4-later', due_date: '2026-12-25', priority: 4, sort_order: 0, created_at: '2026-12-20T10:00:00Z' }),
      makeTask({ id: 'p3-today-b', due_date: '2026-12-23', priority: 3, sort_order: 0, created_at: '2026-12-20T12:00:00Z' }),
      makeTask({ id: 'p1-today', due_date: '2026-12-23', priority: 1, sort_order: 0, created_at: '2026-12-20T15:00:00Z' }),
      makeTask({ id: 'p3-today-a', due_date: '2026-12-23', priority: 3, sort_order: 0, created_at: '2026-12-20T09:00:00Z' }),
      makeTask({ id: 'no-date-p1', priority: 1, sort_order: 0, created_at: '2026-12-20T08:00:00Z' }),
    ];
    expect(hasManualSort(tasks)).toBe(false);
    expect(sortTasks(tasks).map((t) => t.id)).toEqual([
      'p1-today',
      'p3-today-a',
      'p3-today-b',
      'p4-later',
      'no-date-p1',
    ]);
  });

  it('respects manual sort_order (> 0) for dragged tasks and detects hasManualSort', () => {
    const tasks: Task[] = [
      makeTask({ id: 'second', due_date: '2026-12-23', due_time: '09:00', priority: 1, sort_order: 30 }),
      makeTask({ id: 'first', due_date: '2026-12-23', due_time: '18:00', priority: 4, sort_order: 10 }),
      makeTask({ id: 'middle', due_date: '2026-12-23', priority: 2, sort_order: 20 }),
    ];
    expect(hasManualSort(tasks)).toBe(true);
    const todayRes = splitTodayView(tasks, '2026-12-23');
    expect(todayRes.todayTasks.map((t) => t.id)).toEqual(['first', 'middle', 'second']);
    expect(nextSortOrder(tasks)).toBe(31);
  });
});

describe('view projections', () => {
  it('splits Today view into overdue, today, and completedToday while ignoring deleted tasks', () => {
    const tasks: Task[] = [
      makeTask({ id: 'overdue', due_date: '2026-06-14' }),
      makeTask({ id: 'today', due_date: '2026-06-15', due_time: '14:00' }),
      makeTask({ id: 'future', due_date: '2026-06-20' }),
      makeTask({ id: 'done-today', due_date: '2026-06-15', completed_at: '2026-06-15T12:00:00Z' }),
      makeTask({ id: 'deleted', due_date: '2026-06-15', deleted_at: '2026-06-15T11:00:00Z' }),
    ];

    const res = splitTodayView(tasks, '2026-06-15');
    expect(res.overdue.map((t) => t.id)).toEqual(['overdue']);
    expect(res.todayTasks.map((t) => t.id)).toEqual(['today']);
    expect(res.completedToday.map((t) => t.id)).toEqual(['done-today']);
  });

  it('groups Upcoming view by ascending date starting from today', () => {
    const tasks: Task[] = [
      makeTask({ id: 't2', due_date: '2026-06-20' }),
      makeTask({ id: 't1', due_date: '2026-06-15' }),
      makeTask({ id: 't3', due_date: '2026-06-20' }),
      makeTask({ id: 'past', due_date: '2026-06-10' }),
    ];

    const groups = groupUpcomingTasks(tasks, '2026-06-15');
    expect(groups.map((g) => g.date)).toEqual(['2026-06-15', '2026-06-20']);
    expect(groups[1].tasks.map((t) => t.id)).toEqual(['t2', 't3']);
  });
});

describe('mergePullIntoState', () => {
  it('merges deltas by ID, preserves tombstones, and advances cursor monotonically', () => {
    const initial: LocalState = {
      cursor: 5,
      projects: [],
      sections: [],
      tasks: [makeTask({ id: 't1', title: 'Old' })],
      comments: [],
      outbox: [],
    };

    const merged = mergePullIntoState(initial, {
      cursor: 8,
      projects: [],
      sections: [],
      tasks: [
        makeTask({ id: 't1', title: 'Deleted', deleted_at: '2026-06-15T12:00:00Z' }),
        makeTask({ id: 't2', title: 'New' }),
      ],
    });

    expect(merged.cursor).toBe(8);
    expect(merged.tasks).toHaveLength(2);
    expect(merged.tasks.find((t) => t.id === 't1')?.deleted_at).toBe('2026-06-15T12:00:00Z');
    expect(merged.tasks.find((t) => t.id === 't2')?.title).toBe('New');
  });

  it('does not overwrite local optimistic edits that still have pending outbox mutations', () => {
    const initial: LocalState = {
      cursor: 5,
      projects: [],
      sections: [],
      tasks: [makeTask({ id: 't1', due_date: '2026-12-23' })],
      comments: [],
      outbox: [{ mutation_id: 'm1', type: 'task.upsert', entity_id: 't1', due_date: '2026-12-23' }],
    };

    const merged = mergePullIntoState(initial, {
      cursor: 6,
      projects: [],
      sections: [],
      tasks: [makeTask({ id: 't1', due_date: undefined })],
    });

    expect(merged.tasks.find((t) => t.id === 't1')?.due_date).toBe('2026-12-23');
  });

  it('evicts revoked shared projects along with their sections and tasks', () => {
    const initial: LocalState = {
      cursor: 5,
      projects: [
        {
          id: 'p-revoked',
          owner_user_id: 'u1',
          name: 'Former Shared',
          visibility: 'shared',
          is_inbox: false,
          color: '#a5ff90',
          sort_order: 1,
          created_at: '2026-06-15T10:00:00Z',
          updated_at: '2026-06-15T10:00:00Z',
        },
      ],
      sections: [
        {
          id: 's-revoked',
          project_id: 'p-revoked',
          name: 'Sec',
          sort_order: 0,
          created_at: '2026-06-15T10:00:00Z',
          updated_at: '2026-06-15T10:00:00Z',
        },
      ],
      tasks: [makeTask({ id: 't-revoked', project_id: 'p-revoked' }), makeTask({ id: 't-keep', project_id: 'p-other' })],
      comments: [],
      outbox: [],
    };

    const merged = mergePullIntoState(initial, {
      cursor: 6,
      projects: [],
      sections: [],
      tasks: [],
      revoked_project_ids: ['p-revoked'],
    });

    expect(merged.projects).toHaveLength(0);
    expect(merged.sections).toHaveLength(0);
    expect(merged.tasks.map((t) => t.id)).toEqual(['t-keep']);
  });

  it('deduplicates and preserves order when merging IndexedDB outbox with localStorage mirror', () => {
    const merged = mergeOutboxes(
      [{ mutation_id: 'm1', type: 'task.upsert', entity_id: 't1', title: 'A' }],
      [
        { mutation_id: 'm1', type: 'task.upsert', entity_id: 't1', title: 'A' },
        { mutation_id: 'm2', type: 'task.upsert', entity_id: 't2', title: 'B' },
      ],
    );
    expect(merged.map((m) => m.mutation_id)).toEqual(['m1', 'm2']);
  });
});

describe('task comments', () => {
  const author = { id: 'u-1', display_name: 'Ana' };

  function makeComment(overrides: Partial<Comment>): Comment {
    return {
      id: 'c-1',
      task_id: 't-1',
      author_user_id: 'u-1',
      author_name: 'Ana',
      body: 'Server body',
      created_at: '2026-06-15T10:00:00Z',
      updated_at: '2026-06-15T10:00:00Z',
      ...overrides,
    };
  }

  const emptyPull = { cursor: 9, projects: [], sections: [], tasks: [] };

  it('keeps pulling from 0 after an upgrade until the server sends a comments collection', () => {
    const upgraded: LocalState = {
      ...EMPTY_LOCAL_STATE,
      user_id: 'u-1',
      cursor: 9,
      tasks: [makeTask({})],
      outbox: [{ mutation_id: 'm1', type: 'task.complete', entity_id: 't-1' }],
    };
    expect(pullSinceCursor(upgraded, false)).toBe(0);

    const fromOldServer = mergePullIntoState(upgraded, emptyPull);
    expect(pullSinceCursor(fromOldServer, false)).toBe(0);
    expect(fromOldServer.tasks).toHaveLength(1);
    expect(fromOldServer.outbox).toEqual(upgraded.outbox);
    expect(fromOldServer.user_id).toBe('u-1');

    const loaded = mergePullIntoState(fromOldServer, { ...emptyPull, comments: [] });
    expect(pullSinceCursor(loaded, false)).toBe(9);
    expect(pullSinceCursor(loaded, true)).toBe(0);
  });

  it('shows offline create, edit and delete immediately and protects them from pulls', () => {
    let state: LocalState = { ...EMPTY_LOCAL_STATE, comments: [makeComment({ id: 'c-old' })] };
    const offline = (mutation: SyncMutation, now: string) => {
      state = {
        ...state,
        comments: applyCommentMutation(state.comments, mutation, author, now),
        outbox: [...state.outbox, mutation],
      };
    };

    offline({ mutation_id: 'm1', type: 'comment.upsert', entity_id: 'c-new', task_id: 't-1', body: 'First\nline two' }, '2026-06-16T10:00:00.000Z');
    expect(commentsForTask(state.comments, 't-1').map((c) => c.id)).toEqual(['c-old', 'c-new']);
    expect(state.comments[1]).toMatchObject({ author_user_id: 'u-1', author_name: 'Ana', updated_at: state.comments[1].created_at });

    offline({ mutation_id: 'm2', type: 'comment.upsert', entity_id: 'c-new', task_id: 't-1', body: 'Edited' }, '2026-06-16T11:00:00.000Z');
    offline({ mutation_id: 'm3', type: 'comment.delete', entity_id: 'c-old' }, '2026-06-16T12:00:00.000Z');

    state = mergePullIntoState(state, {
      ...emptyPull,
      comments: [makeComment({ id: 'c-old' }), makeComment({ id: 'c-new', body: 'Stale' })],
    });

    const visible = commentsForTask(state.comments, 't-1');
    expect(visible.map((c) => c.body)).toEqual(['Edited']);
    expect(visible[0].updated_at).not.toBe(visible[0].created_at);
  });

  it('applies remote tombstones and evicts comments of revoked projects', () => {
    const initial: LocalState = {
      ...EMPTY_LOCAL_STATE,
      tasks: [makeTask({ id: 't-1', project_id: 'p-revoked' }), makeTask({ id: 't-2', project_id: 'p-keep' })],
      comments: [makeComment({ id: 'c-revoked' }), makeComment({ id: 'c-keep', task_id: 't-2' })],
    };

    const merged = mergePullIntoState(initial, {
      ...emptyPull,
      comments: [makeComment({ id: 'c-keep', task_id: 't-2', deleted_at: '2026-06-16T10:00:00Z' })],
      revoked_project_ids: ['p-revoked'],
    });

    expect(merged.comments.map((c) => c.id)).toEqual(['c-keep']);
    expect(commentsForTask(merged.comments, 't-2')).toEqual([]);
  });
});
