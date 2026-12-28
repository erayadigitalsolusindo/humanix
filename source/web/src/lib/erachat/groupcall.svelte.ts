// COPIED from EraChat (web/src/lib) by web/scripts/share-core.ts. Change it there, not here.
// "Ruang nongkrong": one always-available voice room per group, on LiveKit (SFU). Nobody is rung; members see who is
// inside and walk in. The backend authorizes (group membership) and mints a short-lived token;
// media goes straight to LiveKit. The SDK is loaded lazily: it is large and most sessions never use it.
import type { LocalTrack, RemoteTrack, Room, VideoTrack } from 'livekit-client';
import { api, ApiError } from './api';
import { people } from './people.svelte';
import type { Conversation } from './types';
import { voice } from './voice.svelte';

export interface Tile { id: string; video: VideoTrack | null; speaking: boolean; mic: boolean; screen: boolean }
interface View { id: string; conversation_id: string; created_at: string; call_type: 'voice' | 'video'; participants: { user_id: string; display_name: string; speaker?: boolean; hand_raised?: boolean; muted?: boolean; deafened?: boolean; self_muted?: boolean; self_deafened?: boolean; sharing?: boolean }[]; entry?: Entry; applicants?: { user_id: string; display_name: string }[] }
/** Whether I may walk in, wait for an answer, or have to ask first. */
export type Entry = 'open' | 'waiting' | 'ask';

export class GroupCall {
  active = $state<Record<string, View | null>>({}); // conversation id -> live call (if any)
  callId = $state('');
  convId = $state('');
  tiles = $state<Tile[]>([]);
  camOff = $state(true);
  sharing = $state(false); // my screen
  canSpeak = $state(true); // false for a listener on a stage; LiveKit decides, this only follows it
  gagged = $state(false); // an owner or admin took my microphone; LiveKit refuses it, this only follows
  error = $state('');
  available = $state(false); // the server has LiveKit configured
  busy = $state(false); // entering or leaving
  expanded = $state(false); // RoomStage (people, camera) is open above the messages
  asked = ''; // the conversation whose room I asked to enter from here: I go in once the answer is yes
  private seq = 0;
  private latest: Record<string, number> = {}; // conversation id -> newest request or event, so a slow response never wins
  private room: Room | null = null;
  private joined = false; // connected, so the microphone may be used
  private audio: HTMLElement | null = null;

  constructor(private myId: () => string, private nick: (id: string, name: string) => string, private roleOf: (conv: Conversation | undefined, id: string) => string, private onPhone: () => boolean = () => false) {}

  get inCall() { return this.callId !== ''; }

  people(convId: string) { return (this.active[convId]?.participants ?? []).map((p) => ({ ...p, display_name: this.nick(p.user_id, p.display_name) })); }

  /** For a room that needs approval; boss: the owner and admins, who never ask. */
  entry(conv: Conversation, boss: boolean): Entry { return !conv.room_approval || boss ? 'open' : (this.active[conv.id]?.entry ?? 'ask'); }

  /** Everyone who waits for my answer; the server tells only owners and admins. */
  get applicants() {
    return Object.entries(this.active).flatMap(([convId, v]) => (v?.applicants ?? []).map((p) => ({ convId, id: p.user_id, name: this.nick(p.user_id, p.display_name) })));
  }

  async answer(convId: string, userId: string, yes: boolean) {
    this.error = '';
    try { await api(yes ? 'PUT' : 'DELETE', `/group-calls/${this.active[convId]?.id ?? ''}/applicants/${userId}`); }
    catch (e) { if (!(e instanceof ApiError && e.status === 409)) this.error = 'Gagal menjawab permintaan masuk. Coba lagi sebentar lagi.'; } // 409: another admin was first
    await this.refresh(convId);
  }
  withdraw(convId: string) { this.asked = ''; return this.answer(convId, this.myId(), false); }

  /** Once my request is answered: go in, with the microphone off, or say that it was refused. */
  private settle(id: string) {
    const entry = this.active[id]?.entry ?? 'ask';
    if (!id || id !== this.asked || entry === 'waiting' || this.busy) return; // busy: this may be from before I asked; enter() looks again when it is done
    this.asked = '';
    if (entry === 'ask') this.error = 'Permintaan masuk ditolak, atau ruangnya sudah ditutup.';
    else if (!this.onPhone()) { voice.forceMute(); void this.enter(id); } // on a call: the button lets me in later
  }

