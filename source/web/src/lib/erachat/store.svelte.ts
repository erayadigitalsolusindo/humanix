// COPIED from EraChat (web/src/lib) by web/scripts/share-core.ts. Change it there, not here.
import { ApiError, api, clearTokens, getBackup, hasStoredSession, putBackup, refresh, serverNow, setOnSignedOut, setTokens, swapAccount, unpark } from './api';
import { plainText } from './markdown';
import { tags } from './mention';
import { bots, box, findMate, isCompany, isMate, type BotLink } from './bots.svelte';
import { notice, notify } from './notify.svelte';
import { dayRange } from './calendar';
import { shrink } from './crop';
import { lastSeq, mergeMessages, summary, unreadOf, type UnreadState } from './messages';
import { hasMain, type ChannelType, type Place } from './channels';
import type { Access } from './access';
import type { Conversation, Invite, LogCall, Member, Message, Mode, Preview, Profile, SharedKind, TrashItem, User, UserRef, Rights } from './types';
import { mediaEnvelope, parseEnvelope, textEnvelope, type Envelope } from './e2ee/files';
import { MAX_ARCHIVE, parseRecoveryKey } from './e2ee/backup';
import type { BackupInfo, E2EE, E2EEError } from './e2ee/manager';
import { uploadEncrypted } from './e2ee/upload';
import { uploadFile } from './media';
import { profiles } from './profiles.svelte';
import { claimPush, disablePush, notifyLocal } from './push';
import { ding } from './ringtone';
import { Calls } from './calls.svelte';
import { GroupCall } from './groupcall.svelte';
import { voice } from './voice.svelte';
import { Socket, type WsEvent } from './ws';

const HOUR = 3600e3, DAY = 24 * HOUR;
/** Shown instead of plaintext that turns up in an encrypted conversation. */
const REFUSED = { type: 'refused', content: '⚠️ Ditolak: pesan ini tidak terenkripsi' };

/** Pictures of a profile or community page: a new one, null to remove it, undefined to leave it. */
const upload = (...files: (File | null | undefined)[]) => Promise.all(files.map(async (f) => (f ? uploadFile(f) : f === null ? '' : undefined)));

class Chat {
  user = $state<User | null>(null);
  booting = $state(true);
  online = $state(false);
  status = $state<Mode>('online'); // what I chose; follows the server, so it is the same on all my devices
  convs = $state<Conversation[]>([]);
  trash = $state<TrashItem[]>([]); // what I may restore
  msgs = $state<Record<string, Message[]>>({});
  active = $state('');
  lobby = $state(''); // the community whose home page fills the chat area; no conversation is active then
  exploring = $state(false); // the page with all public communities fills the chat area; then neither active nor lobby is set
  invited = $state(''); // the community whose link was opened
  aliases = $state<Record<string, string>>({}); // user id -> the private name I gave them; never put it in anything that is sent
  members = $state<Record<string, Member[]>>({}); // group id -> members
  profile = $state<{ id: string; x: number; y: number } | null>(null); // whose card is open, and where
  editing = $state(false); // my own profile
  shown = true; // false while the page around the chat hides it, or works on something else (the panel in HR)
  managing = $state(false); // the panel to manage a group's members is open
  pins = $state<Record<string, Message[]>>({}); // conversation id -> pinned messages, once its pin list was opened
  callLog = $state<Record<string, LogCall[]>>({}); // conversation id -> its finished calls, newest first
  typing = $state<Record<string, number>>({}); // conversation id -> expiry (ms epoch)
  popups = $state<{ key: string; convId: string; title: string; body: string; at: string; tagged: boolean; who?: string; face?: string; bot?: BotLink }[]>([]); // in-app notices, newest last; who, face: the sender's name and id, unless hidden
  connId = '';
  /** Loose and strict mode. Unreviewed cryptography, labelled so in the UI; a build with VITE_E2EE=0 leaves it out. */
  readonly e2eeAvailable = import.meta.env.VITE_E2EE !== '0';
  e2ee = $state<E2EE | null>(null);
  e2eeEnabled = $state(false); // this browser has a registered E2EE device
  e2eeRevoked = $state(false); // ... which another browser has replaced
  e2eeMode = $state<'strict' | 'loose'>('loose'); // this browser's, for all its encrypted chats
  e2eeTaken = $state(false); // enabling failed because another browser is the account's device
  e2eeReady = $state<Record<string, boolean>>({}); // conversations this device can read/write encrypted
  e2eeChanged = $state<Record<string, boolean>>({}); // the peer's key changed: nothing is sent until the user accepts it
  backup = $state<BackupInfo | null>(null); // null = backup is off
  backupError = $state('');
  plain = $state<Record<string, string | null>>({}); // message id -> decrypted text (null = unreadable here)
  e2eeError = $state('');
  private clock = $state(serverNow()); // moves every few seconds, see dropExpired
  private expiry: ReturnType<typeof setInterval> | undefined;
  private socket: Socket | null = null;
  private unreads: Record<string, UnreadState> = {};
  calls = new Calls({
    send: (t, d) => this.socket?.send(t, d),
    getMedia: (video) => navigator.mediaDevices.getUserMedia({ audio: true, video }),
    getScreen: async () => (await navigator.mediaDevices.getDisplayMedia({ video: true })).getVideoTracks()[0],
    cameras: async () => (await navigator.mediaDevices.enumerateDevices()).filter((d) => d.kind === 'videoinput'),
    getVideoTrack: async (deviceId) => (await navigator.mediaDevices.getUserMedia({ video: { deviceId: { exact: deviceId } } })).getVideoTracks()[0],
    createPC: (iceServers) => new RTCPeerConnection({ iceServers }),
    iceServers: () => api<{ ice_servers: RTCIceServer[] }>('GET', '/calls/ice-servers').then((r) => r.ice_servers),
    connId: () => this.connId,
    name: (id) => this.nick(id, this.convs.find((c) => c.peer?.id === id)?.peer?.display_name ?? 'Seseorang'),
  });
  groupCall = new GroupCall(() => this.user?.id ?? '', (id, name) => this.nick(id, name), (c, id) => this.members[c?.parent_id ?? c?.id ?? '']?.find((m) => m.user_id === id)?.role ?? '', () => this.calls.busy);

  /** Whether others see me online. */
  get shownOnline() { return this.online && this.status !== 'invisible'; }
  setStatus(status: Mode) { if (status !== this.status) this.socket?.send('presence.set', { status }); }

  toggleMute() { voice.toggleMute(); this.applyVoice(); }
  toggleDeafen() { voice.toggleDeafen(); this.applyVoice(); }
  private applyVoice() { this.calls.applyVoice(); void this.groupCall.applyVoice(); }

  get unread() { return this.convs.reduce((n, c) => n + (this.archived(c) || !this.reachable(c) ? 0 : c.unread), 0); }
  /** In the panel of an outside app only the communities of my companies and the private chats with coworkers can be opened, and only they are counted and give a notice. */
  reachable(c?: Conversation) { return !box.only || isCompany(c?.parent_id ?? c?.id) || (c?.type === 'direct' && !c.parent_id && isMate(c.peer?.id)); }

  nick(userId: string, name: string) { return this.aliases[userId] || name; }
  parentOf(c: Conversation) { return c.parent_id ? this.convs.find((x) => x.id === c.parent_id) : undefined; }
  /** The channel a thread belongs to. */
  channelOf(c: Conversation) { return c.channel_id ? this.convs.find((x) => x.id === c.channel_id) : undefined; }
  /** The threads and channels of a conversation, or the threads of a channel. */
  threadsOf(id: string) { return this.convs.filter((c) => c.parent_id === id || c.channel_id === id); }
  /** Archived itself, or in an archived channel or conversation: silent, and left out of the unread totals. */
  archived(c: Conversation) { return !!(c.archived_at || this.channelOf(c)?.archived_at || this.parentOf(c)?.archived_at); }
  /** Muted itself, or a thread of a muted channel or chat: silent, but still counted. The other channels of a community have their own. */
  muted(c: Conversation) { return !!(c.muted || (!c.is_channel && (c.channel_id ? this.channelOf(c) : this.parentOf(c))?.muted)); }
  convName(c: Conversation) { return (c.type === 'group' || c.parent_id ? c.title : c.peer && this.nick(c.peer.id, c.peer.display_name || c.peer.username)) ?? '…'; }

  constructor() { setOnSignedOut(() => this.reset()); }

