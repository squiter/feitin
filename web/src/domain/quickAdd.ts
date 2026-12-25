import type { Project, RecurrenceMode, RecurrenceRule, RecurrenceUnit, Section, TaskPriority } from './types';
import { addDaysISO, todayISO } from './views';

export interface QuickAddIgnore {
  date?: boolean;
  recurrence?: boolean;
  project?: boolean;
  priority?: boolean;
  labels?: boolean;
}

export interface ParsedQuickAdd {
  title: string;
  priority?: TaskPriority;
  labels?: string[];
  dueDate?: string;
  dueTime?: string;
  recurrence?: RecurrenceRule;
  projectId?: string;
  projectName?: string;
  sectionId?: string;
  sectionName?: string;
}

export interface HashSuggestion {
  key: string;
  projectId: string;
  projectName: string;
  projectColor: string;
  isShared: boolean;
  sectionId?: string;
  sectionName?: string;
  insertText: string; // e.g. "#Trabalho" or "#Trabalho/Super Projeto"
}

export interface HashTrigger {
  start: number; // index of '#'
  end: number; // cursor position
  query: string; // text after '#'
}

const WEEKDAY_MAP: Record<string, number> = {
  // PT-BR
  domingo: 0,
  dom: 0,
  segunda: 1,
  seg: 1,
  terca: 2,
  ter: 2,
  quarta: 3,
  qua: 3,
  quinta: 4,
  qui: 4,
  sexta: 5,
  sex: 5,
  sabado: 6,
  sab: 6,
  // EN
  sunday: 0,
  sun: 0,
  monday: 1,
  mon: 1,
  tuesday: 2,
  tue: 2,
  tues: 2,
  wednesday: 3,
  wed: 3,
  thursday: 4,
  thu: 4,
  thur: 4,
  thurs: 4,
  friday: 5,
  fri: 5,
  saturday: 6,
  sat: 6,
};

const MONTH_MAP: Record<string, number> = {
  // PT-BR
  janeiro: 1,
  jan: 1,
  fevereiro: 2,
  fev: 2,
  marco: 3,
  mar: 3,
  abril: 4,
  abr: 4,
  maio: 5,
  mai: 5,
  junho: 6,
  jun: 6,
  julho: 7,
  jul: 7,
  agosto: 8,
  ago: 8,
  setembro: 9,
  set: 9,
  outubro: 10,
  out: 10,
  novembro: 11,
  nov: 11,
  dezembro: 12,
  dez: 12,
  // EN
  january: 1,
  february: 2,
  feb: 2,
  march: 3,
  april: 4,
  apr: 4,
  may: 5,
  june: 6,
  july: 7,
  august: 8,
  aug: 8,
  september: 9,
  sep: 9,
  sept: 9,
  october: 10,
  oct: 10,
  november: 11,
  december: 12,
  dec: 12,
};

const WEEKDAY_TOKEN =
  '(?:domingo|dom|segunda(?:-feira)?|seg|ter[cç]a(?:-feira)?|ter|quarta(?:-feira)?|qua|quinta(?:-feira)?|qui|sexta(?:-feira)?|sex|s[aá]bado|sab|sunday|sun|monday|mon|tuesday|tues|tue|wednesday|wed|thursday|thurs|thur|thu|friday|fri|saturday|sat)';

const MONTH_TOKEN =
  '(?:janeiro|january|jan|fevereiro|february|fev|feb|mar[cç]o|march|mar|abril|april|abr|apr|maio|may|mai|junho|june|jun|julho|july|jul|agosto|august|ago|aug|setembro|september|sept|set|sep|outubro|october|out|oct|novembro|november|nov|dezembro|december|dez|dec)';

export function stripAccents(s: string): string {
  return s.normalize('NFD').replace(/[\u0300-\u036f]/g, '').toLowerCase();
}

export function stripLeadingEmoji(s: string): string {
  return s.replace(/^[\p{Extended_Pictographic}\p{Emoji_Component}\uFE0F\u200D\s]+/u, '').trim();
}

/**
 * Matches targetNorm (already accent-stripped & lowercased) at working[startIdx..] without
 * relying on NFD index alignment (safe with emojis, variation selectors, and accented chars).
 * Returns the exclusive end index in working if matched on a clean boundary, else -1.
 */
function matchNormalizedAt(working: string, startIdx: number, targetNorm: string): number {
  let acc = '';
  let idx = startIdx;
  while (idx < working.length && acc.length < targetNorm.length) {
    const cp = working.codePointAt(idx)!;
    const ch = String.fromCodePoint(cp);
    idx += ch.length;
    acc += stripAccents(ch);
    if (!targetNorm.startsWith(acc)) {
      return -1;
    }
  }
  if (acc !== targetNorm) return -1;
  if (idx < working.length && !/[\s,;.]/.test(working[idx])) {
    return -1;
  }
  return idx;
}

function nextWeekdayISO(baseISO: string, targetDow: number, allowToday = false): string {
  const [y, m, d] = baseISO.split('-').map(Number);
  const dt = new Date(y, m - 1, d);
  const currentDow = dt.getDay();
  let delta = (targetDow - currentDow + 7) % 7;
  if (delta === 0 && !allowToday) delta = 7;
  return addDaysISO(baseISO, delta);
}

