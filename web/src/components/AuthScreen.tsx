import { useState, type FormEvent } from 'react';
import type { AuthStatus, User } from '../domain/types';
import { api, ApiError } from '../sync/api';
import { isPasskeySupported, loginWithPasskey } from '../sync/passkeys';

interface AuthScreenProps {
  status: AuthStatus;
  initialInviteToken?: string;
  initialResetToken?: string;
  onAuthenticated: (user: User) => void;
}

export function AuthScreen({ status, initialInviteToken, initialResetToken, onAuthenticated }: AuthScreenProps) {
  const defaultMode: 'login' | 'register' | 'reset' = initialResetToken
    ? 'reset'
    : status.needs_bootstrap || Boolean(initialInviteToken)
      ? 'register'
      : 'login';

  const [mode, setMode] = useState<'login' | 'register' | 'reset'>(defaultMode);
  const [resetToken] = useState(initialResetToken ?? '');
  const [email, setEmail] = useState('');
  const [displayName, setDisplayName] = useState('');
  const [password, setPassword] = useState('');
  const [showPassword, setShowPassword] = useState(false);
  const [inviteToken, setInviteToken] = useState(initialInviteToken ?? '');
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  async function handleSubmit(e: FormEvent) {
    e.preventDefault();
    setError(null);
    setShowPassword(false);
    setSubmitting(true);
    try {
      if (mode === 'reset') {
        const res = await api.resetPassword({ token: resetToken.trim(), password });
        window.history.replaceState({}, '', '/');
        onAuthenticated(res.user);
      } else if (mode === 'register') {
        const res = await api.register({
          email,
          display_name: displayName,
          password,
          ...(status.needs_bootstrap ? {} : { invite_token: inviteToken.trim() }),
        });
        onAuthenticated(res.user);
      } else {
        const res = await api.login({ email, password });
        onAuthenticated(res.user);
      }
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Não foi possível conectar ao servidor.');
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <div className="auth-shell">
      <div className="auth-card">
        <div className="auth-brand">
          <div className="logo-mark">✓</div>
          <h1>Feitin</h1>
        </div>

        <p className="auth-sub">
          {mode === 'reset'
            ? 'Defina sua nova senha para voltar a acessar sua conta.'
            : status.needs_bootstrap
              ? 'Crie a primeira conta (administrador) desta instância do Feitin.'
              : mode === 'register'
                ? 'Use o código de convite para criar sua conta.'
                : 'Entre para sincronizar suas listas e tarefas.'}
        </p>

        {error && <div className="error-banner">{error}</div>}

        {mode === 'login' && isPasskeySupported() && (
          <div style={{ marginBottom: 14 }}>
            <button
              type="button"
              className="btn-secondary"
              style={{ width: '100%' }}
              disabled={submitting}
              onClick={async () => {
                setError(null);
                setSubmitting(true);
                try {
                  const u = await loginWithPasskey();
                  onAuthenticated(u);
                } catch (err) {
                  setError(err instanceof Error ? err.message : 'Falha ao entrar com Passkey.');
                } finally {
                  setSubmitting(false);
                }
              }}
            >
              🔑 Entrar com Passkey (Face ID / Touch ID / 1Password)
            </button>
          </div>
        )}

        <form onSubmit={handleSubmit}>
          {mode !== 'reset' && (
            <div className="form-field">
              <label htmlFor="auth-email">E-mail</label>
              <input
                id="auth-email"
                type="email"
                required
                autoComplete="email"
                value={email}
                onChange={(e) => setEmail(e.target.value)}
                placeholder="voce@exemplo.com"
              />
            </div>
          )}

          {mode === 'register' && (
            <div className="form-field">
              <label htmlFor="auth-name">Nome</label>
              <input
                id="auth-name"
                type="text"
                required
                value={displayName}
                onChange={(e) => setDisplayName(e.target.value)}
                placeholder="Como quer aparecer no app"
              />
            </div>
          )}

          <div className="form-field">
            <label htmlFor="auth-password">Senha (mín. 8 caracteres)</label>
            <div className="password-input">
              <input
                id="auth-password"
                type={showPassword ? 'text' : 'password'}
                required
                minLength={8}
                autoComplete={mode === 'register' ? 'new-password' : 'current-password'}
                autoCapitalize="none"
                spellCheck={false}
                value={password}
                onChange={(e) => setPassword(e.target.value)}
              />
              <button
                type="button"
                className="password-toggle"
                aria-label={showPassword ? 'Ocultar senha' : 'Mostrar senha'}
                onClick={() => setShowPassword((v) => !v)}
              >
                <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" aria-hidden="true">
                  <path d="M2 12s3.5-7 10-7 10 7 10 7-3.5 7-10 7S2 12 2 12Z" />
                  <circle cx="12" cy="12" r="3" />
                  {showPassword && <path d="M4 4l16 16" />}
                </svg>
              </button>
            </div>
          </div>

          {mode === 'register' && !status.needs_bootstrap && (
            <div className="form-field">
              <label htmlFor="auth-invite">Código de convite</label>
              <input
                id="auth-invite"
                type="text"
                required
                value={inviteToken}
                onChange={(e) => setInviteToken(e.target.value)}
                placeholder="Cole o token de convite"
              />
            </div>
          )}

          <button type="submit" className="btn-primary" disabled={submitting}>
            {submitting
              ? 'Aguarde...'
              : mode === 'register'
                ? status.needs_bootstrap
                  ? 'Criar conta admin'
                  : 'Criar conta com convite'
                : 'Entrar'}
          </button>
        </form>

        {!status.needs_bootstrap && status.registration_mode === 'invite' && (
          <div className="auth-switch">
            {mode === 'login' ? (
              <>
                Tem um convite?
                <button type="button" onClick={() => setMode('register')}>
                  Criar conta
                </button>
              </>
            ) : (
              <>
                Já tem conta?
                <button type="button" onClick={() => setMode('login')}>
                  Entrar
                </button>
              </>
            )}
          </div>
        )}
      </div>
    </div>
  );
}