  async boot() {
    if (hasStoredSession() && (await refresh())) await this.start();
    this.booting = false;
  }

  async authenticate(path: 'login' | 'register' | 'password/first', body: Record<string, string>) {
    const res = await api<{ access_token: string; refresh_token: string }>('POST', `/auth/${path}`, {
      ...body, device_name: navigator.userAgent.slice(0, 60), platform: 'web',
    });
    setTokens(res);
    await this.start();
  }

  async confirmEmail(code: string) { this.user = await api<User>('POST', '/me/email/confirm', { code }); }

  private async start() {
    this.user = await api<User>('GET', '/me');
    profiles.put(this.user);
    unpark(this.user.id);
    void claimPush().catch(() => {}); // best effort: the next start tries again
    if (this.e2eeAvailable) {
      // Loaded on demand: the crypto libraries are large and the feature is off in default builds.
      const [{ E2EE }, { openIdb, SecureKV }] = await Promise.all([import('./e2ee/manager'), import('./e2ee/storage')]);
      const kv = await SecureKV.open(await openIdb(this.user.id));
      this.e2ee = new E2EE(api, kv, this.user.id, (c) => this.convs.find((x) => x.id === c)?.peer?.id);
      await this.e2ee.init();
      this.e2eeEnabled = !!this.e2ee.device; this.e2eeMode = this.e2ee.mode;
      this.backup = await this.e2ee.backupInfo();
    }
    this.socket = new Socket((e) => this.onEvent(e), () => { void this.resync(); this.calls.onSocketReady(); }, (v) => (this.online = v));
    this.socket.connect();
    clearInterval(this.expiry);
    this.expiry = setInterval(() => void this.dropExpired().catch(() => {}), 5000);
    void this.dropExpired().catch(() => {}); // what went past its time while the app was closed
  }

  /** Whether a message has not passed its time (disappearing messages). */
  live(m: { expires_at?: string }) { return !m.expires_at || Date.parse(m.expires_at) > this.clock; }

  /** The server stops giving out expired messages by itself; this takes away what is already here, decrypted copies included. */
  private async dropExpired() {
    this.clock = serverNow();
    for (const all of [this.msgs, this.pins]) for (const [id, list] of Object.entries(all)) {
      for (const m of list) if (m.reply_to && !this.live(m.reply_to)) m.reply_to = undefined;
      if (!list.every((m) => this.live(m))) all[id] = list.filter((m) => this.live(m));
    }
    if (this.convs.some((c) => c.last_message && !this.live(c.last_message))) void this.loadConvs().catch(() => {}); // the unread count changed too
    const gone = (await this.e2ee?.dropExpired()) ?? [];
    for (const id of gone) delete this.plain[id];
    if (gone.length) void this.autoBackup();
  }

  /** wipe=true is "log out and delete encryption data on this device": the device is revoked server-side first,
   *  otherwise peers would keep encrypting to keys that no longer exist anywhere. */
  async logout(wipe = false) {
    await this.groupCall.leave();
    await disablePush(); // while the token still works: stop wake-ups to this browser (R44)
    if (wipe && this.e2ee) {
      if (this.e2ee.device) await api('DELETE', `/e2ee/device?device_id=${this.e2ee.device.deviceId}`).catch(() => {});
      await this.e2ee.wipe();
    }
    await api('POST', '/auth/logout').catch(() => {});
    this.reset();
  }

  /** Puts another account that is signed in in this tab to use; '' = the sign-in screen, to add one. The page starts over, so nothing
   *  of one account is left when the other one shows. */
  async switchAccount(id = '') {
    this.calls.hangup();
    await this.groupCall.leave();
    this.socket?.close();
    try { await swapAccount(this.user, id); }
    catch (e) { this.socket?.connect(); throw e; }
    location.reload();
  }

  /** Forgets everything of the account in use on this page; its session stays on the server. */
  reset() {
    clearInterval(this.expiry);
    void this.groupCall.leave();
    this.groupCall.active = {}; this.groupCall.asked = '';
    this.calls.hangup();
    this.socket?.close();
    this.socket = null;
    clearTokens();
    profiles.clear(); this.profile = null; this.editing = false;
    box.links = null; box.mates = {};
    this.user = null; this.convs = []; this.trash = []; this.aliases = {}; this.msgs = {}; this.members = {}; this.pins = {}; this.callLog = {}; this.unreads = {}; this.active = ''; this.lobby = ''; this.exploring = false; this.invited = ''; this.popups = []; this.managing = false; this.e2ee = null; this.e2eeEnabled = false; this.e2eeRevoked = false; this.e2eeTaken = false; this.e2eeReady = {}; this.e2eeChanged = {}; this.backup = null; this.backupError = ''; this.nextBackup = 0; this.sessions = {}; this.encrypted = {}; this.plain = {}; this.e2eeError = ''; this.online = false; this.status = 'online';
  }

  /** M7: after every (re)connect refetch the list and pull what we missed (after=<last seq>). Loaded chats are refreshed
   *  even without new messages: an edit or delete does not raise the seq. */
  private async resync() {
    void this.groupCall.load();
    void this.loadCalls(this.active);
    void this.loadTrash();
    void bots.load().catch(() => {}); // the bot tab loads it again
    profiles.refresh();
    await Promise.all([this.loadConvs(), this.loadAliases().catch(() => {})]); // without them the real names show
    await Promise.all([...this.convs.filter((c) => c.id in this.msgs).map((c) => this.loadMessages(c.id)), ...Object.keys(this.pins).map((id) => this.loadPins(id)),
      ...Object.keys(this.members).map((id) => this.loadMembers(id).catch(() => {}))]); // who came or went online meanwhile
  }

  private async loadAliases() { this.aliases = (await api<{ aliases: Record<string, string> }>('GET', '/aliases')).aliases; }

  /** What is known of someone from the conversations I share with them. */
  person(id: string): { username?: string; display_name?: string; online?: boolean; status?: Mode } {
    if (id === this.user?.id) return { username: this.user.username, display_name: this.user.display_name, online: this.shownOnline, status: this.status };
    return this.convs.find((c) => c.peer?.id === id)?.peer ?? Object.values(this.members).flat().find((m) => m.user_id === id) ?? {};
  }
  showProfile(id: string, e: MouseEvent) {
    if (box.only && id === this.user?.id) return; // it leads to my profile page
    const b = (e.currentTarget as Element).getBoundingClientRect();
    this.profile = { id, x: b.right + 8, y: b.top };
  }

  async saveProfile(change: Pick<Profile, 'display_name' | 'bio' | 'banner_color' | 'bio_css' | 'links'>, photo?: File | null, banner?: File | null) {
    const [avatar_id, banner_id] = await upload(photo, banner);
    this.user = await api<User>('PATCH', '/me', { ...change, avatar_id, banner_id });
    profiles.put(this.user);
  }

  /** The line beside my photo; empty removes it. */
  async setStatusText(status_text: string) {
    this.user = await api<User>('PATCH', '/me', { status_text });
    profiles.put(this.user);
  }

  /** Which messages give a notice, on all my devices. */
  async setNotifyLevel(notify_level: NonNullable<User['notify_level']>) {
    this.user = await api<User>('PATCH', '/me', { notify_level });
  }

  /** A name only I see; empty restores the real one. */
  async setAlias(userId: string, alias: string) {
    await api('PUT', `/aliases/${userId}`, { alias });
    await Promise.all([this.loadAliases(), this.loadConvs()]); // untitled private groups are named by the server
  }

  async loadConvs() {
    const { conversations } = await api<{ conversations: Conversation[] }>('GET', '/conversations');
    for (const c of conversations) {
      const u = this.unreadState(c.id);
      if (c.last_seq >= u.upTo) { u.count = c.unread; u.upTo = c.last_seq; } // else: an older answer that arrived late
      if (u.read > c.my_last_read_seq) this.socket?.send('receipt.read', { conversation_id: c.id, seq: u.read }); // the server missed it (offline, rate limit)
      u.read = Math.max(u.read, c.my_last_read_seq);
      c.unread = unreadOf(u);
    }
    const e = this.e2ee;
    if (e) {
      // Its store may have been wiped, here or in another tab. The list still shows then; sending asks again (mustEncrypt) and fails.
      const known = await e.noteEncrypted(Object.fromEntries(conversations.filter((c) => c.e2ee).map((c) => [c.id, null])))
        .then(() => e.encryptedConvs()).catch(() => this.encrypted);
      if (this.e2ee !== e) return; // signed out meanwhile
      this.encrypted = known;
      for (const c of conversations) {
        if (c.id in this.encrypted) c.e2ee = true; // whatever the server says
        if (c.last_message && this.refused(c.id, c.last_seq, c.last_message.type)) Object.assign(c.last_message, REFUSED);
      }
    }
    const before = new Map(this.convs.map((c) => [c.id, c.history_seq]));
    this.convs = conversations;
    for (const c of conversations) if (before.has(c.id) && before.get(c.id) !== c.history_seq) this.historyChanged(c.id);
    await this.syncE2ee();
  }

