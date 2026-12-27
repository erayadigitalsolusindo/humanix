// COPIED from EraChat (web/src/lib) by web/scripts/share-core.ts. Change it there, not here.
/** Where a photo lies under a window (win wide, winH high; square if that is left out). x, y: its centre from the window's centre, in window pixels. turns: quarter turns clockwise. */
export interface Crop { zoom: number; turns: number; x: number; y: number }
export const START: Crop = { zoom: 1, turns: 0, x: 0, y: 0 };
export const MAX_ZOOM = 5;

/** Photo pixels to window pixels; at zoom 1 the photo just covers the window. */
export const scaleOf = (c: Crop, w: number, h: number, win: number, winH = win) => (c.turns % 2 ? Math.max(win / h, winH / w) : Math.max(win / w, winH / h)) * c.zoom;

/** Pulls the photo back so that it always covers the window. */
export function clamp(c: Crop, w: number, h: number, win: number, winH = win): Crop {
  const zoom = Math.min(MAX_ZOOM, Math.max(1, c.zoom)), s = scaleOf({ ...c, zoom }, w, h, win, winH);
  const [W, H] = c.turns % 2 ? [h, w] : [w, h];
  const keep = (v: number, side: number, room: number) => { const m = (side * s - room) / 2; return m > 0 ? Math.min(m, Math.max(-m, v)) : 0; };
  return { ...c, zoom, x: keep(c.x, W, win), y: keep(c.y, H, winH) };
}

/** What is in the middle of the window stays there. */
export const zoomTo = (c: Crop, zoom: number): Crop => ({ ...c, zoom, x: (c.x * zoom) / c.zoom, y: (c.y * zoom) / c.zoom });
export const turn = (c: Crop): Crop => ({ ...c, turns: (c.turns + 1) % 4, x: 0 - c.y, y: c.x });

const canvas = (width: number, height: number) => Object.assign(document.createElement('canvas'), { width, height });

/** A compressed picture. fallback: for a browser that cannot write WebP; JPEG is small but has no transparency. */
async function compress(cv: HTMLCanvasElement, name: string, quality: number, fallback = 'image/jpeg'): Promise<File> {
  const as = (type: string) => new Promise<Blob | null>((ok) => cv.toBlob(ok, type, quality));
  let b = await as('image/webp');
  if (b && b.type !== 'image/webp') b = await as(fallback);
  if (!b) throw new Error('Foto tidak bisa diproses');
  return new File([b], name, { type: b.type });
}

/** What the window shows, as a picture of `out` pixels wide. */
export async function render(img: HTMLImageElement, c: Crop, win: number, winH = win, out = 512): Promise<File> {
  const k = out / win, cv = canvas(out, Math.round(winH * k));
  const g = cv.getContext('2d')!, s = scaleOf(c, img.naturalWidth, img.naturalHeight, win, winH) * k;
  g.imageSmoothingQuality = 'high';
  g.translate(cv.width / 2 + c.x * k, cv.height / 2 + c.y * k);
  g.rotate((c.turns * Math.PI) / 2);
  g.scale(s, s);
  g.drawImage(img, -img.naturalWidth / 2, -img.naturalHeight / 2);
  return win === winH ? compress(cv, 'avatar', 0.9, 'image/png') : compress(cv, 'banner', 0.85);
}

const MAX_WALLPAPER = 2 << 20; // the server's limit
/** A whole photo, made small enough for a wallpaper. */
export async function shrink(file: File, side = 1920): Promise<File> {
  const img = await createImageBitmap(file), k = Math.min(1, side / Math.max(img.width, img.height));
  const cv = canvas(Math.max(1, Math.round(img.width * k)), Math.max(1, Math.round(img.height * k))), g = cv.getContext('2d')!;
  g.imageSmoothingQuality = 'high';
  g.drawImage(img, 0, 0, cv.width, cv.height);
  img.close();
  const out = await compress(cv, 'wallpaper', 0.8);
  return out.size > MAX_WALLPAPER ? compress(cv, 'wallpaper', 0.5) : out;
}
