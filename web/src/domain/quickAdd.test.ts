import { describe, expect, it } from 'vitest';
import { findActiveHashTrigger, getHashSuggestions, parseQuickAdd } from './quickAdd';
import type { Project, Section } from './types';

const projects: Project[] = [
  {
    id: 'p-casa',
    owner_user_id: 'u1',
    name: 'Casa',
    visibility: 'shared',
    is_inbox: false,
    color: '#ff9d00',
    sort_order: 1,
    created_at: '2026-12-01T00:00:00Z',
    updated_at: '2026-12-01T00:00:00Z',
  },
  {
    id: 'p-saude',
    owner_user_id: 'u1',
    name: 'Saúde',
    visibility: 'personal',
    is_inbox: false,
    color: '#a5ff90',
    sort_order: 2,
    created_at: '2026-12-01T00:00:00Z',
    updated_at: '2026-12-01T00:00:00Z',
  },
  {
    id: 'p-viagem',
    owner_user_id: 'u1',
    name: 'Viagem Julho',
    visibility: 'shared',
    is_inbox: false,
    color: '#ff628c',
    sort_order: 3,
    created_at: '2026-12-01T00:00:00Z',
    updated_at: '2026-12-01T00:00:00Z',
  },
  {
    id: 'p-trabalho',
    owner_user_id: 'u1',
    name: 'Trabalho',
    visibility: 'personal',
    is_inbox: false,
    color: '#7e8cff',
    sort_order: 4,
    created_at: '2026-12-01T00:00:00Z',
    updated_at: '2026-12-01T00:00:00Z',
  },
];

const sections: Section[] = [
  {
    id: 's-super',
    project_id: 'p-trabalho',
    name: 'Super Projeto',
    sort_order: 0,
    created_at: '2026-12-01T00:00:00Z',
    updated_at: '2026-12-01T00:00:00Z',
  },
];

// Wednesday, 2026-12-23 10:00
const fixedNow = new Date(2026, 11, 23, 10, 0, 0);