  /** I lost the right to read older messages, or got it back: what is loaded shows too much, or has a gap. */
  private historyChanged(id: string) {
    delete this.pins[id];
    if (!(id in this.msgs)) return;
    this.msgs[id] = this.msgs[id].filter((m) => m.pending || m.failed);
    if (this.active === id) void this.loadMessages(id).catch(() => {});
    else if (!this.msgs[id].length) delete this.msgs[id];
  }

  private encrypted: Record<string, number | null> = {}; // see E2EE.encryptedConvs
  /** Plaintext in a conversation that was encrypted by then: no client sends that, so the server made it up. */
  private refused(convId: string, seq: number, type?: string) {
    const after = this.encrypted[convId];
    return after != null && seq > after && type !== 'e2ee' && type !== 'deleted';
  }
  /** Every message from the server goes through here before it is shown. */
  private checked(m: Message): Message {
    if (this.refused(m.conversation_id, m.seq, m.type)) return { ...m, ...REFUSED, media: undefined, reply_to: undefined, previous_content: undefined };
    return m.type === 'e2ee' ? { ...m, reply_to: undefined } : m; // the real reference is inside the ciphertext
  }
  private async getMessages(id: string, query: string): Promise<Message[]> {
    return (await api<{ messages: Message[] }>('GET', `/conversations/${id}/${query}`)).messages.map((m) => this.checked(m));
  }
  /** Asked right before plaintext leaves: another tab may have turned encryption on, and the server may not have said so. */
  async mustEncrypt(convId: string) {
    const known = (await this.e2ee?.encryptedConvs()) ?? {}, c = this.convs.find((x) => x.id === convId);
    if (!(convId in known || (c?.parent_id && c.parent_id in known))) return false;
    void this.loadConvs().catch(() => {}); // shows it as encrypted
    return true;
  }

  private unreadState(id: string) { return (this.unreads[id] ??= { count: 0, upTo: 0, read: 0, live: new Set() }); }

  private recount(id: string) {
    const c = this.convs.find((x) => x.id === id), u = this.unreadState(id);
    if (c) { c.unread = unreadOf(u); c.my_last_read_seq = Math.max(c.my_last_read_seq, u.read); }
    return c?.unread ?? 0;
  }

  private readUpTo(id: string, seq: number) {
    const u = this.unreadState(id);
    u.read = Math.max(u.read, seq);
    return this.recount(id);
  }

  /** Pick up Welcome messages and mark which encrypted conversations this device can use. */
  private async syncE2ee() {
    const e = this.e2ee;
    if (!e) return;
    await e.topUp().catch(() => {}); // also finds out whether another browser replaced this one
    this.e2eeRevoked = e.revoked; this.e2eeEnabled = !!e.device; this.e2eeMode = e.mode; // another tab may have changed it
    await e.acceptWelcomes().catch(() => []);
    for (const { id, e2ee, e2ee_session } of this.convs) {
      if (!e2ee) continue;
      const was = this.e2eeReady[id];
      let waiting = await e.pending(id);
      if (waiting?.trusted) {
        try { await this.finishSession(id); } catch { continue; } // the next sync tries again; until then the old session stays
        waiting = null;
      }
      this.e2eeChanged[id] = !!waiting && !e.revoked;
      const session = await e.session(id), reset = session !== this.sessions[id]; // here or in another tab
      this.sessions[id] = session;
      const ready = !waiting && !e.revoked && (await e.isReady(id)) && session >= e2ee_session;
      this.e2eeReady[id] = ready;
      if (ready && (!was || reset) && id in this.msgs) { this.retryUnreadable(id); await this.loadMessages(id).catch(() => {}); } // what arrived before we could read it was skipped
    }
    for (const id of Object.keys(this.msgs)) await this.decryptConv(id);
    for (const { last_message: p } of this.convs) { // previews: only what was decrypted before, never out of order
      if (p?.type !== 'e2ee' || p.id in this.plain) continue;
      const text = await e.cached(p.id);
      if (text !== null) this.plain[p.id] = text;
    }
    void this.autoBackup();
  }

  /** Reads what is left of the old session, whose keys go away, then switches to the new one. */
  private async finishSession(id: string, seen?: string) {
    if (await this.e2ee!.isReady(id)) await this.loadEncrypted(id);
    await this.e2ee!.promote(id, seen);
  }

  private sessions: Record<string, number> = {}; // conversation id -> the session its messages were last loaded in
  private retryUnreadable(id: string) { for (const m of this.msgs[id] ?? []) if (this.plain[m.id] === null) delete this.plain[m.id]; }

  /** Decrypts a conversation's encrypted messages strictly in seq order (MLS state advances one message at a time). */
  async decryptConv(id: string) {
    const e = this.e2ee; // it can be gone halfway: signed out
    if (!e || !this.convs.find((c) => c.id === id)?.e2ee) return;
    for (const m of this.msgs[id] ?? []) {
      if (m.type === 'deleted') { await this.forgetPlain(m.id); continue; }
      if (m.type !== 'e2ee' || m.pending || m.id in this.plain) continue;
      const text = await e.read(id, m);
      if (text === null && m.sender_id === this.user?.id) continue; // the tab that sent it may not have stored the text yet
      this.plain[m.id] ??= text; // the live echo of our own message can finish after sendEncrypted stored its text: keep that
    }
  }

  /** What to show for a message: plaintext, decrypted text, or a placeholder. */
  text(m: Message): string {
    if (m.type !== 'e2ee') return m.content;
    if (m.pending || m.failed) return m.content; // our own optimistic copy holds the plaintext
    const p = this.plain[m.id];
    if (p == null) return '🔒 Pesan terenkripsi tidak dapat dibaca di perangkat ini';
    const e = parseEnvelope(p);
    return e.t === 'text' ? e.text : e.caption;
  }

  private async forgetPlain(messageId: string) {
    delete this.plain[messageId];
    await this.e2ee?.forgetMessage(messageId);
  }

  preview(m: Message): Preview {
    return { id: m.id, sender_id: m.sender_id, sender_name: this.nameOf(m.conversation_id, m.sender_id), type: m.type,
      content: m.type === 'e2ee' ? '' : m.content, mime_type: m.media?.mime_type, expires_at: m.expires_at };
  }

  previewText(p: Preview): string {
    if (p.type === 'deleted') return '🚫 Pesan dihapus';
    if (p.type !== 'e2ee') return summary(plainText(p.content), p.mime_type);
    const s = this.plain[p.id];
    if (s == null) return '🔒 Pesan terenkripsi';
    const e = parseEnvelope(s);
    return e.t === 'text' ? plainText(e.text) : summary(plainText(e.caption), e.mime);
  }

  /** The message m answers. Encrypted replies carry only an id, so the quote comes from what this device has loaded. */
  replyOf(m: Message): Preview | null {
    if (m.type !== 'e2ee' || m.reply_to) return m.reply_to ?? null;
    const s = this.plain[m.id];
    const id = s == null ? undefined : parseEnvelope(s).reply_to;
    if (!id) return null;
    const q = this.msgs[m.conversation_id]?.find((x) => x.id === id);
    return q ? this.preview(q) : { id, sender_id: '', sender_name: 'Pesan sebelumnya', content: 'Tidak dimuat di perangkat ini' };
  }

  /** The file attached to a decrypted message, taken from the ENCRYPTED payload (never from server metadata). */
  mediaOf(m: Message): Extract<Envelope, { t: 'media' }> | null {
    if (m.type !== 'e2ee' || m.pending || m.failed) return null;
    const p = this.plain[m.id];
    const e = p == null ? null : parseEnvelope(p);
    // The blob the server attached must be the one the sender named inside the ciphertext.
    return e?.t === 'media' && m.media?.id === e.media_id ? e : null;
  }

