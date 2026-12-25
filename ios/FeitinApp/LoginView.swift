import AuthenticationServices
import SwiftUI

enum FeitinAppConfig {
    static var serverURL: String {
        if let configured = Bundle.main.object(forInfoDictionaryKey: "FEITIN_SERVER_URL") as? String {
            let trimmed = configured.trimmingCharacters(in: .whitespacesAndNewlines)
            if !trimmed.isEmpty, !trimmed.contains("$(") {
                return trimmed.trimmingCharacters(in: CharacterSet(charactersIn: "/"))
            }
        }
        return "https://feitin.example.com"
    }
}

struct LoginView: View {
    @Environment(AppViewModel.self) private var viewModel
    @Environment(\.colorScheme) private var colorScheme

    @State private var email: String = ""
    @State private var password: String = ""
    @State private var isSubmitting: Bool = false
    @State private var errorMessage: String?
    @State private var showingRequestInvite: Bool = false

    var body: some View {
        NavigationStack {
            ScrollView {
                VStack(alignment: .leading, spacing: 20) {
                    HStack(spacing: 14) {
                        ZStack {
                            RoundedRectangle(cornerRadius: 14, style: .continuous)
                                .fill(
                                    LinearGradient(
                                        colors: [Color(hex: "#B362FF"), Color(hex: "#6943FF"), Color(hex: "#2D2B55")],
                                        startPoint: .topLeading,
                                        endPoint: .bottomTrailing
                                    )
                                )
                                .frame(width: 52, height: 52)
                                .shadow(color: Color(hex: "#B362FF").opacity(0.4), radius: 10, y: 4)
                            Image(systemName: "checkmark")
                                .font(.system(size: 24, weight: .bold))
                                .foregroundStyle(FeitinTheme.gold)
                        }
                        VStack(alignment: .leading, spacing: 2) {
                            Text("Feitin")
                                .font(.largeTitle.bold())
                                .foregroundStyle(.white)
                            Text("Suas tarefas, no seu servidor.")
                                .font(.subheadline)
                                .foregroundStyle(Color(hex: "#A599E9"))
                        }
                    }
                    .padding(.top, 16)

                    VStack(spacing: 14) {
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
                                .background(Color(hex: "#232149"))
                                .clipShape(RoundedRectangle(cornerRadius: 12))
                        }

                        VStack(alignment: .leading, spacing: 6) {
                            Text("Password")
                                .font(.caption.weight(.semibold))
                                .foregroundStyle(.secondary)
                            SecureField("Password", text: $password)
                                .textContentType(.password)
                                .padding(12)
                                .background(Color(hex: "#232149"))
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
                    .disabled(isSubmitting || email.isEmpty || password.isEmpty)

                    Button {
                        Task { await submitPasskeyLogin() }
                    } label: {
                        Label("Entrar com Passkey", systemImage: "person.badge.key.fill")
                            .font(.subheadline.weight(.semibold))
                            .frame(maxWidth: .infinity)
                            .padding(.vertical, 12)
                            .background(FeitinTheme.elevated(colorScheme))
                            .foregroundStyle(FeitinTheme.lavender)
                            .clipShape(RoundedRectangle(cornerRadius: 12))
                    }
                    .disabled(isSubmitting)

                    Button {
                        showingRequestInvite = true
                    } label: {
                        Label("Não tem conta? Pedir convite", systemImage: "envelope.badge.person.crop")
                            .font(.subheadline.weight(.medium))
                            .frame(maxWidth: .infinity)
                            .padding(.vertical, 12)
                            .background(Color(hex: "#232149"))
                            .foregroundStyle(FeitinTheme.cyan)
                            .clipShape(RoundedRectangle(cornerRadius: 12))
                    }
                }
                .padding(20)
            }
            .background(FeitinWaveBackdrop())
            .toolbar(.hidden, for: .navigationBar)
            .sheet(isPresented: $showingRequestInvite) {
                RequestInviteSheet()
            }
        }
        .environment(\.colorScheme, .dark)
        .preferredColorScheme(.dark)
    }

    private func submitLogin() async {
        isSubmitting = true
        errorMessage = nil
        defer { isSubmitting = false }

        do {
            try await viewModel.signIn(serverURL: FeitinAppConfig.serverURL, email: email, password: password)
        } catch {
            errorMessage = error.localizedDescription
        }
    }

    private func submitPasskeyLogin() async {
        isSubmitting = true
        errorMessage = nil
        defer { isSubmitting = false }

        do {
            try await viewModel.loginWithPasskey(serverURL: FeitinAppConfig.serverURL)
        } catch {
            errorMessage = error.localizedDescription
        }
    }
}

private struct RequestInviteSheet: View {
    @Environment(\.dismiss) private var dismiss
    @Environment(\.colorScheme) private var colorScheme