  /** When the room opened, ms epoch. */
  since(convId: string) { return Date.parse(this.active[convId]?.created_at ?? ''); }

  /** "Anda, Raka, dan Dini" */
  names(...convIds: string[]) { return this.list(convIds.flatMap((id) => this.people(id))); }
  list(people: { user_id: string; display_name: string }[]) {
    return new Intl.ListFormat('id').format(people.map((p) => (p.user_id === this.myId() ? 'Anda' : p.display_name)));
  }

  /** Every room of my groups; called after each (re)connect. */
  async load() {
    const at = ++this.seq;
    try {
      const { calls } = await api<{ calls: View[] }>('GET', '/group-calls');
      this.available = true;
      const next: Record<string, View | null> = Object.fromEntries(calls.map((c) => [c.conversation_id, c]));
      for (const k of Object.keys(this.latest)) if (this.latest[k] > at) next[k] = this.active[k] ?? null;
      this.active = next;
      if (!(this.latest[this.asked] > at)) this.settle(this.asked); // else the newer answer is still on its way
    } catch (e) { if (e instanceof ApiError && e.status === 404) this.available = false; }
  }

  private async refresh(convId: string) {
    const at = (this.latest[convId] = ++this.seq);
    const r = await api<{ call: View | null }>('GET', `/conversations/${convId}/group-call`).catch(() => null);
    if (r && this.latest[convId] === at) { this.active[convId] = r.call; this.settle(convId); }
  }

  /** Walk into a group's room (leaving the one I am in, if any). */
  async enter(convId: string) {
    if (this.busy || this.convId === convId) return;
    this.error = ''; this.busy = true;
    let room: Room | null = null;
    try {
      const { call_id, url, token, waiting } = await api<{ call_id: string; url: string; token: string; waiting?: boolean }>('POST', `/conversations/${convId}/group-call/enter`);
      if (waiting) { this.asked = convId; return; } // and stay in the room I am in
      if (this.inCall) { await this.leave(); this.busy = true; }
      this.asked = '';
      this.callId = call_id; this.convId = convId; this.camOff = true;
      const lk = await import('livekit-client');
      if (this.callId !== call_id) return; // left while the SDK was loading
      // App.svelte leaves on pagehide; the SDK's own page-leave handler would run first and hide from us which room it was.
      room = this.room = new lk.Room({ adaptiveStream: true, dynacast: true, disconnectOnPageLeave: false });
      this.audio = document.getElementById('gc-audio');
      const sync = () => this.syncTiles();
      room
        .on(lk.RoomEvent.TrackSubscribed, (t, _, p) => { if (t.kind === 'audio') { const el = t.attach(); el.dataset.sid = t.sid; el.dataset.user = p.identity; this.audio?.appendChild(el); this.applyPeople(); } sync(); })
        .on(lk.RoomEvent.TrackUnsubscribed, (t) => { this.audio?.querySelector(`[data-sid="${t.sid}"]`)?.remove(); sync(); }) // the SDK has detached it by now
        .on(lk.RoomEvent.ParticipantConnected, sync).on(lk.RoomEvent.ParticipantDisconnected, sync)
        .on(lk.RoomEvent.TrackMuted, sync).on(lk.RoomEvent.TrackUnmuted, sync)
        .on(lk.RoomEvent.ActiveSpeakersChanged, sync).on(lk.RoomEvent.LocalTrackPublished, sync)
        .on(lk.RoomEvent.TrackUnpublished, sync) // TrackUnsubscribed comes while the SDK still lists the track
        .on(lk.RoomEvent.LocalTrackUnpublished, sync) // also when sharing is stopped from the browser's own bar
        .on(lk.RoomEvent.ParticipantPermissionsChanged, (_, p) => { if (p === room?.localParticipant) this.speechChanged(); })
        .on(lk.RoomEvent.Disconnected, () => { if (this.room === room) this.cleanup(); });
      await room.connect(url, token);
      this.canSpeak = room.localParticipant.permissions?.canPublish ?? true;
      this.gagged = this.isGagged(room);
      this.joined = true;
      await this.applyVoice();
      sync();
    } catch (e) {
      if (room && this.room !== room) return; // kicked, or the room closed, while connecting
      this.error = e instanceof ApiError && e.status === 409 ? 'Ruang sudah penuh.' : 'Gagal masuk ruang. Coba lagi sebentar lagi.';
      await this.leave();
    } finally { this.busy = false; if (this.asked) void this.refresh(this.asked); }
  }

