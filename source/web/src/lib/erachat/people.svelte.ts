// COPIED from EraChat (web/src/lib) by web/scripts/share-core.ts. Change it there, not here.
/** How I hear and see one person in calls. Only on this device: they are not told. */
export interface Pref { volume: number; muted: boolean; noVideo: boolean }

const KEY = 'erachat.people';
const DEFAULT: Pref = { volume: 1, muted: false, noVideo: false };
const saved = (): Record<string, Partial<Pref>> => { try { return JSON.parse(localStorage.getItem(KEY) ?? '{}') ?? {}; } catch { return {}; } };

class People {
  private all = $state(saved());

  of(id: string): Pref { return { ...DEFAULT, ...this.all[id] }; }
  set(id: string, change: Partial<Pref>) {
    this.all[id] = { ...this.of(id), ...change };
    try { localStorage.setItem(KEY, JSON.stringify(this.all)); } catch { /* only lasts until the page is closed */ }
  }
}

export const people = new People();
