import { parseQuickAdd } from './quickAdd';
import type { RecurrenceRule } from './types';

export interface ImportedTodoistTask {
  title: string;
  sectionName?: string;
  dueDate?: string;
  dueTime?: string;
  recurrence?: RecurrenceRule;
}

export interface ImportedTodoistProject {
  name: string;
  sections: string[];
  tasks: ImportedTodoistTask[];
}

/**
 * RFC-4180 CSV parser supporting quoted fields, embedded commas, escaped quotes (""), and CRLF/LF newlines.
 */
export function parseCSV(text: string): string[][] {
  const clean = text.replace(/^\uFEFF/, ''); // strip UTF-8 BOM
  const rows: string[][] = [];
  let row: string[] = [];
  let field = '';
  let inQuotes = false;

  for (let i = 0; i < clean.length; i++) {
    const ch = clean[i];
    if (inQuotes) {
      if (ch === '"') {
        if (clean[i + 1] === '"') {
          field += '"';
          i++;
        } else {
          inQuotes = false;
        }
      } else {
        field += ch;
      }
      continue;
    }

    if (ch === '"') {
      inQuotes = true;
    } else if (ch === ',') {
      row.push(field);
      field = '';
    } else if (ch === '\r') {
      if (clean[i + 1] === '\n') i++;
      row.push(field);
      rows.push(row);
      row = [];
      field = '';
    } else if (ch === '\n') {
      row.push(field);
      rows.push(row);
      row = [];
      field = '';
    } else {
      field += ch;
    }
  }

  if (field.length > 0 || row.length > 0) {
    row.push(field);
    rows.push(row);
  }

  return rows;
}

/**
 * Parses a Todoist exported project CSV file into Feitin sections and tasks.
 * Todoist CSV columns typically include: TYPE, CONTENT, DESCRIPTION, PRIORITY, INDENT, AUTHOR, RESPONSIBLE, DATE, DATE_LANG, TIMEZONE.
 */
export function parseTodoistCSV(
  csvText: string,
  filename: string,
  now: Date = new Date(),
): ImportedTodoistProject {
  const projectName = filename.replace(/\.csv$/i, '').trim() || 'Importado do Todoist';
  const rows = parseCSV(csvText);
  if (rows.length < 2) {
    return { name: projectName, sections: [], tasks: [] };
  }

  const header = rows[0].map((h) => h.trim().toUpperCase());
  const typeIdx = header.indexOf('TYPE');
  const contentIdx = header.indexOf('CONTENT');
  const dateIdx = header.indexOf('DATE');

  if (typeIdx === -1 || contentIdx === -1) {
    return { name: projectName, sections: [], tasks: [] };
  }

  const sections: string[] = [];
  const sectionSet = new Set<string>();
  const tasks: ImportedTodoistTask[] = [];
  let currentSection: string | undefined;

  for (let i = 1; i < rows.length; i++) {
    const r = rows[i];
    const rowType = (r[typeIdx] ?? '').trim().toLowerCase();
    const content = (r[contentIdx] ?? '').trim();
    if (!content) continue;

    if (rowType === 'section') {
      currentSection = content;
      if (!sectionSet.has(content)) {
        sectionSet.add(content);
        sections.push(content);
      }
      continue;
    }

    if (rowType === 'task') {
      const rawDate = dateIdx !== -1 ? (r[dateIdx] ?? '').trim() : '';
      let dueDate: string | undefined;
      let dueTime: string | undefined;
      let recurrence: RecurrenceRule | undefined;

      if (rawDate) {
        // Handle ISO YYYY-MM-DD[ HH:MM] directly, otherwise delegate to bilingual Quick Add parser.
        const isoMatch = rawDate.match(/^(\d{4}-\d{2}-\d{2})(?:[T\s](\d{2}:\d{2}))?/);
        if (isoMatch) {
          dueDate = isoMatch[1];
          dueTime = isoMatch[2];
        } else {
          const parsed = parseQuickAdd(`placeholder ${rawDate}`, [], now, []);
          dueDate = parsed.dueDate;
          dueTime = parsed.dueTime;
          recurrence = parsed.recurrence;
        }
      }

      tasks.push({
        title: content,
        sectionName: currentSection,
        dueDate,
        dueTime,
        recurrence,
      });
    }
  }

  return { name: projectName, sections, tasks };
}
