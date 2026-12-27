// COPIED from EraChat (web/src/lib) by web/scripts/share-core.ts. Change it there, not here.
// End-to-end encryption for 1-1 chats on MLS (ts-mls). Stages E1 and E3 of docs/E2EE.md: one device per user.
// The server only relays public key packages, Welcome messages and ciphertext; every secret stays in SecureKV.
import {
  createApplicationMessage, createCommit, createGroup, decodeGroupState, decodeMlsMessage, defaultCapabilities,
  defaultLifetime, emptyPskIndex, encodeGroupState, encodeMlsMessage, generateKeyPackageWithKey, getCiphersuiteFromName,
  getCiphersuiteImpl, joinGroup, processPrivateMessage, zeroOutUint8Array, type CiphersuiteImpl, type ClientState,
  type KeyPackage, type PrivateKeyPackage,
} from 'ts-mls';
import { serverNow } from '../api';
import { PinStore, clientConfig } from './trust';
import { withLock, type SecureKV } from './storage';
import { safetyNumber } from './safety';
import { importRecoveryKey, openArchive, openLegacy, sealArchive, type Pins, type Saved } from './backup';

export const SUITE = 'MLS_128_DHKEMX25519_AES128GCM_SHA256_Ed25519';
const enc = new TextEncoder(), dec = new TextDecoder();

export function b64(b: Uint8Array): string { let s = ''; for (let i = 0; i < b.length; i += 0x8000) s += String.fromCharCode(...b.subarray(i, i + 0x8000)); return btoa(s); }
export const unb64 = (s: string) => Uint8Array.from(atob(s), (c) => c.charCodeAt(0));

export type Api = <T>(method: string, path: string, body?: unknown) => Promise<T>;
interface StoredKP { pub: string; priv: { init: string; hpke: string; sig: string } }
interface Device { deviceId: string; sigPriv: string; sigPub: string }
/** A group of a newer session, not in use yet. n: session number; after: the last message seq of the session before it. */
interface Pending { n: number; after: number; state: string }
/** The archive last stored on the server: its version there, when it was made, how many messages it held. */
export interface BackupInfo { version: number; at: number; n: number }

export class E2EEError extends Error {
  constructor(public code: 'not_enabled' | 'device_exists' | 'peer_not_ready' | 'key_changed' | 'bad_peer' | 'already_started' | 'no_state' | 'decrypt', message: string) { super(message); }
}

export class E2EE {
  private impl!: CiphersuiteImpl;
  private pins = new PinStore();
  private locks = new Map<string, Promise<unknown>>();
  device: Device | null = null;
  /** Another browser took over as this account's device: this one can only show the history it has. */
  revoked = false;
  /** 'strict' = nothing leaves this browser; 'loose' = the history (never keys) may be archived. Old devices count as loose. */
  mode: 'strict' | 'loose' = 'loose';

  constructor(private api: Api, private kv: SecureKV, private userId: string, private peerOf: (convId: string) => string | undefined) {}

  async init() {
    this.impl = await getCiphersuiteImpl(getCiphersuiteFromName(SUITE));
    this.pins = await this.loadPins();
    await this.loadDevice();
  }

  // Pins, device and mode are shared with the other tabs of this browser: what is in memory may be outdated.
  private async loadPins() { return PinStore.fromJSON((await this.kv.getJSON<[string, string][]>('pins')) ?? []); }
  private updatePins<T>(f: (pins: PinStore) => T): Promise<T> {
    return this.exclusive('pins', async () => {
      const pins = await this.loadPins(), r = f(pins);
      await this.kv.putJSON('pins', pins.toJSON());
      this.pins = pins;
      return r;
    });
  }
  private async loadDevice() {
    const d = (await this.kv.getJSON<Device>('device')) ?? null;
    if (d?.deviceId !== this.device?.deviceId) { this.device = d; this.revoked = false; }
    this.mode = (await this.kv.getJSON<'strict' | 'loose'>('mode')) ?? 'loose';
  }