  /** Brings back the readable history, nothing else: sending again takes enableE2ee and a new session. Returns what was found. */
  async restoreHistory(from: { recoveryKey: string } | { file: string; pass: string }): Promise<string> {
    this.e2eeError = '';
    const e = this.e2ee!;
    try {
      let found: string;
      if ('file' in from) found = `${await e.importLegacy(from.file, from.pass)} pesan dipulihkan dari berkas lama.`;
      else {
        const key = await parseRecoveryKey(from.recoveryKey);
        const { blob, version } = await getBackup().catch((err) => { throw err instanceof ApiError && err.status === 404 ? new Error('Tidak ada cadangan di server untuk akun ini.') : err; });
        const { at, n } = await e.restoreArchive(blob, version, key);
        found = `${n} pesan dipulihkan. Cadangan ini dibuat pada ${new Date(at).toLocaleString('id-ID')}; pesan sesudahnya tidak ada di dalamnya.`;
      }
      this.backup = await e.backupInfo();
      for (const id of Object.keys(this.msgs)) this.retryUnreadable(id);
      await this.syncE2ee();
      return found;
    } catch (err) {
      this.e2eeError = err instanceof Error ? err.message : 'Gagal memulihkan cadangan';
      return '';
    }
  }

  /** Turns encryption on for a conversation, or starts it over in one that already has it (a new session, never plaintext).
   *  replace: this browser takes over from the one that was the account's device. */
  async enableE2ee(convId: string, mode: 'strict' | 'loose' = 'strict', replace = false) {
    this.e2eeError = ''; this.e2eeTaken = false;
    const was = this.e2eeReady[convId];
    try {
      await this.e2ee!.enable(mode, undefined, replace);
      this.e2eeEnabled = true; this.e2eeRevoked = false; this.e2eeMode = this.e2ee!.mode;
      this.backup = await this.e2ee!.backupInfo();
      if (this.convs.find((c) => c.id === convId)?.e2ee) await this.loadConvs(); // the current session number; and the peer may have been faster, then there is nothing left to start
      if (was || !(this.e2eeReady[convId] || this.e2eeChanged[convId])) {
        await this.e2ee!.start(convId, this.convs.find((c) => c.id === convId)?.e2ee_session);
        await this.loadConvs();
      }
    } catch (e) {
      this.e2eeTaken = (e as E2EEError).code === 'device_exists';
      this.e2eeError = e instanceof Error ? e.message : 'Gagal mengaktifkan enkripsi'; // E2EEError messages are user-facing
    }
  }

  /** The user accepts the peer's new key. seen: the safety number that was on the screen. */
  async acceptKey(convId: string, seen: string) {
    this.e2eeError = '';
    try { await this.finishSession(convId, seen); await this.loadConvs(); }
    catch (e) { this.e2eeError = e instanceof Error ? e.message : 'Gagal menerima kunci baru'; }
  }

  async turnOnBackup(recoveryKey: Uint8Array) {
    await this.e2ee!.enableBackup(recoveryKey);
    this.backup = await this.e2ee!.backupInfo();
    await this.backupNow();
  }

  async turnOffBackup() {
    this.backupError = '';
    try { await api('DELETE', '/e2ee/backup'); await this.e2ee!.disableBackup(); this.backup = null; }
    catch { this.backupError = 'Gagal menghapus cadangan di server. Coba lagi.'; }
  }

  /** To strict: the backup on the server goes first. When that fails the mode stays, so "Maksimal" never hides a backup. */
  async switchMode(mode: 'strict' | 'loose') {
    this.backupError = '';
    if (mode === 'strict') {
      await this.backingUp; // or its upload could land after the delete
      await this.turnOffBackup();
      if (this.backupError) return;
    }
    try { await this.e2ee!.setMode(mode); this.e2eeMode = mode; }
    catch (e) { this.backupError = e instanceof Error ? e.message : 'Gagal mengganti mode'; }
  }

  private backingUp: Promise<void> | null = null;
  backupNow(): Promise<void> { return (this.backingUp ??= this.uploadBackup().finally(() => (this.backingUp = null))); }

  private async uploadBackup() {
    const e = this.e2ee!;
    this.backupError = '';
    const attempt = async () => {
      const { version } = (await e.backupInfo())!, { blob, at, n } = await e.makeArchive();
      if (blob.length > MAX_ARCHIVE) throw new Error('Riwayat terenkripsi melebihi batas cadangan 25 MB. Cadangan terakhir di server tetap ada.');
      await e.setBackupInfo({ version: await putBackup(blob, version), at, n });
    };
    try {
      try { await attempt(); }
      catch (err) {
        if (!(err instanceof ApiError && err.status === 412)) throw err;
        // The server holds another version than we think: an upload whose answer got lost, or one from another browser. Never
        // write over it blindly: take it in first. That fails if it is under another recovery key, or older than ours.
        const got = await getBackup();
        try { await e.restoreArchive(got.blob, got.version); }
        catch (bad) { throw (await e.backupInfo())?.at ? bad : new Error('Di server sudah ada cadangan dengan kunci pemulihan lain, jadi tidak ditimpa. Pulihkan dulu dengan kunci itu, atau hapus cadangannya lalu aktifkan lagi.'); }
        await attempt();
      }
    } catch (err) {
      this.backupError = err instanceof ApiError ? (err.status === 404 ? 'Cadangan di server sudah dihapus. Matikan cadangan, lalu aktifkan lagi.' : 'Gagal mengunggah cadangan. Coba lagi sebentar lagi.')
        : err instanceof Error ? err.message : 'Gagal membuat cadangan';
    }
    if (this.e2ee === e) this.backup = await e.backupInfo();
  }

  private nextBackup = 0;
  /** At most once a day, and only when messages came or went since the last one. shortcut: compares counts, so equally many
   *  new and deleted messages wait for the next change. */
  private async autoBackup() {
    const e = this.e2ee;
    if (!e?.device || e.revoked || Date.now() < this.nextBackup) return;
    this.nextBackup = Date.now() + HOUR; // after a failure too
    const info = await e.backupInfo();
    if (!info) return;
    if (Date.now() - info.at < DAY) { this.nextBackup = info.at + DAY; return; }
    if (info.n !== (await e.savedCount())) await this.backupNow();
  }

  async loadMessages(id: string) {
    if (await this.e2ee?.isReady(id)) return this.loadEncrypted(id); // also a session that is over: its messages stay readable here
    let have = (this.msgs[id] ??= []); // from now on live messages are kept too; have is only what the server listed, for the cursor
    const reopened = have.length > 0;
    // With a cursor the server pages ascending (50 per call): keep pulling until caught up, or messages would be skipped.
    for (;;) {
      const after = lastSeq(have);
      const got = await this.getMessages(id, 'messages?limit=50' + (after ? `&after=${after}` : ''));
      have = mergeMessages(have, got);
      this.msgs[id] = mergeMessages(this.msgs[id] ?? [], got);
      if (!after || got.length < 50) break;
    }
    if (reopened) { // edits and deletes made while we were away. shortcut: only the newest 50, add a change cursor if older ones matter
      const latest = await this.getMessages(id, 'messages?limit=50');
      this.msgs[id] = mergeMessages(this.msgs[id] ?? [], latest);
    }
    await this.decryptConv(id);
    this.ackThrough(id);
  }

  /** Encrypted conversations are processed strictly in order, page by page, from the last message this device
   *  handled: MLS keeps only the last few keys it skipped, so "load the newest 50" would make the messages before them
   *  unreadable for good (BACKLOG R56). The cursor is advanced only after a page was
   *  decrypted, so a network error simply resumes from the same place. */
  private async loadEncrypted(id: string) {
    const e = this.e2ee!;
    let cursor = await e.cursor(id);
    const session = await e.session(id);
    for (;;) {
      const page = await this.getMessages(id, `messages?limit=100&order=asc${cursor ? `&after=${cursor}` : ''}`);
      if (!page.length) break;
      this.msgs[id] = mergeMessages(this.msgs[id] ?? [], page);
      await this.decryptConv(id);
      cursor = page[page.length - 1].seq;
      await e.setCursor(id, cursor, session);
      if (page.length < 100) break;
    }
    // Also show the latest messages that were processed before (their text is cached locally): this is what a reopened chat needs.
    const latest = await this.getMessages(id, 'messages?limit=50');
    this.msgs[id] = mergeMessages(this.msgs[id] ?? [], latest);
    await this.decryptConv(id);
    this.ackThrough(id);
  }

