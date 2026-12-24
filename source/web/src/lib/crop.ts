// Posisi foto di bingkai potong persegi. x/y = sudut kiri atas foto terhadap bingkai; zoom 1 = foto pas menutup bingkai.
export type View = { x: number; y: number; zoom: number };
export const MAX_ZOOM = 5;

export const scaleOf = (zoom: number, w: number, h: number, size: number) => (size / Math.min(w, h)) * zoom;

/** Foto selalu menutup bingkai penuh, jadi hasil potong tidak pernah bertepi kosong. */
export function clampView(v: View, w: number, h: number, size: number): View {
	const s = scaleOf(v.zoom, w, h, size);
	return { x: Math.min(0, Math.max(size - w * s, v.x)), y: Math.min(0, Math.max(size - h * s, v.y)), zoom: v.zoom };
}

/** Zoom dengan titik (px, py) tetap di tempatnya. */
export function zoomAt(v: View, zoom: number, px: number, py: number, w: number, h: number, size: number): View {
	const z = Math.min(MAX_ZOOM, Math.max(1, zoom)), k = z / v.zoom;
	return clampView({ x: px - (px - v.x) * k, y: py - (py - v.y) * k, zoom: z }, w, h, size);
}

export const centered = (w: number, h: number, size: number): View => {
	const s = scaleOf(1, w, h, size);
	return { x: (size - w * s) / 2, y: (size - h * s) / 2, zoom: 1 };
};
