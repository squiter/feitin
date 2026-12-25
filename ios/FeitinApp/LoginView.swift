import AuthenticationServices
import SwiftUI

struct LoginView: View {
    @Environment(AppViewModel.self) private var viewModel
    @Environment(\.colorScheme) private var colorScheme

    @State private var serverURL: String = ""
    @State private var email: String = ""
    @State private var password: String = ""
    @State private var isSubmitting: Bool = false
    @State private var errorMessage: String?

    var body: some View {
        NavigationStack {
            ScrollView {
                VStack(alignment: .leading, spacing: 20) {
                    VStack(alignment: .leading, spacing: 8) {
                        Text("Feitin")
                            .font(.largeTitle.bold())
                            .foregroundStyle(FeitinTheme.gold)
                        Text("Self-hosted, offline-first task manager.")
                            .font(.subheadline)
                            .foregroundStyle(.secondary)
                    }
                    .padding(.top, 12)

                    VStack(spacing: 14) {
                        VStack(alignment: .leading, spacing: 6) {
                            Text("Server URL")
                                .font(.caption.weight(.semibold))
                                .foregroundStyle(.secondary)
                            TextField("https://feitin.example.com", text: $serverURL)
                                .textContentType(.URL)
                                .keyboardType(.URL)
                                .textInputAutocapitalization(.never)
                                .autocorrectionDisabled()
                                .padding(12)
                                .background(FeitinTheme.surface(colorScheme))
                                .clipShape(RoundedRectangle(cornerRadius: 12))
                        }

                        VStack(alignment: .leading, spacing: 6) {
                            Text("Email")
                                .font(.caption.weight(.semibold))
                                .foregroundStyle(.secondary)
                            TextField("you@example.com", text: $email)
                                .textContentType(.username)
                                .keyboardType(.emailAddress)
                                .textInputAutocapitalization(.never)
                                .autocorrectionDisabled()
                                .padding(12)
                                .background(FeitinTheme.surface(colorScheme))
                                .clipShape(RoundedRectangle(cornerRadius: 12))
                        }

                        VStack(alignment: .leading, spacing: 6) {
                            Text("Password")
                                .font(.caption.weight(.semibold))
                                .foregroundStyle(.secondary)
                            SecureField("Password", text: $password)
                                .textContentType(.password)
                                .padding(12)
                                .background(FeitinTheme.surface(colorScheme))
                                .clipShape(RoundedRectangle(cornerRadius: 12))
                        }
                    }

                    if let errorMessage {
                        Text(errorMessage)
                            .font(.footnote)
                            .foregroundStyle(FeitinTheme.coral)
                    }

                    Button {
                        Task { await submitLogin() }
                    } label: {
                        HStack {
                            if isSubmitting {
                                ProgressView()
                                    .tint(.black)
                            }
                            Text(isSubmitting ? "Signing in..." : "Sign in")
                                .font(.headline)
                        }
                        .frame(maxWidth: .infinity)
                        .padding(.vertical, 14)
                        .background(FeitinTheme.gold)
                        .foregroundStyle(.black)
                        .clipShape(RoundedRectangle(cornerRadius: 12))
                    }
                    .disabled(isSubmitting || serverURL.isEmpty || email.isEmpty || password.isEmpty)

                    Button {
                        startPasskeySignIn()
                    } label: {
                        Label("Sign in with Passkey", systemImage: "person.badge.key.fill")
                            .font(.subheadline.weight(.semibold))
                            .frame(maxWidth: .infinity)
                            .padding(.vertical, 12)
                            .background(FeitinTheme.elevated(colorScheme))
                            .foregroundStyle(FeitinTheme.lavender)
                            .clipShape(RoundedRectangle(cornerRadius: 12))
                    }

                    VStack(alignment: .leading, spacing: 6) {
                        Label("1Password & iOS AutoFill", systemImage: "key.fill")
                            .font(.caption.weight(.semibold))
                            .foregroundStyle(FeitinTheme.cyan)
                        Text("Configure Associated Domains (webcredentials:feitin.example.com) in Feitin.entitlements and apple-app-site-association on your server so 1Password matches your server URL automatically.")
                            .font(.caption)
                            .foregroundStyle(.secondary)
                    }
                    .padding(12)
                    .background(FeitinTheme.surface(colorScheme))
                    .clipShape(RoundedRectangle(cornerRadius: 12))
                }
                .padding(20)
            }
            .background(FeitinTheme.background(colorScheme))
            .navigationTitle("Sign In")
            .navigationBarTitleDisplayMode(.inline)
        }
    }

    private func submitLogin() async {
        isSubmitting = true
        errorMessage = nil
        defer { isSubmitting = false }

        do {
            try await viewModel.signIn(serverURL: serverURL, email: email, password: password)
        } catch {
            errorMessage = error.localizedDescription
        }
    }

    private func startPasskeySignIn() {
        let host = URL(string: serverURL)?.host ?? serverURL
        guard !host.isEmpty else {
            errorMessage = "Enter your Server URL first so Passkey knows which relying party to query."
            return
        }
        // Hook for ASAuthorizationPlatformPublicKeyCredentialProvider(relyingPartyIdentifier: host)
        // Requires Associated Domains (webcredentials:<host>) and backend WebAuthn challenge endpoint.
        _ = ASAuthorizationPlatformPublicKeyCredentialProvider(relyingPartyIdentifier: host)
        errorMessage = "Passkey sign-in requires Associated Domains (webcredentials:\(host)) configured on your server."
    }
}
