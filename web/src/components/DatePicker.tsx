import { useMemo, useState } from 'react';
import { addDaysISO, formatDateDMY, todayISO } from '../domain/views';

interface DatePickerProps {
  value: string; // YYYY-MM-DD or ''
  onChange: (nextISO: string) => void;
}

const WEEKDAYS_PT = ['D', 'S', 'T', 'Q', 'Q', 'S', 'S'];
const MONTHS_PT = [
  'Janeiro',
  'Fevereiro',
  'Março',
  'Abril',
  'Maio',
  'Junho',
  'Julho',
  'Agosto',
  'Setembro',
  'Outubro',
  'Novembro',
  'Dezembro',
];

export function buildCalendarDays(year: number, monthIndex: number): Array<{ iso: string; day: number; inMonth: boolean }> {
  const firstOfMonth = new Date(year, monthIndex, 1);
  const startOffset = firstOfMonth.getDay(); // 0=Sun..6=Sat
  const daysInMonth = new Date(year, monthIndex + 1, 0).getDate();
  const prevMonthDays = new Date(year, monthIndex, 0).getDate();

  const cells: Array<{ iso: string; day: number; inMonth: boolean }> = [];

  for (let i = startOffset - 1; i >= 0; i--) {
    const day = prevMonthDays - i;
    const dt = new Date(year, monthIndex - 1, day);
    cells.push({ iso: todayISO(dt), day, inMonth: false });
  }

  for (let day = 1; day <= daysInMonth; day++) {
    const dt = new Date(year, monthIndex, day);
    cells.push({ iso: todayISO(dt), day, inMonth: true });
  }

  const remaining = (7 - (cells.length % 7)) % 7;
  for (let day = 1; day <= remaining; day++) {
    const dt = new Date(year, monthIndex + 1, day);
    cells.push({ iso: todayISO(dt), day, inMonth: false });
  }

  return cells;
}

export function DatePicker({ value, onChange }: DatePickerProps) {
  const today = todayISO();
  const initialDate = value || today;
  const [initY, initM] = initialDate.split('-').map(Number);

  const [open, setOpen] = useState(false);
  const [viewYear, setViewYear] = useState(initY);
  const [viewMonth, setViewMonth] = useState(initM - 1);

  const cells = useMemo(() => buildCalendarDays(viewYear, viewMonth), [viewYear, viewMonth]);

  function openCalendar() {
    const ref = value || today;
    const [y, m] = ref.split('-').map(Number);
    setViewYear(y);
    setViewMonth(m - 1);
    setOpen(true);
  }

  function shiftMonth(delta: number) {
    const dt = new Date(viewYear, viewMonth + delta, 1);
    setViewYear(dt.getFullYear());
    setViewMonth(dt.getMonth());
  }

  function selectDate(iso: string) {
    onChange(iso);
    setOpen(false);
  }

  return (
    <div className="datepicker-wrap">
      <button
        type="button"
        className="datepicker-trigger"
        onClick={openCalendar}
        aria-haspopup="dialog"
        aria-expanded={open}
      >
        <span className={value ? '' : 'datepicker-placeholder'}>
          {value ? formatDateDMY(value) : 'dd-mm-yyyy'}
        </span>
        <span className="datepicker-icon" aria-hidden="true">
          📅
        </span>
      </button>

      {open && (
        <div className="datepicker-backdrop" onClick={() => setOpen(false)}>
          <div className="datepicker-dialog" role="dialog" aria-label="Selecionar data" onClick={(e) => e.stopPropagation()}>
            <div className="dp-header">
              <button type="button" className="dp-nav" onClick={() => shiftMonth(-1)} aria-label="Mês anterior">
                ‹
              </button>
              <span className="dp-month">
                {MONTHS_PT[viewMonth]} {viewYear}
              </span>
              <button type="button" className="dp-nav" onClick={() => shiftMonth(1)} aria-label="Próximo mês">
                ›
              </button>
            </div>

            <div className="dp-shortcuts">
              <button type="button" className="dp-shortcut" onClick={() => selectDate(today)}>
                Hoje
              </button>
              <button type="button" className="dp-shortcut" onClick={() => selectDate(addDaysISO(today, 1))}>
                Amanhã
              </button>
              <button type="button" className="dp-shortcut dp-clear" onClick={() => selectDate('')}>
                Sem data
              </button>
            </div>

            <div className="dp-weekdays">
              {WEEKDAYS_PT.map((wd, idx) => (
                <span key={idx}>{wd}</span>
              ))}
            </div>

            <div className="dp-grid">
              {cells.map((cell) => {
                const isSelected = cell.iso === value;
                const isToday = cell.iso === today;
                return (
                  <button
                    key={cell.iso}
                    type="button"
                    className={`dp-cell ${cell.inMonth ? '' : 'outside'} ${isToday ? 'today' : ''} ${isSelected ? 'selected' : ''}`}
                    onClick={() => selectDate(cell.iso)}
                  >
                    {cell.day}
                  </button>
                );
              })}
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
