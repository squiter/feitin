import { getPreferenceValues, LaunchProps, openExtensionPreferences, showHUD, showToast, Toast } from '@raycast/api';
import { buildCreateTaskInput, FeitinClient } from './api';
import type { FeitinPreferences, Project, Section } from './types';
import { formatDueLabel, formatRecurrenceLabel } from './views';

interface QuickAddArguments {
  task: string;
  description?: string;
}

export default async function Command(props: LaunchProps<{ arguments: QuickAddArguments }>) {
  const rawTask = props.arguments.task?.trim() ?? '';
  if (!rawTask) {
    await showToast({ style: Toast.Style.Failure, title: 'Task title is required' });
    return;
  }

  const toast = await showToast({ style: Toast.Style.Animated, title: 'Creating task in Feitin...' });

  try {
    const prefs = getPreferenceValues<FeitinPreferences>();
    const client = new FeitinClient(prefs);

    // Fetch projects (and sections only when `#` is present) so #Project / #Project/Section resolve accurately.
    let projects: Project[] = [];
    let sections: Section[] = [];
    if (rawTask.includes('#')) {
      projects = await client.listProjects();
      if (rawTask.includes('/')) {
        sections = await client.listAllSections(projects);
      }
    }

    const input = buildCreateTaskInput(
      {
        rawTitle: rawTask,
        description: props.arguments.description,
      },
      projects,
      sections,
    );

    const created = await client.createTask(input);

    const details: string[] = [];
    if (created.priority && created.priority < 4) details.push(`P${created.priority}`);
    if (created.due_date) details.push(formatDueLabel(created.due_date, created.due_time));
    if (created.recurrence) details.push(formatRecurrenceLabel(created.recurrence));
    const project = projects.find((p) => p.id === created.project_id);
    if (project) details.push(`#${project.name}`);

    toast.hide();
    const suffix = details.length > 0 ? ` (${details.join(' · ')})` : '';
    await showHUD(`✓ ${created.title}${suffix}`);
  } catch (err) {
    const message = err instanceof Error ? err.message : String(err);
    toast.style = Toast.Style.Failure;
    toast.title = 'Failed to create task';
    toast.message = message;
    if (message.toLowerCase().includes('preferences') || message.toLowerCase().includes('token')) {
      toast.primaryAction = {
        title: 'Open Extension Preferences',
        onAction: () => openExtensionPreferences(),
      };
    }
  }
}
