import { expect, test } from 'bun:test';
import { MAX_ZOOM, centered, clampView, scaleOf, zoomAt } from '../src/lib/crop.ts';

const W = 800, H = 400, S = 100;

test('posisi awal di tengah dan menutup bingkai', () => {
	expect(centered(W, H, S)).toEqual({ x: -50, y: 0, zoom: 1 });
});

test('geser tidak pernah meninggalkan tepi kosong', () => {
	expect(clampView({ x: 30, y: 30, zoom: 1 }, W, H, S)).toEqual({ x: 0, y: 0, zoom: 1 });
	expect(clampView({ x: -999, y: -999, zoom: 2 }, W, H, S)).toEqual({ x: -300, y: -100, zoom: 2 });
});

test('zoom menahan titik acuan, dibatasi 1 sampai maksimum', () => {
	const a = centered(W, H, S), b = zoomAt(a, 2, 50, 50, W, H, S);
	const at = (v: typeof a) => (50 - v.x) / scaleOf(v.zoom, W, H, S);
	expect(at(b)).toBeCloseTo(at(a));
	expect(zoomAt(b, 99, 50, 50, W, H, S).zoom).toBe(MAX_ZOOM);
	expect(zoomAt(b, 0.1, 50, 50, W, H, S)).toEqual(a);
});