  private cfg() { return clientConfig(PinStore.fromJSON(this.pins.toJSON())); }
  /** For looking into a group before trusting it: pins nothing, and lets the peer turn up with a new device. */
  private probe(peerUser: string) { return clientConfig(PinStore.fromJSON(this.pins.toJSON()), undefined, peerUser); }
  private identity(deviceId = this.device!.deviceId) { return `${this.userId}:${deviceId}`; }

  /** Serialises work per conversation, in all tabs: MLS state must advance strictly one message at a time, or two messages
   *  get the same key. Everything read inside comes from the store, never from memory. */
  private exclusive<T>(convId: string, f: () => Promise<T>): Promise<T> {
    const run = (this.locks.get(convId) ?? Promise.resolve()).then(() => withLock(`${this.userId}/${convId}`, f));
    this.locks.set(convId, run.catch(() => {}));
    return run;
  }

  private async makeKP(deviceId: string, sig: { signKey: Uint8Array; publicKey: Uint8Array }) {
    const credential = { credentialType: 'basic' as const, identity: enc.encode(this.identity(deviceId)) };
    return generateKeyPackageWithKey(credential, defaultCapabilities(), defaultLifetime, [], sig, this.impl);
  }
  private wire(kp: KeyPackage) { return encodeMlsMessage({ keyPackage: kp, wireformat: 'mls_key_package', version: 'mls10' }); }
  private unwireKP(b: Uint8Array): KeyPackage {
    const m = decodeMlsMessage(b, 0)?.[0];
    if (!m || m.wireformat !== 'mls_key_package') throw new E2EEError('bad_peer', 'bukan key package');
    return m.keyPackage;
  }

  /** Creates this browser's device identity and uploads PUBLIC key packages. Secrets are saved locally FIRST.
   *  replace revokes the account's device in another browser; that one is never copied, this is always a new identity. */
  enable(mode: 'strict' | 'loose' = 'strict', count = 20, replace = false) { return this.exclusive('device', () => this.enableLocked(mode, count, replace)); }

  private async enableLocked(mode: 'strict' | 'loose', count: number, replace: boolean) {
    await this.loadDevice(); // another tab may have done it already
    if (this.device && !this.revoked) return;
    await this.discardLocal();
    this.device = null;
    await this.updatePins((p) => p.drop(this.identity(''))); // our own earlier device: we know that it changed
    const deviceId = crypto.randomUUID();
    const sig = await this.impl.signature.keygen();
    const dev: Device = { deviceId, sigPriv: b64(sig.signKey), sigPub: b64(sig.publicKey) };
    const pubs: string[] = [];
    for (let i = 0; i < count; i++) {
      const kp = await this.makeKP(deviceId, sig);
      const wire = this.wire(kp.publicPackage);
      pubs.push(b64(wire));
      await this.kv.putJSON(`kp/${i}`, { pub: b64(wire), priv: { init: b64(kp.privatePackage.initPrivateKey), hpke: b64(kp.privatePackage.hpkePrivateKey), sig: b64(kp.privatePackage.signaturePrivateKey) } } satisfies StoredKP);
    }
    await this.kv.putJSON('device', dev);
    await this.kv.putJSON('mode', mode);
    await this.kv.putJSON('kpnext', count);
    try { await this.api('POST', '/e2ee/device', { device_id: deviceId, key_packages: pubs, ...(replace && { replace }) }); }
    catch (e: any) {
      await this.discardLocal();
      if (e?.status === 409) throw new E2EEError('device_exists', 'Enkripsi sudah aktif di perangkat lain, dan hanya bisa aktif di satu perangkat.');
      throw e;
    }
    this.device = dev;
    this.revoked = false;
    this.mode = mode;
    if (mode === 'strict') await this.disableBackup();
  }