function nextOfWeekdaysISO(baseISO: string, weekdays: number[]): string {
  const [y, m, d] = baseISO.split('-').map(Number);
  const dt = new Date(y, m - 1, d);
  const currentDow = dt.getDay();
  let bestDelta = 8;
  for (const target of weekdays) {
    let delta = (target - currentDow + 7) % 7;
    if (delta === 0) delta = 7;
    if (delta < bestDelta) bestDelta = delta;
  }
  return addDaysISO(baseISO, bestDelta === 8 ? 1 : bestDelta);
}

function nextDayOfMonthISO(baseISO: string, dayOfMonth: number): string {
  const [y, m, d] = baseISO.split('-').map(Number);
  const clamp = (year: number, monthIndex: number, targetDay: number): string => {
    const lastDay = new Date(year, monthIndex + 1, 0).getDate();
    return todayISO(new Date(year, monthIndex, Math.min(targetDay, lastDay)));
  };
  if (d <= dayOfMonth) {
    return clamp(y, m - 1, dayOfMonth);
  }
  return clamp(y, m, dayOfMonth);
}

function nextMonthDayISO(baseISO: string, month: number, day: number, explicitYear?: number): string | null {
  const [baseY] = baseISO.split('-').map(Number);
  const year = explicitYear ?? baseY;
  const candidate = new Date(year, month - 1, day);
  if (candidate.getMonth() !== month - 1 || candidate.getDate() !== day) {
    return null;
  }
  let iso = todayISO(candidate);
  if (!explicitYear && iso < baseISO) {
    const nextYr = new Date(year + 1, month - 1, day);
    iso = todayISO(nextYr);
  }
  return iso;
}

function addMonthsClampedISO(baseISO: string, months: number): string {
  const [y, m, d] = baseISO.split('-').map(Number);
  const totalMonths = y * 12 + (m - 1) + months;
  const ny = Math.floor(totalMonths / 12);
  const nm = totalMonths % 12;
  const lastDay = new Date(ny, nm + 1, 0).getDate();
  return todayISO(new Date(ny, nm, Math.min(d, lastDay)));
}

function endOfMonthISO(baseISO: string): string {
  const [y, m] = baseISO.split('-').map(Number);
  return todayISO(new Date(y, m, 0));
}

function startOfNextMonthISO(baseISO: string): string {
  const [y, m] = baseISO.split('-').map(Number);
  return todayISO(new Date(y, m, 1));
}

function parseUnit(raw: string): RecurrenceUnit | null {
  const clean = stripAccents(raw);
  if (clean.startsWith('dia') || clean.startsWith('day')) return 'day';
  if (clean.startsWith('sem') || clean.startsWith('week') || clean === 'wk' || clean === 'wks') return 'week';
  if (clean.startsWith('mes') || clean.startsWith('month') || clean === 'mo' || clean === 'mos') return 'month';
  if (clean.startsWith('ano') || clean.startsWith('year') || clean === 'yr' || clean === 'yrs') return 'year';
  return null;
}

function parseWeekdayToken(raw: string): number | undefined {
  const key = stripAccents(raw).replace('-feira', '');
  return WEEKDAY_MAP[key];
}

function parseWeekdayList(rawList: string): number[] {
  const tokens = rawList
    .split(/(?:\s*,\s*|\s+(?:e|and)\s+)/i)
    .map((t) => t.trim())
    .filter(Boolean);
  const set = new Set<number>();
  for (const tok of tokens) {
    const dow = parseWeekdayToken(tok);
    if (dow === undefined) return [];
    set.add(dow);
  }
  return Array.from(set).sort((a, b) => a - b);
}


