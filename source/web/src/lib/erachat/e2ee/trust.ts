// COPIED from EraChat (web/src/lib) by web/scripts/share-core.ts. Change it there, not here.
import { defaultKeyPackageEqualityConfig, defaultKeyRetentionConfig, defaultLifetimeConfig, defaultPaddingConfig, type AuthenticationService, type ClientConfig } from 'ts-mls';

// ts-mls's default AuthenticationService accepts ANY credential. With it, a malicious server could hand out
// key packages under someone else's identity and sit in the middle. This service refuses that.
//
// Credential identity = "<userId>:<deviceId>" (both UUIDs; set at device registration). Keys are pinned on
// first sight (TOFU). A different key for the same identity is always refused. A new device of a user we already know is
// 'replaced': that is what moving to another browser looks like, and also what a server slipping in its own device looks
// like, so it counts only after the user accepted it (safety number, docs/E2EE.md). TOFU alone does not stop an attacker present at FIRST contact; the safety
// number comparison does.
const IDENTITY = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}:[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/;
const hex = (b: Uint8Array) => Array.from(b, (x) => x.toString(16).padStart(2, '0')).join('');

export type PinState = 'new' | 'same' | 'changed' | 'replaced';

export class PinStore {
  constructor(private pins: Map<string, string> = new Map()) {}
  check(identity: string, sigKey: Uint8Array): PinState {
    const p = this.pins.get(identity);
    if (p !== undefined) return p === hex(sigKey) ? 'same' : 'changed';
    return this.of(identity).length ? 'replaced' : 'new';
  }
  /** Pinned identities of the user this identity belongs to. */
  private of(identity: string) { const user = identity.split(':')[0] + ':'; return [...this.pins.keys()].filter((k) => k.startsWith(user)); }
  pin(identity: string, sigKey: Uint8Array) { this.pinHex(identity, hex(sigKey)); }
  pinHex(identity: string, key: string) { this.pins.set(identity, key); }
  /** The user accepted this key: it replaces every earlier device of the same user. */
  accept(identity: string, sigKey: Uint8Array) { this.drop(identity); this.pin(identity, sigKey); }
  drop(identity: string) { for (const k of this.of(identity)) this.pins.delete(k); }
  toJSON(): [string, string][] { return [...this.pins]; }
  static fromJSON(a: [string, string][]) { return new PinStore(new Map(a)); }
}

/** replacedOk: this user may turn up with a new device. The caller must then ask the user before relying on it. */
export function authService(pins: PinStore, onNew?: (identity: string) => void, replacedOk?: string): AuthenticationService {
  return {
    async validateCredential(cred, sigKey) {
      if (cred.credentialType !== 'basic') return false;
      const identity = new TextDecoder().decode(cred.identity);
      if (!IDENTITY.test(identity)) return false;
      const s = pins.check(identity, sigKey);
      if (s === 'changed') return false;
      if (s === 'replaced') return replacedOk !== undefined && identity.startsWith(replacedOk + ':');
      if (s === 'new') { pins.pin(identity, sigKey); onNew?.(identity); }
      return true;
    },
  };
}

export function clientConfig(pins: PinStore, onNew?: (identity: string) => void, replacedOk?: string): ClientConfig {
  return {
    // Messages that expired while this device was away leave a gap in the ratchet; past the limit (200 by default) nothing after it can be read.
    // shortcut: 10,000 from one sender (about a second of work), more if a chat ever loses that many between two visits.
    keyRetentionConfig: { ...defaultKeyRetentionConfig, maximumForwardRatchetSteps: 10_000 },
    lifetimeConfig: defaultLifetimeConfig,
    keyPackageEqualityConfig: defaultKeyPackageEqualityConfig,
    paddingConfig: defaultPaddingConfig,
    authService: authService(pins, onNew, replacedOk),
  };
}
