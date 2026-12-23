import { strToU8, zipSync } from 'fflate';
import { describe, expect, it } from 'vitest';
import { cleanTodoistProjectName, parseCSV, parseTodoistBackupZip, parseTodoistCSV } from './todoistImport';

const fixedNow = new Date(2026, 11, 23, 10, 0, 0);

describe('Todoist CSV & Backup ZIP importer', () => {
  it('parses RFC-4180 CSV with quoted commas, escaped quotes, and BOM', () => {
    const raw = '\uFEFFTYPE,CONTENT,DATE\r\ntask,"Comprar ""café"", leite",2026-12-24\r\n';
    const rows = parseCSV(raw);
    expect(rows).toEqual([
      ['TYPE', 'CONTENT', 'DATE'],
      ['task', 'Comprar "café", leite', '2026-12-24'],
    ]);
  });

  it('strips Todoist backup numeric and alphanumeric ID suffixes from project filenames', () => {
    expect(cleanTodoistProjectName('backup/Mercado [2314567890].csv')).toBe('Mercado');
    expect(cleanTodoistProjectName('Personal [6G3cPjRqVrWHMf5G].csv')).toBe('Personal');
    expect(cleanTodoistProjectName('Inbox [10001].csv')).toBe('Inbox');
    expect(cleanTodoistProjectName('✅ Feitin.csv')).toBe('✅ Feitin');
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
    expect(imported.isInbox).toBe(false);
    expect(imported.sections).toEqual(['Hortifrúti', 'Despensa']);
    expect(imported.tasks).toHaveLength(3);

    expect(imported.tasks[0]).toEqual({
      title: 'Pagar luz',
      sectionName: undefined,
      priority: 1,
      labels: undefined,
      dueDate: '2027-01-10',
      dueTime: undefined,
      recurrence: { mode: 'fixed', unit: 'month', interval: 1, day_of_month: 10 },
    });
    expect(imported.tasks[1]).toEqual({
      title: 'Banana prata',
      sectionName: 'Hortifrúti',
      priority: undefined,
      labels: undefined,
      dueDate: '2026-12-24',
      dueTime: '18:00',
      recurrence: undefined,
    });
    expect(imported.tasks[2]).toEqual({
      title: 'Trocar filtro',
      sectionName: 'Despensa',
      priority: undefined,
      labels: undefined,
      dueDate: '2026-12-23',
      dueTime: undefined,
      recurrence: { mode: 'after_completion', unit: 'week', interval: 2 },
    });
  });

  it('unpacks a Todoist Backup ZIP archive, skips __MACOSX files, and detects Inbox', () => {
    const zipBytes = zipSync({
      '__MACOSX/._Inbox [1].csv': strToU8('garbage'),
      'Inbox [1111].csv': strToU8('TYPE,CONTENT,DATE\ntask,Ideia rápida,hoje\n'),
      'Casa [2222].csv': strToU8('TYPE,CONTENT,DATE\nsection,Cozinha,\ntask,Comprar café,amanhã\n'),
      'Vazio [3333].csv': strToU8('TYPE,CONTENT,DATE\n'),
    });

    const projects = parseTodoistBackupZip(zipBytes, fixedNow);
    expect(projects.map((p) => p.name)).toEqual(['Inbox', 'Casa']);
    expect(projects[0].isInbox).toBe(true);
    expect(projects[0].tasks[0].title).toBe('Ideia rápida');
    expect(projects[1].sections).toEqual(['Cozinha']);
    expect(projects[1].tasks[0].dueDate).toBe('2026-12-24');
  });

  it('imports PRIORITY (P1-P3) and inline @labels from Todoist CSV', () => {
    const csv = [
      'TYPE,CONTENT,DESCRIPTION,PRIORITY,DATE',
      'task,Pagar IPVA @financas @urgente,,1,2026-12-24',
      'task,Normal task,,4,',
    ].join('\n');
    const imported = parseTodoistCSV(csv, 'Financas.csv', fixedNow);
    expect(imported.tasks[0]).toEqual({
      title: 'Pagar IPVA',
      sectionName: undefined,
      priority: 1,
      labels: ['financas', 'urgente'],
      dueDate: '2026-12-24',
      dueTime: undefined,
      recurrence: undefined,
    });
    expect(imported.tasks[1].priority).toBeUndefined();
    expect(imported.tasks[1].labels).toBeUndefined();
  });

  it('imports TYPE=reminder relative rows and flags every-year tasks missing an anchor date', () => {
    const csv = [
      'TYPE,CONTENT,DESCRIPTION,PRIORITY,DATE,REMINDER_TYPE,REMINDER_OFFSET,REMINDER_DATE',
      'task,Annual call,,4,every year at 18:00,,,',
      'reminder,relative,,4,,relative,30,',
      'task,Monthly bill,,1,every 9,,,',
      'task,Month end,,4,every last day,,,',
    ].join('\n');
    const imported = parseTodoistCSV(csv, 'Personal [6G3cPjRqVrWHMf5G].csv', fixedNow);
    expect(imported.name).toBe('Personal');
    expect(imported.tasks[0].missingAnchorDate).toBe(true);
    expect(imported.tasks[0].dueTime).toBe('18:00');
    expect(imported.tasks[0].reminders?.length).toBe(1);
    expect(imported.tasks[1].recurrence).toEqual({ mode: 'fixed', unit: 'month', interval: 1, day_of_month: 9 });
    expect(imported.tasks[1].dueDate).toBe('2027-01-09');
    expect(imported.tasks[2].recurrence).toEqual({ mode: 'fixed', unit: 'month', interval: 1, day_of_month: 31 });
    expect(imported.tasks[2].dueDate).toBe('2026-12-31');
  });
});
