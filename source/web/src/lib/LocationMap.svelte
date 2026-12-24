<script lang="ts">
  import { onMount } from 'svelte';
  import type * as Leaflet from 'leaflet';
  import 'leaflet/dist/leaflet.css';

  // Pemilih titik presensi di peta OpenStreetMap: cari alamat, klik peta, atau geser pin.
  let { lat = $bindable(), lng = $bindable(), radius }: { lat?: number | null; lng?: number | null; radius: number | null } = $props();

  type Place = { place_id: number; display_name: string; lat: string; lon: string };
  let box = $state<HTMLDivElement>();
  let map = $state.raw<Leaflet.Map>();
  let L: typeof Leaflet;
  let pin: Leaflet.Marker;
  let area: Leaflet.Circle;
  let fitted: number | null | undefined; // radius saat peta terakhir dipaskan

  let q = $state('');
  let places = $state.raw<Place[]>([]);
  let searching = $state(false);
  let note = $state('');

  onMount(() => {
    let gone = false;
    // Impor dinamis: Leaflet baru membaca ukuran wadah setelah dialog induknya terbuka.
    import('leaflet').then((mod) => {
      if (gone || !box) return;
      L = mod;
      const m = L.map(box).setView([-2.5, 118], 4);
      // shortcut: ubin & pencarian publik OSM (maks 1 permintaan/detik), pakai penyedia sendiri bila pemakaian besar
      L.tileLayer('https://tile.openstreetmap.org/{z}/{x}/{y}.png', {
        maxZoom: 19,
        attribution: '&copy; <a href="https://www.openstreetmap.org/copyright" target="_blank" rel="noreferrer">OpenStreetMap</a>'
      }).addTo(m);
      area = L.circle([0, 0], { radius: 1, color: '#2563eb', weight: 2, fillOpacity: 0.15, interactive: false });
      pin = L.marker([0, 0], {
        draggable: true,
        title: 'Geser untuk memindahkan titik',
        icon: L.divIcon({ className: '', html: '<svg width="30" height="38" viewBox="0 0 30 38" aria-hidden="true"><path d="M15 37C15 37 28 23 28 14A13 13 0 0 0 2 14C2 23 15 37 15 37Z" fill="#dc2626" stroke="#fff" stroke-width="2"/><circle cx="15" cy="14" r="5" fill="#fff"/></svg>', iconSize: [30, 38], iconAnchor: [15, 37] })
      });
      pin.on('dragend', () => set(pin.getLatLng()));
      m.on('click', (e) => set(e.latlng));
      map = m;
    }).catch(() => (note = 'Peta gagal dimuat. Isi latitude dan longitude secara manual.'));
    return () => {
      gone = true;
      map?.remove();
    };
  });

  function set(p: Leaflet.LatLng) {
    const w = p.wrap();
    lat = Number(w.lat.toFixed(6));
    lng = Number(w.lng.toFixed(6));
  }

  function fit() {
    if (map && lat != null && lng != null) map.fitBounds(L.latLng(lat, lng).toBounds(2 * (radius || 1)), { maxZoom: 17 });
  }

  $effect(() => {
    if (!map) return;
    if (lat == null || lng == null) {
      pin.remove();
      area.remove();
    } else {
      pin.setLatLng([lat, lng]).addTo(map);
      area.setLatLng([lat, lng]).setRadius(radius || 1).addTo(map);
      if (radius !== fitted || !map.getBounds().contains([lat, lng])) fit();
    }
    fitted = radius;
  });

  async function search() {
    if (!q.trim() || searching) return;
    searching = true;
    note = '';
    places = [];
    try {
      const res = await fetch(`https://nominatim.openstreetmap.org/search?${new URLSearchParams({ q: q.trim(), format: 'jsonv2', limit: '5', countrycodes: 'id', 'accept-language': 'id' })}`);
      if (!res.ok) throw new Error();
      places = await res.json();
      if (!places.length) note = 'Alamat tidak ditemukan. Coba nama jalan atau kelurahan saja, lalu klik titik tepatnya di peta.';
    } catch {
      note = 'Pencarian alamat gagal. Coba lagi, atau klik langsung titiknya di peta.';
    } finally {
      searching = false;
    }
  }

  function pick(p: Place) {
    lat = Number(Number(p.lat).toFixed(6));
    lng = Number(Number(p.lon).toFixed(6));
    places = [];
    fit();
  }
</script>

<div class="space-y-2">
  <div class="flex items-start gap-2">
    <div class="min-w-0 flex-1">
      <label class="label" for="map-q">Cari alamat</label>
      <!-- Enter mencari alamat, bukan mengirim form induk. -->
      <input class="input" id="map-q" autocomplete="off" bind:value={q} onkeydown={(e) => { if (e.key === 'Enter') { e.preventDefault(); search(); } }} />
    </div>
    <button type="button" class="btn btn-outline" disabled={searching || !q.trim()} onclick={search}>Cari</button>
  </div>
  {#if places.length}
    <ul class="max-h-40 divide-y divide-slate-200 overflow-y-auto rounded-xl border border-slate-200 text-sm" aria-label="Hasil pencarian alamat">
      {#each places as p (p.place_id)}
        <li><button type="button" data-noicon class="w-full px-3 py-2 text-left hover:bg-slate-100" onclick={() => pick(p)}>{p.display_name}</button></li>
      {/each}
    </ul>
  {/if}
  <p class="text-xs text-slate-500" role="status">{note || 'Klik peta atau geser pin ke titik presensi. Lingkaran biru = radius yang diizinkan.'}</p>
  <div bind:this={box} class="isolate h-72 w-full rounded-xl border border-slate-200" role="application" aria-label="Peta titik presensi"></div>
</div>
