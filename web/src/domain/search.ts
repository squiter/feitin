import { stripAccents } from './quickAdd';
import type { Project, Section, Task, TaskPriority } from './types';

export interface SearchResults {
  projects: Project[];
  sections: Array<{ section: Section; project: Project }>;
  tasks: Array<{ task: Task; project?: Project; section?: Section }>;
}

/**
 * Accent-insensitive offline search across projects, sections, and open/completed tasks (including task codes).
 * Supports optional `p1`..`p4` priority tokens and `@label` tokens mixed with free text.
 */
export function searchLocalData(
  rawQuery: string,
  projects: Project[],
  sections: Section[],
  tasks: Task[],
): SearchResults {
  const trimmed = rawQuery.trim();
  const activeProjects = projects.filter((p) => !p.deleted_at);
  const activeSections = sections.filter((s) => !s.deleted_at);
  const activeTasks = tasks.filter((t) => !t.deleted_at);

  const projectById = new Map(activeProjects.map((p) => [p.id, p]));
  const sectionById = new Map(activeSections.map((s) => [s.id, s]));

  if (!trimmed) {
    return { projects: [], sections: [], tasks: [] };
  }

  let priorityFilter: TaskPriority | null = null;
  const labelFilters: string[] = [];
  const textTerms: string[] = [];

  for (const token of trimmed.split(/\s+/)) {
    const pMatch = /^p([1-4])$/i.exec(token);
    if (pMatch) {
      priorityFilter = Number(pMatch[1]) as TaskPriority;
      continue;
    }
    if (token.startsWith('@') && token.length > 1) {
      labelFilters.push(stripAccents(token.slice(1)));
      continue;
    }
    textTerms.push(stripAccents(token));
  }

  const matchesText = (haystack: string): boolean => {
    if (textTerms.length === 0) return true;
    const norm = stripAccents(haystack);
    return textTerms.every((term) => norm.includes(term));
  };

  // Projects & sections only match when no task-only priority/label filter is active.
  const matchedProjects =
    priorityFilter === null && labelFilters.length === 0
      ? activeProjects.filter((p) => matchesText(p.name)).slice(0, 6)
      : [];

  const matchedSections =
    priorityFilter === null && labelFilters.length === 0
      ? activeSections
          .map((section) => ({ section, project: projectById.get(section.project_id) }))
          .filter((item): item is { section: Section; project: Project } => Boolean(item.project))
          .filter(({ section, project }) => matchesText(`${section.name} ${project.name}`))
          .slice(0, 6)
      : [];

  const matchedTasks = activeTasks
    .filter((task) => {
      const taskPrio = (task.priority ?? 4) as TaskPriority;
      if (priorityFilter !== null && taskPrio !== priorityFilter) return false;
      const taskLabels = (task.labels ?? []).map((l) => stripAccents(l));
      if (labelFilters.length > 0 && !labelFilters.every((lf) => taskLabels.some((tl) => tl.includes(lf)))) {
        return false;
      }
      if (textTerms.length === 0) return true;
      const project = projectById.get(task.project_id);
      const section = task.section_id ? sectionById.get(task.section_id) : undefined;
      const blob = `${task.code ?? ''} ${task.title} ${task.description ?? ''} ${project?.name ?? ''} ${section?.name ?? ''} ${(task.labels ?? []).join(' ')}`;
      return matchesText(blob);
    })
    .sort((a, b) => {
      // Open tasks first, then higher priority (1 < 4), then due date, then updated_at desc
      const aDone = a.completed_at ? 1 : 0;
      const bDone = b.completed_at ? 1 : 0;
      if (aDone !== bDone) return aDone - bDone;
      const aPrio = a.priority ?? 4;
      const bPrio = b.priority ?? 4;
      if (aPrio !== bPrio) return aPrio - bPrio;
      return (b.updated_at ?? '').localeCompare(a.updated_at ?? '');
    })
    .slice(0, 30)
    .map((task) => ({
      task,
      project: projectById.get(task.project_id),
      section: task.section_id ? sectionById.get(task.section_id) : undefined,
    }));

  return {
    projects: matchedProjects,
    sections: matchedSections,
    tasks: matchedTasks,
  };
}
