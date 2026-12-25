# Feitin Onboarding & Monetization Plan (3 Modes)

Future product and architecture plan for replacing the invite-request onboarding flow when Feitin ships to the iOS App Store.

---

## 1. Three Onboarding Modes (iOS App)

When a user opens the iOS app for the first time, they choose one of three paths:

| Mode | Price | Billing | What It Includes | Target Audience |
|---|---|---|---|---|
| **1. Self-Hosted ("Add your own server")** | **Free** | None | Custom server URL (`https://...`), password/Passkey login, real-time SSE sync, shared lists, CLI & MCP, native local notifications | Self-hosters (Docker, NAS, VPS) |
| **2. 100% Offline ("On-device only")** | **One-time purchase** | StoreKit 2 (`Non-Consumable`) | On-device `OfflineStore`, no account or server required, native local notifications (`UNUserNotificationCenter`), portable JSON export/restore | Users who want a fast task manager with no subscription and no server |
| **3. Feitin Cloud ("Managed hosting")** | **Subscription** (monthly / yearly) | StoreKit 2 (`Auto-Renewable`) on iOS, Stripe on Web | Managed hosting, real-time multi-device sync (iOS + Web + CLI + MCP), shared lists, automated backups, push notifications | Users who want everything managed out of the box |

---

## 2. Applicability to the Webapp

| Mode | iOS App | Webapp | Rationale |
|---|---|---|---|
| **Self-Hosted (Free)** | Yes | Yes (already shipped via Docker/GHCR) | Same REST/Sync protocol |
| **100% Offline (One-time)** | Yes | **No (keep iOS-only)** | Safari evicts browser IndexedDB after 7 days of inactivity and there is no clean offline license enforcement without an account |
| **Feitin Cloud (Subscription)** | Yes (StoreKit 2) | Yes (Stripe) | Single account synced across iPhone, desktop browser, CLI, and MCP |

---

## 3. Technical Architecture

`FeitinCore` already separates `OfflineStore`, `SyncEngine`, and `FeitinAPI`, keeping the refactor small:

1. **Introduce `AppMode` in `FeitinCore`:**
   ```swift
   public enum AppMode: Codable, Sendable, Equatable {
       case selfHosted(serverURL: URL)
       case localOnly
       case managedCloud
   }
   ```
2. **`.localOnly` mode:**
   - Skips `LoginView`, `SyncEngine` network calls, and `SSEClient`.
   - Mutations persist directly to `OfflineStore` (empty `outbox`), `LocalNotificationManager` continues scheduling all native local notifications, and JSON export/restore works 100% offline.
3. **StoreKit 2 (`EntitlementManager.swift` in `FeitinApp`):**
   - Product IDs: `feitin.offline.unlock` (`Non-Consumable`), `feitin.cloud.monthly`, `feitin.cloud.yearly` (`Auto-Renewable`).
   - Observe `Transaction.currentEntitlements` and `Transaction.updates`, and expose a **Restore Purchases** button (required by Apple).
4. **Lossless migration between modes:**
   - **Offline → Cloud or Self-Hosted:** upload local `LocalState` via `POST /api/v1/account/import` (shipped in `v0.7.0`).
   - **Cancelled Cloud subscription:** never lock user data — allow read-only access + JSON export or switching to Self-Hosted / Offline.

---

## 4. App Store Review Considerations

- **Guideline 3.1.1 (IAP):** In-app digital unlocks (Offline one-time purchase and Feitin Cloud subscription) must use StoreKit 2. Enroll in the **Apple Small Business Program** (15% fee instead of 30%).
- **Free Self-Hosted client:** Permitted by Apple (same model as Bitwarden, Nextcloud, Immich, Home Assistant), provided the iOS app does not link to external paid checkouts.
- **App Review demo path:** Offer a **7-day free trial** (or limited free offline tier) plus test server credentials in App Review Notes so Apple reviewers can immediately exercise the app without hosting their own server.
- **Multi-tenant isolation for Feitin Cloud:** New cloud accounts must default to `scope = 'isolated'` (shipped in `v0.3.0`), combined later with per-project sharing (`project_members`) so households share lists only with their own members.

---

## 5. Phased Rollout

1. **Phase 1:** `AppMode` + `.localOnly` mode + 3-option `OnboardingView` (no billing yet; testable in Simulator & TestFlight).
2. **Phase 2:** StoreKit 2 `EntitlementManager` + App Store Connect products + Restore Purchases flow.
3. **Phase 3:** Managed Cloud backend (`POST /api/v1/billing/apple/verify` JWS verification, Apple Server Notifications v2 webhook, self-service `isolated` signup, Stripe for Web).
