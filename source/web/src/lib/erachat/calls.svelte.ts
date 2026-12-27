// COPIED from EraChat (web/src/lib) by web/scripts/share-core.ts. Change it there, not here.
// 1-on-1 calls: WebSocket signaling (call.*) + WebRTC. Server contract: BACKLOG M17.
// Roles: the caller creates the offer after call.accept; the callee answers. Only the connection that
// invited/accepted may signal, so after a reconnect we send call.rejoin and the caller restarts ICE.
import { voice } from './voice.svelte';

export interface CallDeps {
  send: (type: string, data: unknown) => void;
  getMedia: (video: boolean) => Promise<MediaStream>;
  cameras: () => Promise<{ deviceId: string }[]>; // video inputs; labels/ids are only complete after permission was granted
  getScreen: () => Promise<MediaStreamTrack>; // asks the user which screen or window; rejects when cancelled
  getVideoTrack: (deviceId: string) => Promise<MediaStreamTrack>;
  createPC: (iceServers: RTCIceServer[]) => RTCPeerConnection;
  iceServers: () => Promise<RTCIceServer[]>; // fetched right before each call (credentials last 1h)
  connId: () => string;
  name: (userId: string) => string;
}

type Phase = 'idle' | 'outgoing' | 'incoming' | 'connecting' | 'active';

export class Calls {
  phase = $state<Phase>('idle');
  info = $state(''); // human-readable status or the reason the last call ended
  callId = '';
  convId = $state('');
  video = $state(false);
  peerName = $state('');
  camOff = $state(false);
  cameraCount = $state(0); // >1 shows the "switch camera" control
  local = $state<MediaStream | null>(null);
  remote = $state<MediaStream | null>(null);
  since = $state(0); // when the call first connected
  rtt = $state<number | null>(null); // round trip to the other side in ms, see measure()
  sharing = $state(false); // my screen is being sent (instead of my camera, if this is a video call)
  peerSharing = $state(false);
  private screen: MediaStreamTrack | null = null;
  private peerVideo: MediaStreamTrack | null = null;
  private notes: RTCDataChannel | null = null; // peer to peer: tells the other side whether the video is a screen
  private pc: RTCPeerConnection | null = null;
  private caller = false;
  private pending: RTCIceCandidateInit[] = []; // candidates that arrived before the remote description

  constructor(private d: CallDeps) {}

  get busy() { return this.phase !== 'idle'; }

  async invite(convId: string, video: boolean, peerId: string) {
    if (this.busy) return;
    this.reset();
    this.convId = convId; this.video = video; this.caller = true; this.peerName = this.d.name(peerId);
    this.phase = 'outgoing'; this.info = 'Menghubungi…';
    try { this.local = await this.d.getMedia(video); this.applyVoice(); }
    catch { return this.end('Izin kamera/mikrofon ditolak'); } // nothing was sent yet, so nobody is rung
    if (video) this.cameraCount = (await this.d.cameras().catch(() => [])).length;
    this.d.send('call.invite', { conversation_id: convId, call_type: video ? 'video' : 'voice' });
  }

  async accept() {
    if (this.phase !== 'incoming') return;
    this.phase = 'connecting'; this.info = 'Menyambung…';
    try { this.local = await this.d.getMedia(this.video); this.applyVoice(); }
    catch {
      this.d.send('call.failed', { call_id: this.callId, reason: 'permission_denied' });
      return this.end('Izin kamera/mikrofon ditolak');
    }
    if (this.video) this.cameraCount = (await this.d.cameras().catch(() => [])).length;
    await this.setupPC();
    this.d.send('call.accept', { call_id: this.callId });
  }

  reject() { if (this.phase === 'incoming') { this.d.send('call.reject', { call_id: this.callId }); this.end(''); } }

  hangup() {
    if (this.phase === 'idle') return;
    this.d.send(this.phase === 'outgoing' ? 'call.cancel' : 'call.hangup', { call_id: this.callId });
    this.end('');
  }

  applyVoice() { this.local?.getAudioTracks().forEach((t) => (t.enabled = !voice.muted)); }
  toggleCamera() { this.camOff = !this.camOff; this.local?.getVideoTracks().forEach((t) => (t.enabled = !this.camOff)); }

