import { describe, expect, it } from 'vitest';
import type { Project, Section } from '../domain/types';
import { buildQuickAddModalPayload, type QuickAddModalDraft } from './QuickAddModal';

const PROJECTS: Project[] = [
  {
    id: 'p-inbox',
    owner_user_id: 'u1',
    name: 'Caixa de Entrada',
    visibility: 'personal',
    is_inbox: true,
    color: '#b362ff',
    sort_order: 0,
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-01T00:00:00Z',
  },
  {
    id: 'p-home',
    owner_user_id: 'u1',
    name: 'Casa',
    visibility: 'personal',
    is_inbox: false,
    color: '#a5ff90',
    sort_order: 1,
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-01T00:00:00Z',
  },
];

const SECTIONS: Section[] = [
  {
    id: 's-contas',
    project_id: 'p-home',
    name: 'Contas',
    sort_order: 0,
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-01T00:00:00Z',
  },
];

function makeDraft(overrides: Partial<QuickAddModalDraft> = {}): QuickAddModalDraft {
  return {
    rawTitle: '',
    description: '',
    projectId: 'p-inbox',
    projectEdited: false,
    sectionId: '',
    sectionEdited: false,
    priority: 4,
    priorityEdited: false,
    labels: [],
    dueDate: '',
    dueEdited: false,
    dueTime: '',
    deadlineDate: '',
    recurrence: undefined,
    recurrenceEdited: false,
    ignore: {},
    ...overrides,
  };
}

describe('buildQuickAddModalPayload', () => {
  const fixedNow = new Date(2026, 5, 15, 10, 0, 0); // 2026-06-15

  it('parses natural-language tokens and combines description, deadline, and explicit labels', () => {
    const payload = buildQuickAddModalPayload(
      makeDraft({
        rawTitle: 'Pagar luz todo dia 10 09:00 p1 @fixo #Casa/Contas',
        description: '  Boleto no e-mail  ',
        deadlineDate: '2026-06-20',
        labels: ['urgente', 'fixo'],
      }),
      PROJECTS,
      SECTIONS,
      fixedNow,
    );

    expect(payload).toEqual({
      title: 'Pagar luz',
      description: 'Boleto no e-mail',
      project_id: 'p-home',
      section_id: 's-contas',
      priority: 1,
      labels: ['urgente', 'fixo'],
      due_date: '2026-07-10',
      due_time: '09:00',
      deadline_date: '2026-06-20',
      recurrence: { mode: 'fixed', unit: 'month', interval: 1, day_of_month: 10 },
    });
  });

  it('lets explicit user overrides win over parsed tokens and clears mismatched sections', () => {
    const payload = buildQuickAddModalPayload(
      makeDraft({
        rawTitle: 'Revisar contrato p1 #Casa/Contas',
        projectId: 'p-inbox',
        projectEdited: true,
        sectionId: 's-contas',
        sectionEdited: true,
        priority: 3,
        priorityEdited: true,
        dueDate: '2026-06-18',
        dueEdited: true,
        dueTime: '15:30',
        recurrence: { mode: 'after_completion', unit: 'month', interval: 6 },
        recurrenceEdited: true,
      }),
      PROJECTS,
      SECTIONS,
      fixedNow,
    );

    expect(payload).toEqual({
      title: 'Revisar contrato',
      project_id: 'p-inbox',
      priority: 3,
      labels: [],
      due_date: '2026-06-18',
      due_time: '15:30',
      recurrence: { mode: 'after_completion', unit: 'month', interval: 6 },
    });
  });

  it('auto-fills due_date to today when recurrence is set without a due date', () => {
    const payload = buildQuickAddModalPayload(
      makeDraft({
        rawTitle: 'Trocar filtro',
        recurrence: { mode: 'fixed', unit: 'month', interval: 6 },
        recurrenceEdited: true,
      }),
      PROJECTS,
      SECTIONS,
      fixedNow,
    );

    expect(payload?.due_date).toBe('2026-06-15');
    expect(payload?.recurrence).toEqual({ mode: 'fixed', unit: 'month', interval: 6 });
  });

  it('returns null when title is empty after stripping whitespace', () => {
    expect(buildQuickAddModalPayload(makeDraft({ rawTitle: '   ' }), PROJECTS, SECTIONS, fixedNow)).toBeNull();
  });
});
