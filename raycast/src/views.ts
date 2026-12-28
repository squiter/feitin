import type { RecurrenceRule, Task } from './types';

export function todayISO(now: Date = new Date()): string {
  const y = now.getFullYear();
  const m = String(now.getMonth() + 1).padStart(2, '0');
  const d = String(now.getDate()).padStart(2, '0');
  return `${y}-${m}-${d}`;
}

export function dateToISO(dt: Date): string {
  return todayISO(dt);
}

export function addDaysISO(baseISO: string, days: number): string {
  const [y, m, d] = baseISO.split('-').map(Number);
  const dt = new Date(y, m - 1, d + days);
  return todayISO(dt);
}

export function formatDateDMY(isoDate: string): string {
  const parts = isoDate.split('-');
  if (parts.length !== 3) return isoDate;
  return `${parts[2]}-${parts[1]}-${parts[0]}`;
}

export function diffDaysISO(targetISO: string, baseISO: string): number | null {
  const tParts = targetISO.split('-').map(Number);
  const bParts = baseISO.split('-').map(Number);
  if (tParts.length !== 3 || bParts.length !== 3) return null;
  if (tParts.some(Number.isNaN) || bParts.some(Number.isNaN)) return null;
  const tUTC = Date.UTC(tParts[0], tParts[1] - 1, tParts[2]);
  const bUTC = Date.UTC(bParts[0], bParts[1] - 1, bParts[2]);
  return Math.round((tUTC - bUTC) / 86_400_000);
}

export function formatDueLabel(dueDate?: string, dueTime?: string, today: string = todayISO()): string {
  if (!dueDate) return '';
  const diff = diffDaysISO(dueDate, today);

  let dayPart = formatDateDMY(dueDate);
  if (diff === 0) {
    dayPart = 'Hoje';
  } else if (diff === 1) {
    dayPart = 'Amanhã';
  } else if (diff === -1) {
    dayPart = 'Ontem';
  } else if (diff !== null && diff >= 2 && diff <= 6) {
    dayPart = `Em ${diff} dias`;
  } else if (diff !== null && diff <= -2 && diff >= -6) {
    dayPart = `Há ${Math.abs(diff)} dias`;
  }

  return dueTime ? `${dayPart}, ${dueTime}` : dayPart;
}

const WEEKDAY_SHORT_PT = ['dom', 'seg', 'ter', 'qua', 'qui', 'sex', 'sáb'];

export function formatRecurrenceLabel(rule?: RecurrenceRule): string {
  if (!rule) return '';
  const prefix = rule.mode === 'after_completion' ? 'após concluir · ' : '';
  if (rule.unit === 'week' && rule.weekdays && rule.weekdays.length > 0) {
    const key = rule.weekdays.join(',');
    if (key === '1,2,3,4,5') return `${prefix}dias úteis`;
    if (key === '0,6') return `${prefix}fins de semana`;
    const names = rule.weekdays.map((d) => WEEKDAY_SHORT_PT[d] ?? String(d)).join(', ');
    return `${prefix}toda ${names}`;
  }
  if (rule.interval === 1) {
    switch (rule.unit) {
      case 'day':
        return `${prefix}todo dia`;
      case 'week':
        return `${prefix}toda semana`;
      case 'month':
        return rule.day_of_month ? `${prefix}todo dia ${rule.day_of_month}` : `${prefix}todo mês`;
      case 'year':
        return `${prefix}todo ano`;
    }
  }
  const plural = { day: 'dias', week: 'sem', month: 'meses', year: 'anos' }[rule.unit];
  return `${prefix}a cada ${rule.interval} ${plural}`;
}

export function isOverdue(task: Task, today: string = todayISO()): boolean {
  return !task.completed_at && Boolean(task.due_date && task.due_date < today);
}
