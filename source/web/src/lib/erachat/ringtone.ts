// COPIED from EraChat (web/src/lib) by web/scripts/share-core.ts. Change it there, not here.
// A two-tone ring made with WebAudio: no audio asset to ship, no network, nothing to copyright.
// Browsers only allow audio after the user has interacted with the page (they have: they logged in).
export interface AudioLike {
  state: string;
  currentTime: number;
  destination: unknown;
  resume(): Promise<void>;
  close(): Promise<void>;
  createOscillator(): { type: string; frequency: { value: number }; connect(n: unknown): void; start(t?: number): void; stop(t?: number): void };
  createGain(): { gain: { value: number; setValueAtTime(v: number, t: number): void }; connect(n: unknown): void };
}

// One page-wide context, unlocked on the first tap/key. A context made later at ring time (no gesture, e.g. after a
// page reload) stays suspended on desktop browsers, so the call is silent. Android Chrome is laxer, hence "works on Samsung".
let shared: AudioLike | null = null;
const sharedCtx = () => (shared ??= new AudioContext() as unknown as AudioLike);
if (typeof window !== 'undefined') {
  for (const ev of ['pointerdown', 'keydown']) {
    window.addEventListener(ev, () => { try { void sharedCtx().resume().catch(() => {}); } catch { /* no audio */ } }, { once: true, passive: true });
  }
}

/** Plays [frequency, start, length] tones once. */
function tones(c: AudioLike, list: readonly (readonly [number, number, number])[]) {
  const t = c.currentTime;
  for (const [freq, at, len] of list) {
    const o = c.createOscillator(), g = c.createGain();
    o.type = 'sine'; o.frequency.value = freq; g.gain.value = 0.0001;
    g.gain.setValueAtTime(0.15, t + at); g.gain.setValueAtTime(0.0001, t + at + len);
    o.connect(g); g.connect(c.destination);
    o.start(t + at); o.stop(t + at + len + 0.02);
  }
}

/** Short "new message" sound. Skipped while audio is locked: queued tones would all play at once on the first click. */
export function ding(make: () => AudioLike = sharedCtx) {
  try { const c = make(); if (c.state === 'running') tones(c, [[1047, 0, 0.1], [1397, 0.11, 0.16]]); } catch { /* no audio */ }
}

/** Rings in bursts (0.4s on, 0.2s on another tone, 1.6s pause) until stop(). Returns a stop function. */
export function startRing(make: () => AudioLike = sharedCtx, burstEveryMs = 2200): () => void {
  const own = make !== sharedCtx; // the shared context outlives the call
  let ctx: AudioLike | null = null;
  try { ctx = make(); void ctx.resume().catch(() => {}); } catch { return () => {}; } // no audio available: the on-screen call UI still works
  const c = ctx;
  const burst = () => tones(c, [[880, 0, 0.4], [660, 0.45, 0.2]]);
  burst();
  const timer = setInterval(burst, burstEveryMs);
  return () => { clearInterval(timer); if (own) void c.close().catch(() => {}); };
}