function extractSingleDate(working: string, today: string, now: Date): { dueDate?: string; rest: string } {
  // 1. Explicit numeric dd/mm[/yyyy] or dd-mm[-yyyy]
  const explicitNum = working.match(/(?:^|\s)(\d{1,2})[/-](\d{1,2})(?:[/-](\d{4}))?(?=$|[\s,;.])/);
  if (explicitNum) {
    const day = Number(explicitNum[1]);
    const month = Number(explicitNum[2]);
    const year = explicitNum[3] ? Number(explicitNum[3]) : undefined;
    if (month >= 1 && month <= 12 && day >= 1 && day <= 31) {
      const iso = nextMonthDayISO(today, month, day, year);
      if (iso) {
        return { dueDate: iso, rest: working.replace(explicitNum[0], ' ') };
      }
    }
  }

  // 2. Named month: "15 de janeiro [2027]", "15 jan", "8th Oct", "8th of October"
  const dayMonthRe = new RegExp(
    `(?:^|\\s)(\\d{1,2})(?:st|nd|rd|th)?(?:\\s+(?:de|of))?\\s+(${MONTH_TOKEN})(?:\\s+(?:de\\s+)?(\\d{4}))?(?=$|[\\s,;.])`,
    'i',
  );
  const dm = working.match(dayMonthRe);
  if (dm) {
    const day = Number(dm[1]);
    const month = MONTH_MAP[stripAccents(dm[2])];
    const year = dm[3] ? Number(dm[3]) : undefined;
    if (month && day >= 1 && day <= 31) {
      const iso = nextMonthDayISO(today, month, day, year);
      if (iso) return { dueDate: iso, rest: working.replace(dm[0], ' ') };
    }
  }

  // 3. EN month-first: "jan 15", "january 15th", "dec 25 2026"
  const monthDayRe = new RegExp(`(?:^|\\s)(${MONTH_TOKEN})\\s+(\\d{1,2})(?:st|nd|rd|th)?(?:,?\\s+(\\d{4}))?(?=$|[\\s,;.])`, 'i');
  const md = working.match(monthDayRe);
  if (md) {
    const month = MONTH_MAP[stripAccents(md[1])];
    const day = Number(md[2]);
    const year = md[3] ? Number(md[3]) : undefined;
    if (month && day >= 1 && day <= 31) {
      const iso = nextMonthDayISO(today, month, day, year);
      if (iso) return { dueDate: iso, rest: working.replace(md[0], ' ') };
    }
  }

  // 4. "dia 20" (PT-BR)
  const dayOnly = working.match(/(?:^|\s)dia\s+(\d{1,2})(?=$|[\s,;.])/i);
  if (dayOnly) {
    const day = Number(dayOnly[1]);
    if (day >= 1 && day <= 31) {
      return { dueDate: nextDayOfMonthISO(today, day), rest: working.replace(dayOnly[0], ' ') };
    }
  }

  // 5a. Compact relative offsets: "+3d", "+2s" / "+2w", "+1m" (leading '+' prevents false positives like "3d")
  const plusOffset = working.match(/(?:^|\s)\+(\d{1,3})([dswm])(?=$|[\s,;.])/i);
  if (plusOffset) {
    const count = Number(plusOffset[1]);
    const u = plusOffset[2].toLowerCase();
    if (u === 'd') return { dueDate: addDaysISO(today, count), rest: working.replace(plusOffset[0], ' ') };
    if (u === 's' || u === 'w') return { dueDate: addDaysISO(today, count * 7), rest: working.replace(plusOffset[0], ' ') };
    if (u === 'm') return { dueDate: addMonthsClampedISO(today, count), rest: working.replace(plusOffset[0], ' ') };
  }

  // 5b. Relative intervals: "em 3 dias", "daqui a 2 semanas", "in 2 weeks", "in 1 month"
  const inInterval = working.match(
    /(?:^|\s)(?:em|daqui\s+a|in)\s+(\d{1,3})\s+(dias?|days?|semanas?|sem|weeks?|wks?|m[eê]s|meses|months?|mos?)(?=$|[\s,;.])/i,
  );
  if (inInterval) {
    const count = Number(inInterval[1]);
    const unit = parseUnit(inInterval[2]);
    if (unit === 'day') return { dueDate: addDaysISO(today, count), rest: working.replace(inInterval[0], ' ') };
    if (unit === 'week') return { dueDate: addDaysISO(today, count * 7), rest: working.replace(inInterval[0], ' ') };
    if (unit === 'month') return { dueDate: addMonthsClampedISO(today, count), rest: working.replace(inInterval[0], ' ') };
  }

  // 6. Compound relative phrases & shorthands (PT-BR + EN)
  const afterTomorrow = working.match(/(?:^|\s)(?:depois\s+de\s+amanh[aã]|dep\s+amn|dda)(?=$|[\s,;.])/i);
  if (afterTomorrow) return { dueDate: addDaysISO(today, 2), rest: working.replace(afterTomorrow[0], ' ') };

  const endOfMonth = working.match(
    /(?:^|\s)(?:final\s+do\s+m[eê]s|fim\s+do\s+m[eê]s|[uú]ltimo\s+dia\s+do\s+m[eê]s|end\s+of\s+month|eom)(?=$|[\s,;.])/i,
  );
  if (endOfMonth) return { dueDate: endOfMonthISO(today), rest: working.replace(endOfMonth[0], ' ') };

  const nextWeek = working.match(
    /(?:^|\s)(?:pr[oó]xima\s+semana|prox\s+sem|semana\s+que\s+vem|sem\s+q\s+vem|next\s+week|nxt\s+wk)(?=$|[\s,;.])/i,
  );
  if (nextWeek) return { dueDate: nextWeekdayISO(today, 1), rest: working.replace(nextWeek[0], ' ') };

  const nextMonth = working.match(
    /(?:^|\s)(?:pr[oó]ximo\s+m[eê]s|prox\s+m[eê]s|m[eê]s\s+que\s+vem|m[eê]s\s+q\s+vem|next\s+month|nxt\s+mo)(?=$|[\s,;.])/i,
  );
  if (nextMonth) return { dueDate: startOfNextMonthISO(today), rest: working.replace(nextMonth[0], ' ') };

  const weekend = working.match(/(?:^|\s)(?:fim\s+de\s+semana|fds|weekend|wknd)(?=$|[\s,;.])/i);
  if (weekend) return { dueDate: nextWeekdayISO(today, 6), rest: working.replace(weekend[0], ' ') };

  // 7. Tomorrow / Today (PT-BR + EN + shorthands)
  const tomorrow = working.match(/(?:^|\s)(?:amanh[aã]|amn|tomorrow|tmrw|tmr|tom)(?=$|[\s,;.])/i);
  if (tomorrow) return { dueDate: addDaysISO(today, 1), rest: working.replace(tomorrow[0], ' ') };

  const todayRe = working.match(/(?:^|\s)(?:hoje|hj|today|tod)(?=$|[\s,;.])/i);
  if (todayRe) return { dueDate: today, rest: working.replace(todayRe[0], ' ') };

  // 8. Weekday with optional "próxima / esta / next / this"
  const wdRe = new RegExp(`(?:^|\\s)(?:(?:pr[oó]xim[ao]|est[ae]|next|this)\\s+)?(${WEEKDAY_TOKEN})(?=$|[\\s,;.])`, 'i');
  const wdMatch = working.match(wdRe);
  if (wdMatch) {
    const dow = parseWeekdayToken(wdMatch[1]);
    if (dow !== undefined) {
      const hasNextPrefix = /(?:pr[oó]xim[ao]|next)\s+/i.test(wdMatch[0]);
      const base = hasNextPrefix ? addDaysISO(today, 7) : today;
      const iso = hasNextPrefix ? nextWeekdayISO(base, dow, true) : nextWeekdayISO(today, dow, false);
      return { dueDate: iso, rest: working.replace(wdMatch[0], ' ') };
    }
  }

  void now;
  return { rest: working };
}

