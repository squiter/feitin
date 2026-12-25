import Foundation

public actor OfflineStore {
    private let fileURL: URL

    public init(fileURL: URL? = nil) {
        if let fileURL {
            self.fileURL = fileURL
        } else {
            let appSupport = FileManager.default.urls(for: .applicationSupportDirectory, in: .userDomainMask).first
                ?? FileManager.default.temporaryDirectory
            self.fileURL = appSupport
                .appendingPathComponent("Feitin", isDirectory: true)
                .appendingPathComponent("offline_state.json")
        }
    }

    public func load(forUserID userID: String?) throws -> LocalState {
        guard FileManager.default.fileExists(atPath: fileURL.path) else {
            return LocalState(userID: userID)
        }
        let data = try Data(contentsOf: fileURL)
        let decoded = try JSONDecoder().decode(LocalState.self, from: data)

        // Enforce user_id binding: wipe stale cache if a different user signs in.
        if let userID, decoded.userID != userID {
            try? FileManager.default.removeItem(at: fileURL)
            return LocalState(userID: userID)
        }
        return decoded
    }

    public func save(_ state: LocalState) throws {
        let dir = fileURL.deletingLastPathComponent()
        try FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
        let data = try JSONEncoder().encode(state)
        try data.write(to: fileURL, options: [.atomic])
    }

    public func clear() throws {
        if FileManager.default.fileExists(atPath: fileURL.path) {
            try FileManager.default.removeItem(at: fileURL)
        }
    }
}
