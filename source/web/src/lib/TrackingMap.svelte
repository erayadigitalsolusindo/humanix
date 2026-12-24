<script lang="ts">
  // Peta live tracking: pin semua karyawan yang bertugas, atau rute satu sesi.
  import { onMount } from 'svelte';
  import type * as Leaflet from 'leaflet';
  import { initials } from '#lib/employee';
  import { osmMap } from '#lib/osm';
  import { clock, liveStatus, type Live, type Route } from '#lib/tracking';

  let { people = [], route = null, selected = null, onselect }: { people?: Live[]; route?: Route | null; selected?: string | null; onselect?: (id: string) => void } = $props();
  let box = $state<HTMLDivElement>();
  let map = $state.raw<Leaflet.Map>();
  let L: typeof Leaflet;
  let failed = $state(false);
  let fitted = false; // posisi peta hanya dipaskan sekali; pembaruan berikutnya tidak menggeser pandangan
  let focused: string | null = null;
  const pins = new Map<string, Leaflet.Marker>();

  onMount(() => {
    let gone = false;
    const ro = new ResizeObserver(() => map?.invalidateSize());
    import('leaflet').then((mod) => {
      if (gone || !box) return;
      L = mod;
      map = osmMap(L, box);
      ro.observe(box);
    }).catch(() => (failed = true));
    return () => { gone = true; ro.disconnect(); map?.remove(); };
  });

  // Isi pin dan keterangan dibuat sebagai elemen (textContent), bukan HTML, karena memuat nama dari data.
  function dot(text: string, color: string, size: number, ring = false) {
    const el = document.createElement('span');
    el.textContent = text;
    el.style.cssText = `display:grid;place-items:center;width:${size}px;height:${size}px;border-radius:50%;background:${color};color:#fff;font:600 ${size > 28 ? 12 : 11}px 'Plus Jakarta Sans',sans-serif;border:2px solid #fff;box-shadow:${ring ? '0 0 0 3px #2563eb,' : ''}0 2px 6px rgb(15 23 42/.45)`;
    return L.divIcon({ className: '', html: el, iconSize: [size, size] });
  }
  function tip(text: string) {
    const el = document.createElement('span');
    el.textContent = text;
    return el;
  }

  $effect(() => {
    if (!map || route) return;
    const m = map, live = people.filter((p) => p.last_lat != null && p.last_lng != null), ids = new Set(live.map((p) => p.session_id));
    for (const [id, pin] of pins) if (!ids.has(id)) { pin.remove(); pins.delete(id); }
    for (const p of live) {
      const st = liveStatus[p.status] ?? liveStatus.stale, at: [number, number] = [p.last_lat!, p.last_lng!], on = p.session_id === selected;
      let pin = pins.get(p.session_id);
      if (!pin) {
        pin = L.marker(at, { alt: p.employee_name, keyboard: true }).bindTooltip('', { direction: 'top', offset: [0, -16] }).addTo(m);
        pin.on('click', () => onselect?.(p.session_id));
        pins.set(p.session_id, pin);
      }
      pin.setLatLng(at).setIcon(dot(initials(p.employee_name), st.color, 34, on)).setZIndexOffset(on ? 1000 : 0);
      pin.setTooltipContent(tip(`${p.employee_name}, ${st.label.toLowerCase()}, ${clock(p.last_at)}${p.client_name ? `, di ${p.client_name}` : ''}`));
    }
    if (!fitted && live.length) { m.fitBounds(L.latLngBounds(live.map((p) => [p.last_lat!, p.last_lng!])), { padding: [48, 48], maxZoom: 16 }); fitted = true; }
    const sel = live.find((p) => p.session_id === selected);
    if (sel && selected !== focused) m.setView([sel.last_lat!, sel.last_lng!], Math.max(m.getZoom(), 16));
    else if (sel && !m.getBounds().contains([sel.last_lat!, sel.last_lng!])) m.panTo([sel.last_lat!, sel.last_lng!]);
    focused = sel ? selected : null;
  });

  $effect(() => {
    if (!map || !route) return;
    const line = route.points.map((p): [number, number] => [p.latitude, p.longitude]);
    const group = L.featureGroup();
    if (line.length > 1) L.polyline(line, { color: '#2563eb', weight: 4, opacity: 0.85 }).addTo(group);
    if (line.length) {
      L.marker(line[0], { icon: dot('A', '#15803d', 24), alt: 'Titik awal' }).bindTooltip(tip(`Mulai ${clock(route.points[0].recorded_at)}`)).addTo(group);
      const end = route.points[line.length - 1];
      if (line.length > 1) L.marker(line[line.length - 1], { icon: dot('B', '#dc2626', 24), alt: 'Titik terakhir' }).bindTooltip(tip(`Terakhir ${clock(end.recorded_at)}`)).addTo(group);
    }
    route.visits.forEach((v, i) => {
      if (v.latitude != null && v.longitude != null) L.marker([v.latitude, v.longitude], { icon: dot(String(i + 1), '#7c3aed', 28), alt: `Kunjungan ${i + 1}`, zIndexOffset: 500 }).bindTooltip(tip(`${v.client_name || 'Klien dihapus'}, ${clock(v.arrived_at)}`)).addTo(group);
    });
    group.addTo(map);
    if (group.getLayers().length) map.fitBounds(group.getBounds(), { padding: [40, 40], maxZoom: 17 });
    return () => { group.remove(); };
  });
</script>

{#if failed}<p class="grid h-full min-h-72 place-items-center p-6 text-center text-sm text-slate-500">Peta gagal dimuat. Periksa koneksi internet, lalu muat ulang halaman.</p>
{:else}<div bind:this={box} class="isolate h-full min-h-72 w-full" role="application" aria-label={route ? 'Peta rute perjalanan' : 'Peta posisi karyawan'}></div>{/if}