    @State private var displayName: String = ""
    @State private var email: String = ""
    @State private var note: String = ""
    @State private var isSending: Bool = false
    @State private var sent: Bool = false
    @State private var errorMessage: String?

    var body: some View {
        NavigationStack {
            Form {
                if sent {
                    SwiftUI.Section {
                        VStack(alignment: .leading, spacing: 8) {
                            Label("Pedido enviado!", systemImage: "checkmark.circle.fill")
                                .font(.headline)
                                .foregroundStyle(Color.green)
                            Text("O administrador deste servidor recebeu seu pedido de convite e poderá gerar um link de acesso para você.")
                                .font(.subheadline)
                                .foregroundStyle(.secondary)
                        }
                        .padding(.vertical, 6)
                    }
                } else {
                    SwiftUI.Section("Seus dados") {
                        TextField("Seu nome", text: $displayName)
                            .textContentType(.name)
                        TextField("voce@exemplo.com", text: $email)
                            .textContentType(.emailAddress)
                            .keyboardType(.emailAddress)
                            .textInputAutocapitalization(.never)
                            .autocorrectionDisabled()
                        TextField("Mensagem opcional (ex: como conheceu o Feitin)", text: $note, axis: .vertical)
                            .lineLimit(2...4)
                    }

                    if let errorMessage {
                        SwiftUI.Section {
                            Text(errorMessage)
                                .font(.footnote)
                                .foregroundStyle(FeitinTheme.coral)
                        }
                    }

                    SwiftUI.Section {
                        Button {
                            Task { await submitRequest() }
                        } label: {
                            HStack {
                                Spacer()
                                if isSending {
                                    ProgressView()
                                }
                                Text(isSending ? "Enviando..." : "Enviar pedido de convite")
                                    .fontWeight(.semibold)
                                Spacer()
                            }
                        }
                        .disabled(isSending || displayName.trimmingCharacters(in: .whitespaces).isEmpty || email.trimmingCharacters(in: .whitespaces).isEmpty)
                    }

                    SwiftUI.Section {
                        Text("O Feitin é open-source e self-hosted. Você também pode rodar seu próprio servidor em github.com/squiter/feitin.")
                            .font(.footnote)
                            .foregroundStyle(.secondary)
                    }
                }
            }
            .navigationTitle("Pedir convite")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button(sent ? "Concluir" : "Fechar") { dismiss() }
                }
            }
        }
    }

    private func submitRequest() async {
        isSending = true
        errorMessage = nil
        defer { isSending = false }

        let trimmed = FeitinAppConfig.serverURL
        guard let url = URL(string: "\(trimmed)/api/v1/auth/invite-requests") else {
            errorMessage = "URL do servidor inválida."
            return
        }

        var request = URLRequest(url: url)
        request.httpMethod = "POST"
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        request.setValue(trimmed, forHTTPHeaderField: "Origin")

        let body: [String: String] = [
            "display_name": displayName.trimmingCharacters(in: .whitespacesAndNewlines),
            "email": email.trimmingCharacters(in: .whitespacesAndNewlines),
            "note": note.trimmingCharacters(in: .whitespacesAndNewlines),
        ]
        request.httpBody = try? JSONSerialization.data(withJSONObject: body)

        do {
            let (_, response) = try await URLSession.shared.data(for: request)
            guard let http = response as? HTTPURLResponse, (200...299).contains(http.statusCode) else {
                errorMessage = "Não foi possível enviar o pedido para este servidor. Verifique a URL ou tente novamente."
                return
            }
            sent = true
        } catch {
            errorMessage = error.localizedDescription
        }
    }
}