  /** The other mode for this device and all its encrypted chats. Keys, groups and history stay as they are. */
  setMode(mode: 'strict' | 'loose') {
    return this.exclusive('device', async () => {
      await this.loadDevice(); // another tab may have replaced or wiped it
      if (!this.device || this.revoked) throw new E2EEError('not_enabled', 'Aktifkan enkripsi di perangkat ini dulu.');
      if (mode === 'strict') await this.disableBackup();
      await this.kv.putJSON('mode', mode);
      this.mode = mode;
    });
  }

  /** Each new conversation and each Welcome consumes one key package: keep the server's supply from running dry
   *  (an empty supply makes this device unreachable for new chats). */
  topUp(min = 5, add = 20) { return this.exclusive('device', () => this.topUpLocked(min, add)); }

  private async topUpLocked(min: number, add: number) {
    await this.loadDevice();
    const dev = this.device;
    if (!dev) return;
    const { device_id, free } = await this.api<{ device_id: string; free: number }>('GET', '/e2ee/key-packages/count')
      .catch((e: any) => { if (e?.status === 404) return { device_id: '', free: 0 }; throw e; });
    if (this.device !== dev) return; // wiped while we asked
    this.revoked = device_id !== dev.deviceId;
    if (this.revoked || free >= min) return;
    const sig = { signKey: unb64(this.device.sigPriv), publicKey: unb64(this.device.sigPub) };
    const next = (await this.kv.getJSON<number>('kpnext')) ?? 0;
    const n = Math.min(add, 100 - free), pubs: string[] = [];
    for (let i = 0; i < n; i++) {
      const kp = await this.makeKP(this.device.deviceId, sig);
      const wire = b64(this.wire(kp.publicPackage));
      pubs.push(wire);
      await this.kv.putJSON(`kp/${next + i}`, { pub: wire, priv: { init: b64(kp.privatePackage.initPrivateKey), hpke: b64(kp.privatePackage.hpkePrivateKey), sig: b64(kp.privatePackage.signaturePrivateKey) } } satisfies StoredKP);
    }
    await this.kv.putJSON('kpnext', next + n);
    try { await this.api('POST', '/e2ee/key-packages', { device_id: this.device.deviceId, key_packages: pubs }); }
    catch (e) { for (let i = 0; i < n; i++) await this.kv.del(`kp/${next + i}`); throw e; } // never keep private halves the server does not know
  }

  private async discardLocal() { for (const k of await this.kv.keys('kp/')) await this.kv.del(k); await this.kv.del('device'); await this.kv.del('mode'); await this.kv.del('kpnext'); }

  private async loadState(convId: string): Promise<ClientState | null> {
    const b = await this.kv.get(`grp/${convId}`);
    return b ? this.decode(b) : null;
  }
  private decode(b: Uint8Array): ClientState { return { ...decodeGroupState(b, 0)![0], clientConfig: this.cfg() }; }
  private saveState(convId: string, s: ClientState) { return this.kv.put(`grp/${convId}`, encodeGroupState(s)); }
  async isReady(convId: string) { return (await this.kv.get(`grp/${convId}`)) !== undefined; }

  /** Conversations that are encrypted, with the last seq from before that (null: not known). Encryption never goes back, so what is
   *  noted here outlives the group, a deleted chat and whatever the server says later: no plaintext is sent there any more. */
  async encryptedConvs() { return (await this.kv.getJSON<Record<string, number | null>>('enc')) ?? {}; }
  async noteEncrypted(convs: Record<string, number | null>) {
    const isNew = (known: Record<string, number | null>) => Object.keys(convs).filter((id) => known[id] === undefined || (known[id] === null && convs[id] !== null));
    if (!isNew(await this.encryptedConvs()).length) return;
    await this.exclusive('enc', async () => {
      const known = await this.encryptedConvs();
      for (const id of isNew(known)) known[id] = convs[id];
      await this.kv.putJSON('enc', known);
    });
  }

