import { describe, expect, it } from 'vitest';
import { parseCSV, parseTodoistCSV } from './todoistImport';

const fixedNow = new Date(2026, 11, 23, 10, 0, 0);

describe('Todoist CSV importer', () => {
  it('parses RFC-4180 CSV with quoted commas, escaped quotes, and BOM', () => {
    const raw = '\uFEFFTYPE,CONTENT,DATE\r\ntask,"Comprar ""café"", leite",2026-12-24\r\n';
    const rows = parseCSV(raw);
    expect(rows).toEqual([
      ['TYPE', 'CONTENT', 'DATE'],
      ['task', 'Comprar "café", leite', '2026-12-24'],
    ]);
  });

  it('imports projects, sections, ISO dates, and PT-BR/EN recurring dates from Todoist CSV', () => {
    const csv = [
      'TYPE,CONTENT,DESCRIPTION,PRIORITY,INDENT,AUTHOR,RESPONSIBLE,DATE,DATE_LANG,TIMEZONE',
      'task,Pagar luz,,1,1,,,todo dia 10,pt,',
      'section,Hortifrúti,,,,,,,,',
      'task,Banana prata,,4,1,,,2026-12-24 18:00,pt,',
      'note,Comentário ignorado,,,,,,,,',
      'section,Despensa,,,,,,,,',
      'task,Trocar filtro,,4,1,,,every! 2 weeks,en,',
    ].join('\n');

    const imported = parseTodoistCSV(csv, 'Mercado.csv', fixedNow);
    expect(imported.name).toBe('Mercado');
    expect(imported.sections).toEqual(['Hortifrúti', 'Despensa']);
    expect(imported.tasks).toHaveLength(3);

    expect(imported.tasks[0]).toEqual({
      title: 'Pagar luz',
      sectionName: undefined,
      dueDate: '2027-01-10',
      dueTime: undefined,
      recurrence: { mode: 'fixed', unit: 'month', interval: 1, day_of_month: 10 },
    });
    expect(imported.tasks[1]).toEqual({
      title: 'Banana prata',
      sectionName: 'Hortifrúti',
      dueDate: '2026-12-24',
      dueTime: '18:00',
      recurrence: undefined,
    });
    expect(imported.tasks[2]).toEqual({
      title: 'Trocar filtro',
      sectionName: 'Despensa',
      dueDate: '2026-12-23',
      dueTime: undefined,
      recurrence: { mode: 'after_completion', unit: 'week', interval: 2 },
    });
  });
});