  /** A live encrypted message: process it right away only if it is the next one in order, otherwise catch up first. */
  private async onEncryptedLive(m: Message) {
    const e = this.e2ee!, id = m.conversation_id;
    if (!this.e2eeReady[id]) return;
    if (!(id in this.msgs) || (await e.cursor(id)) + 1 !== m.seq) return this.loadEncrypted(id); // not open yet, or a gap: pull everything in order, including this one
    const session = await e.session(id);
    this.msgs[id] = mergeMessages(this.msgs[id] ?? [], [m]);
    await this.decryptConv(id);
    if (m.sender_id === this.user?.id && !(m.id in this.plain)) setTimeout(() => void this.decryptConv(id), 1000); // sent from another tab
    await e.setCursor(id, m.seq, session);
    this.ackThrough(id);
    void this.autoBackup();
  }

  async open(id: string) {
    const to = this.convs.find((x) => x.id === id);
    if (!this.reachable(to)) return;
    if (to?.type === 'group' && !to.personal && !to.parent_id && !hasMain(to)) return this.openHome(id); // it has no main chat to show
    this.active = id;
    this.lobby = ''; this.exploring = false;
    this.closePopup(id);
    void this.loadCalls(id);
    const c = this.convs.find((x) => x.id === id);
    await Promise.all([this.loadMessages(id), c?.type === 'group' ? this.loadMembers(c.parent_id ?? id) : undefined]);
  }

  /** The home page of a community. */
  async openHome(id: string) {
    if (box.only && !isCompany(id)) return;
    this.active = ''; this.managing = false; this.exploring = false;
    this.lobby = id;
    await this.loadMembers(id).catch(() => {}); // only the number online is missing
  }

  private callSeq = 0; // so a slow answer never replaces a newer one
  /** Best effort: without it the chat only misses its call cards until the next call or reopening. */
  private async loadCalls(id: string) {
    if (!id) return;
    const at = ++this.callSeq;
    const r = await api<{ calls: LogCall[] }>('GET', `/conversations/${id}/calls`).catch(() => null);
    if (r && at === this.callSeq && this.convs.some((c) => c.id === id)) this.callLog[id] = r.calls;
  }

  async shared(id: string, kind: SharedKind, before: number, limit: number) {
    return this.getMessages(id, `shared?kind=${kind}&limit=${limit}${before ? `&before=${before}` : ''}`);
  }

  async loadMembers(id: string) {
    this.members[id] = (await api<{ members: Member[] }>('GET', `/groups/${id}/members`)).members;
  }

  /** The members of a thread are those of its parent. */
  private memberName(convId: string, userId: string) {
    return this.members[this.convs.find((c) => c.id === convId)?.parent_id ?? convId]?.find((m) => m.user_id === userId)?.display_name ?? '';
  }

  /** What to call a group member on screen. */
  senderName(convId: string, userId: string) { return this.nick(userId, this.memberName(convId, userId)); }

  /** Real name of a member, for groups and direct chats: quotes put it into messages. */
  private nameOf(convId: string, userId: string) {
    if (userId === this.user?.id) return this.user.display_name;
    const peer = this.convs.find((c) => c.id === convId)?.peer;
    return peer?.id === userId ? peer.display_name : this.memberName(convId, userId);
  }

  /** A personal group. */
  async createGroup(title: string, memberIds: string[]) {
    const { id } = await api<{ id: string }>('POST', '/groups', { title, member_ids: memberIds, personal: true });
    await this.loadConvs();
    await this.open(id);
  }

  /** false: it was made, but without its description and pictures, and private. */
  async createCommunity({ title, description, is_public }: { title: string; description: string; is_public: boolean }, memberIds: string[], photo?: File | null, banner?: File | null) {
    const [avatar_id, banner_id] = await upload(photo, banner); // first: when this fails there is no half-made community
    const { id } = await api<{ id: string }>('POST', '/groups', { title, member_ids: memberIds });
    const saved = !(description || avatar_id || banner_id || is_public) || (await api('PATCH', `/groups/${id}`, { description, avatar_id, banner_id, is_public }).then(() => true, () => false));
    await this.loadConvs();
    await this.openHome(id);
    return saved;
  }

  async savePage(id: string, change: { title: string; description: string; is_public: boolean }, photo?: File | null, banner?: File | null) {
    const [avatar_id, banner_id] = await upload(photo, banner);
    await api('PATCH', `/groups/${id}`, { ...change, avatar_id, banner_id });
    await this.loadConvs();
  }

  openExplore() { this.active = ''; this.lobby = ''; this.managing = false; this.exploring = true; }
  async explore(q: string, offset: number) { return (await api<{ communities: Invite[] }>('GET', `/communities?q=${encodeURIComponent(q)}&offset=${offset}`)).communities; }

  invite(id: string) { return api<Invite>('GET', `/groups/${id}/invite`); }

  /** Goes into the community, or asks to: the status in the answer says which. */
  async join(id: string) {
    const r = await api<Invite>('POST', `/groups/${id}/join`);
    if (r.status === 'member') { await this.loadConvs(); await this.openHome(id); }
    return r;
  }

  /** Who asked to join; addMember lets them in. */
  async joinRequests(id: string) { return (await api<{ requests: UserRef[] }>('GET', `/groups/${id}/requests`)).requests; }

  async rejectJoin(groupId: string, userId: string) {
    await api('DELETE', `/groups/${groupId}/requests/${userId}`);
    await this.loadConvs();
  }

  /** The folder name of my own list holds exactly these communities, in place of the folder old ('' = none). None: it is gone. */
  async saveFolder(name: string, old: string, ids: string[]) {
    await api('PUT', '/folders', { name, old_name: old, conversation_ids: ids });
    await this.loadConvs();
  }

  async addMember(groupId: string, userId: string) {
    await api('POST', `/groups/${groupId}/members`, { user_id: userId });
    await this.loadMembers(groupId);
  }

  async removeMember(groupId: string, userId: string) {
    await api('DELETE', `/groups/${groupId}/members/${userId}`);
    if (userId === this.user?.id) this.dropConv(groupId); else await this.loadMembers(groupId);
  }

  async setRole(groupId: string, userId: string, role: 'admin' | 'member' | 'owner') {
    await api('PATCH', `/groups/${groupId}/members/${userId}`, { role });
    await Promise.all([this.loadMembers(groupId), this.loadConvs()]);
  }

  async renameGroup(groupId: string, title: string) {
    await api('PATCH', `/groups/${groupId}`, { title });
    await this.loadConvs();
  }

  /** The conversation is no longer ours (left or removed): forget it and its messages. */
  private dropConv(id: string) {
    for (const t of this.threadsOf(id)) this.dropConv(t.id);
    this.convs = this.convs.filter((c) => c.id !== id);
    delete this.msgs[id]; delete this.members[id]; delete this.pins[id]; delete this.callLog[id]; delete this.unreads[id];
    if (this.active === id) { this.active = ''; this.managing = false; }
    if (this.lobby === id) { this.lobby = ''; this.managing = false; }
    this.closePopup(id);
  }

  async pin(id: string, on: boolean) {
    await api(on ? 'PUT' : 'DELETE', `/conversations/${id}/pin`);
    await this.loadConvs();
  }

  async archive(id: string, on: boolean) {
    await api(on ? 'PUT' : 'DELETE', `/conversations/${id}/archive`);
    await this.loadConvs();
  }

  async mute(id: string, on: boolean) {
    await api(on ? 'PUT' : 'DELETE', `/conversations/${id}/mute`);
    await this.loadConvs();
  }

  /** New messages of this conversation vanish for everyone after so many days; 0 = they stay. */
  async setDisappearing(id: string, days: number) {
    await api('PUT', `/conversations/${id}/disappearing`, { days });
    await this.loadConvs();
  }

  async block(userId: string, on: boolean) {
    await api(on ? 'PUT' : 'DELETE', `/blocks/${userId}`);
    await this.loadConvs();
  }

  /** My own background for a conversation; null restores the default. */
  async setWallpaper(id: string, photo: File | null) {
    await api('PUT', `/conversations/${id}/wallpaper`, { media_id: photo ? await uploadFile(await shrink(photo)) : '' });
    await this.loadConvs();
  }

  /** A thread of c: a private chat, a group, or a channel. */
  async createThread(c: Conversation, title: string) {
    const { id } = await api<{ id: string }>('POST', `/conversations/${c.parent_id ?? c.id}/threads`, { title, ...(c.is_channel && { channel_id: c.id }) });
    await this.loadConvs();
    await this.open(id);
  }