  /** The session of the group in use here; the server refuses messages for any other than the current one. */
  async session(convId: string) { return (await this.sessionInfo(convId)).n; }
  private async sessionInfo(convId: string): Promise<{ n: number; after: number }> {
    return (await this.kv.getJSON<{ n: number; after: number }>(`ses/${convId}`)) ?? { n: (await this.isReady(convId)) ? 1 : 0, after: 0 }; // from before resets existed
  }

  /** A newer group waiting to be used. trusted = false: the peer's key is not the one we know, ask the user. */
  async pending(convId: string): Promise<{ after: number; trusted: boolean } | null> {
    const p = await this.kv.getJSON<Pending>(`new/${convId}`);
    if (!p) return null;
    this.pins = await this.loadPins();
    const peer = this.peerLeaf(this.decode(unb64(p.state)));
    return { after: p.after, trusted: this.pins.check(peer.identity, peer.sigKey) === 'same' };
  }

  /** Puts a new group aside, or into use when it is the first one and the peer's key is no surprise. Otherwise the caller first
   *  reads what is left of the old session, then calls promote() or accept(). */
  private async settle(convId: string, state: ClientState, n: number, after: number) {
    await this.noteEncrypted({ [convId]: after });
    const peer = this.peerLeaf(state);
    await this.updatePins((p) => { if (p.check(peer.identity, peer.sigKey) === 'new') p.pin(peer.identity, peer.sigKey); });
    await this.exclusive(convId, () => this.kv.putJSON(`new/${convId}`, { n, after, state: b64(encodeGroupState(state)) } satisfies Pending));
    if (!(await this.isReady(convId)) && (await this.pending(convId))?.trusted) await this.promote(convId);
  }

  /** Switches to the waiting group. seen: the safety number the user accepted, needed when the peer's key changed. */
  promote(convId: string, seen?: string) {
    return this.exclusive(convId, async () => {
      const p = await this.kv.getJSON<Pending>(`new/${convId}`);
      if (!p) return;
      const state = this.decode(unb64(p.state)), peer = this.peerLeaf(state);
      const asSeen = !!seen && seen === (await this.safetyNumber(convId));
      await this.updatePins((pins) => {
        const known = pins.check(peer.identity, peer.sigKey);
        if (known !== 'same' && !(known === 'replaced' && asSeen)) throw new E2EEError('key_changed', 'Kunci keamanan lawan bicara berubah. Periksa kode keamanannya dulu.');
        pins.accept(peer.identity, peer.sigKey);
      });
      const cur = await this.cursor(convId);
      // The group goes last, after its waiting copy is gone: a crash in between costs a reset. The other way around the group
      // could be put into use twice, and its second start would reuse the keys of the first.
      await this.kv.del(`grp/${convId}`);
      await this.kv.putJSON(`ses/${convId}`, { n: p.n, after: p.after });
      await this.kv.putJSON(`cur/${convId}`, Math.min(cur, p.after));
      await this.kv.del(`new/${convId}`);
      await this.saveState(convId, state);
    });
  }

