import Foundation

public typealias QuickAddResult = ParsedQuickAdd

public struct ParsedQuickAdd: Sendable, Equatable {
    public var title: String
    public var projectID: String?
    public var sectionID: String?
    public var priority: Int
    public var labels: [String]
    public var dueDate: String?
    public var dueTime: String?
    public var recurrence: RecurrenceRule?

    public init(
        title: String,
        projectID: String? = nil,
        sectionID: String? = nil,
        priority: Int = 4,
        labels: [String] = [],
        dueDate: String? = nil,
        dueTime: String? = nil,
        recurrence: RecurrenceRule? = nil
    ) {
        self.title = title
        self.projectID = projectID
        self.sectionID = sectionID
        self.priority = priority
        self.labels = labels
        self.dueDate = dueDate
        self.dueTime = dueTime
        self.recurrence = recurrence
    }
}

public enum QuickAddParser {
    public static func parse(
        _ input: String,
        projects: [Project] = [],
        sections: [Section] = [],
        referenceDate: Date = Date(),
        calendar: Calendar = .current
    ) -> ParsedQuickAdd {
        let trimmed = input.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else {
            return ParsedQuickAdd(title: "")
        }

        var working = trimmed
        var priority = 4
        var labels: [String] = []
        var projectID: String?
        var sectionID: String?
        var dueDate: String?
        var dueTime: String?
        var recurrence: RecurrenceRule?

        // 1. Recurrence (multi-word phrases first, then single-word)
        let recurrenceResult = extractRecurrence(from: working, referenceDate: referenceDate, calendar: calendar)
        working = recurrenceResult.remaining
        recurrence = recurrenceResult.rule

        // 2. Multi-word dates ("depois de amanhã", "fim do mês")
        let multiDateResult = extractMultiWordDate(from: working, referenceDate: referenceDate, calendar: calendar)
        working = multiDateResult.remaining
        if let d = multiDateResult.date {
            dueDate = d
        }

        // 3. Token-by-token pass for #Project, #Project/Section, p1..p4, @label, single-word dates, times
        let tokens = working.split(omittingEmptySubsequences: true, whereSeparator: { $0.isWhitespace }).map(String.init)
        var keptTokens: [String] = []

        for token in tokens {
            let lower = fold(token)

            // Priority p1..p4
            if lower.count == 2, lower.first == "p", let level = Int(String(lower.dropFirst())), (1...4).contains(level) {
                priority = level
                continue
            }

            // @label (preserve emails like foo@bar.com where '@' is not at index 0)
            if token.hasPrefix("@"), token.count > 1 {
                let label = String(token.dropFirst())
                if !labels.contains(label) {
                    labels.append(label)
                }
                continue
            }

            // #Project or #Project/Section
            if token.hasPrefix("#"), token.count > 1 {
                let raw = String(token.dropFirst())
                let parts = raw.split(separator: "/", maxSplits: 1, omittingEmptySubsequences: false).map(String.init)
                let projectQuery = parts[0]
                if let matchedProject = matchProject(projectQuery, in: projects) {
                    projectID = matchedProject.id
                    if parts.count == 2, !parts[1].isEmpty {
                        if let matchedSection = matchSection(parts[1], projectID: matchedProject.id, in: sections) {
                            sectionID = matchedSection.id
                        }
                    }
                    continue
                }
            }

            // Single-word date
            if dueDate == nil, let parsedDate = parseSingleDateToken(lower, raw: token, referenceDate: referenceDate, calendar: calendar) {
                dueDate = parsedDate
                continue
            }

            // Time token
            if dueTime == nil, let parsedTime = parseTimeToken(lower) {
                dueTime = parsedTime
                continue
            }

            keptTokens.append(token)
        }

        // A recurrence or a time only implies today when the text names no date.
        // The server rejects a due time without a due date.
        dueDate = dueDate ?? recurrenceResult.inferredDate
        if dueDate == nil, dueTime != nil {
            dueDate = formatDate(referenceDate, calendar: calendar)
        }

        let cleanTitle = keptTokens.joined(separator: " ").trimmingCharacters(in: .whitespacesAndNewlines)

        return ParsedQuickAdd(
            title: cleanTitle,
            projectID: projectID,
            sectionID: sectionID,
            priority: priority,
            labels: labels,
            dueDate: dueDate,
            dueTime: dueTime,
            recurrence: recurrence
        )
    }

    // MARK: - Helpers

    private static func fold(_ s: String) -> String {
        s.folding(options: [.diacriticInsensitive, .caseInsensitive], locale: .current)
            .lowercased()
    }

    private static func stripLeadingEmoji(_ s: String) -> String {
        var idx = s.startIndex
        while idx < s.endIndex {
            let scalar = s[idx].unicodeScalars.first
            let isEmojiOrSpace = s[idx].isWhitespace || (scalar?.properties.isEmojiPresentation == true)
            if isEmojiOrSpace {
                idx = s.index(after: idx)
            } else {
                break
            }
        }
        return String(s[idx...])
    }

