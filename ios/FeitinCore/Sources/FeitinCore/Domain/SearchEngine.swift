import Foundation

public struct SearchResults: Sendable, Equatable {
    public var projects: [Project]
    public var sections: [Section]
    public var openTasks: [FeitinTask]
    public var completedTasks: [FeitinTask]

    public init(
        projects: [Project] = [],
        sections: [Section] = [],
        openTasks: [FeitinTask] = [],
        completedTasks: [FeitinTask] = []
    ) {
        self.projects = projects
        self.sections = sections
        self.openTasks = openTasks
        self.completedTasks = completedTasks
    }
}

public enum SearchEngine {
    public static func search(
        query: String,
        projects: [Project],
        sections: [Section],
        tasks: [FeitinTask]
    ) -> SearchResults {
        let trimmed = query.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else {
            return SearchResults()
        }

        let needle = fold(trimmed)

        let matchedProjects = projects.filter { !$0.isDeleted && fold($0.name).contains(needle) }
        let matchedSections = sections.filter { !$0.isDeleted && fold($0.name).contains(needle) }

        let matchedTasks = tasks.filter { task in
            guard !task.isDeleted else { return false }
            return taskMatches(task, needle: needle, rawLower: trimmed.lowercased())
        }

        return SearchResults(
            projects: matchedProjects,
            sections: matchedSections,
            openTasks: matchedTasks.filter { !$0.isCompleted },
            completedTasks: matchedTasks.filter { $0.isCompleted }
        )
    }

    private static func taskMatches(_ task: FeitinTask, needle: String, rawLower: String) -> Bool {
        if fold(task.title).contains(needle) {
            return true
        }
        if let desc = task.description, fold(desc).contains(needle) {
            return true
        }
        if let code = task.code, fold(code).contains(needle) {
            return true
        }
        if rawLower.count == 2, rawLower.first == "p", let p = Int(String(rawLower.dropFirst())), (1...4).contains(p) {
            if task.effectivePriority == p {
                return true
            }
        }
        if rawLower.hasPrefix("@"), rawLower.count > 1 {
            let labelNeedle = fold(String(rawLower.dropFirst()))
            if (task.labels ?? []).contains(where: { fold($0).contains(labelNeedle) }) {
                return true
            }
        } else if (task.labels ?? []).contains(where: { fold($0).contains(needle) }) {
            return true
        }
        return false
    }

    private static func fold(_ s: String) -> String {
        s.folding(options: [.diacriticInsensitive, .caseInsensitive], locale: .current)
            .lowercased()
    }
}