  /** Whether I am owner or admin of the group c is, or belongs to. */
  manages(c?: Conversation) { return !!c && ['owner', 'admin'].includes((this.parentOf(c) ?? c).my_role ?? ''); }

  /** What I may do in a conversation. The server refuses the rest too. */
  may(c?: Conversation): Rights { return c?.may ?? { send: true, create_threads: true, attach: true, react: true, pin: true, moderate: false }; }

  async createChannel(groupId: string, title: string, type: ChannelType, categoryId: string) {
    const { id } = await api<{ id: string }>('POST', `/groups/${groupId}/channels`, { title, channel_type: type, category_id: categoryId });
    await this.loadConvs();
    return id;
  }

  /** Whether members have to ask before they enter the room of this channel. */
  async setRoomApproval(groupId: string, id: string, on: boolean) {
    await api('PUT', `/groups/${groupId}/channels/${id}/room-approval`, { on });
    await this.loadConvs();
  }

  /** The settings of a channel (owner and admins). */
  channelAccess(c: Conversation) { return api<Access>('GET', `/groups/${c.parent_id}/channels/${c.id}/access`); }

  /** Replaces them; the threads of the channel follow. */
  async setChannelAccess(groupId: string, id: string, access: Access) {
    await api('PUT', `/groups/${groupId}/channels/${id}/access`, access);
    await this.loadConvs();
  }

  /** Renames a channel or thread of a group, makes a thread a channel, or moves a channel to a category ('' = none) or a place. */
  async updateChannel(c: Conversation, change: { title: string; category_id?: string } | { is_channel: true } | { category_id: string } | Place) {
    await api('PATCH', `/groups/${c.parent_id}/channels/${c.id}`, change);
    await this.loadConvs();
  }

  /** Moves a channel or thread of a group to the trash; if it was open, goes back to its channel, the group or the home page of the community. */
  async deleteChannel(c: Conversation) {
    const open = this.active === c.id;
    await api('DELETE', `/groups/${c.parent_id}/channels/${c.id}`);
    this.dropConv(c.id);
    if (open || !this.active) await this.open(c.channel_id ?? c.parent_id!); // the event about it may have closed it already
  }

  /** Creates a category, or renames it when it has an id. */
  async saveCategory(groupId: string, title: string, id = '') {
    await api(id ? 'PATCH' : 'POST', `/groups/${groupId}/categories${id && `/${id}`}`, { title });
    await this.loadConvs();
  }

  /** Puts a category just before another one ('' = last). */
  async moveCategory(groupId: string, id: string, before: string) {
    await api('PATCH', `/groups/${groupId}/categories/${id}`, { before });
    await this.loadConvs();
  }

  /** Its channels stay, without a category. */
  async deleteCategory(groupId: string, id: string) {
    await api('DELETE', `/groups/${groupId}/categories/${id}`);
    await this.loadConvs();
  }

  async deleteGroup(id: string) {
    await api('DELETE', `/groups/${id}`);
    this.dropConv(id);
  }

  async restore(id: string) {
    await api('POST', `/groups/trash/${id}/restore`);
    await Promise.all([this.loadConvs(), this.loadTrash()]);
  }

  /** Deletes these items of the trash for good, now. */
  async purge(ids: string[]) {
    await api('POST', '/groups/trash/purge', { ids }).finally(() => this.loadTrash());
  }

  /** Best effort: without it only the entry to the trash is missing or stale until the next change. */
  async loadTrash() {
    const r = await api<{ items: TrashItem[] }>('GET', '/groups/trash').catch(() => null);
    if (r && this.user) this.trash = r.items;
  }

  /** scope "me": hide the history from this user only. "all": delete it for both sides (irreversible).
   *  convId omitted = every direct chat. A group can only be cleared for me, and stays in the list. */
  async resetChats(scope: 'me' | 'all', convId = '') {
    const before = this.convs.map((c) => c.id), upTo = this.convs.find((c) => c.id === convId)?.last_seq ?? 0;
    await api('DELETE', convId ? `/conversations/${convId}?scope=${scope}` : `/conversations?scope=${scope}`);
    await this.loadConvs();
    for (const id of before) {
      if (this.convs.some((c) => c.id === id)) {
        if (id !== convId) continue;
        this.msgs[id] = (this.msgs[id] ?? []).filter((m) => m.pending || m.seq > upTo);
        delete this.pins[id]; delete this.callLog[id];
        continue;
      }
      this.dropConv(id);
      if (scope === 'all') void this.e2ee?.forget(id);
    }
  }

  async startChat(userId: string) {
    const { id } = await api<{ id: string }>('POST', '/conversations', { user_id: userId });
    await this.loadConvs();
    await this.open(id);
  }

  /** Sends a private message without leaving the screen I am on. Throws when it did not arrive, and then leaves no failed copy in the chat. */
  async sendTo(userId: string, text: string) {
    const { id } = await api<{ id: string }>('POST', '/conversations', { user_id: userId });
    await this.loadConvs(); // also says whether it is encrypted
    const failed = () => (this.msgs[id] ?? []).filter((m) => m.failed && m.content === text), before = new Set(failed().map((m) => m.id));
    await this.send(id, text);
    const lost = failed().find((m) => !before.has(m.id));
    if (!lost) return;
    this.msgs[id] = this.msgs[id].filter((m) => m.id !== lost.id);
    throw new Error('not sent');
  }

  private sending: Record<string, Promise<void>> = {}; // conversation id -> its last queued send

  /** The server orders messages by arrival, so each one waits until the previous one of its conversation is stored (or failed). */
  private inOrder(convId: string, f: () => Promise<void>): Promise<void> {
    const me = this.user?.id;
    const run = (this.sending[convId] ?? Promise.resolve()).then(() => (this.user?.id === me ? f() : undefined)); // signed out while waiting: drop it
    this.sending[convId] = run.catch(() => {});
    return run;
  }

  async send(convId: string, content: string, mediaId?: string, file?: File, reply?: Preview) {
    const conv = this.convs.find((c) => c.id === convId);
    if (conv?.e2ee) return this.sendEncrypted(convId, content, file, reply);
    const client_message_id = crypto.randomUUID();
    const tmp: Message = { id: 'tmp-' + client_message_id, conversation_id: convId, seq: 0, sender_id: this.user!.id,
      client_message_id, content, created_at: new Date().toISOString(), reply_to: reply, pending: true };
    this.msgs[convId] = mergeMessages(this.msgs[convId] ?? [], [tmp]);
    return this.inOrder(convId, async () => { try {
      if (await this.mustEncrypt(convId)) throw new Error('encrypted');
      const m = await api<Message>('POST', `/conversations/${convId}/messages`, { client_message_id, content, ...(mediaId && { media_id: mediaId }), ...(reply && { reply_to_id: reply.id }) });
      this.msgs[convId] = mergeMessages(this.msgs[convId], [m]);
      void this.bump(m);
    } catch {
      this.msgs[convId] = this.msgs[convId].map((x) => (x.id === tmp.id ? { ...x, pending: false, failed: true } : x));
    } });
  }

  private pendingFiles = new Map<string, File>(); // so a failed encrypted upload can be retried
  hasPendingFile(tmpId: string) { return this.pendingFiles.has(tmpId); }

  private async sendEncrypted(convId: string, text: string, file?: File, reply?: Preview) {
    const client_message_id = crypto.randomUUID();
    const tmp: Message = { id: 'tmp-' + client_message_id, conversation_id: convId, seq: 0, sender_id: this.user!.id, client_message_id,
      content: text, created_at: new Date().toISOString(), type: 'e2ee', reply_to: reply, pending: true };
    if (file) this.pendingFiles.set(tmp.id, file);
    this.msgs[convId] = mergeMessages(this.msgs[convId] ?? [], [tmp]);
    return this.inOrder(convId, async () => { try {
      let plain: string, mediaId: string | undefined;
      if (file) {
        const up = await uploadEncrypted(file);
        mediaId = up.mediaId;
        plain = mediaEnvelope({ media_id: up.mediaId, key: up.key, name: file.name, mime: file.type, size: file.size, caption: text, reply_to: reply?.id });
      } else plain = textEnvelope(text, reply?.id);
      const e2ee_session = await this.e2ee!.session(convId); // before encrypting: if a reset comes in between, the server refuses the message
      const ciphertext = await this.e2ee!.encrypt(convId, plain);
      const m = await api<Message>('POST', `/conversations/${convId}/messages`, { client_message_id, type: 'e2ee', e2ee_session, content: ciphertext, ...(mediaId && { media_id: mediaId }) });
      await this.e2ee!.rememberOwn(m.id, plain, m); // this browser cannot decrypt its own ciphertext again
      this.plain[m.id] = plain;
      if ((await this.e2ee!.cursor(convId)) + 1 === m.seq) await this.e2ee!.setCursor(convId, m.seq, e2ee_session); // keeps catch-up from re-fetching our own message
      this.pendingFiles.delete(tmp.id);
      this.msgs[convId] = mergeMessages(this.msgs[convId], [m]);
      void this.bump(m);
      void this.autoBackup();
    } catch (err) {
      this.msgs[convId] = this.msgs[convId].map((x) => (x.id === tmp.id ? { ...x, pending: false, failed: true } : x));
      if (err instanceof ApiError && err.status === 409) void this.loadConvs(); // the session ended: find out why
    } });
  }