  /** We initiate: fetch the peer's key package, verify it, create the group, send the Welcome. session is the conversation's
   *  current one: 0 turns encryption on, anything else resets it. */
  async start(convId: string, session = 0) {
    if (!this.device || this.revoked) throw new E2EEError('not_enabled', 'Aktifkan enkripsi di perangkat ini dulu.');
    const peerUser = this.peerOf(convId);
    if (!peerUser) throw new E2EEError('bad_peer', 'Lawan bicara tidak dikenal.');
    let peer: { device_id: string; key_package: string };
    try { peer = await this.api('GET', `/conversations/${convId}/e2ee/key-package`); }
    catch (e: any) { throw e?.status === 404 ? new E2EEError('peer_not_ready', 'Lawan bicara belum mengaktifkan enkripsi.') : e; }
    const theirs = this.unwireKP(unb64(peer.key_package));
    const cred = theirs.leafNode.credential;
    const expected = `${peerUser}:${peer.device_id}`;
    if (cred.credentialType !== 'basic' || dec.decode(cred.identity) !== expected) throw new E2EEError('bad_peer', 'Identitas pada key package tidak cocok dengan lawan bicara.');
    this.pins = await this.loadPins();
    const cfg = this.probe(peerUser);
    if (!(await cfg.authService.validateCredential(cred, theirs.leafNode.signaturePublicKey))) throw new E2EEError('key_changed', 'Server memberi kunci lain untuk perangkat yang sama. Ini tidak wajar; enkripsi tidak dimulai.');

    const sig = { signKey: unb64(this.device.sigPriv), publicKey: unb64(this.device.sigPub) };
    const mine = await this.makeKP(this.device.deviceId, sig);
    let state = await createGroup(enc.encode(convId), mine.publicPackage, mine.privatePackage, [], this.impl, cfg);
    const r = await createCommit({ state, cipherSuite: this.impl }, { extraProposals: [{ proposalType: 'add', add: { keyPackage: theirs } }], ratchetTreeExtension: true });
    state = r.newState;
    r.consumed.forEach(zeroOutUint8Array);
    const welcome = encodeMlsMessage({ welcome: r.welcome!, wireformat: 'mls_welcome', version: 'mls10' });
    let started: { session: number; after_seq: number };
    try { started = await this.api('POST', `/conversations/${convId}/e2ee/welcome`, { from_device_id: this.device.deviceId, to_device_id: peer.device_id, welcome: b64(welcome), session }); }
    catch (e: any) { throw e?.status === 409 ? new E2EEError('already_started', 'Lawan bicara baru saja memulai enkripsi. Tunggu sebentar.') : e; }
    await this.settle(convId, state, started.session, started.after_seq);
  }

  /** We are the invited side: turn Welcome messages into group state. Returns the conversations now ready. One at a time: a
   *  Welcome joined twice would start its group over and reuse keys. */
  acceptWelcomes(): Promise<string[]> { return this.exclusive('welcomes', () => this.joinWelcomes()); }

  private async joinWelcomes(): Promise<string[]> {
    if (!this.device || this.revoked) return [];
    this.pins = await this.loadPins();
    const { welcomes } = await this.api<{ welcomes: { id: string; conversation_id: string; welcome: string; session: number; after_seq: number }[] }>('GET', '/e2ee/welcomes');
    const ready: string[] = [];
    for (const w of welcomes) {
      const msg = decodeMlsMessage(unb64(w.welcome), 0)?.[0];
      const peerUser = this.peerOf(w.conversation_id);
      if (!msg || msg.wireformat !== 'mls_welcome' || !peerUser) continue; // unknown conversation: leave it until we know it
      const waiting = await this.kv.getJSON<Pending>(`new/${w.conversation_id}`);
      if (w.session <= Math.max(await this.session(w.conversation_id), waiting?.n ?? 0)) continue; // we already have this one or a later one
      for (const k of await this.kv.keys('kp/')) {
        const kp = (await this.kv.getJSON<StoredKP>(k))!;
        const priv: PrivateKeyPackage = { initPrivateKey: unb64(kp.priv.init), hpkePrivateKey: unb64(kp.priv.hpke), signaturePrivateKey: unb64(kp.priv.sig) };
        let state: ClientState;
        try { state = await joinGroup(msg.welcome, this.unwireKP(unb64(kp.pub)), priv, emptyPskIndex, this.impl, undefined, undefined, this.probe(peerUser)); }
        catch { continue; } // not the key package this Welcome was made for (or the sender's key does not match our pin)
        if (!this.groupIsExactly(state, peerUser)) continue; // refuse a group with anyone else in it
        const peer = this.peerLeaf(state);
        if (this.pins.check(peer.identity, peer.sigKey) === 'changed') continue; // the same device cannot get another key
        await this.kv.del(k); // a key package is single use; gone first, so a crash cannot join this group a second time
        await this.settle(w.conversation_id, state, w.session, w.after_seq);
        await this.api('DELETE', `/e2ee/welcomes/${w.id}`);
        if (!(await this.pending(w.conversation_id))) ready.push(w.conversation_id);
        break;
      }
    }
    return ready;
  }