/**
 * Pure, deterministic bilingual (PT-BR + EN) natural-language Quick Add parser.
 * Extracts #Project (including multi-word names) and #Project/Section, fixed & completion-relative
 * recurrence rules, dates, times (24h & am/pm), and day periods.
 */
export function parseQuickAdd(
  input: string,
  projects: Project[],
  now: Date = new Date(),
  sections: Section[] = [],
  ignore: QuickAddIgnore = {},
): ParsedQuickAdd {
  const today = todayISO(now);
  let working = input.trim();
  if (!working) {
    return { title: '' };
  }

  let dueDate: string | undefined;
  let dueTime: string | undefined;
  let recurrence: RecurrenceRule | undefined;
  let projectId: string | undefined;
  let projectName: string | undefined;
  let sectionId: string | undefined;
  let sectionName: string | undefined;

  // 1. Extract #Project or #Project/Section (supports multi-word names and leading emojis, longest match first)
  if (!ignore.project && working.includes('#')) {
    const activeProjs = projects.filter((p) => !p.deleted_at);
    const activeSecs = sections.filter((s) => !s.deleted_at);

    interface TargetCand {
      project: Project;
      section?: Section;
      normalized: string;
    }

    const candidates: TargetCand[] = [];
    const seenKeys = new Set<string>();
    const addCand = (project: Project, rawLabel: string, section?: Section) => {
      const normalized = stripAccents(rawLabel.trim());
      if (!normalized) return;
      const dedupKey = `${project.id}:${section?.id ?? ''}:${normalized}`;
      if (seenKeys.has(dedupKey)) return;
      seenKeys.add(dedupKey);
      candidates.push({ project, section, normalized });
    };

    for (const p of activeProjs) {
      const pClean = stripLeadingEmoji(p.name);
      const pVariants = pClean && pClean !== p.name ? [p.name, pClean] : [p.name];

      for (const s of activeSecs) {
        if (s.project_id !== p.id) continue;
        const sClean = stripLeadingEmoji(s.name);
        const sVariants = sClean && sClean !== s.name ? [s.name, sClean] : [s.name];
        for (const pv of pVariants) {
          for (const sv of sVariants) {
            addCand(p, `${pv}/${sv}`, s);
          }
        }
      }
      for (const pv of pVariants) {
        addCand(p, pv);
      }
    }
    candidates.sort((a, b) => b.normalized.length - a.normalized.length);

    // Find every '#' at a word boundary in the original string and try longest candidate match.
    let matched = false;
    for (let hashIdx = working.indexOf('#'); hashIdx !== -1 && !matched; hashIdx = working.indexOf('#', hashIdx + 1)) {
      if (hashIdx > 0 && !/\s/.test(working[hashIdx - 1])) continue;
      for (const cand of candidates) {
        const endIdx = matchNormalizedAt(working, hashIdx + 1, cand.normalized);
        if (endIdx !== -1) {
          projectId = cand.project.id;
          projectName = cand.project.name;
          sectionId = cand.section?.id;
          sectionName = cand.section?.name;
          working = `${working.slice(0, hashIdx)} ${working.slice(endIdx)}`;
          matched = true;
          break;
        }
      }
    }

    if (!matched) {
      const hashMatch = working.match(/(?:^|\s)#([^\s#/]+)(?:\/([^\s#]+))?/);
      if (hashMatch) {
        const projNeedle = stripAccents(stripLeadingEmoji(hashMatch[1]) || hashMatch[1]);
        const foundProj =
          activeProjs.find((p) => {
            const full = stripAccents(p.name);
            const clean = stripAccents(stripLeadingEmoji(p.name));
            return full === projNeedle || clean === projNeedle;
          }) ??
          activeProjs.find((p) => {
            const full = stripAccents(p.name);
            const clean = stripAccents(stripLeadingEmoji(p.name));
            return full.startsWith(projNeedle) || clean.startsWith(projNeedle);
          });
        if (foundProj) {
          projectId = foundProj.id;
          projectName = foundProj.name;
          if (hashMatch[2]) {
            const secNeedle = stripAccents(stripLeadingEmoji(hashMatch[2]) || hashMatch[2]);
            const foundSec = activeSecs.find((s) => {
              if (s.project_id !== foundProj.id) return false;
              const full = stripAccents(s.name);
              const clean = stripAccents(stripLeadingEmoji(s.name));
              return full.startsWith(secNeedle) || clean.startsWith(secNeedle);
            });
            if (foundSec) {
              sectionId = foundSec.id;
              sectionName = foundSec.name;
            }
          }
          working = working.replace(hashMatch[0], ' ');
        }
      }
    }
  }

  // 2. Extract recurrence rules (PT-BR + EN)
  if (!ignore.recurrence) {
    // 2a. "a partir de <date>" / "starting <date>" paired with recurrence
    let startingDate: string | undefined;
    const startMatch = working.match(/(?:^|\s)(?:a\s+partir\s+de|starting)\s+([^\s]+(?:\s+de\s+[^\s]+|\s+\d{1,2})?)/i);
    if (startMatch) {
      const parsedStart = extractSingleDate(startMatch[1], today, now);
      if (parsedStart.dueDate) {
        startingDate = parsedStart.dueDate;
        working = working.replace(startMatch[0], ' ');
      }
    }

    // 2b. Annual fixed date: "todo 25 de dezembro", "todo dia 25/12", "every dec 25", "every 25 dec"
    const annualPtNum = working.match(/(?:^|\s)(todo!?|every!?|ev!?)\s+(?:dia\s+)?(\d{1,2})[/-](\d{1,2})(?=$|[\s,;.])/i);
    if (annualPtNum) {
      const day = Number(annualPtNum[2]);
      const month = Number(annualPtNum[3]);
      const iso = nextMonthDayISO(today, month, day);
      if (iso) {
        const mode: RecurrenceMode = annualPtNum[1].includes('!') ? 'after_completion' : 'fixed';
        recurrence = { mode, unit: 'year', interval: 1 };
        dueDate = startingDate ?? iso;
        working = working.replace(annualPtNum[0], ' ');
      }
    }

    if (!recurrence) {
      const annualNamed1 = new RegExp(
        `(?:^|\\s)(todo!?|every!?|ev!?)\\s+(?:dia\\s+)?(\\d{1,2})(?:st|nd|rd|th)?(?:\\s+(?:de|of))?\\s+(${MONTH_TOKEN})(?=$|[\\s,;.])`,
        'i',
      );
      const m1 = working.match(annualNamed1);
      if (m1) {
        const day = Number(m1[2]);
        const month = MONTH_MAP[stripAccents(m1[3])];
        const iso = month ? nextMonthDayISO(today, month, day) : null;
        if (iso) {
          const mode: RecurrenceMode = m1[1].includes('!') ? 'after_completion' : 'fixed';
          recurrence = { mode, unit: 'year', interval: 1 };
          dueDate = startingDate ?? iso;
          working = working.replace(m1[0], ' ');
        }
      }
    }

    if (!recurrence) {
      const annualNamed2 = new RegExp(
        `(?:^|\\s)(todo!?|every!?|ev!?)\\s+(${MONTH_TOKEN})\\s+(\\d{1,2})(?:st|nd|rd|th)?(?=$|[\\s,;.])`,
        'i',
      );
      const m2 = working.match(annualNamed2);
      if (m2) {
        const month = MONTH_MAP[stripAccents(m2[2])];
        const day = Number(m2[3]);
        const iso = month ? nextMonthDayISO(today, month, day) : null;
        if (iso) {
          const mode: RecurrenceMode = m2[1].includes('!') ? 'after_completion' : 'fixed';
          recurrence = { mode, unit: 'year', interval: 1 };
          dueDate = startingDate ?? iso;
          working = working.replace(m2[0], ' ');
        }
      }
    }

    // 2c. Weekdays / Workdays / Weekends
    if (!recurrence) {
      const workdays = working.match(
        /(?:^|\s)(?:todo!?\s+dia\s+[uú]til|todos\s+os\s+dias\s+[uú]teis|dias\s+[uú]teis|every!?\s+(?:weekday|workday)|ev!?\s+(?:weekday|workday))(?=$|[\s,;.])/i,
      );
      if (workdays) {
        const mode: RecurrenceMode = workdays[0].includes('!') ? 'after_completion' : 'fixed';
        const wds = [1, 2, 3, 4, 5];
        recurrence = { mode, unit: 'week', interval: 1, weekdays: wds };
        dueDate = startingDate ?? nextOfWeekdaysISO(today, wds);
        working = working.replace(workdays[0], ' ');
      }
    }

    if (!recurrence) {
      const recWeekend = working.match(
        /(?:^|\s)(?:todo!?\s+fim\s+de\s+semana|todos\s+os\s+fins\s+de\s+semana|every!?\s+weekend|ev!?\s+weekend)(?=$|[\s,;.])/i,
      );
      if (recWeekend) {
        const mode: RecurrenceMode = recWeekend[0].includes('!') ? 'after_completion' : 'fixed';
        const wds = [0, 6];
        recurrence = { mode, unit: 'week', interval: 1, weekdays: wds };
        dueDate = startingDate ?? nextOfWeekdaysISO(today, wds);
        working = working.replace(recWeekend[0], ' ');
      }
    }

    // 2d. "dia sim, dia não" / "semana sim, semana não" / "every other day|week|month|year"
    if (!recurrence) {
      const everyOther = working.match(
        /(?:^|\s)(?:dia\s+sim,?\s+dia\s+n[aã]o|semana\s+sim,?\s+semana\s+n[aã]o|(?:every!?|ev!?)\s+other\s+(day|week|month|year))(?=$|[\s,;.])/i,
      );
      if (everyOther) {
        const mode: RecurrenceMode = everyOther[0].includes('!') ? 'after_completion' : 'fixed';
        const rawText = stripAccents(everyOther[0]);
        let unit: RecurrenceUnit = 'day';
        if (rawText.includes('semana') || everyOther[1]?.toLowerCase() === 'week') unit = 'week';
        else if (everyOther[1]?.toLowerCase() === 'month') unit = 'month';
        else if (everyOther[1]?.toLowerCase() === 'year') unit = 'year';
        recurrence = { mode, unit, interval: 2 };
        if (startingDate) dueDate = startingDate;
        working = working.replace(everyOther[0], ' ');
      }
    }

    // 2e. Monthly last day: "every last day [of month]" / "todo último dia [do mês]"
    if (!recurrence) {
      const recLastDay = working.match(
        /(?:^|\s)(todo!?|every!?|ev!?)\s+(?:[uú]ltimo\s+dia(?:\s+do\s+m[eê]s)?|last\s+day(?:\s+of\s+(?:the\s+)?month)?)(?=$|[\s,;.])/i,
      );
      if (recLastDay) {
        const mode: RecurrenceMode = recLastDay[1].includes('!') ? 'after_completion' : 'fixed';
        recurrence = { mode, unit: 'month', interval: 1, day_of_month: 31 };
        dueDate = startingDate ?? endOfMonthISO(today);
        working = working.replace(recLastDay[0], ' ');
      }
    }

    // 2f. Interval (checked before bare monthly day so "every 15 days" / "every 3rd day" / "every 3th day" match here)
    if (!recurrence) {
      const recInterval = working.match(
        /(?:^|\s)(todo!?|a\s+cada!?|every!?|ev!?)\s+(\d{1,3})(?:st|nd|rd|th)?\s+(dias?|days?|semanas?|sem|weeks?|wks?|m[eê]s|meses|months?|mos?|anos?|years?|yrs?)(?=$|[\s,;.])/i,
      );
      if (recInterval) {
        const interval = Number(recInterval[2]);
        const unit = parseUnit(recInterval[3]);
        if (unit && interval >= 1 && interval <= 365) {
          const mode: RecurrenceMode = recInterval[1].includes('!') ? 'after_completion' : 'fixed';
          recurrence = { mode, unit, interval };
          if (startingDate) dueDate = startingDate;
          working = working.replace(recInterval[0], ' ');
        }
      }
    }

    // 2f2. Monthly day: "todo dia 10" / "todo! dia 10" / "every 10th" / "every 9" / "every! 20"
    if (!recurrence) {
      const recDayOfMonth = working.match(
        /(?:^|\s)(todo!?|every!?|ev!?)\s+(?:dia\s+(\d{1,2})|(?:the\s+)?(\d{1,2})(?:st|nd|rd|th)?)(?=$|[\s,;.])/i,
      );
      if (recDayOfMonth) {
        const day = Number(recDayOfMonth[2] ?? recDayOfMonth[3]);
        if (day >= 1 && day <= 31) {
          const mode: RecurrenceMode = recDayOfMonth[1].includes('!') ? 'after_completion' : 'fixed';
          recurrence = { mode, unit: 'month', interval: 1, day_of_month: day };
          dueDate = startingDate ?? nextDayOfMonthISO(today, day);
          working = working.replace(recDayOfMonth[0], ' ');
        }
      }
    }

    // 2g. Single or multiple weekdays: "toda seg, qua e sex", "toda segunda e quinta", "every mon, wed, fri"
    if (!recurrence) {
      const multiWdRe = new RegExp(
        `(?:^|\\s)(tod[ao]s?\\s+as|tod[ao]!?|every!?|ev!?)\\s+(${WEEKDAY_TOKEN}(?:(?:\\s*,\\s*|\\s+(?:e|and)\\s+)${WEEKDAY_TOKEN})*)(?=$|[\\s;.])`,
        'i',
      );
      const mwd = working.match(multiWdRe);
      if (mwd) {
        const wds = parseWeekdayList(mwd[2]);
        if (wds.length > 0) {
          const mode: RecurrenceMode = mwd[1].includes('!') ? 'after_completion' : 'fixed';
          recurrence = { mode, unit: 'week', interval: 1, weekdays: wds };
          dueDate = startingDate ?? nextOfWeekdaysISO(today, wds);
          working = working.replace(mwd[0], ' ');
        }
      }
    }

    // 2h. Simple periodic phrases & shorthands (PT-BR + EN: "td", "evd", "du")
    if (!recurrence) {
      const duMatch = working.match(/(?:^|\s)du(?=$|[\s,;.])/i);
      if (duMatch) {
        recurrence = { mode: 'fixed', unit: 'week', interval: 1, weekdays: [1, 2, 3, 4, 5] };
        dueDate = startingDate ?? nextOfWeekdaysISO(today, [1, 2, 3, 4, 5]);
        working = working.replace(duMatch[0], ' ');
      }
    }

    if (!recurrence) {
      const simpleRec: Array<{ re: RegExp; unit: RecurrenceUnit }> = [
        { re: /(?:^|\s)(?:td|evd|todo!?\s+dia|todos\s+os\s+dias|diariamente|(?:every!?|ev!?)\s+day|daily)(?=$|[\s,;.])/i, unit: 'day' },
        { re: /(?:^|\s)(?:toda!?\s+semana|semanalmente|(?:every!?|ev!?)\s+week|weekly)(?=$|[\s,;.])/i, unit: 'week' },
        { re: /(?:^|\s)(?:todo!?\s+m[eê]s|mensalmente|(?:every!?|ev!?)\s+month|monthly)(?=$|[\s,;.])/i, unit: 'month' },
        { re: /(?:^|\s)(?:todo!?\s+ano|anualmente|(?:every!?|ev!?)\s+year|yearly|annually)(?=$|[\s,;.])/i, unit: 'year' },
      ];
      for (const item of simpleRec) {
        const m = working.match(item.re);
        if (m) {
          const mode: RecurrenceMode = m[0].includes('!') ? 'after_completion' : 'fixed';
          recurrence = { mode, unit: item.unit, interval: 1 };
          if (startingDate) dueDate = startingDate;
          working = working.replace(m[0], ' ');
          break;
        }
      }
    }
  }

  // 3. Extract time (24h, 12h am/pm, "in N hours" / "daqui a N horas", and day periods)
  if (!ignore.date) {
    // 3a. "daqui a N horas" / "em N horas" / "in N hours"
    const inHours = working.match(/(?:^|\s)(?:em|daqui\s+a|in)\s+(\d{1,2})\s+(?:horas?|hrs?|hours?)(?=$|[\s,;.])/i);
    if (inHours) {
      const hrs = Number(inHours[1]);
      if (hrs >= 1 && hrs <= 72) {
        const target = new Date(now.getTime() + hrs * 3600 * 1000);
        dueDate = dueDate ?? todayISO(target);
        dueTime = `${String(target.getHours()).padStart(2, '0')}:${String(target.getMinutes()).padStart(2, '0')}`;
        working = working.replace(inHours[0], ' ');
      }
    }

    // 3b. 12h am/pm: "9am", "2:30pm", "at 5pm"
    if (!dueTime) {
      const ampmMatch = working.match(/(?:^|\s)(?:(?:at|[aà]s)\s+)?(\d{1,2})(?::(\d{2}))?\s*(am|pm)(?=$|[\s,;.])/i);
      if (ampmMatch) {
        let hh = Number(ampmMatch[1]);
        const mm = Number(ampmMatch[2] ?? '0');
        const meridiem = ampmMatch[3].toLowerCase();
        if (hh >= 1 && hh <= 12 && mm >= 0 && mm <= 59) {
          if (meridiem === 'am' && hh === 12) hh = 0;
          if (meridiem === 'pm' && hh !== 12) hh += 12;
          dueTime = `${String(hh).padStart(2, '0')}:${String(mm).padStart(2, '0')}`;
          working = working.replace(ampmMatch[0], ' ');
        }
      }
    }

    // 3c. 24h: "às 14h30", "14h", "14:30", "at 9:00"
    if (!dueTime) {
      const time24 = working.match(/(?:^|\s)(?:(?:[aà]s|at)\s+)?(\d{1,2})(?:h(\d{2})?|:(\d{2}))(?=$|[\s,;.])/i);
      if (time24) {
        const hh = Number(time24[1]);
        const mm = Number(time24[2] ?? time24[3] ?? '0');
        if (hh >= 0 && hh <= 23 && mm >= 0 && mm <= 59) {
          dueTime = `${String(hh).padStart(2, '0')}:${String(mm).padStart(2, '0')}`;
          working = working.replace(time24[0], ' ');
        }
      }
    }

    // 3d. Day periods (PT-BR + EN)
    if (!dueTime) {
      const periods: Array<{ re: RegExp; time: string }> = [
        { re: /(?:^|\s)(?:(?:de|pela)\s+)?(?:manh[aã]|morning)(?=$|[\s,;.])/i, time: '09:00' },
        { re: /(?:^|\s)(?:ao\s+)?(?:meio-dia|noon)(?=$|[\s,;.])/i, time: '12:00' },
        { re: /(?:^|\s)(?:[aà]\s+|de\s+)?(?:tarde|afternoon)(?=$|[\s,;.])/i, time: '14:00' },
        { re: /(?:^|\s)(?:[aà]\s+|de\s+)?(?:noite|evening)(?=$|[\s,;.])/i, time: '19:00' },
        { re: /(?:^|\s)(?:[aà]\s+)?(?:meia-noite|midnight)(?=$|[\s,;.])/i, time: '00:00' },
      ];
      for (const p of periods) {
        const m = working.match(p.re);
        if (m) {
          dueTime = p.time;
          working = working.replace(m[0], ' ');
          break;
        }
      }
    }

    // 4. Extract date (if not already set by recurrence or "in N hours")
    if (!dueDate) {
      const res = extractSingleDate(working, today, now);
      if (res.dueDate) {
        dueDate = res.dueDate;
        working = res.rest;
      }
    }

    // Default dueDate to today when time or recurrence was parsed without an explicit date.
    if (!dueDate && (dueTime || recurrence)) {
      dueDate = today;
    }
  } else if (!dueDate && recurrence) {
    dueDate = today;
  }

  // Parse standalone priority token: p1, p2, p3, p4
  let priority: TaskPriority | undefined;
  if (!ignore.priority) {
    const prioMatch = /(?:^|\s)(p[1-4])(?=\s|$)/i.exec(working);
    if (prioMatch) {
      priority = Number(prioMatch[1].slice(1)) as TaskPriority;
      working = working.replace(/(?:^|\s)p[1-4](?=\s|$)/i, ' ');
    }
  }

  // Parse @label tokens (must be preceded by start-of-string or whitespace so emails stay intact)
  let labels: string[] | undefined;
  if (!ignore.labels) {
    const found: string[] = [];
    const seen = new Set<string>();
    working = working.replace(/(^|\s)@([^\s@#]{1,32})(?=\s|$)/g, (full, lead: string, rawTag: string) => {
      const clean = rawTag.replace(/[.,;:!?]+$/, '').toLowerCase();
      if (!clean) return full;
      if (!seen.has(clean) && found.length < 10) {
        seen.add(clean);
        found.push(clean);
      }
      return lead;
    });
    if (found.length > 0) {
      labels = found;
    }
  }

  const cleanTitle = working.replace(/\s+/g, ' ').trim();
  return {
    title: cleanTitle || input.trim(),
    priority,
    labels,
    dueDate,
    dueTime,
    recurrence,
    projectId,
    projectName,
    sectionId,
    sectionName,
  };
}

/**
 * Detects an active `#query` token right before the caret for Quick Add project/section autocomplete.
 */
export function findActiveHashTrigger(text: string, caret: number): HashTrigger | null {
  const before = text.slice(0, caret);
  const hashIdx = before.lastIndexOf('#');
  if (hashIdx === -1) return null;
  if (hashIdx > 0 && !/\s/.test(before[hashIdx - 1])) return null;
  const query = before.slice(hashIdx + 1);
  // Stop suggesting once user types two spaces after a completed tag
  if (query.includes('  ')) return null;
  return { start: hashIdx, end: caret, query };
}

/**
 * Builds ranked `#Project` and `#Project/Section` autocomplete suggestions for a `#` query.
 */
export function getHashSuggestions(
  query: string,
  projects: Project[],
  sections: Section[],
): HashSuggestion[] {
  const activeProjs = projects.filter((p) => !p.deleted_at);
  const activeSecs = sections.filter((s) => !s.deleted_at);
  const qNorm = stripAccents(query.trim());

  const out: HashSuggestion[] = [];
  const hasSlash = qNorm.includes('/');
  const [projPart, secPart] = hasSlash ? qNorm.split('/', 2) : [qNorm, ''];

  for (const p of activeProjs) {
    const pNorm = stripAccents(p.name);
    const pClean = stripAccents(stripLeadingEmoji(p.name));
    const projMatches = projPart === '' || pNorm.includes(projPart) || pClean.includes(projPart);
    if (!projMatches) continue;

    if (!hasSlash) {
      out.push({
        key: `p:${p.id}`,
        projectId: p.id,
        projectName: p.name,
        projectColor: p.color || '#b362ff',
        isShared: p.visibility === 'shared',
        insertText: `#${p.name}`,
      });
    }

    const pSections = activeSecs.filter((s) => s.project_id === p.id);
    for (const s of pSections) {
      const sNorm = stripAccents(s.name);
      const sClean = stripAccents(stripLeadingEmoji(s.name));
      if (!hasSlash || secPart === '' || sNorm.includes(secPart) || sClean.includes(secPart)) {
        out.push({
          key: `s:${s.id}`,
          projectId: p.id,
          projectName: p.name,
          projectColor: p.color || '#b362ff',
          isShared: p.visibility === 'shared',
          sectionId: s.id,
          sectionName: s.name,
          insertText: `#${p.name}/${s.name}`,
        });
      }
    }
  }

  // Prioritize starts-with matches (both with and without leading emoji)
  return out
    .sort((a, b) => {
      const aFull = stripAccents(a.projectName);
      const aClean = stripAccents(stripLeadingEmoji(a.projectName));
      const bFull = stripAccents(b.projectName);
      const bClean = stripAccents(stripLeadingEmoji(b.projectName));
      const aStarts = aFull.startsWith(projPart) || aClean.startsWith(projPart) ? 0 : 1;
      const bStarts = bFull.startsWith(projPart) || bClean.startsWith(projPart) ? 0 : 1;
      if (aStarts !== bStarts) return aStarts - bStarts;
      return Number(Boolean(a.sectionId)) - Number(Boolean(b.sectionId));
    })
    .slice(0, 8);
}
