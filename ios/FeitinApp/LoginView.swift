import AuthenticationServices
import FeitinCore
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

/// Placeholder text that stays readable on the dark auth surfaces.
private func authPrompt(_ text: String) -> Text {
    Text(text).foregroundStyle(FeitinTheme.softLavender)
}

struct LoginView: View {
    @Environment(AppViewModel.self) private var viewModel
    /// The signed-out screen is always dark, whatever theme the app is set to.
    private let colorScheme: ColorScheme = .dark

    @State private var email: String = ""
    @State private var password: String = ""
    @State private var isSubmitting: Bool = false
    @State private var emailError: String?
    @State private var errorMessage: String?
    @State private var activeForm: AuthForm?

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
                            Text("E-mail")
                                .font(.caption.weight(.semibold))
                                .foregroundStyle(.secondary)
                            TextField("E-mail", text: $email, prompt: authPrompt("voce@exemplo.com"))
                                .textContentType(.username)
                                .keyboardType(.emailAddress)
                                .textInputAutocapitalization(.never)
                                .autocorrectionDisabled()
                                .padding(12)
                                .background(Color(hex: "#232149"))
                                .clipShape(RoundedRectangle(cornerRadius: 12))
                            if let emailError {
                                Text(emailError)
                                    .font(.footnote)
                                    .foregroundStyle(FeitinTheme.coralText(colorScheme))
                            }
                        }

                        VStack(alignment: .leading, spacing: 6) {
                            Text("Senha")
                                .font(.caption.weight(.semibold))
                                .foregroundStyle(.secondary)
                            SecureField("Senha", text: $password, prompt: authPrompt("Senha"))
                                .textContentType(.password)
                                .padding(12)
                                .background(Color(hex: "#232149"))
                                .clipShape(RoundedRectangle(cornerRadius: 12))
                        }
                    }
                    .onChange(of: email) { emailError = nil }

                    if let errorMessage {
                        Text(errorMessage)
                            .font(.footnote)
                            .foregroundStyle(FeitinTheme.coralText(colorScheme))
                    }

                    Button {
                        Task { await submitLogin() }
                    } label: {
                        HStack {
                            if isSubmitting {
                                ProgressView()
                                    .tint(.black)
                            }
                            Text(isSubmitting ? "Entrando..." : "Entrar")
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
                            .foregroundStyle(FeitinTheme.lavenderText(colorScheme))
                            .clipShape(RoundedRectangle(cornerRadius: 12))
                    }
                    .disabled(isSubmitting)

                    VStack(spacing: 10) {
                        formButton(.register, systemImage: "ticket")
                        formButton(.request, systemImage: "envelope.badge.person.crop")
                        formButton(.reset, systemImage: "key")
                    }
                    .disabled(isSubmitting)
                }
                .padding(20)
            }
            .background(FeitinWaveBackdrop())
            .toolbar(.hidden, for: .navigationBar)
            .sheet(item: $activeForm) { form in
                AuthFormSheet(form: form)
            }
        }
        .environment(\.colorScheme, .dark)
        .preferredColorScheme(.dark)
    }

    private func formButton(_ form: AuthForm, systemImage: String) -> some View {
        Button {
            activeForm = form
        } label: {
            Label(form.title, systemImage: systemImage)
                .font(.subheadline.weight(.medium))
                .frame(maxWidth: .infinity)
                .padding(.vertical, 12)
                .background(Color(hex: "#232149"))
                .foregroundStyle(FeitinTheme.cyanText(colorScheme))
                .clipShape(RoundedRectangle(cornerRadius: 12))
        }
    }

    private func submitLogin() async {
        errorMessage = nil
        guard let address = EmailAddress.normalize(email) else {
            emailError = AuthErrorMessage.invalidEmail
            return
        }
        isSubmitting = true
        defer { isSubmitting = false }

        do {
            try await viewModel.signIn(serverURL: FeitinAppConfig.serverURL, email: address, password: password)
        } catch {
            errorMessage = AuthErrorMessage.text(for: error)
        }
    }

    private func submitPasskeyLogin() async {
        isSubmitting = true
        errorMessage = nil
        defer { isSubmitting = false }

        do {
            try await viewModel.loginWithPasskey(serverURL: FeitinAppConfig.serverURL)
        } catch PasskeyAuthError.cancelled {
            errorMessage = "Nenhuma chave de acesso foi selecionada."
        } catch is PasskeyAuthError, is ASAuthorizationError {
            errorMessage = "Não foi possível usar a chave de acesso. Entre com e-mail e senha."
        } catch {
            errorMessage = AuthErrorMessage.text(for: error)
        }
    }
}

private enum AuthForm: String, Identifiable {
    case register
    case request
    case reset

    var id: String { rawValue }

    var title: String {
        switch self {
        case .register: "Tenho convite"
        case .request: "Pedir convite"
        case .reset: "Redefinir senha"
        }
    }

    var submitTitle: String {
        switch self {
        case .register: "Criar conta"
        case .request: "Enviar pedido de convite"
        case .reset: "Redefinir senha"
        }
    }
}

private struct AuthFormSheet: View {
    let form: AuthForm

    @Environment(AppViewModel.self) private var viewModel
    @Environment(\.dismiss) private var dismiss
    @Environment(\.colorScheme) private var colorScheme

    @State private var displayName: String = ""
    @State private var email: String = ""
    @State private var code: String = ""
    @State private var password: String = ""
    @State private var revealPassword: Bool = false
    @State private var note: String = ""
    @State private var isSending: Bool = false
    @State private var sent: Bool = false
    @State private var emailError: String?
    @State private var errorMessage: String?