  /** The group must contain exactly us and the conversation's peer: nobody else may be able to read it. */
  private groupIsExactly(state: ClientState, peerUser: string): boolean {
    const ids = this.leaves(state).map((l) => l.identity);
    return ids.length === 2 && ids.includes(this.identity()) && ids.some((i) => i.startsWith(peerUser + ':'));
  }
  private peerLeaf(state: ClientState) { return this.leaves(state).find((l) => !l.identity.startsWith(this.userId + ':'))!; }
  private leaves(state: ClientState) {
    return state.ratchetTree.flatMap((n) => (n && n.nodeType === 'leaf' ? [{ identity: dec.decode((n.leaf.credential as any).identity), sigKey: n.leaf.signaturePublicKey }] : []));
  }

  async encrypt(convId: string, text: string): Promise<string> {
    return this.exclusive(convId, async () => {
      if (this.revoked) throw new E2EEError('not_enabled', 'Enkripsi akun ini sudah pindah ke perangkat lain.');
      if (await this.kv.get(`new/${convId}`)) throw new E2EEError('key_changed', 'Pesan ditahan: enkripsi percakapan ini baru dimulai ulang.');
      const state = await this.loadState(convId);
      if (!state) throw new E2EEError('no_state', 'Sesi enkripsi belum ada di perangkat ini.');
      const r = await createApplicationMessage(state, enc.encode(text), this.impl);
      r.consumed.forEach(zeroOutUint8Array);
      await this.saveState(convId, r.newState);
      return b64(encodeMlsMessage({ privateMessage: r.privateMessage, wireformat: 'mls_private_message', version: 'mls10' }));
    });
  }

  /** Highest message seq this device has processed in order for a conversation (0 = none). Catch-up resumes after it. */
  async cursor(convId: string): Promise<number> { return (await this.kv.getJSON<number>(`cur/${convId}`)) ?? 0; }
  /** session: the one the messages were read in. If another one took over meanwhile they are read again, so the cursor stays. */
  setCursor(convId: string, seq: number, session?: number) {
    return this.exclusive(convId, async () => {
      if (session !== undefined && session !== (await this.session(convId))) return;
      if (seq > (await this.cursor(convId))) await this.kv.putJSON(`cur/${convId}`, seq);
    });
  }

  /** The browser that sent a message cannot decrypt it again (its key was consumed): remember the text. */
  rememberOwn(messageId: string, text: string, m?: { conversation_id: string; sender_id: string; seq: number; created_at: string; expires_at?: string }) {
    return this.save({ id: messageId, text, conv: m?.conversation_id, sender: m?.sender_id, seq: m?.seq, at: m?.created_at, exp: m?.expires_at });
  }
  private async save({ id, ...r }: Saved) {
    if (r.exp) await this.kv.put(`exp/${r.exp}/${id}`, new Uint8Array()); // first, so that no text is left without its end
    await this.kv.putJSON(`plain/${id}`, { r: 1, ...r });
  }
  private async saved(id: string): Promise<Saved | null> {
    const b = await this.kv.get(`plain/${id}`);
    if (!b) return null;
    const s = dec.decode(b);
    try { const { r, ...o } = JSON.parse(s); if (r === 1) return { id, ...o }; } catch { /* raw text from before E1 envelopes */ }
    return { id, text: s }; // from before E3: only the text
  }

  /** Plaintext this device already has, without touching the ratchet (safe out of order: used for previews). */
  async cached(messageId: string): Promise<string | null> { return (await this.saved(messageId))?.text ?? null; }

