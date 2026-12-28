import Foundation

/// What the server's sync event stream asks the client to do.
public enum SSESignal: Sendable, Equatable {
    /// The stream (re)connected: events may have been missed, so sync.
    case connected
    /// The server applied a change up to this cursor.
    case changed(cursor: Int64)
    /// The token was refused; the stream has stopped.
    case unauthorized
}

/// Line-oriented parser for `/api/v1/sync/events`. `AsyncBytes.lines` drops blank
/// lines, so an `event:` line stays in effect until the next one.
struct SSELineParser {
    private var event: String?

    mutating func consume(_ line: String) -> SSESignal? {
        if line.isEmpty {
            event = nil
        } else if line.hasPrefix("event:") {
            event = line.dropFirst(6).trimmingCharacters(in: .whitespaces)
        } else if line.hasPrefix("data:") {
            switch event {
            case "ready":
                return .connected
            case "sync", nil:
                return SSEClient.parseSSECursor(from: line).map { .changed(cursor: $0) }
            default:
                break
            }
        }
        return nil
    }
}

public actor SSEClient {
    private static let initialBackoffSeconds: UInt64 = 2
    private static let maxBackoffSeconds: UInt64 = 30

    private let baseURL: URL
    private let session: URLSession
    private let bearerToken: String?
    private var task: Task<Void, Never>?
    private var backoffSeconds = SSEClient.initialBackoffSeconds

    public init(baseURL: URL, bearerToken: String? = nil, session: URLSession = .shared) {
        self.baseURL = baseURL
        self.bearerToken = bearerToken
        self.session = session
    }

    public func start(onSignal: @escaping @Sendable (SSESignal) async -> Void) {
        stop()
        backoffSeconds = Self.initialBackoffSeconds
        task = Task { [weak self] in
            await self?.runLoop(onSignal: onSignal)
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

    private func runLoop(onSignal: @escaping @Sendable (SSESignal) async -> Void) async {
        while !Task.isCancelled {
            do {
                try await connectOnce(onSignal: onSignal)
            } catch FeitinAPIError.unauthorized {
                if !Task.isCancelled { await onSignal(.unauthorized) }
                return
            } catch {
                // Network drops and server restarts are expected; reconnect below.
            }

            do {
                try await Task.sleep(nanoseconds: backoffSeconds * 1_000_000_000)
            } catch {
                return // stopped or replaced while waiting
            }
            backoffSeconds = min(backoffSeconds * 2, Self.maxBackoffSeconds)
        }
    }

    private func connectOnce(onSignal: @escaping @Sendable (SSESignal) async -> Void) async throws {
        guard let url = URL(string: "/api/v1/sync/events", relativeTo: baseURL) else {
            throw FeitinAPIError.invalidURL
        }
        // The default 60 s idle timeout outlasts the server's 25 s keepalive.
        var req = URLRequest(url: url)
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
        backoffSeconds = Self.initialBackoffSeconds

        var parser = SSELineParser()
        for try await line in bytes.lines {
            if Task.isCancelled { return }
            if let signal = parser.consume(line) {
                await onSignal(signal)
            }
        }
    }
}
