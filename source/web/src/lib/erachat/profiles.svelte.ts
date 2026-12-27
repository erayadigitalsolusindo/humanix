// COPIED from EraChat (web/src/lib) by web/scripts/share-core.ts. Change it there, not here.
import { api } from './api';
import { downloadUrl } from './media';
import type { Profile } from './types';

const BATCH = 100; // the server's limit

/** Public profiles and their pictures. Whoever shows a person asks for them; everything asked for at once is one request. */
class Profiles {
  private all = $state<Record<string, Profile>>({});
  private pics = $state<Record<string, string>>({}); // media id -> blob: URL (a download URL lives only a minute)
  private asked = new Set<string>(); // user and media ids
  private queue = new Set<string>();
  private era = 0; // answers from before a sign-out are dropped

  of(id = ''): Profile | undefined { return this.all[id]; }
  pic(id = '') { return this.pics[this.all[id]?.avatar_id ?? '']; }
  /** A picture asked for with loadPic: a banner or a wallpaper. */
  file(media?: string | null) { return this.pics[media ?? '']; }

  want(id: string) {
    if (this.asked.has(id)) return;
    this.asked.add(id);
    if (!this.queue.size) setTimeout(() => void this.load());
    this.queue.add(id);
  }

  /** After a reconnect: changes made meanwhile were not announced to us. */
  refresh() { const ids = Object.keys(this.all); for (const id of ids) { this.asked.delete(id); this.want(id); } }

  put(p: Profile) {
    const was = this.all[p.id];
    this.all[p.id] = p;
    for (const old of [was?.avatar_id, was?.banner_id]) if (old && old !== p.avatar_id && old !== p.banner_id) { if (this.pics[old]) URL.revokeObjectURL(this.pics[old]); delete this.pics[old]; this.asked.delete(old); }
    if (p.avatar_id) void this.loadPic(p.avatar_id);
  }

  clear() {
    this.era++;
    for (const u of Object.values(this.pics)) URL.revokeObjectURL(u);
    this.all = {}; this.pics = {}; this.asked.clear(); this.queue.clear();
  }

  private async load() {
    const ids = [...this.queue], era = this.era;
    this.queue.clear();
    for (let i = 0; i < ids.length; i += BATCH) {
      const part = ids.slice(i, i + BATCH);
      const r = await api<{ profiles: Profile[] }>('GET', `/users/profiles?ids=${part.join(',')}`).catch(() => null);
      if (era !== this.era) return;
      if (r) r.profiles.forEach((p) => this.put(p)); else part.forEach((id) => this.asked.delete(id)); // initials show; the next one to ask tries again
    }
  }

  async loadPic(media: string) {
    if (this.asked.has(media)) return;
    this.asked.add(media);
    const era = this.era;
    try {
      const r = await fetch(await downloadUrl(media));
      if (!r.ok) throw new Error('download');
      const b = await r.blob();
      if (era === this.era && this.asked.has(media)) this.pics[media] = URL.createObjectURL(b);
    } catch { if (era === this.era) this.asked.delete(media); }
  }
}

export const profiles = new Profiles();