  /** Toggles my reaction. The server also echoes it to every member (and my other devices) as message.reaction. */
  async react(m: Message, emoji: string) {
    const { on } = await api<{ on: boolean }>('POST', `/conversations/${m.conversation_id}/messages/${m.id}/reactions`, { emoji });
    this.applyReaction(m.conversation_id, m.id, this.user!.id, emoji, on);
  }

  async editMessage(m: Message, content: string) {
    if (await this.mustEncrypt(m.conversation_id)) throw new Error('encrypted');
    this.applyUpdate(await api<Message>('PATCH', `/conversations/${m.conversation_id}/messages/${m.id}`, { content }));
  }

  /** Removes a message for everyone: mine, or with the right to moderate anybody's. */
  async deleteMessage(m: Message) {
    this.applyUpdate(await api<Message>('DELETE', `/conversations/${m.conversation_id}/messages/${m.id}`));
  }

  /** Pins a message for everyone in the conversation. */
  async pinMessage(m: Message, on: boolean) {
    this.applyUpdate(await api<Message>(on ? 'PUT' : 'DELETE', `/conversations/${m.conversation_id}/messages/${m.id}/pin`));
  }

  async loadPins(id: string) {
    const messages = await this.getMessages(id, 'pins');
    await this.readCached(messages);
    this.pins[id] = messages;
  }

  /** Encrypted messages outside the normal order: only what was decrypted before, never out of order. */
  private async readCached(messages: Message[]) {
    for (const m of messages) {
      if (m.type !== 'e2ee' || m.id in this.plain) continue;
      const text = await this.e2ee?.cached(m.id);
      if (text != null) this.plain[m.id] = text;
    }
  }

  /** Every message of a conversation from the first one, for an export. */
  async history(id: string): Promise<Message[]> {
    const all: Message[] = [];
    for (let after = 0; ;) {
      const page = await this.getMessages(id, `messages?limit=100&order=asc${after ? `&after=${after}` : ''}`);
      all.push(...page);
      if (page.length < 100) break;
      after = page[page.length - 1].seq;
    }
    await this.readCached(all);
    return all;
  }

  /** An edited, pinned or deleted message: replace it, the quotes of it and the chat list preview. Idempotent (response + event). */
  private applyUpdate(raw: Message) {
    const m = this.checked(raw);
    const list = this.msgs[m.conversation_id];
    if (list?.some((x) => x.id === m.id)) this.msgs[m.conversation_id] = mergeMessages(list, [m]);
    for (const x of this.msgs[m.conversation_id] ?? []) if (x.reply_to?.id === m.id) x.reply_to = { ...this.preview(m), sender_name: x.reply_to.sender_name };
    const c = this.convs.find((x) => x.id === m.conversation_id);
    if (c?.last_message?.id === m.id) c.last_message = { ...this.preview(m), sender_name: c.last_message.sender_name };
    const pins = this.pins[m.conversation_id]?.filter((x) => x.id !== m.id);
    if (pins) this.pins[m.conversation_id] = (m.pinned_at ? [m, ...pins] : pins).sort((a, b) => b.pinned_at!.localeCompare(a.pinned_at!));
    if (m.type === 'deleted') void this.forgetPlain(m.id);
  }

  /** Idempotent: the same change arrives from the POST response and from the event. */
  private applyReaction(convId: string, messageId: string, userId: string, emoji: string, on: boolean) {
    const m = this.msgs[convId]?.find((x) => x.id === messageId);
    if (!m) return;
    const rest = (m.reactions ?? []).filter((r) => !(r.user_id === userId && r.emoji === emoji));
    m.reactions = on ? [...rest, { user_id: userId, emoji }] : rest;
  }

  /** Finds messages in one conversation by text, by day, or both. Encrypted chats are searched locally in what this device has decrypted. */
  async search(convId: string, q: string, day: Date | null = null): Promise<Message[]> {
    q = q.trim();
    if (!q && !day) return [];
    const [from, to] = day ? dayRange(day) : [];
    if (this.convs.find((c) => c.id === convId)?.e2ee) {
      const n = q.toLowerCase();
      return (this.msgs[convId] ?? []).filter((m) => !m.pending && m.type !== 'deleted' && this.text(m).toLowerCase().includes(n)
        && (!from || (new Date(m.created_at) >= from && new Date(m.created_at) < to!))).reverse();
    }
    return (await api<{ messages: Message[] }>('GET', `/conversations/${convId}/search?q=${encodeURIComponent(q)}`
      + (from ? `&from=${from.toISOString()}&to=${to!.toISOString()}` : ''))).messages;
  }

  /** Loads an older message together with everything between it and what is already loaded, so the chat has no gap.
   *  shortcut: at most 2000 messages back, page both ways around the message if that is not enough. */
  async loadBack(id: string, seq: number) {
    const first = Math.min(...(this.msgs[id] ?? []).filter((m) => !m.pending).map((m) => m.seq));
    if (first <= seq) return;
    if (first - seq > 2000) throw new Error('too far back');
    let got: Message[] = [];
    for (let after = Math.max(0, seq - 20); ;) {
      const page = await this.getMessages(id, `messages?limit=100&order=asc${after ? `&after=${after}` : ''}`);
      got = [...got, ...page];
      if (page.length < 100 || (after = page[page.length - 1].seq) >= first) break;
    }
    this.msgs[id] = mergeMessages(got, this.msgs[id] ?? []); // what is loaded wins: it may be decrypted or newer
    await this.decryptConv(id);
  }

  retry(m: Message) {
    this.msgs[m.conversation_id] = this.msgs[m.conversation_id].filter((x) => x.id !== m.id);
    const file = this.pendingFiles.get(m.id);
    this.pendingFiles.delete(m.id);
    return this.send(m.conversation_id, m.content, m.media?.id, file, m.reply_to); // for encrypted ones content is still the plaintext
  }

  typingStart(convId: string) { this.socket?.send('typing.start', { conversation_id: convId }); }
  typingStop(convId: string) { this.socket?.send('typing.stop', { conversation_id: convId }); }

  /** The user is looking at this conversation right now (not in another tab, window or app). */
  private looking(id: string) { return this.shown && this.active === id && document.visibilityState === 'visible' && document.hasFocus(); }

  dismissPopup(key: string) { this.popups = this.popups.filter((p) => p.key !== key); }
  closePopup(convId: string) { this.popups = this.popups.filter((p) => p.convId !== convId); }

  /** Sound plus a notice inside the page, and one from the OS when the app is in the background. Always the first too: the browser
   *  reports success even when Windows has its notifications turned off. */
  private async alert(m: Message) {
    const id = m.conversation_id, c = this.convs.find((x) => x.id === id);
    if (box.only && c?.type === 'direct') await findMate(c.peer?.id);
    if (this.status === 'dnd' || !c || !this.reachable(c) || this.archived(c) || this.muted(c) || this.looking(id)) return;
    const level = this.user?.notify_level, tagged = tags(this.text(m), this.user?.username);
    if (level === 'none' || (level === 'mentions' && c.type === 'group' && !tagged)) return; // the server does the same for Web Push
    if (notify.sound) ding();
    const who = this.nick(m.sender_id, this.nameOf(id, m.sender_id)) || 'Seseorang', text = this.previewText(this.preview(m));
    const parent = this.parentOf(c), shared = c.type === 'group' || !!parent;
    const about = { chat: (parent ? `${this.convName(parent)} › ` : '') + this.convName(c), who, text, shared, tagged };
    // Decrypted text stays inside the app: the OS keeps notifications in its own history.
    const os = notice(m.type === 'e2ee' && notify.detail === 'full' ? 'name' : notify.detail, about);
    if (!document.hasFocus()) void notifyLocal(os.title, os.body, id);
    const p = { key: m.id, convId: id, ...notice(notify.detail, about), at: m.created_at, tagged, ...(notify.detail !== 'hidden' && { who, face: m.sender_id }) };
    this.popups = [...this.popups, p].slice(-5); // MessagePopups takes each away after a while
  }

