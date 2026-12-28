import { describe, expect, it, vi } from 'vitest';
import { buildCreateTaskInput, FeitinClient, normalizeBaseUrl, normalizeDueTime, parseLabelsText } from './api';
import type { Project, Section } from './types';

const PROJECTS: Project[] = [
  {
    id: 'p-inbox',
    name: 'Inbox',
    visibility: 'personal',
    is_inbox: true,
    color: '#b362ff',
  },
  {
    id: 'p-home',
    name: 'Casa',
    visibility: 'personal',
    is_inbox: false,
    color: '#a5ff90',
  },
];

const SECTIONS: Section[] = [
  {
    id: 's-bills',
    project_id: 'p-home',
    name: 'Contas',
    sort_order: 0,
  },
];

describe('raycast api helpers', () => {
  const fixedNow = new Date(2026, 5, 15, 10, 0, 0); // 2026-06-15

  it('normalizes server URLs and rejects invalid protocols', () => {
    expect(normalizeBaseUrl('https://feitin.example.com/// ')).toBe('https://feitin.example.com');
    expect(() => normalizeBaseUrl('feitin.example.com')).toThrow(/http/);
    expect(() => normalizeBaseUrl('   ')).toThrow(/Server URL/);
  });

  it('normalizes valid 24h times and rejects invalid values', () => {
    expect(normalizeDueTime('9:05')).toBe('09:05');
    expect(normalizeDueTime('23:59')).toBe('23:59');
    expect(normalizeDueTime('   ')).toBeUndefined();
    expect(() => normalizeDueTime('25:00')).toThrow(/00:00/);
    expect(() => normalizeDueTime('9am')).toThrow(/HH:MM/);
  });

  it('parses and deduplicates @labels text', () => {
    expect(parseLabelsText('@Casa, work, @casa  urgente')).toEqual(['casa', 'work', 'urgente']);
  });

  it('builds a full CreateTaskInput from natural language plus explicit fields', () => {
    const input = buildCreateTaskInput(
      {
        rawTitle: 'Pagar luz todo dia 10 09:00 p1 @fixo #Casa/Contas',
        description: '  Boleto PDF  ',
        deadlineDate: new Date(2026, 5, 25),
        labelsText: 'urgente, @fixo',
      },
      PROJECTS,
      SECTIONS,
      fixedNow,
    );

    expect(input).toEqual({
      title: 'Pagar luz',
      description: 'Boleto PDF',
      project_id: 'p-home',
      section_id: 's-bills',
      priority: 1,
      labels: ['urgente', 'fixo'],
      due_date: '2026-07-10',
      due_time: '09:00',
      deadline_date: '2026-06-25',
      recurrence: { mode: 'fixed', unit: 'month', interval: 1, day_of_month: 10 },
    });
  });

  it('lets explicit form overrides win and auto-fills today when recurrence has no due date', () => {
    const input = buildCreateTaskInput(
      {
        rawTitle: 'Trocar filtro p1 #Casa/Contas',
        projectId: 'p-inbox',
        priority: 3,
        priorityEdited: true,
        recurrence: { mode: 'after_completion', unit: 'month', interval: 6 },
      },
      PROJECTS,
      SECTIONS,
      fixedNow,
    );

    expect(input).toEqual({
      title: 'Trocar filtro',
      project_id: 'p-inbox',
      priority: 3,
      due_date: '2026-06-15',
      recurrence: { mode: 'after_completion', unit: 'month', interval: 6 },
    });
  });

  it('rejects dueTime without dueDate', () => {
    expect(() =>
      buildCreateTaskInput(
        {
          rawTitle: 'Sem data',
          dueTime: '14:00',
        },
        PROJECTS,
        SECTIONS,
        fixedNow,
      ),
    ).toThrow(/due date/i);
  });

  it('sends Bearer auth and decodes created task via FeitinClient', async () => {
    const mockFetch = vi.fn(async (url: string | URL | Request, init?: RequestInit) => {
      expect(String(url)).toBe('https://feitin.example.com/api/v1/tasks');
      expect(init?.method).toBe('POST');
      expect((init?.headers as Record<string, string>).Authorization).toBe('Bearer ftn_secret');
      return new Response(
        JSON.stringify({
          task: {
            id: 't-1',
            project_id: 'p-inbox',
            title: 'Buy milk',
            priority: 4,
            labels: [],
          },
        }),
        { status: 201, headers: { 'Content-Type': 'application/json' } },
      );
    });

    const client = new FeitinClient(
      { serverUrl: 'https://feitin.example.com/', apiToken: 'ftn_secret' },
      mockFetch as unknown as typeof fetch,
    );
    const created = await client.createTask({ title: 'Buy milk' });
    expect(created.id).toBe('t-1');
    expect(created.title).toBe('Buy milk');
  });
});
