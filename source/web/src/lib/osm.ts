// Dasar peta Leaflet + ubin OpenStreetMap yang dipakai semua peta.
import type * as Leaflet from 'leaflet';
import 'leaflet/dist/leaflet.css';

export function osmMap(L: typeof Leaflet, box: HTMLElement): Leaflet.Map {
  const map = L.map(box).setView([-2.5, 118], 4);
  // shortcut: ubin publik OSM, pakai penyedia sendiri bila pemakaian besar
  L.tileLayer('https://tile.openstreetmap.org/{z}/{x}/{y}.png', {
    maxZoom: 19,
    attribution: '&copy; <a href="https://www.openstreetmap.org/copyright" target="_blank" rel="noreferrer">OpenStreetMap</a>'
  }).addTo(map);
  return map;
}