describe('parseQuickAdd (PT-BR & EN)', () => {
  it('parses fixed monthly recurrence + project tag (PT-BR)', () => {
    const res = parseQuickAdd('Pagar conta de luz todo dia 10 #Casa', projects, fixedNow, sections);
    expect(res.title).toBe('Pagar conta de luz');
    expect(res.projectId).toBe('p-casa');
    expect(res.dueDate).toBe('2027-01-10');
    expect(res.recurrence).toEqual({
      mode: 'fixed',
      unit: 'month',
      interval: 1,
      day_of_month: 10,
    });
  });

  it('parses completion-relative recurrence (PT-BR & EN)', () => {
    const pt = parseQuickAdd('Trocar filtro todo! 2 semanas #saude', projects, fixedNow, sections);
    expect(pt.title).toBe('Trocar filtro');
    expect(pt.projectId).toBe('p-saude');
    expect(pt.recurrence).toEqual({ mode: 'after_completion', unit: 'week', interval: 2 });

    const en = parseQuickAdd('Change filter every! 3 days', projects, fixedNow, sections);
    expect(en.title).toBe('Change filter');
    expect(en.recurrence).toEqual({ mode: 'after_completion', unit: 'day', interval: 3 });
  });

  it('parses multiple weekdays, workdays, weekends, and every-other rules', () => {
    const multiPt = parseQuickAdd('Academia toda seg, qua e sex', projects, fixedNow, sections);
    expect(multiPt.title).toBe('Academia');
    expect(multiPt.recurrence).toEqual({ mode: 'fixed', unit: 'week', interval: 1, weekdays: [1, 3, 5] });
    expect(multiPt.dueDate).toBe('2026-12-25'); // Friday

    const multiEn = parseQuickAdd('Standup every mon, wed and fri 9:30am', projects, fixedNow, sections);
    expect(multiEn.title).toBe('Standup');
    expect(multiEn.dueTime).toBe('09:30');
    expect(multiEn.recurrence).toEqual({ mode: 'fixed', unit: 'week', interval: 1, weekdays: [1, 3, 5] });

    const workPt = parseQuickAdd('Checar e-mail todo dia útil', projects, fixedNow, sections);
    expect(workPt.recurrence).toEqual({ mode: 'fixed', unit: 'week', interval: 1, weekdays: [1, 2, 3, 4, 5] });

    const workEn = parseQuickAdd('Daily standup every weekday', projects, fixedNow, sections);
    expect(workEn.recurrence).toEqual({ mode: 'fixed', unit: 'week', interval: 1, weekdays: [1, 2, 3, 4, 5] });

    const weekendEn = parseQuickAdd('Water plants every weekend', projects, fixedNow, sections);
    expect(weekendEn.recurrence).toEqual({ mode: 'fixed', unit: 'week', interval: 1, weekdays: [0, 6] });

    const altPt = parseQuickAdd('Regar plantas dia sim, dia não', projects, fixedNow, sections);
    expect(altPt.title).toBe('Regar plantas');
    expect(altPt.recurrence).toEqual({ mode: 'fixed', unit: 'day', interval: 2 });

    const altEn = parseQuickAdd('Run every other day', projects, fixedNow, sections);
    expect(altEn.title).toBe('Run');
    expect(altEn.recurrence).toEqual({ mode: 'fixed', unit: 'day', interval: 2 });
  });

  it('parses named months, compound relatives, annual fixed dates, and starting dates', () => {
    const ptMonth = parseQuickAdd('Consulta 15 de janeiro 14h', projects, fixedNow, sections);
    expect(ptMonth.title).toBe('Consulta');
    expect(ptMonth.dueDate).toBe('2027-01-15');
    expect(ptMonth.dueTime).toBe('14:00');

    const enMonth = parseQuickAdd('Flight jan 15 at 5pm', projects, fixedNow, sections);
    expect(enMonth.title).toBe('Flight');
    expect(enMonth.dueDate).toBe('2027-01-15');
    expect(enMonth.dueTime).toBe('17:00');

    const nextWk = parseQuickAdd('Planejar sprint próxima semana', projects, fixedNow, sections);
    expect(nextWk.dueDate).toBe('2026-12-28'); // next Monday

    const eom = parseQuickAdd('Fechar mês end of month', projects, fixedNow, sections);
    expect(eom.dueDate).toBe('2026-12-31');

    const annual = parseQuickAdd('Comprar panetone todo 25 de dezembro', projects, fixedNow, sections);
    expect(annual.title).toBe('Comprar panetone');
    expect(annual.dueDate).toBe('2026-12-25');
    expect(annual.recurrence).toEqual({ mode: 'fixed', unit: 'year', interval: 1 });

    const starting = parseQuickAdd('Relatório toda segunda a partir de 05/01', projects, fixedNow, sections);
    expect(starting.title).toBe('Relatório');
    expect(starting.dueDate).toBe('2027-01-05');
    expect(starting.recurrence).toEqual({ mode: 'fixed', unit: 'week', interval: 1, weekdays: [1] });
  });

  it('parses day periods and relative hours (PT-BR & EN)', () => {
    const evening = parseQuickAdd('Jantar amanhã à noite', projects, fixedNow, sections);
    expect(evening.title).toBe('Jantar');
    expect(evening.dueDate).toBe('2026-12-24');
    expect(evening.dueTime).toBe('19:00');

    const inHrs = parseQuickAdd('Ligar banco daqui a 2 horas', projects, fixedNow, sections);
    expect(inHrs.title).toBe('Ligar banco');
    expect(inHrs.dueDate).toBe('2026-12-23');
    expect(inHrs.dueTime).toBe('12:00');

    const noonEn = parseQuickAdd('Lunch tomorrow noon', projects, fixedNow, sections);
    expect(noonEn.title).toBe('Lunch');
    expect(noonEn.dueDate).toBe('2026-12-24');
    expect(noonEn.dueTime).toBe('12:00');
  });

  it('parses multi-word #Project and #Project/Section and supports ignore flags', () => {
    const multi = parseQuickAdd('Reservar hotel #Viagem Julho amanhã', projects, fixedNow, sections);
    expect(multi.title).toBe('Reservar hotel');
    expect(multi.projectId).toBe('p-viagem');
    expect(multi.dueDate).toBe('2026-12-24');

    const withSec = parseQuickAdd('Subir deploy #Trabalho/Super Projeto hoje', projects, fixedNow, sections);
    expect(withSec.title).toBe('Subir deploy');
    expect(withSec.projectId).toBe('p-trabalho');
    expect(withSec.sectionId).toBe('s-super');
    expect(withSec.sectionName).toBe('Super Projeto');

    const ignored = parseQuickAdd('Fazer bolo hoje #Casa', projects, fixedNow, sections, { date: true });
    expect(ignored.title).toBe('Fazer bolo hoje');
    expect(ignored.dueDate).toBeUndefined();
    expect(ignored.projectId).toBe('p-casa');
  });

  it('detects # autocomplete triggers and ranks project + section suggestions', () => {
    const trig = findActiveHashTrigger('Comprar passagens #Trab', 23);
    expect(trig).toEqual({ start: 18, end: 23, query: 'Trab' });

    const suggestions = getHashSuggestions('Trab', projects, sections);
    expect(suggestions.map((s) => s.insertText)).toEqual(['#Trabalho', '#Trabalho/Super Projeto']);

    const secOnly = getHashSuggestions('Trabalho/Sup', projects, sections);
    expect(secOnly.map((s) => s.insertText)).toEqual(['#Trabalho/Super Projeto']);
  });

  it('matches and autocompletes projects & sections with leading emojis (with or without typing the emoji)', () => {
    const emojiProjects: Project[] = [
      ...projects,
      {
        id: 'p-feitin',
        owner_user_id: 'u1',
        name: '✅ Feitin',
        visibility: 'shared',
        is_inbox: false,
        color: '#a5ff90',
        sort_order: 5,
        created_at: '2026-12-01T00:00:00Z',
        updated_at: '2026-12-01T00:00:00Z',
      },
    ];
    const emojiSections: Section[] = [
      ...sections,
      {
        id: 's-feitos',
        project_id: 'p-feitin',
        name: '✅ Feitos',
        sort_order: 0,
        created_at: '2026-12-01T00:00:00Z',
        updated_at: '2026-12-01T00:00:00Z',
      },
    ];

    const withoutEmoji = parseQuickAdd('Testando NLP no #Feitin hoje', emojiProjects, fixedNow, emojiSections);
    expect(withoutEmoji.title).toBe('Testando NLP no');
    expect(withoutEmoji.projectId).toBe('p-feitin');
    expect(withoutEmoji.projectName).toBe('✅ Feitin');

    const withEmoji = parseQuickAdd('Testando NLP no #✅ Feitin/✅ Feitos amanhã', emojiProjects, fixedNow, emojiSections);
    expect(withEmoji.title).toBe('Testando NLP no');
    expect(withEmoji.projectId).toBe('p-feitin');
    expect(withEmoji.sectionId).toBe('s-feitos');

    const cleanSection = parseQuickAdd('Deploy #Feitin/Feitos', emojiProjects, fixedNow, emojiSections);
    expect(cleanSection.projectId).toBe('p-feitin');
    expect(cleanSection.sectionId).toBe('s-feitos');

    const sugg = getHashSuggestions('Feitin', emojiProjects, emojiSections);
    expect(sugg.map((s) => s.insertText)).toEqual(['#✅ Feitin', '#✅ Feitin/✅ Feitos']);
  });

  it('parses p1-p4 priorities and @labels without touching emails', () => {
    const res = parseQuickAdd('Pagar IPVA p1 @Finanças @urgente enviar para foo@bar.com amanhã', projects, fixedNow, []);
    expect(res.priority).toBe(1);
    expect(res.labels).toEqual(['finanças', 'urgente']);
    expect(res.dueDate).toBe('2026-12-24');
    expect(res.title).toBe('Pagar IPVA enviar para foo@bar.com');
  });

  it('parses bare monthly days, ordinal intervals, every last day, and ordinal day-month dates', () => {
    const r1 = parseQuickAdd('Rent every 9', projects, fixedNow, []);
    expect(r1.recurrence).toEqual({ mode: 'fixed', unit: 'month', interval: 1, day_of_month: 9 });
    expect(r1.dueDate).toBe('2027-01-09');

    const r2 = parseQuickAdd('Water plants every 3th day', projects, fixedNow, []);
    expect(r2.recurrence).toEqual({ mode: 'fixed', unit: 'day', interval: 3 });

    const r3 = parseQuickAdd('Close books every last day', projects, fixedNow, []);
    expect(r3.recurrence).toEqual({ mode: 'fixed', unit: 'month', interval: 1, day_of_month: 31 });
    expect(r3.dueDate).toBe('2026-12-31');

    const r4 = parseQuickAdd('Birthday every 8th Oct at 6pm', projects, fixedNow, []);
    expect(r4.recurrence).toEqual({ mode: 'fixed', unit: 'year', interval: 1 });
    expect(r4.dueDate).toBe('2027-10-08');
    expect(r4.dueTime).toBe('18:00');
  });

  it('supports compact natural-language shorthands (hj, amn, dda, fds, eom, +Nd/+Ns/+Nm, td, du) without false positives', () => {
    expect(parseQuickAdd('Ligar banco hj 15h', projects, fixedNow, [])).toMatchObject({
      title: 'Ligar banco',
      dueDate: '2026-12-23',
      dueTime: '15:00',
    });
    expect(parseQuickAdd('Pagar boleto amn', projects, fixedNow, [])).toMatchObject({
      title: 'Pagar boleto',
      dueDate: '2026-12-24',
    });
    expect(parseQuickAdd('Revisar PR dda', projects, fixedNow, [])).toMatchObject({
      title: 'Revisar PR',
      dueDate: '2026-12-25',
    });
    expect(parseQuickAdd('Lavar carro fds', projects, fixedNow, [])).toMatchObject({
      title: 'Lavar carro',
      dueDate: '2026-12-26',
    });
    expect(parseQuickAdd('Fechar contas eom', projects, fixedNow, [])).toMatchObject({
      title: 'Fechar contas',
      dueDate: '2026-12-31',
    });
    expect(parseQuickAdd('Follow-up +3d', projects, fixedNow, [])).toMatchObject({
      title: 'Follow-up',
      dueDate: '2026-12-26',
    });
    expect(parseQuickAdd('Revisao +2s', projects, fixedNow, [])).toMatchObject({
      title: 'Revisao',
      dueDate: '2027-01-06',
    });
    expect(parseQuickAdd('Tomar vitamina td 08h', projects, fixedNow, [])).toMatchObject({
      title: 'Tomar vitamina',
      dueTime: '08:00',
      recurrence: { mode: 'fixed', unit: 'day', interval: 1 },
    });
    expect(parseQuickAdd('Checar emails du 09h', projects, fixedNow, [])).toMatchObject({
      title: 'Checar emails',
      dueTime: '09:00',
      recurrence: { mode: 'fixed', unit: 'week', interval: 1, weekdays: [1, 2, 3, 4, 5] },
    });
    // Negative case: "3d" without '+' must NOT be parsed as a date.
    const neg = parseQuickAdd('Comprar impressora 3d', projects, fixedNow, []);
    expect(neg.dueDate).toBeUndefined();
    expect(neg.title).toBe('Comprar impressora 3d');
  });
});