  /** A notice from an outside app: it is always for me alone, so only turning notices off silences it. */
  private async alertBot(d: { bot: string; company_id: string; title: string }) {
    await bots.load().catch(() => {});
    const bot = box.links?.find((l) => l.bot === d.bot && l.company_id === d.company_id);
    if (!bot || this.status === 'dnd' || this.user?.notify_level === 'none') return;
    if (notify.sound) ding();
    const n = notice(notify.detail, { chat: bot.bot_name, who: bot.bot_name, text: d.title, shared: false, tagged: false });
    if (!document.hasFocus()) void notifyLocal(n.title, n.body, '');
    this.popups = [...this.popups, { key: crypto.randomUUID(), convId: '', ...n, at: new Date().toISOString(), tagged: false, bot }].slice(-5);
  }

  /** M8: ack delivered only for messages we hold; read only when the conversation is actually visible. */
  private ackThrough(id: string) {
    const list = this.msgs[id] ?? [];
    const seq = lastSeq(list);
    if (!seq) return;
    this.socket?.send('message.ack', { conversation_id: id, seq });
    if (this.looking(id)) {
      this.socket?.send('receipt.read', { conversation_id: id, seq });
      this.readUpTo(id, seq);
    }
  }

  /** A conversation with its channels and threads, without opening it. If the server misses it, loadConvs sends it again. */
  markRead(id: string) {
    for (const { id: x, unread, last_seq: seq } of this.convs.filter((c) => c.id === id).concat(this.threadsOf(id))) {
      if (!unread) continue;
      this.socket?.send('receipt.read', { conversation_id: x, seq });
      this.readUpTo(x, seq);
      this.closePopup(x);
    }
  }

  markVisible() { if (this.active) this.ackThrough(this.active); }

  private async bump(m: Message) {
    const c = this.convs.find((x) => x.id === m.conversation_id);
    if (!c) return this.loadConvs();
    if (m.seq >= c.last_seq) c.last_message = this.preview(m);
    c.last_seq = Math.max(c.last_seq, m.seq);
    c.updated_at = m.created_at;
    this.convs.sort((a, b) => b.updated_at.localeCompare(a.updated_at));
    const home = c.parent_id ?? c.id;
    if (c.type === 'group' && !(home in this.members)) await this.loadMembers(home).catch(() => {}); // live messages carry no sender name
  }

  private onEvent(e: WsEvent) {
    const d = e.data;
    if (e.type === 'auth.ok') { this.connId = d.conn_id; if (d.status) this.status = d.status; }
    // A call from anyone else rings where EraChat itself is open, not in the panel.
    if (e.type === 'call.invite' && box.only) void findMate(d.caller_id).then((ok) => { if (ok) void this.calls.onEvent(e.type, d); });
    else if (e.type.startsWith('call.')) void this.calls.onEvent(e.type, d);
    if (e.type.startsWith('groupcall.')) this.groupCall.onEvent(e.type, d);
    if (e.type === 'groupcall.participant_left' || e.type === 'groupcall.ended') void this.loadConvs(); // hangout time counts for the level
    if (/^(call\.(invited|state|hangup|reject|cancel|missed|failed)|groupcall\.(participant_joined|participant_left|ended))$/.test(e.type)) void this.loadCalls(this.active); // a call may just have ended
    switch (e.type) {
      case 'bot.message': void this.alertBot(d); break;
      case 'bot.read': void bots.load().catch(() => {}); break;
      case 'message.new': {
        const m = this.checked(d as Message);
        const mine = m.sender_id === this.user?.id;
        let decrypted: Promise<void> | undefined;
        if (m.type === 'e2ee' && this.e2ee) decrypted = this.onEncryptedLive(m);
        else if (m.conversation_id in this.msgs) this.msgs[m.conversation_id] = mergeMessages(this.msgs[m.conversation_id], [m]);
        const ready = Promise.allSettled([this.bump(m), decrypted]); // names and text the notice needs
        if (!mine) void ready.then(() => this.alert(m));
        if (!mine && !this.looking(m.conversation_id)) { this.unreadState(m.conversation_id).live.add(m.seq); this.recount(m.conversation_id); }
        if (m.conversation_id in this.msgs) this.ackThrough(m.conversation_id);
        else if (!mine) this.socket?.send('message.ack', { conversation_id: m.conversation_id, seq: m.seq });
        break;
      }
      case 'message.updated':
        this.applyUpdate(d as Message);
        if (d.type === 'deleted' && d.sender_id !== this.user?.id) { // no longer unread
          this.unreadState(d.conversation_id).live.delete(d.seq);
          if (this.recount(d.conversation_id)) void this.loadConvs();
        }
        break;
      case 'message.reaction':
        this.applyReaction(d.conversation_id, d.message_id, d.user_id, d.emoji, d.on);
        break;
      case 'message.delivered':
      case 'message.read': {
        if (d.user_id === this.user?.id) { // read on another device or tab of mine
          if (e.type === 'message.read' && !this.readUpTo(d.conversation_id, d.seq)) this.closePopup(d.conversation_id);
          break;
        }
        const c = this.convs.find((x) => x.id === d.conversation_id);
        if (!c) break;
        if (e.type === 'message.read') c.peer_last_read_seq = Math.max(c.peer_last_read_seq, d.seq);
        c.peer_last_delivered_seq = Math.max(c.peer_last_delivered_seq, d.seq);
        break;
      }
      case 'profile.update': { // mine from another device, or of someone I share a conversation with
        const p: Profile = d;
        profiles.put(p);
        if (p.id === this.user?.id) {
          this.user = { ...this.user, ...p };
          void api<User>('GET', '/me').then((u) => { if (this.user?.id === u.id) this.user = u; }, () => {}); // notify_level is not in the profile
        }
        for (const list of Object.values(this.members)) for (const m of list) if (m.user_id === p.id) m.display_name = p.display_name;
        void this.loadConvs(); // the names in it, also of untitled private groups
        break;
      }
      case 'presence.mode': this.status = d.status; break; // chosen here or on another device of mine
      case 'presence.update': {
        for (const c of this.convs) if (c.peer?.id === d.user_id) { c.peer!.online = d.online; c.peer!.status = d.status; c.peer!.last_seen = d.last_seen; } // the chat and its threads
        for (const list of Object.values(this.members)) for (const m of list) if (m.user_id === d.user_id) { m.online = d.online; m.status = d.status; }
        break;
      }
      case 'conversation.deleted':
        for (const id of d.conversation_ids ?? []) { this.dropConv(id); void this.e2ee?.forget(id); }
        void this.loadTrash();
        break;
      case 'e2ee.device_changed':
      case 'e2ee.started':
        void this.loadConvs(); // also accepts the Welcome and decrypts what was waiting
        break;
      case 'thread.created':
      case 'group.created':
      case 'group.updated':
      case 'group.role_changed':
      case 'group.member_added':
      case 'group.join_requested':
        void this.loadConvs();
        if (e.type === 'group.updated' && box.links?.length) void bots.load().catch(() => {}); // a company may have its community only now
        if (e.type === 'group.updated' || e.type === 'group.role_changed') void this.loadTrash(); // restored, or what I may restore changed
        if (d.conversation_id in this.members) void this.loadMembers(d.conversation_id);
        break;
      case 'group.member_removed':
        if (d.user_id === this.user?.id) { this.dropConv(d.conversation_id); void this.loadTrash(); } // M14: removed members lose access at once
        else {
          void this.loadConvs(); // refreshes member_count in the chat header
          if (d.conversation_id in this.members) void this.loadMembers(d.conversation_id);
        }
        break;
      case 'typing.update':
        if (d.typing) this.typing[d.conversation_id] = Date.now() + (d.expires_in_ms ?? 5000);
        else delete this.typing[d.conversation_id];
        break;
    }
  }
}

export const chat = new Chat();