    private static func matchProject(_ query: String, in projects: [Project]) -> Project? {
        let q = fold(stripLeadingEmoji(query))
        guard !q.isEmpty else { return nil }
        let active = projects.filter { !$0.isDeleted }
        if let exact = active.first(where: { fold(stripLeadingEmoji($0.name)) == q || fold($0.name) == fold(query) }) {
            return exact
        }
        return active.first(where: { fold(stripLeadingEmoji($0.name)).hasPrefix(q) })
    }

    private static func matchSection(_ query: String, projectID: String, in sections: [Section]) -> Section? {
        let q = fold(stripLeadingEmoji(query))
        guard !q.isEmpty else { return nil }
        let active = sections.filter { !$0.isDeleted && $0.projectID == projectID }
        if let exact = active.first(where: { fold(stripLeadingEmoji($0.name)) == q || fold($0.name) == fold(query) }) {
            return exact
        }
        return active.first(where: { fold(stripLeadingEmoji($0.name)).hasPrefix(q) })
    }

    private static func formatDate(_ date: Date, calendar: Calendar) -> String {
        let comps = calendar.dateComponents([.year, .month, .day], from: date)
        return String(format: "%04d-%02d-%02d", comps.year ?? 1970, comps.month ?? 1, comps.day ?? 1)
    }

    private static func extractMultiWordDate(
        from input: String,
        referenceDate: Date,
        calendar: Calendar
    ) -> (remaining: String, date: String?) {
        let patterns: [(String, Int?, Bool)] = [
            ("depois de amanha", 2, false),
            ("fim do mes", nil, true),
        ]

        var working = input
        for (phrase, dayOffset, isEom) in patterns {
            let folded = fold(working)
            if let range = folded.range(of: phrase) {
                let startOffset = folded.distance(from: folded.startIndex, to: range.lowerBound)
                let length = folded.distance(from: range.lowerBound, to: range.upperBound)
                let origStart = working.index(working.startIndex, offsetBy: startOffset)
                let origEnd = working.index(origStart, offsetBy: length)
                working.removeSubrange(origStart..<origEnd)

                if let offset = dayOffset, let target = calendar.date(byAdding: .day, value: offset, to: referenceDate) {
                    return (working, formatDate(target, calendar: calendar))
                }
                if isEom, let target = endOfMonth(from: referenceDate, calendar: calendar) {
                    return (working, formatDate(target, calendar: calendar))
                }
            }
        }
        return (working, nil)
    }

    private static func endOfMonth(from date: Date, calendar: Calendar) -> Date? {
        guard let range = calendar.range(of: .day, in: .month, for: date) else { return nil }
        var comps = calendar.dateComponents([.year, .month], from: date)
        comps.day = range.count
        return calendar.date(from: comps)
    }

    private static func parseSingleDateToken(
        _ lower: String,
        raw: String,
        referenceDate: Date,
        calendar: Calendar
    ) -> String? {
        switch lower {
        case "hoje", "hj", "today", "tod":
            return formatDate(referenceDate, calendar: calendar)
        case "amanha", "amn", "tomorrow", "tmr", "tmrw":
            guard let d = calendar.date(byAdding: .day, value: 1, to: referenceDate) else { return nil }
            return formatDate(d, calendar: calendar)
        case "dda":
            guard let d = calendar.date(byAdding: .day, value: 2, to: referenceDate) else { return nil }
            return formatDate(d, calendar: calendar)
        case "fds", "weekend":
            // Next Saturday (weekday == 7 in Gregorian)
            let weekday = calendar.component(.weekday, from: referenceDate)
            let daysUntilSat = (7 - weekday + 7) % 7
            let offset = daysUntilSat == 0 ? 7 : daysUntilSat
            guard let d = calendar.date(byAdding: .day, value: offset, to: referenceDate) else { return nil }
            return formatDate(d, calendar: calendar)
        case "eom":
            guard let d = endOfMonth(from: referenceDate, calendar: calendar) else { return nil }
            return formatDate(d, calendar: calendar)
        default:
            break
        }

        // +Nd, +Ns, +Nw, +Nm
        if lower.hasPrefix("+"), lower.count >= 3 {
            let unitChar = lower.last!
            let numStr = String(lower.dropFirst().dropLast())
            if let value = Int(numStr), value > 0 {
                let component: Calendar.Component?
                switch unitChar {
                case "d": component = .day
                case "s", "w": component = .weekOfYear
                case "m": component = .month
                default: component = nil
                }
                if let comp = component, let d = calendar.date(byAdding: comp, value: value, to: referenceDate) {
                    return formatDate(d, calendar: calendar)
                }
            }
        }

        // YYYY-MM-DD
        if raw.count == 10, raw[raw.index(raw.startIndex, offsetBy: 4)] == "-", raw[raw.index(raw.startIndex, offsetBy: 7)] == "-" {
            let parts = raw.split(separator: "-")
            if parts.count == 3,
               let y = Int(parts[0]), let m = Int(parts[1]), let d = Int(parts[2]),
               (1...12).contains(m), (1...31).contains(d) {
                return String(format: "%04d-%02d-%02d", y, m, d)
            }
        }

        // DD-MM-YYYY
        if raw.count == 10, raw[raw.index(raw.startIndex, offsetBy: 2)] == "-", raw[raw.index(raw.startIndex, offsetBy: 5)] == "-" {
            let parts = raw.split(separator: "-")
            if parts.count == 3,
               let d = Int(parts[0]), let m = Int(parts[1]), let y = Int(parts[2]),
               (1...12).contains(m), (1...31).contains(d) {
                return String(format: "%04d-%02d-%02d", y, m, d)
            }
        }

        // DD/MM
        if raw.contains("/"), raw.count <= 5 {
            let parts = raw.split(separator: "/")
            if parts.count == 2,
               let d = Int(parts[0]), let m = Int(parts[1]),
               (1...12).contains(m), (1...31).contains(d) {
                let year = calendar.component(.year, from: referenceDate)
                return String(format: "%04d-%02d-%02d", year, m, d)
            }
        }

        return nil
    }