    private var isIncomplete: Bool {
        let blank = { (text: String) in text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty }
        switch form {
        case .register: return blank(displayName) || blank(email) || blank(code) || password.isEmpty
        case .request: return blank(displayName) || blank(email)
        case .reset: return blank(code) || password.isEmpty
        }
    }

    var body: some View {
        NavigationStack {
            Form {
                if sent {
                    SwiftUI.Section {
                        VStack(alignment: .leading, spacing: 8) {
                            Label("Pedido enviado!", systemImage: "checkmark.circle.fill")
                                .font(.headline)
                                .foregroundStyle(FeitinTheme.mintText(colorScheme))
                            Text("O administrador deste servidor recebeu seu pedido de convite e poderá gerar um link de acesso para você.")
                                .font(.subheadline)
                                .foregroundStyle(.secondary)
                        }
                        .padding(.vertical, 6)
                    }
                } else {
                    SwiftUI.Section("Seus dados") {
                        if form != .reset {
                            TextField("Nome", text: $displayName, prompt: authPrompt("Seu nome"))
                                .textContentType(.name)
                            TextField("E-mail", text: $email, prompt: authPrompt("voce@exemplo.com"))
                                .textContentType(form == .register ? .username : .emailAddress)
                                .keyboardType(.emailAddress)
                                .textInputAutocapitalization(.never)
                                .autocorrectionDisabled()
                            if let emailError {
                                Text(emailError)
                                    .font(.footnote)
                                    .foregroundStyle(FeitinTheme.coralText(colorScheme))
                            }
                        }
                        if form == .request {
                            TextField(
                                "Mensagem",
                                text: $note,
                                prompt: authPrompt("Mensagem opcional (ex: como conheceu o Feitin)"),
                                axis: .vertical
                            )
                            .lineLimit(2...4)
                        } else {
                            let codeLabel = form == .reset ? "Link ou código de redefinição" : "Link ou código de convite"
                            TextField(codeLabel, text: $code, prompt: authPrompt(codeLabel))
                                .textInputAutocapitalization(.never)
                                .autocorrectionDisabled()
                            passwordField(form == .reset ? "Nova senha" : "Senha")
                        }
                    }

                    if let errorMessage {
                        SwiftUI.Section {
                            Text(errorMessage)
                                .font(.footnote)
                                .foregroundStyle(FeitinTheme.coralText(colorScheme))
                        }
                    }

                    SwiftUI.Section {
                        Button {
                            Task { await submit() }
                        } label: {
                            HStack {
                                Spacer()
                                if isSending {
                                    ProgressView()
                                }
                                Text(isSending ? "Enviando..." : form.submitTitle)
                                    .fontWeight(.semibold)
                                Spacer()
                            }
                        }
                        .disabled(isSending || isIncomplete)
                    }

                    if form == .request {
                        SwiftUI.Section {
                            Text("O Feitin é open-source e self-hosted. Você também pode rodar seu próprio servidor em github.com/squiter/feitin.")
                                .font(.footnote)
                                .foregroundStyle(.secondary)
                        }
                    }
                }
            }
            .onChange(of: email) { emailError = nil }
            .navigationTitle(form.title)
            .navigationBarTitleDisplayMode(.inline)
            .preferredColorScheme(.dark)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button(sent ? "Concluir" : "Fechar") { dismiss() }
                }
            }
        }
    }

    private func passwordField(_ label: String) -> some View {
        HStack {
            Group {
                if revealPassword {
                    TextField(label, text: $password, prompt: authPrompt(label))
                        .textInputAutocapitalization(.never)
                        .autocorrectionDisabled()
                } else {
                    SecureField(label, text: $password, prompt: authPrompt(label))
                }
            }
            .textContentType(.newPassword)

            Button {
                revealPassword.toggle()
            } label: {
                Image(systemName: revealPassword ? "eye.slash" : "eye")
                    .foregroundStyle(FeitinTheme.lavenderText(colorScheme))
            }
            .buttonStyle(.borderless)
            .accessibilityLabel(revealPassword ? "Ocultar senha" : "Mostrar senha")
        }
    }

    private func submit() async {
        errorMessage = nil
        let serverURL = FeitinAppConfig.serverURL
        var address = ""
        if form != .reset {
            guard let normalized = EmailAddress.normalize(email) else {
                emailError = AuthErrorMessage.invalidEmail
                return
            }
            address = normalized
        }
        var token = ""
        if form != .request {
            guard let parsed = (form == .reset ? AuthLink.reset : .invite).token(from: code, serverURL: serverURL) else {
                errorMessage = "Este link não contém um código válido. Copie o link completo ou apenas o código."
                return
            }
            token = parsed
        }
        let name = displayName.trimmingCharacters(in: .whitespacesAndNewlines)
        isSending = true
        defer { isSending = false }

        do {
            switch form {
            case .register:
                try await viewModel.register(
                    serverURL: serverURL, email: address, displayName: name, password: password, inviteToken: token
                )
            case .reset:
                try await viewModel.resetPassword(serverURL: serverURL, token: token, password: password)
            case .request:
                guard let url = URL(string: serverURL) else { throw FeitinAPIError.invalidURL }
                try await FeitinAPIClient(baseURL: url).requestInvite(
                    email: address, displayName: name, note: note.trimmingCharacters(in: .whitespacesAndNewlines)
                )
                sent = true
            }
        } catch {
            errorMessage = AuthErrorMessage.text(for: error)
        }
    }
}