  async leave() {
    const id = this.callId;
    void this.room?.disconnect();
    this.cleanup();
    if (!id) return;
    this.busy = true; // re-entering before the server has processed this would be undone by it
    await api('POST', `/group-calls/${id}/leave`).catch(() => {});
    this.busy = false;
  }

  async end() { // owner/admin: closes the room for everyone
    const id = this.callId;
    if (id) await api('POST', `/group-calls/${id}/end`).catch(() => {});
    await this.leave();
  }

  /** On a stage: someone let me speak (the microphone stays off until I turn it on), or ended that. */
  private speechChanged() {
    const me = this.room!.localParticipant, can = me.permissions?.canPublish ?? true, gagged = this.isGagged(this.room!);
    if (gagged !== this.gagged) {
      this.gagged = gagged;
      if (gagged) void me.setMicrophoneEnabled(false).catch(() => {}); // also stops the device
      else voice.forceMute(); // given back: off until I turn it on
    }
    this.tell();
    if (can === this.canSpeak) return;
    this.canSpeak = can; this.camOff = true;
    if (can) voice.forceMute(); // not when it ends: that would keep me muted in the next room
    if (!can) { void me.setMicrophoneEnabled(false).catch(() => {}); void me.setCameraEnabled(false).catch(() => {}); void me.setScreenShareEnabled(false).catch(() => {}); } // also stops the devices
    this.syncTiles();
  }

  /** A microphone that is not among the allowed sources; an empty list allows all. */
  private isGagged(room: Room) {
    const src = room.localParticipant.permissions?.canPublishSources ?? [];
    return src.length > 0 && !src.includes(2); // 2: TrackSource.MICROPHONE
  }

  /** Whether I may act on this person for everyone: owners on all, admins on members (the server checks it too). */
  outranks(conv: Conversation | undefined, id: string) {
    const mine = this.roleOf(conv, this.myId()), theirs = this.roleOf(conv, id);
    return id !== this.myId() && (mine === 'owner' ? theirs !== 'owner' : mine === 'admin' && theirs === 'member');
  }
  restrict(userId: string, what: 'mute' | 'deafen', on: boolean) { return this.moderate(on ? 'PUT' : 'DELETE', `${userId}/${what}`); }
  kick(userId: string) { return this.moderate('DELETE', userId); }
  private async moderate(method: string, what: string) {
    this.error = '';
    await api(method, `/group-calls/${this.callId}/participants/${what}`).catch(() => { this.error = 'Gagal mengatur peserta. Coba lagi sebentar lagi.'; });
  }

  raiseHand(up: boolean) { return this.stage(up ? 'PUT' : 'DELETE', this.callId, 'hand'); }
  /** Owner and admin: let someone with a raised hand speak, or make them a listener again. */
  setSpeaker(convId: string, userId: string, on: boolean) { return this.stage(on ? 'PUT' : 'DELETE', this.active[convId]?.id ?? '', `speakers/${userId}`); }
  private async stage(method: string, callId: string, what: string) {
    this.error = '';
    await api(method, `/group-calls/${callId}/${what}`).catch(() => { this.error = 'Gagal mengubah izin bicara. Coba lagi sebentar lagi.'; });
  }

  /** Without a microphone you can still sit in and listen. */
  async applyVoice(): Promise<void> {
    this.applyPeople();
    if (this.joined) this.tell();
    if (!this.joined || !this.canSpeak || this.gagged) return;
    this.error = '';
    const on = !voice.muted;
    try { await this.room?.localParticipant.setMicrophoneEnabled(on); }
    catch { voice.forceMute(); this.tell(); this.error = 'Mikrofon tidak dapat diakses. Anda hanya bisa mendengarkan.'; return; }
    if (on === voice.muted) return this.applyVoice(); // changed while the microphone was starting
  }
  private telling: ReturnType<typeof setTimeout> | undefined;
  private told = '';
  /** Shows my switches to the whole group, once I stopped clicking. After a failure it tries again. */
  private tell(wait = 300) {
    clearTimeout(this.telling);
    this.telling = setTimeout(() => {
      const id = this.callId, state = { self_muted: voice.muted, self_deafened: voice.deafened, sharing: this.sharing }, key = id + JSON.stringify(state);
      if (!this.joined || key === this.told) return;
      api('PUT', `/group-calls/${id}/self`, state).then(() => { this.told = key; }, () => { if (this.callId === id) this.tell(5000); });
    }, wait);
  }