    private static func parseTimeToken(_ lower: String) -> String? {
        // 15h or 15h30
        if lower.contains("h"), !lower.hasPrefix("h") {
            let parts = lower.split(separator: "h", omittingEmptySubsequences: false)
            if parts.count == 2, let hour = Int(parts[0]), (0...23).contains(hour) {
                if parts[1].isEmpty {
                    return String(format: "%02d:00", hour)
                }
                if let minute = Int(parts[1]), (0...59).contains(minute) {
                    return String(format: "%02d:%02d", hour, minute)
                }
            }
        }

        // 6pm, 6:30pm, 12am
        if lower.hasSuffix("am") || lower.hasSuffix("pm") {
            let isPM = lower.hasSuffix("pm")
            let body = String(lower.dropLast(2))
            let parts = body.split(separator: ":")
            if parts.count == 1, let rawHour = Int(parts[0]), (1...12).contains(rawHour) {
                let hour = isPM ? (rawHour == 12 ? 12 : rawHour + 12) : (rawHour == 12 ? 0 : rawHour)
                return String(format: "%02d:00", hour)
            }
            if parts.count == 2,
               let rawHour = Int(parts[0]), (1...12).contains(rawHour),
               let minute = Int(parts[1]), (0...59).contains(minute) {
                let hour = isPM ? (rawHour == 12 ? 12 : rawHour + 12) : (rawHour == 12 ? 0 : rawHour)
                return String(format: "%02d:%02d", hour, minute)
            }
        }

        // HH:MM
        if lower.contains(":") {
            let parts = lower.split(separator: ":")
            if parts.count == 2,
               let hour = Int(parts[0]), (0...23).contains(hour),
               let minute = Int(parts[1]), (0...59).contains(minute) {
                return String(format: "%02d:%02d", hour, minute)
            }
        }

        return nil
    }