  /** Drops the local copies of messages past their time and returns their ids. The next backup then replaces the one that still has them. */
  async dropExpired(now = serverNow()): Promise<string[]> {
    const due = (await this.kv.keys('exp/')).map((k) => k.split('/')).filter(([, at]) => Date.parse(at) <= now);
    if (!due.length) return [];
    for (const [, at, id] of due) { await this.kv.del(`plain/${id}`); await this.kv.del(`exp/${at}/${id}`); }
    const info = await this.backupInfo();
    if (info) await this.setBackupInfo({ ...info, n: -1 }); // or as many new messages would hide the change
    return due.map(([, , id]) => id);
  }

  /** Drops the local copy of a message its sender deleted. */
  forgetMessage(messageId: string) { return this.kv.del(`plain/${messageId}`); }

  /** Returns the plaintext, or null when it can never be decrypted on this device (shown as such in the UI). */
  async read(convId: string, m: { id: string; sender_id: string; content: string; seq?: number; created_at?: string; expires_at?: string }): Promise<string | null> {
    // A stored text keeps the sender it was verified with: the server must not relabel it later.
    const stored = async () => { const s = await this.saved(m.id); return s && { text: s.sender && s.sender !== m.sender_id ? null : s.text }; };
    const cached = await stored();
    if (cached) return cached.text;
    return this.exclusive(convId, async () => {
      const again = await stored();
      if (again) return again.text;
      const state = await this.loadState(convId);
      if (!state || (m.seq && m.seq <= (await this.sessionInfo(convId)).after)) return null; // no key, or of a session that is over
      try {
        const wire = decodeMlsMessage(unb64(m.content), 0)?.[0];
        if (!wire || wire.wireformat !== 'mls_private_message') throw new Error('not a private message');
        const r = await processPrivateMessage(state, wire.privateMessage, emptyPskIndex, this.impl);
        if (r.kind === 'newState') throw new Error('not an application message');
        // Only the real sender's ratchet moved: the server must not pass off the peer's message as ours, or ours as theirs.
        const me = state.privatePath.leafIndex * 2; // leaf n is node 2n
        if ((r.newState.secretTree[me] !== state.secretTree[me]) !== (m.sender_id === this.userId)) throw new Error('wrong sender');
        r.consumed.forEach(zeroOutUint8Array);
        const text = dec.decode(r.message);
        await this.save({ id: m.id, text, conv: convId, sender: m.sender_id, seq: m.seq, at: m.created_at, exp: m.expires_at }); // text first: if we crash before the state write the message is still readable
        await this.saveState(convId, r.newState);
        return text;
      } catch {
        return null; // not remembered: a transient failure (e.g. arrival order) must not become permanent
      }
    });
  }

  // --- history archive (docs/E3-DESIGN.md): what was read, never what can read ---
  async backupInfo(): Promise<BackupInfo | null> { return (await this.kv.getJSON<BackupInfo>('bak')) ?? null; }
  setBackupInfo(i: BackupInfo) { return this.kv.putJSON('bak', i); }
  async savedCount() { return (await this.kv.keys('plain/')).length; }

  private async notStrict() { await this.loadDevice(); if (this.mode === 'strict') throw new E2EEError('not_enabled', 'Mode Maksimal: tidak ada yang dicadangkan dari perangkat ini.'); }
  async enableBackup(recoveryKey: Uint8Array) {
    await this.notStrict();
    await this.kv.putKey('backupKey', await importRecoveryKey(recoveryKey));
    await this.setBackupInfo({ version: 0, at: 0, n: -1 });
  }
  async disableBackup() { await this.kv.delKey('backupKey'); await this.kv.del('bak'); }

  async makeArchive(): Promise<{ blob: Uint8Array; at: number; n: number }> {
    await this.notStrict();
    const key = await this.kv.getKey('backupKey'), info = await this.backupInfo();
    if (!key || !info) throw new E2EEError('not_enabled', 'Cadangan belum diaktifkan.');
    await this.dropExpired();
    const messages: Saved[] = [];
    for (const k of await this.kv.keys('plain/')) { const s = await this.saved(k.slice(6)); if (s) messages.push(s); } // may be deleted meanwhile
    const at = Math.max(Date.now(), info.at + 1);
    const pins = (await this.loadPins()).toJSON().filter(([id]) => !id.startsWith(this.userId + ':'));
    return { blob: await sealArchive(key, { at, user: this.userId, pins, messages }), at, n: messages.length };
  }