  /** Swaps the outgoing video to the next camera without renegotiating the call (RTCRtpSender.replaceTrack). */
  async switchCamera() {
    if (!this.video || !this.pc || !this.local || this.sharing) return;
    const cams = await this.d.cameras();
    if (cams.length < 2) return;
    const old = this.local.getVideoTracks()[0];
    const cur = old?.getSettings?.().deviceId;
    const next = cams[(Math.max(0, cams.findIndex((c) => c.deviceId === cur)) + 1) % cams.length];
    const track = await this.d.getVideoTrack(next.deviceId);
    track.enabled = !this.camOff; // a camera that was switched off stays off
    const sender = this.pc.getSenders().find((x) => x.track?.kind === 'video');
    if (!sender) { track.stop(); return; }
    await sender.replaceTrack(track);
    if (old) { this.local.removeTrack?.(old); old.stop(); }
    this.local.addTrack(track);
  }

  /** Starts or stops sending my screen. Every call has a video slot from the start, so nothing is renegotiated. */
  async toggleShare() {
    if (this.sharing) return this.stopShare();
    const pc = this.pc, sender = this.videoSlot()?.sender;
    if (this.phase !== 'active' || !pc) return;
    if (!sender) { this.info = 'Lawan bicara perlu memuat ulang Erachat agar layar bisa dibagikan'; return; } // their client predates the slot
    const track = await this.d.getScreen().catch(() => null);
    if (!track) return; // cancelled in the browser's picker
    if (this.pc !== pc || this.sharing) { track.stop(); return; } // the call ended while choosing
    this.screen = track; this.sharing = true;
    track.onended = () => void this.stopShare(); // the browser's own "stop sharing" button
    try { await sender.replaceTrack(track); } catch { return this.stopShare(); }
    this.tellSharing();
  }

  /** Reads the current round trip time of the connection. */
  async measure() {
    const pc = this.pc, stats = await pc?.getStats().catch(() => null);
    if (!stats || this.pc !== pc) return;
    stats.forEach((r) => { if (r.type === 'candidate-pair' && r.nominated && r.currentRoundTripTime !== undefined) this.rtt = Math.round(r.currentRoundTripTime * 1000); });
  }

  /** How loud the other side is now, 0 to 1. Always 0 in browsers that do not report it. */
  level() { return this.pc?.getReceivers().find((r) => r.track.kind === 'audio')?.getSynchronizationSources?.()[0]?.audioLevel ?? 0; }

  private async stopShare() {
    if (!this.sharing) return;
    this.screen?.stop();
    this.screen = null; this.sharing = false;
    this.tellSharing();
    await this.videoSlot()?.sender.replaceTrack(this.local?.getVideoTracks()[0] ?? null).catch(() => {});
  }

  private tellSharing() { if (this.notes?.readyState === 'open') this.notes.send(this.sharing ? 'screen:on' : 'screen:off'); }

  private videoSlot() { return this.pc?.getTransceivers().find((t) => t.receiver.track.kind === 'video'); }

  /** In a voice call the video track is attached only while it carries a screen: a player waits for the first frame of an idle one, muting the call. */
  private showPeerScreen(on: boolean) {
    this.peerSharing = on;
    if (this.video || !this.peerVideo) return;
    // A new stream each time: Chrome's player stalls, sound included, when a track is taken out of the one it plays.
    this.remote = new MediaStream([...(this.remote?.getAudioTracks() ?? []), ...(on ? [this.peerVideo] : [])]);
  }

  /** Called after every WebSocket (re)connect: re-bind a live call to this connection. */
  onSocketReady() {
    if (this.callId && (this.phase === 'active' || this.phase === 'connecting') && this.pc) this.d.send('call.rejoin', { call_id: this.callId });
  }