    private static func extractRecurrence(
        from input: String,
        referenceDate: Date,
        calendar: Calendar
    ) -> (remaining: String, rule: RecurrenceRule?, inferredDate: String?) {
        var working = input

        // Helper to remove matched range in folded string from working string
        func removeFoldedRange(_ range: Range<String.Index>, in folded: String) {
            let startOffset = folded.distance(from: folded.startIndex, to: range.lowerBound)
            let length = folded.distance(from: range.lowerBound, to: range.upperBound)
            let origStart = working.index(working.startIndex, offsetBy: startOffset)
            let origEnd = working.index(origStart, offsetBy: length)
            working.removeSubrange(origStart..<origEnd)
        }

        // "every last day"
        do {
            let folded = fold(working)
            if let range = folded.range(of: "every last day") {
                removeFoldedRange(range, in: folded)
                let rule = RecurrenceRule(mode: .fixed, unit: .month, interval: 1, dayOfMonth: -1)
                return (working, rule, formatDate(referenceDate, calendar: calendar))
            }
        }

        // "todo dia N" or "every N" (monthly day N)
        for prefix in ["todo dia ", "every "] {
            let folded = fold(working)
            if let range = folded.range(of: prefix) {
                let after = folded[range.upperBound...]
                let digits = after.prefix(while: { $0.isNumber })
                if !digits.isEmpty, let day = Int(digits), (1...31).contains(day) {
                    let fullEnd = folded.index(range.upperBound, offsetBy: digits.count)
                    removeFoldedRange(range.lowerBound..<fullEnd, in: folded)
                    let rule = RecurrenceRule(mode: .fixed, unit: .month, interval: 1, dayOfMonth: day)
                    return (working, rule, formatDate(referenceDate, calendar: calendar))
                }
            }
        }

        let phraseRules: [(String, RecurrenceRule)] = [
            ("todo dia", RecurrenceRule(mode: .fixed, unit: .day, interval: 1)),
            ("every day", RecurrenceRule(mode: .fixed, unit: .day, interval: 1)),
            ("dias uteis", RecurrenceRule(mode: .fixed, unit: .week, interval: 1, weekdays: [1, 2, 3, 4, 5])),
            ("every workday", RecurrenceRule(mode: .fixed, unit: .week, interval: 1, weekdays: [1, 2, 3, 4, 5])),
            ("toda semana", RecurrenceRule(mode: .fixed, unit: .week, interval: 1)),
            ("every week", RecurrenceRule(mode: .fixed, unit: .week, interval: 1)),
            ("todo mes", RecurrenceRule(mode: .fixed, unit: .month, interval: 1)),
            ("every month", RecurrenceRule(mode: .fixed, unit: .month, interval: 1)),
            ("todo ano", RecurrenceRule(mode: .fixed, unit: .year, interval: 1)),
            ("every year", RecurrenceRule(mode: .fixed, unit: .year, interval: 1)),
        ]

        for (phrase, rule) in phraseRules {
            let folded = fold(working)
            if let range = folded.range(of: phrase) {
                removeFoldedRange(range, in: folded)
                return (working, rule, formatDate(referenceDate, calendar: calendar))
            }
        }

        // Short tokens: td, evd, du
        let tokens = working.split(omittingEmptySubsequences: true, whereSeparator: { $0.isWhitespace }).map(String.init)
        var kept: [String] = []
        var matchedRule: RecurrenceRule?
        for token in tokens {
            let lower = fold(token)
            if matchedRule == nil {
                if lower == "td" || lower == "evd" {
                    matchedRule = RecurrenceRule(mode: .fixed, unit: .day, interval: 1)
                    continue
                }
                if lower == "du" {
                    matchedRule = RecurrenceRule(mode: .fixed, unit: .week, interval: 1, weekdays: [1, 2, 3, 4, 5])
                    continue
                }
            }
            kept.append(token)
        }
        if let matchedRule {
            return (kept.joined(separator: " "), matchedRule, formatDate(referenceDate, calendar: calendar))
        }

        return (working, nil, nil)
    }

    public static func hashSuggestions(
        for query: String,
        projects: [Project],
        sections: [Section]
    ) -> [HashSuggestion] {
        let trimmed = query.trimmingCharacters(in: .whitespacesAndNewlines)
        let activeProjects = projects.filter { !$0.isDeleted }
        let activeSections = sections.filter { !$0.isDeleted }
        let projectByID = Dictionary(uniqueKeysWithValues: activeProjects.map { ($0.id, $0) })

        var results: [HashSuggestion] = []

        if let slashIndex = trimmed.firstIndex(of: "/") {
            let projQuery = fold(String(trimmed[..<slashIndex]))
            let secQuery = fold(String(trimmed[trimmed.index(after: slashIndex)...]))

            for section in activeSections {
                guard let project = projectByID[section.projectID] else { continue }
                let projMatch = projQuery.isEmpty || fold(project.name).contains(projQuery)
                let secMatch = secQuery.isEmpty || fold(section.name).contains(secQuery)
                if projMatch && secMatch {
                    let path = "\(project.name)/\(section.name)"
                    results.append(HashSuggestion(
                        id: "section:\(section.id)",
                        display: path,
                        insertText: "#\(path)"
                    ))
                }
            }
            return Array(results.prefix(12))
        }

        let foldedQuery = fold(trimmed)
        for project in activeProjects {
            if foldedQuery.isEmpty || fold(project.name).contains(foldedQuery) {
                results.append(HashSuggestion(
                    id: "project:\(project.id)",
                    display: project.name,
                    insertText: "#\(project.name)"
                ))
            }
        }

        if !foldedQuery.isEmpty {
            for section in activeSections {
                guard let project = projectByID[section.projectID] else { continue }
                if fold(section.name).contains(foldedQuery) {
                    let path = "\(project.name)/\(section.name)"
                    results.append(HashSuggestion(
                        id: "section:\(section.id)",
                        display: path,
                        insertText: "#\(path)"
                    ))
                }
            }
        }

        return Array(results.prefix(12))
    }
}

public struct HashSuggestion: Sendable, Equatable, Identifiable {
    public var id: String
    public var display: String
    public var insertText: String

    public init(id: String, display: String, insertText: String) {
        self.id = id
        self.display = display
        self.insertText = insertText
    }
}
