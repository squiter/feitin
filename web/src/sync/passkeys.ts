import { api } from './api';
import type { User } from '../domain/types';

export function isPasskeySupported(): boolean {
  return (
    typeof window !== 'undefined' &&
    typeof window.PublicKeyCredential !== 'undefined' &&
    typeof navigator.credentials?.create === 'function' &&
    typeof navigator.credentials?.get === 'function'
  );
}

function base64urlToBytes(input: string): Uint8Array<ArrayBuffer> {
  const pad = '='.repeat((4 - (input.length % 4)) % 4);
  const b64 = (input + pad).replace(/-/g, '+').replace(/_/g, '/');
  const raw = atob(b64);
  const buf = new ArrayBuffer(raw.length);
  const out = new Uint8Array(buf);
  for (let i = 0; i < raw.length; i++) {
    out[i] = raw.charCodeAt(i);
  }
  return out;
}

function bytesToBase64url(buf: ArrayBuffer): string {
  const bytes = new Uint8Array(buf);
  let bin = '';
  for (let i = 0; i < bytes.length; i++) {
    bin += String.fromCharCode(bytes[i]);
  }
  return btoa(bin).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');
}

interface RawCreationOptions {
  publicKey: {
    challenge: string;
    rp: PublicKeyCredentialRpEntity;
    user: { id: string; name: string; displayName: string };
    pubKeyCredParams: PublicKeyCredentialParameters[];
    timeout?: number;
    excludeCredentials?: Array<{ type: PublicKeyCredentialType; id: string; transports?: AuthenticatorTransport[] }>;
    authenticatorSelection?: AuthenticatorSelectionCriteria;
    attestation?: AttestationConveyancePreference;
  };
}

interface RawRequestOptions {
  publicKey: {
    challenge: string;
    timeout?: number;
    rpId?: string;
    allowCredentials?: Array<{ type: PublicKeyCredentialType; id: string; transports?: AuthenticatorTransport[] }>;
    userVerification?: UserVerificationRequirement;
  };
}

export async function registerPasskey(name: string) {
  const begin = await api.beginPasskeyRegister();
  const raw = begin.options as RawCreationOptions;
  const publicKey: PublicKeyCredentialCreationOptions = {
    ...raw.publicKey,
    challenge: base64urlToBytes(raw.publicKey.challenge),
    user: {
      ...raw.publicKey.user,
      id: base64urlToBytes(raw.publicKey.user.id),
    },
    excludeCredentials: raw.publicKey.excludeCredentials?.map((c) => ({
      ...c,
      id: base64urlToBytes(c.id),
    })),
  };

  const cred = (await navigator.credentials.create({ publicKey })) as PublicKeyCredential | null;
  if (!cred) {
    throw new Error('Registro de passkey cancelado.');
  }
  const resp = cred.response as AuthenticatorAttestationResponse;
  return api.finishPasskeyRegister({
    challenge_id: begin.challenge_id,
    name,
    credential: {
      id: cred.id,
      rawId: bytesToBase64url(cred.rawId),
      type: cred.type,
      response: {
        attestationObject: bytesToBase64url(resp.attestationObject),
        clientDataJSON: bytesToBase64url(resp.clientDataJSON),
      },
    },
  });
}

export async function loginWithPasskey(): Promise<User> {
  const begin = await api.beginPasskeyLogin();
  const raw = begin.options as RawRequestOptions;
  const publicKey: PublicKeyCredentialRequestOptions = {
    ...raw.publicKey,
    challenge: base64urlToBytes(raw.publicKey.challenge),
    allowCredentials: raw.publicKey.allowCredentials?.map((c) => ({
      ...c,
      id: base64urlToBytes(c.id),
    })),
  };

  const cred = (await navigator.credentials.get({ publicKey })) as PublicKeyCredential | null;
  if (!cred) {
    throw new Error('Login com passkey cancelado.');
  }
  const resp = cred.response as AuthenticatorAssertionResponse;
  const res = await api.finishPasskeyLogin({
    challenge_id: begin.challenge_id,
    credential: {
      id: cred.id,
      rawId: bytesToBase64url(cred.rawId),
      type: cred.type,
      response: {
        authenticatorData: bytesToBase64url(resp.authenticatorData),
        clientDataJSON: bytesToBase64url(resp.clientDataJSON),
        signature: bytesToBase64url(resp.signature),
        userHandle: resp.userHandle ? bytesToBase64url(resp.userHandle) : null,
      },
    },
  });
  return res.user;
}
