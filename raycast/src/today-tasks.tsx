import {
  Action,
  ActionPanel,
  Color,
  getPreferenceValues,
  Icon,
  LaunchType,
  launchCommand,
  List,
  openExtensionPreferences,
  showToast,
  Toast,
} from '@raycast/api';
import { useCachedPromise } from '@raycast/utils';
import { useMemo } from 'react';
import { FeitinClient } from './api';
import type { FeitinPreferences, Project, Task } from './types';
import { formatDueLabel, formatRecurrenceLabel, isOverdue, todayISO } from './views';

function priorityColor(priority: number): Color | undefined {
  switch (priority) {
    case 1:
      return Color.Red;
    case 2:
      return Color.Orange;
    case 3:
      return Color.Blue;
    default:
      return undefined;
  }
}

export default function TodayTasksCommand() {
  const prefs = getPreferenceValues<FeitinPreferences>();
  const client = useMemo(() => {
    try {
      return new FeitinClient(prefs);
    } catch {
      return null;
    }
  }, [prefs.serverUrl, prefs.apiToken]);

  const { data: projects = [] } = useCachedPromise(
    async (): Promise<Project[]> => (client ? client.listProjects() : []),
    [],
    { execute: Boolean(client), keepPreviousData: true },
  );

  const {
    data: tasks = [],
    isLoading,
    revalidate,
  } = useCachedPromise(
    async (): Promise<Task[]> => (client ? client.listTasks('today') : []),
    [],
    { execute: Boolean(client), keepPreviousData: true },
  );

  const projectMap = useMemo(() => new Map(projects.map((p) => [p.id, p])), [projects]);
  const today = todayISO();
  const overdue = tasks.filter((t) => isOverdue(t, today));
  const dueToday = tasks.filter((t) => !isOverdue(t, today));

  async function handleComplete(task: Task) {
    if (!client) return;
    const toast = await showToast({ style: Toast.Style.Animated, title: 'Completing task...' });
    try {
      const updated = await client.completeTask(task.id);
      toast.style = Toast.Style.Success;
      toast.title = updated.recurrence ? 'Recurring task advanced' : 'Task completed';
      toast.message = updated.recurrence && updated.due_date
        ? `Next: ${formatDueLabel(updated.due_date, updated.due_time)}`
        : task.title;
      await revalidate();
    } catch (err) {
      toast.style = Toast.Style.Failure;
      toast.title = 'Failed to complete task';
      toast.message = err instanceof Error ? err.message : String(err);
    }
  }

  function renderTask(task: Task) {
    const project = projectMap.get(task.project_id);
    const accessories: List.Item.Accessory[] = [];
    if (task.priority < 4) {
      accessories.push({ tag: { value: `P${task.priority}`, color: priorityColor(task.priority) } });
    }
    if (task.recurrence) {
      accessories.push({ icon: Icon.Repeat, tooltip: formatRecurrenceLabel(task.recurrence) });
    }
    if (task.due_date) {
      accessories.push({
        text: {
          value: formatDueLabel(task.due_date, task.due_time, today),
          color: isOverdue(task, today) ? Color.Red : Color.SecondaryText,
        },
      });
    }
    if (project) {
      accessories.push({ tag: { value: project.name, color: project.color } });
    }

    return (
      <List.Item
        key={task.id}
        icon={{ source: Icon.Circle, tintColor: priorityColor(task.priority) ?? Color.SecondaryText }}
        title={task.title}
        subtitle={task.labels.length > 0 ? task.labels.map((l) => `@${l}`).join(' ') : undefined}
        accessories={accessories}
        actions={
          <ActionPanel>
            <Action title="Complete Task" icon={Icon.CheckCircle} onAction={() => handleComplete(task)} />
            <Action
              title="Create Task"
              icon={Icon.PlusCircle}
              shortcut={{ modifiers: ['cmd'], key: 'n' }}
              onAction={() => launchCommand({ name: 'create-task', type: LaunchType.UserInitiated })}
            />
            {client && (
              <Action.OpenInBrowser
                title="Open Feitin"
                url={client.baseUrl}
                shortcut={{ modifiers: ['cmd'], key: 'o' }}
              />
            )}
            <Action
              title="Refresh"
              icon={Icon.ArrowClockwise}
              shortcut={{ modifiers: ['cmd'], key: 'r' }}
              onAction={() => revalidate()}
            />
            <Action title="Open Extension Preferences" icon={Icon.Gear} onAction={openExtensionPreferences} />
          </ActionPanel>
        }
      />
    );
  }

  return (
    <List isLoading={isLoading} searchBarPlaceholder="Filter today's tasks...">
      {!client ? (
        <List.EmptyView
          icon={Icon.Gear}
          title="Configure Feitin"
          description="Set your Feitin Server URL and API Token in extension preferences."
          actions={
            <ActionPanel>
              <Action title="Open Extension Preferences" onAction={openExtensionPreferences} />
            </ActionPanel>
          }
        />
      ) : tasks.length === 0 && !isLoading ? (
        <List.EmptyView
          icon={Icon.CheckCircle}
          title="All clear for today"
          description="Press ⌘N to create a new task."
          actions={
            <ActionPanel>
              <Action
                title="Create Task"
                icon={Icon.PlusCircle}
                shortcut={{ modifiers: ['cmd'], key: 'n' }}
                onAction={() => launchCommand({ name: 'create-task', type: LaunchType.UserInitiated })}
              />
              <Action.OpenInBrowser title="Open Feitin" url={client.baseUrl} />
            </ActionPanel>
          }
        />
      ) : (
        <>
          {overdue.length > 0 && <List.Section title={`Overdue (${overdue.length})`}>{overdue.map(renderTask)}</List.Section>}
          {dueToday.length > 0 && <List.Section title={`Today (${dueToday.length})`}>{dueToday.map(renderTask)}</List.Section>}
        </>
      )}
    </List>
  );
}
