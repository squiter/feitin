import {
  Action,
  ActionPanel,
  Form,
  getPreferenceValues,
  Icon,
  openExtensionPreferences,
  popToRoot,
  showToast,
  Toast,
} from '@raycast/api';
import { useCachedPromise } from '@raycast/utils';
import { useMemo, useState } from 'react';
import { buildCreateTaskInput, FeitinClient } from './api';
import { parseQuickAdd } from './quickAdd';
import type { FeitinPreferences, Project, RecurrenceMode, RecurrenceRule, RecurrenceUnit, Section, TaskPriority } from './types';
import { formatDueLabel, formatRecurrenceLabel } from './views';

export default function CreateTaskCommand() {
  const prefs = getPreferenceValues<FeitinPreferences>();
  const client = useMemo(() => {
    try {
      return new FeitinClient(prefs);
    } catch {
      return null;
    }
  }, [prefs.serverUrl, prefs.apiToken]);

  const [rawTitle, setRawTitle] = useState('');
  const [description, setDescription] = useState('');
  const [projectId, setProjectId] = useState('');
  const [sectionId, setSectionId] = useState('');
  const [priority, setPriority] = useState<string>('');
  const [dueDate, setDueDate] = useState<Date | null>(null);
  const [dueTime, setDueTime] = useState('');
  const [deadlineDate, setDeadlineDate] = useState<Date | null>(null);
  const [recUnit, setRecUnit] = useState<string>('');
  const [recInterval, setRecInterval] = useState<string>('1');
  const [recMode, setRecMode] = useState<RecurrenceMode>('fixed');
  const [labelsText, setLabelsText] = useState('');
  const [isSubmitting, setIsSubmitting] = useState(false);

  const { data: projects = [], isLoading: loadingProjects } = useCachedPromise(
    async (): Promise<Project[]> => (client ? client.listProjects() : []),
    [],
    { execute: Boolean(client), keepPreviousData: true },
  );

  const parsedPreview = useMemo(() => parseQuickAdd(rawTitle, projects), [rawTitle, projects]);
  const effectiveProjectId = projectId || parsedPreview.projectId || '';

  const { data: sections = [], isLoading: loadingSections } = useCachedPromise(
    async (pid: string): Promise<Section[]> => (client && pid ? client.listSections(pid) : []),
    [effectiveProjectId],
    { execute: Boolean(client && effectiveProjectId), keepPreviousData: false },
  );

  const parsedFull = useMemo(() => parseQuickAdd(rawTitle, projects, new Date(), sections), [rawTitle, projects, sections]);

  const previewSummary = useMemo(() => {
    if (!rawTitle.trim()) return '';
    const parts: string[] = [];
    if (parsedFull.priority && !priority) parts.push(`P${parsedFull.priority}`);
    if (parsedFull.dueDate && !dueDate) parts.push(`📅 ${formatDueLabel(parsedFull.dueDate, parsedFull.dueTime)}`);
    if (parsedFull.recurrence && !recUnit) parts.push(`↻ ${formatRecurrenceLabel(parsedFull.recurrence)}`);
    if (parsedFull.projectName && !projectId) {
      parts.push(`#${parsedFull.projectName}${parsedFull.sectionName ? ` / ${parsedFull.sectionName}` : ''}`);
    }
    if (parsedFull.labels && parsedFull.labels.length > 0) {
      parts.push(parsedFull.labels.map((l) => `@${l}`).join(' '));
    }
    return parts.join('  ·  ');
  }, [rawTitle, parsedFull, priority, dueDate, recUnit, projectId]);

  function resetForm() {
    setRawTitle('');
    setDescription('');
    setSectionId('');
    setPriority('');
    setDueDate(null);
    setDueTime('');
    setDeadlineDate(null);
    setRecUnit('');
    setRecInterval('1');
    setRecMode('fixed');
    setLabelsText('');
  }

  async function submitTask(keepOpen: boolean) {
    if (!client) {
      await showToast({
        style: Toast.Style.Failure,
        title: 'Feitin is not configured',
        message: 'Set Server URL and API Token in extension preferences.',
        primaryAction: { title: 'Open Preferences', onAction: () => openExtensionPreferences() },
      });
      return;
    }

    setIsSubmitting(true);
    const toast = await showToast({ style: Toast.Style.Animated, title: 'Creating task...' });
    try {
      let recurrence: RecurrenceRule | undefined;
      if (recUnit) {
        const interval = Math.max(1, Math.min(365, Number.parseInt(recInterval, 10) || 1));
        recurrence = {
          mode: recMode,
          unit: recUnit as RecurrenceUnit,
          interval,
        };
      }

      const input = buildCreateTaskInput(
        {
          rawTitle,
          description,
          projectId: projectId || undefined,
          sectionId: sectionId || undefined,
          priority: priority ? (Number(priority) as TaskPriority) : undefined,
          priorityEdited: Boolean(priority),
          dueDate,
          dueTime,
          deadlineDate,
          recurrence,
          labelsText,
        },
        projects,
        sections,
      );

      const created = await client.createTask(input);

      toast.style = Toast.Style.Success;
      toast.title = 'Task created';
      toast.message = created.title;

      if (keepOpen) {
        resetForm();
      } else {
        await popToRoot();
      }
    } catch (err) {
      toast.style = Toast.Style.Failure;
      toast.title = 'Could not create task';
      toast.message = err instanceof Error ? err.message : String(err);
    } finally {
      setIsSubmitting(false);
    }
  }

  return (
    <Form
      isLoading={loadingProjects || loadingSections || isSubmitting}
      actions={
        <ActionPanel>
          <Action.SubmitForm
            title="Create Task"
            icon={Icon.PlusCircle}
            onSubmit={() => submitTask(false)}
          />
          <Action.SubmitForm
            title="Create & Add Another"
            icon={Icon.Plus}
            shortcut={{ modifiers: ['cmd', 'shift'], key: 'enter' }}
            onSubmit={() => submitTask(true)}
          />
          {client && (
            <Action.OpenInBrowser
              title="Open Feitin"
              url={client.baseUrl}
              shortcut={{ modifiers: ['cmd'], key: 'o' }}
            />
          )}
          <Action
            title="Open Extension Preferences"
            icon={Icon.Gear}
            onAction={openExtensionPreferences}
          />
        </ActionPanel>
      }
    >
      <Form.TextField
        id="title"
        title="Task"
        placeholder="e.g. Pagar internet todo dia 10 09:00 p1 @casa #Finanças"
        value={rawTitle}
        onChange={setRawTitle}
        autoFocus
      />
      {previewSummary ? <Form.Description title="Detected" text={previewSummary} /> : null}

      <Form.TextArea
        id="description"
        title="Description"
        placeholder="Notes, links, context... (optional)"
        value={description}
        onChange={setDescription}
      />

      <Form.Separator />

      <Form.Dropdown
        id="project_id"
        title="List"
        value={projectId}
        onChange={(next) => {
          setProjectId(next);
          setSectionId('');
        }}
      >
        <Form.Dropdown.Item value="" title="Auto (from #List or Inbox)" icon={Icon.Tray} />
        {projects.map((p) => (
          <Form.Dropdown.Item
            key={p.id}
            value={p.id}
            title={p.visibility === 'shared' ? `${p.name} (Shared)` : p.name}
            icon={{ source: p.is_inbox ? Icon.Tray : Icon.List, tintColor: p.color }}
          />
        ))}
      </Form.Dropdown>

      {sections.length > 0 && (
        <Form.Dropdown id="section_id" title="Section" value={sectionId} onChange={setSectionId}>
          <Form.Dropdown.Item value="" title="No section" />
          {sections.map((s) => (
            <Form.Dropdown.Item key={s.id} value={s.id} title={s.name} />
          ))}
        </Form.Dropdown>
      )}

      <Form.DatePicker
        id="due_date"
        title="Due Date"
        type={Form.DatePicker.Type.Date}
        value={dueDate}
        onChange={setDueDate}
      />

      <Form.TextField
        id="due_time"
        title="Due Time"
        placeholder="HH:MM (24h, e.g. 09:30)"
        value={dueTime}
        onChange={setDueTime}
      />

      <Form.Dropdown id="priority" title="Priority" value={priority} onChange={setPriority}>
        <Form.Dropdown.Item value="" title="Auto (from p1-p4 or P4)" />
        <Form.Dropdown.Item value="1" title="P1 — Urgent" />
        <Form.Dropdown.Item value="2" title="P2 — High" />
        <Form.Dropdown.Item value="3" title="P3 — Medium" />
        <Form.Dropdown.Item value="4" title="P4 — Default" />
      </Form.Dropdown>

      <Form.DatePicker
        id="deadline_date"
        title="Deadline"
        type={Form.DatePicker.Type.Date}
        value={deadlineDate}
        onChange={setDeadlineDate}
      />

      <Form.Separator />

      <Form.Dropdown id="rec_unit" title="Repeat" value={recUnit} onChange={setRecUnit}>
        <Form.Dropdown.Item value="" title="Does not repeat (or from text)" />
        <Form.Dropdown.Item value="day" title="Every N day(s)" />
        <Form.Dropdown.Item value="week" title="Every N week(s)" />
        <Form.Dropdown.Item value="month" title="Every N month(s)" />
        <Form.Dropdown.Item value="year" title="Every N year(s)" />
      </Form.Dropdown>

      {recUnit ? (
        <>
          <Form.TextField
            id="rec_interval"
            title="Repeat Every"
            placeholder="1"
            value={recInterval}
            onChange={setRecInterval}
          />
          <Form.Dropdown
            id="rec_mode"
            title="Repeat Mode"
            value={recMode}
            onChange={(v) => setRecMode(v as RecurrenceMode)}
          >
            <Form.Dropdown.Item value="fixed" title="Fixed schedule (from due date)" />
            <Form.Dropdown.Item value="after_completion" title="After completion date" />
          </Form.Dropdown>
        </>
      ) : null}

      <Form.TextField
        id="labels"
        title="Labels"
        placeholder="@home, @work (optional)"
        value={labelsText}
        onChange={setLabelsText}
      />
    </Form>
  );
}