  async onEvent(type: string, data: any) {
    const mine = data?.call_id === this.callId;
    switch (type) {
      case 'call.invite': // someone is calling us
        if (mine) return; // the same invite delivered twice must not reject itself as "busy"
        if (this.busy) { this.d.send('call.reject', { call_id: data.call_id }); return; }
        this.reset();
        this.callId = data.call_id; this.convId = data.conversation_id; this.video = data.call_type === 'video';
        this.caller = false; this.peerName = this.d.name(data.caller_id);
        this.phase = 'incoming'; this.info = this.video ? 'Panggilan video masuk' : 'Panggilan suara masuk';
        this.d.send('call.ringing', { call_id: data.call_id });
        return;
      case 'call.invited': // reply to our invite
        if (this.phase !== 'outgoing') return;
        this.callId = data.call_id;
        if (data.status === 'missed') this.end('Tidak tersedia');
        return;
      case 'call.ringing': if (mine && this.phase === 'outgoing') this.info = 'Berdering…'; return;
      case 'call.accept':
        if (mine && this.caller && this.phase === 'outgoing') {
          this.phase = 'connecting'; this.info = 'Menyambung…';
          await this.setupPC();
          await this.offer(false);
        }
        return;
      case 'call.offer':
        if (!mine || !this.pc) return;
        await this.pc.setRemoteDescription({ type: 'offer', sdp: data.sdp });
        await this.flush();
        if (!this.video) { const slot = this.videoSlot(); if (slot) slot.direction = 'sendrecv'; } // so that I can share my screen too
        await this.pc.setLocalDescription(await this.pc.createAnswer());
        this.d.send('call.answer', { call_id: this.callId, sdp: this.pc.localDescription!.sdp });
        return;
      case 'call.answer':
        if (!mine || !this.pc) return;
        await this.pc.setRemoteDescription({ type: 'answer', sdp: data.sdp });
        await this.flush();
        return;
      case 'call.ice_candidate':
        if (!mine || !this.pc) return;
        if (this.pc.remoteDescription) await this.pc.addIceCandidate(data.candidate).catch(() => {});
        else this.pending.push(data.candidate);
        return;
      case 'call.state': // another device of ours answered/declined: stop ringing here
        if (mine && this.phase === 'incoming' && data.by_conn && data.by_conn !== this.d.connId()) this.end('Dijawab di perangkat lain');
        return;
      case 'call.peer_disconnected': if (mine) this.info = 'Lawan bicara terputus, menunggu…'; return;
      case 'call.peer_reconnected': if (mine && this.caller && this.pc) await this.offer(true); return; // restart ICE
      case 'call.hangup': if (mine) this.end('Panggilan berakhir'); return;
      case 'call.reject': if (mine) this.end('Panggilan ditolak'); return;
      case 'call.cancel': if (mine) this.end('Panggilan dibatalkan'); return;
      case 'call.missed': if (mine) this.end(this.caller ? 'Tidak dijawab' : 'Panggilan terlewat'); return;
      case 'call.failed': if (mine) this.end('Panggilan gagal'); return;
    }
  }

  private async setupPC() {
    const pc = (this.pc = this.d.createPC(await this.d.iceServers()));
    this.remote = new MediaStream();
    for (const t of this.local?.getTracks() ?? []) pc.addTrack(t, this.local!);
    if (this.caller && !this.video) pc.addTransceiver('video', { direction: 'sendrecv' }); // the idle slot for a screen
    pc.ontrack = (e) => {
      if (e.track.kind === 'video') this.peerVideo = e.track;
      if (this.video || e.track.kind === 'audio') this.remote!.addTrack(e.track);
    };
    this.notes = pc.createDataChannel('notes', { negotiated: true, id: 0 });
    this.notes.onopen = () => { if (this.sharing) this.tellSharing(); };
    this.notes.onmessage = (e) => this.showPeerScreen(e.data === 'screen:on');
    pc.onicecandidate = (e) => { if (e.candidate) this.d.send('call.ice_candidate', { call_id: this.callId, candidate: e.candidate.toJSON() }); };
    pc.onconnectionstatechange = () => {
      if (pc.connectionState === 'connected') { this.phase = 'active'; this.info = ''; this.since ||= Date.now(); }
      else if (pc.connectionState === 'failed' && this.caller) void this.offer(true);
      else if (pc.connectionState === 'failed') this.info = 'Koneksi bermasalah…';
    };
  }

  private async offer(iceRestart: boolean) {
    if (!this.pc) return;
    await this.pc.setLocalDescription(await this.pc.createOffer({ iceRestart }));
    this.d.send('call.offer', { call_id: this.callId, sdp: this.pc.localDescription!.sdp });
  }

  private async flush() {
    for (const c of this.pending.splice(0)) await this.pc?.addIceCandidate(c).catch(() => {});
  }

  /** Releases camera/mic and the connection; `why` is shown briefly on the idle screen. */
  private end(why: string) {
    this.local?.getTracks().forEach((t) => t.stop());
    this.screen?.stop();
    this.pc?.close();
    this.screen = null; this.peerVideo = null; this.notes = null; this.sharing = false; this.peerSharing = false;
    this.pc = null; this.local = null; this.remote = null;
    this.phase = 'idle'; this.info = why; this.callId = ''; this.pending = [];
    this.camOff = false; this.cameraCount = 0; this.since = 0; this.rtt = null;
  }

  private reset() { this.info = ''; }
}
