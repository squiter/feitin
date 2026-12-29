import { describe, expect, it } from 'vitest';
import { searchLocalData } from './search';
import type { Project, Section, Task } from './types';

const now = '2026-12-23T12:00:00Z';

const projects: Project[] = [
  { id: 'p1', owner_user_id: 'u1', name: 'Mercado', visibility: 'shared', is_inbox: false, color: '#a5ff90', sort_order: 1, created_at: now, updated_at: now },
  { id: 'p2', owner_user_id: 'u1', name: 'Finanças', visibility: 'personal', is_inbox: false, color: '#ff9d00', sort_order: 2, created_at: now, updated_at: now },
];

const sections: Section[] = [
  { id: 's1', project_id: 'p1', name: 'Hortifrúti', sort_order: 0, created_at: now, updated_at: now },
];

const tasks: Task[] = [
  { id: 't1', project_id: 'p2', created_by_user_id: 'u1', title: 'Pagar IPVA do carro', priority: 1, labels: ['urgente', 'carro'], sort_order: 0, created_at: now, updated_at: now },
  { id: 't2', project_id: 'p1', section_id: 's1', created_by_user_id: 'u1', title: 'Comprar café em grão', priority: 4, labels: ['casa'], sort_order: 1, created_at: now, updated_at: now },
  { id: 't3', project_id: 'p2', created_by_user_id: 'u1', title: 'Revisar fatura cartão', priority: 2, labels: ['carro'], completed_at: now, sort_order: 2, created_at: now, updated_at: now },
];

describe('searchLocalData', () => {
  it('matches tasks, projects, and sections without accents', () => {
    const res = searchLocalData('cafe', projects, sections, tasks);
    expect(res.tasks.map((r) => r.task.id)).toEqual(['t2']);

    const projRes = searchLocalData('financas', projects, sections, tasks);
    expect(projRes.projects.map((p) => p.id)).toEqual(['p2']);

    const secRes = searchLocalData('hortifruti', projects, sections, tasks);
    expect(secRes.sections.map((s) => s.section.id)).toEqual(['s1']);
  });

  it('matches task codes case-insensitively', () => {
    const coded = tasks.map((t) => (t.id === 't2' ? { ...t, code: 'FED-01' } : t));
    expect(searchLocalData('fed-01', projects, sections, coded).tasks.map((r) => r.task.id)).toEqual(['t2']);
  });

  it('supports p1-p4 priority and @label filters and ranks open tasks before completed', () => {
    const p1 = searchLocalData('p1', projects, sections, tasks);
    expect(p1.tasks.map((r) => r.task.id)).toEqual(['t1']);

    const tag = searchLocalData('@carro', projects, sections, tasks);
    expect(tag.tasks.map((r) => r.task.id)).toEqual(['t1', 't3']); // t1 open before t3 completed

    const combined = searchLocalData('p2 @carro fatura', projects, sections, tasks);
    expect(combined.tasks.map((r) => r.task.id)).toEqual(['t3']);
  });
});
