import { strFromU8, unzipSync } from 'fflate';
import { parseQuickAdd, stripAccents } from './quickAdd';
import type { ProjectVisibility, RecurrenceRule, TaskPriority } from './types';

export interface ImportedTodoistTask {
  title: string;
  description?: string;
  sectionName?: string;
  priority?: TaskPriority;
  labels?: string[];
  dueDate?: string;
  dueTime?: string;
  deadlineDate?: string;
  recurrence?: RecurrenceRule;
  reminders?: string[]; // RFC3339 timestamps computed from Todoist TYPE=reminder rows
  missingAnchorDate?: boolean; // true when Todoist CSV omits the anchor day/month (e.g. "every year at 18:00")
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
 * strips folder paths, `.csv` extension, and Todoist backup ID suffixes
 * (both legacy numeric "[2314567890]" and modern alphanumeric "[6G3cPjRqVrWHMf5G]").
 */
export function cleanTodoistProjectName(filename: string): string {
  const base = filename.split('/').pop() ?? filename;
  const noExt = base.replace(/\.csv$/i, '');
  const noID = noExt.replace(/\s*\[(?:\d+|[A-Za-z0-9_-]{6,})\]\s*$/, '');
  return noID.trim() || 'Importado do Todoist';
}

function computeRelativeReminderISO(dueDate: string, dueTime: string, offsetMinutes: number): string | undefined {
  const [y, m, d] = dueDate.split('-').map(Number);
  const [hh, mm] = dueTime.split(':').map(Number);
  if (!y || !m || !d || Number.isNaN(hh) || Number.isNaN(mm)) return undefined;
  const dt = new Date(y, m - 1, d, hh, mm, 0, 0);
  if (Number.isNaN(dt.getTime())) return undefined;
  dt.setMinutes(dt.getMinutes() - offsetMinutes);
  return dt.toISOString();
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
  const descriptionIdx = header.indexOf('DESCRIPTION');
  const priorityIdx = header.indexOf('PRIORITY');
  const dateIdx = header.indexOf('DATE');
  const deadlineIdx = header.indexOf('DEADLINE');
  const remTypeIdx = header.indexOf('REMINDER_TYPE');
  const remOffsetIdx = header.indexOf('REMINDER_OFFSET');
  const remDateIdx = header.indexOf('REMINDER_DATE');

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

    if (rowType === 'reminder' && tasks.length > 0) {
      const parentTask = tasks[tasks.length - 1];
      const remType = remTypeIdx !== -1 ? (r[remTypeIdx] ?? '').trim().toLowerCase() : '';
      let remindAt: string | undefined;
      if (remType === 'relative' && parentTask.dueDate && parentTask.dueTime) {
        const offsetMin = remOffsetIdx !== -1 ? Number((r[remOffsetIdx] ?? '0').trim()) : 0;
        if (!Number.isNaN(offsetMin) && offsetMin >= 0 && offsetMin <= 60 * 24 * 30) {
          remindAt = computeRelativeReminderISO(parentTask.dueDate, parentTask.dueTime, offsetMin);
        }
      } else if (remType === 'absolute' && remDateIdx !== -1) {
        const rawRem = (r[remDateIdx] ?? '').trim();
        if (rawRem) {
          const parsedRem = parseQuickAdd(`placeholder ${rawRem}`, [], now, []);
          if (parsedRem.dueDate) {
            remindAt = computeRelativeReminderISO(parsedRem.dueDate, parsedRem.dueTime ?? '09:00', 0);
          }
        }
      }
      if (remindAt) {
        parentTask.reminders = [...(parentTask.reminders ?? []), remindAt];
      }
      continue;
    }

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
      const rawDescription = descriptionIdx !== -1 ? (r[descriptionIdx] ?? '').trim() : '';
      const rawDeadline = deadlineIdx !== -1 ? (r[deadlineIdx] ?? '').trim() : '';
      const deadlineMatch = rawDeadline.match(/^(\d{4}-\d{2}-\d{2})/);
      const deadlineDate = deadlineMatch ? deadlineMatch[1] : undefined;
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
      let missingAnchorDate: boolean | undefined;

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
          // Todoist CSV exports only `due.string` (e.g. "every year at 18:00"), dropping the anchor day/month.
          if (
            recurrence?.unit === 'year' &&
            /^(?:every!?|ev!?|todo!?)\s+year|^(?:todo!?\s+ano|anualmente|yearly|annually)/i.test(rawDate)
          ) {
            missingAnchorDate = true;
          }
        }
      }

      tasks.push({
        title: cleanedTitle || content,
        ...(rawDescription ? { description: rawDescription } : {}),
        sectionName: currentSection,
        priority,
        labels: labels.length > 0 ? labels : undefined,
        dueDate,
        dueTime,
        ...(deadlineDate ? { deadlineDate } : {}),
        recurrence,
        ...(missingAnchorDate ? { missingAnchorDate: true } : {}),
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