  /** Adds an archive to the history here and goes on backing up under the same key. Without recoveryKey: the key in use. */
  async restoreArchive(blob: Uint8Array, version: number, recoveryKey?: Uint8Array): Promise<{ at: number; n: number }> {
    const key = recoveryKey ? await importRecoveryKey(recoveryKey) : await this.kv.getKey('backupKey');
    if (!key) throw new E2EEError('not_enabled', 'Cadangan belum diaktifkan.');
    const a = await openArchive(key, blob), info = await this.backupInfo();
    if (a.user !== this.userId) throw new Error('Cadangan ini milik akun lain.');
    if (info && a.at < info.at) throw new Error(`Server memberi cadangan lama (${new Date(a.at).toLocaleString('id-ID')}), padahal perangkat ini mengenal yang lebih baru (${new Date(info.at).toLocaleString('id-ID')}). Pemulihan dibatalkan.`);
    await this.addHistory(a.pins, a.messages);
    await this.loadDevice(); // the mode may have changed in another tab
    if (this.device && this.mode === 'strict') return { at: a.at, n: a.messages.length };
    await this.kv.putKey('backupKey', key);
    await this.setBackupInfo({ version, at: a.at, n: a.messages.length });
    return { at: a.at, n: a.messages.length };
  }

  async importLegacy(file: string, pass: string): Promise<number> {
    const { pins, messages } = await openLegacy(file, pass);
    await this.addHistory(pins, messages);
    return messages.length;
  }

  /** What this browser verified itself wins over what comes from a backup. */
  private async addHistory(pins: Pins, messages: Saved[]) {
    const first: Record<string, number> = {}; // only encrypted messages are archived: nothing after them was plaintext
    for (const m of messages) {
      if (!(m.exp && Date.parse(m.exp) <= serverNow()) && !(await this.kv.get(`plain/${m.id}`))) await this.save(m);
      if (m.conv && m.seq) first[m.conv] = Math.min(first[m.conv] ?? Infinity, m.seq - 1);
    }
    await this.noteEncrypted(first);
    await this.updatePins((mine) => {
      const known = PinStore.fromJSON(mine.toJSON());
      for (const [id, key] of pins) if (!id.startsWith(this.userId + ':') && known.check(id, new Uint8Array()) === 'new') mine.pinHex(id, key);
    });
  }

  /** The conversation was deleted for everyone: its state is useless now, and its messages must not reach the next backup. */
  async forget(convId: string) {
    for (const k of ['grp', 'cur', 'ses', 'new']) await this.kv.del(`${k}/${convId}`);
    for (const k of await this.kv.keys('plain/')) if ((await this.saved(k.slice(6)))?.conv === convId) await this.kv.del(k);
  }

  /** Deletes every key and message record of this device (after the server-side device was revoked). */
  async wipe() { await this.kv.wipe(); this.device = null; }

  /** Both sides show this; if the numbers differ, someone sits in the middle. Of the waiting group, if there is one. */
  async safetyNumber(convId: string): Promise<string | null> {
    const p = await this.kv.getJSON<Pending>(`new/${convId}`);
    const state = p ? this.decode(unb64(p.state)) : await this.loadState(convId);
    const peerUser = this.peerOf(convId);
    if (!state || !peerUser || !this.device) return null;
    const ls = this.leaves(state);
    const me = ls.find((l) => l.identity === this.identity()), them = ls.find((l) => l.identity.startsWith(peerUser + ':'));
    if (!me || !them) return null;
    return safetyNumber({ userId: this.userId, sigKey: me.sigKey }, { userId: peerUser, sigKey: them.sigKey });
  }
}