  /** Volume and mute per person, and my own headphones switch. */
  applyPeople() {
    this.audio?.querySelectorAll('audio').forEach((el) => {
      const p = people.of(el.dataset.user ?? '');
      el.muted = voice.deafened || p.muted; el.volume = p.volume;
    });
  }
  async toggleCamera() {
    this.error = '';
    try { await this.room?.localParticipant.setCameraEnabled(this.camOff); this.camOff = !this.camOff; }
    catch { this.error = 'Kamera tidak dapat diakses.'; }
  }

  readonly canShare = !!globalThis.navigator?.mediaDevices?.getDisplayMedia; // phones cannot
  async toggleScreen() {
    this.error = '';
    try { await this.room?.localParticipant.setScreenShareEnabled(!this.sharing); }
    catch (e) { if ((e as Error).name !== 'NotAllowedError') this.error = 'Layar tidak dapat dibagikan.'; } // that one: I closed the browser's question
  }

  /** Server events: keep who-is-inside right and obey removal. */
  onEvent(type: string, d: any) {
    if (type === 'groupcall.started') void this.refresh(d.conversation_id);
    else if (type === 'groupcall.ended') {
      for (const k of Object.keys(this.active)) if (this.active[k]?.id === d.call_id) { this.latest[k] = ++this.seq; this.active[k] = null; this.settle(k); }
      if (this.callId === d.call_id) { this.room?.disconnect(); this.cleanup(); }
    } else if (type === 'groupcall.participant_joined' || type === 'groupcall.participant_left' || type === 'groupcall.stage_changed') {
      // A server from before the hangout room sends only the call id (rolling update).
      const conv = d.conversation_id ?? Object.keys(this.active).find((k) => this.active[k]?.id === d.call_id);
      if (conv) void this.refresh(conv);
      if (type === 'groupcall.participant_left' && d.removed && d.user_id === this.myId() && this.callId === d.call_id) { this.room?.disconnect(); this.cleanup(); }
    }
  }

  /** How loud someone is right now, 0..1. From the WebRTC stats: LiveKit's own number comes late and ignores short sounds. */
  async level(id: string) {
    const r = this.room, p = r?.localParticipant.identity === id ? r.localParticipant : r?.remoteParticipants.get(id);
    if (!p?.isMicrophoneEnabled) return 0;
    const track = p.audioTrackPublications.values().next().value?.track as Partial<LocalTrack & RemoteTrack> | undefined;
    const stats = await (track?.sender ?? track?.receiver)?.getStats().catch(() => null);
    for (const s of stats?.values() ?? []) if (s.audioLevel !== undefined) return s.audioLevel as number;
    return p.audioLevel;
  }

  private syncTiles() {
    const r = this.room;
    if (!r) return;
    this.tiles = [r.localParticipant, ...r.remoteParticipants.values()].map((p) => {
      const videos = [...p.videoTrackPublications.values()], screen = videos.find((v) => v.source === 'screen_share' && v.videoTrack); // it goes before the camera
      return { id: p.identity, video: (screen ?? videos[0])?.videoTrack ?? null, speaking: p.isSpeaking, mic: p.isMicrophoneEnabled, screen: !!screen };
    });
    if (this.sharing !== r.localParticipant.isScreenShareEnabled) { this.sharing = !this.sharing; this.tell(); }
  }

  private cleanup() {
    clearTimeout(this.telling); this.told = '';
    this.audio?.replaceChildren();
    this.room = null; this.callId = ''; this.convId = ''; this.tiles = []; this.joined = false; this.canSpeak = true; this.gagged = false; this.camOff = true; this.sharing = false; this.expanded = false;
  }
}
