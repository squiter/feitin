import { strFromU8, unzipSync } from 'fflate';
import { parseQuickAdd, stripAccents } from './quickAdd';
import type { ProjectVisibility, RecurrenceRule, TaskPriority } from './types';

export interface ImportedTodoistTask {
  title: string;
  sectionName?: string;
  priority?: TaskPriority;
  labels?: string[];
  dueDate?: string;
  dueTime?: string;
  recurrence?: RecurrenceRule;
}

export interface ImportedTodoistProject {
  key: string;
  name: string;
  isInbox: boolean;
  selected: boolean;
  visibility: ProjectVisibility;
  sections: string[];
  tasks: ImportedTodoistTask[];
}

/**
 * Normalizes a Todoist export filename into a clean project name:
 * strips folder paths, `.csv` extension, and Todoist backup numeric ID suffixes like " [2314567890]".
 */
export function cleanTodoistProjectName(filename: string): string {
  const base = filename.split('/').pop() ?? filename;
  const noExt = base.replace(/\.csv$/i, '');
  const noID = noExt.replace(/\s*\[\d+\]\s*$/, '');
  return noID.trim() || 'Importado do Todoist';
}

function isTodoistInboxName(name: string): boolean {
  const norm = stripAccents(name.trim());
  return norm === 'inbox' || norm === 'caixa de entrada';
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
 */
export function parseTodoistCSV(
  csvText: string,
  filename: string,
  now: Date = new Date(),
): ImportedTodoistProject {
  const name = cleanTodoistProjectName(filename);
  const inbox = isTodoistInboxName(name);
  const rows = parseCSV(csvText);
  if (rows.length < 2) {
    return { key: filename, name, isInbox: inbox, selected: true, visibility: 'personal', sections: [], tasks: [] };
  }

  const header = rows[0].map((h) => h.trim().toUpperCase());
  const typeIdx = header.indexOf('TYPE');
  const contentIdx = header.indexOf('CONTENT');
  const priorityIdx = header.indexOf('PRIORITY');
  const dateIdx = header.indexOf('DATE');

  if (typeIdx === -1 || contentIdx === -1) {
    return { key: filename, name, isInbox: inbox, selected: true, visibility: 'personal', sections: [], tasks: [] };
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
      const rawPriority = priorityIdx !== -1 ? Number((r[priorityIdx] ?? '').trim()) : 4;
      const priority: TaskPriority | undefined =
        rawPriority >= 1 && rawPriority <= 4 && rawPriority !== 4 ? (rawPriority as TaskPriority) : undefined;

      // Extract inline @labels from Todoist CONTENT while preserving emails
      const labels: string[] = [];
      const seenLabels = new Set<string>();
      const cleanedTitle = content
        .replace(/(^|\s)@([^\s@#]{1,32})(?=\s|$)/g, (full, lead: string, rawTag: string) => {
          const clean = rawTag.replace(/[.,;:!?]+$/, '').toLowerCase();
          if (!clean) return full;
          if (!seenLabels.has(clean) && labels.length < 10) {
            seenLabels.add(clean);
            labels.push(clean);
          }
          return lead;
        })
        .replace(/\s+/g, ' ')
        .trim();

      let dueDate: string | undefined;
      let dueTime: string | undefined;
      let recurrence: RecurrenceRule | undefined;

      if (rawDate) {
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
        title: cleanedTitle || content,
        sectionName: currentSection,
        priority,
        labels: labels.length > 0 ? labels : undefined,
        dueDate,
        dueTime,
        recurrence,
      });
    }
  }

  return {
    key: filename,
    name,
    isInbox: inbox,
    selected: true,
    visibility: 'personal',
    sections,
    tasks,
  };
}

/**
 * Unpacks an official Todoist Backup `.zip` archive in-memory and parses every project CSV inside it.
 */
export function parseTodoistBackupZip(zipBytes: Uint8Array, now: Date = new Date()): ImportedTodoistProject[] {
  const entries = unzipSync(zipBytes);
  const imported: ImportedTodoistProject[] = [];

  for (const [path, bytes] of Object.entries(entries)) {
    const base = path.split('/').pop() ?? '';
    if (!base || base.startsWith('.') || path.includes('__MACOSX/')) continue;
    if (!/\.csv$/i.test(base)) continue;

    const csvText = strFromU8(bytes);
    const proj = parseTodoistCSV(csvText, path, now);
    if (proj.tasks.length > 0 || proj.sections.length > 0) {
      imported.push(proj);
    }
  }

  return imported.sort((a, b) => Number(b.isInbox) - Number(a.isInbox) || a.name.localeCompare(b.name));
}
