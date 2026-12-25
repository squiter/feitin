import Foundation

public actor SSEClient {
    private let baseURL: URL
    private let session: URLSession
    private var bearerToken: String?
    private var task: Task<Void, Never>?

    public init(baseURL: URL, bearerToken: String? = nil, session: URLSession = .shared) {
        self.baseURL = baseURL
        self.bearerToken = bearerToken
        self.session = session
    }

    public func setBearerToken(_ token: String?) {
        self.bearerToken = token
    }

    public func start(onCursor: @escaping @Sendable (Int64) async -> Void) {
        stop()
        task = Task { [weak self] in
            guard let self else { return }
            await self.runLoop(onCursor: onCursor)
        }
    }

    public func stop() {
        task?.cancel()
        task = nil
    }

    public static func parseSSECursor(from dataLine: String) -> Int64? {
        let trimmed = dataLine.trimmingCharacters(in: .whitespacesAndNewlines)
        let payload: String
        if trimmed.hasPrefix("data:") {
            payload = trimmed.dropFirst(5).trimmingCharacters(in: .whitespaces)
        } else {
            payload = trimmed
        }
        guard !payload.isEmpty else { return nil }
        if let direct = Int64(payload) {
            return direct
        }
        if let data = payload.data(using: .utf8),
           let obj = try? JSONSerialization.jsonObject(with: data) as? [String: Any] {
            if let cursor = obj["cursor"] as? Int64 {
                return cursor
            }
            if let cursor = obj["cursor"] as? Int {
                return Int64(cursor)
            }
        }
        return nil
    }

    private func runLoop(onCursor: @escaping @Sendable (Int64) async -> Void) async {
        var backoffSeconds: UInt64 = 2

        while !Task.isCancelled {
            do {
                try await connectOnce(onCursor: onCursor)
                backoffSeconds = 2
            } catch is CancellationError {
                return
            } catch {
                // Reconnect with exponential backoff (2s..30s)
            }

            if Task.isCancelled { return }
            try? await Task.sleep(nanoseconds: backoffSeconds * 1_000_000_000)
            backoffSeconds = min(backoffSeconds * 2, 30)
        }
    }

    private func connectOnce(onCursor: @escaping @Sendable (Int64) async -> Void) async throws {
        guard let url = URL(string: "/api/v1/sync/events", relativeTo: baseURL) else {
            throw FeitinAPIError.invalidURL
        }
        var req = URLRequest(url: url)
        req.httpMethod = "GET"
        req.setValue("text/event-stream", forHTTPHeaderField: "Accept")
        if let token = bearerToken, !token.isEmpty {
            req.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization")
        }

        let (bytes, response) = try await session.bytes(for: req)
        guard let http = response as? HTTPURLResponse else {
            throw FeitinAPIError.httpError(statusCode: -1, message: "Non-HTTP response")
        }
        if http.statusCode == 401 {
            throw FeitinAPIError.unauthorized
        }
        guard (200..<300).contains(http.statusCode) else {
            throw FeitinAPIError.httpError(statusCode: http.statusCode, message: "SSE HTTP \(http.statusCode)")
        }

        var currentEvent: String?
        for try await line in bytes.lines {
            if Task.isCancelled { return }
            if line.isEmpty {
                currentEvent = nil
                continue
            }
            if line.hasPrefix("event:") {
                currentEvent = line.dropFirst(6).trimmingCharacters(in: .whitespaces)
            } else if line.hasPrefix("data:") {
                if currentEvent == nil || currentEvent == "sync" {
                    if let cursor = Self.parseSSECursor(from: line) {
                        await onCursor(cursor)
                    }
                }
            }
        }
    }
}
