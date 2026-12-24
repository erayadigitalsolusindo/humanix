<script lang="ts" module>
  export type Settings = {
    face_required: boolean; face_threshold: number; late_fine_per_event: number; late_fine_per_minute: number;
    auto_checkout: boolean; auto_checkout_grace_minutes: number; max_work_hours: number;
  };
</script>

<script lang="ts">
  import { untrack } from 'svelte';
  import { act } from '#lib/act';
  import { api } from '#lib/api';
  import MoneyInput from '#lib/MoneyInput.svelte';

  let { settings = $bindable() }: { settings: Settings } = $props();
  let form = $state(untrack(() => ({ ...settings })));
  let busy = $state(false);

  async function save() {
    busy = true;
    await act(async () => { settings = await api<Settings>('/api/v1/attendance-settings', { method: 'PUT', body: JSON.stringify(form) }); form = { ...settings }; }, 'Pengaturan presensi disimpan.', 'Gagal menyimpan pengaturan presensi.');
    busy = false;
  }
</script>

<form class="card mt-4 max-w-3xl divide-y divide-slate-200" onsubmit={(e) => { e.preventDefault(); save(); }}>
  <fieldset class="grid items-start gap-3 p-5 sm:grid-cols-2">
    <legend class="float-left mb-1 font-semibold sm:col-span-2">Verifikasi wajah</legend>
    <label class="clear-both flex items-start gap-2 text-sm sm:col-span-2"><input type="checkbox" class="mt-1" bind:checked={form.face_required} /><span>Wajib verifikasi wajah<span class="block text-xs font-normal normal-case text-slate-500">Karyawan yang belum mendaftarkan wajah di aplikasi tidak bisa absen.</span></span></label>
    <div><label class="label" for="s-thr">Ambang kecocokan (0,20–0,90)</label><input class="input" id="s-thr" type="number" min="0.2" max="0.9" step="any" bind:value={form.face_threshold} required /></div>
    <p class="text-xs text-slate-500">Naikkan bila wajah orang lain lolos; turunkan bila pemilik wajah sering ditolak. Nilai awal 0,363.</p>
  </fieldset>
  <fieldset class="grid items-start gap-3 p-5 sm:grid-cols-2">
    <legend class="float-left mb-1 font-semibold sm:col-span-2">Denda keterlambatan</legend>
    <div class="clear-both"><label class="label" for="s-fine-ev">Per kejadian</label><MoneyInput class="input" id="s-fine-ev" bind:value={form.late_fine_per_event} /></div>
    <div><label class="label" for="s-fine-min">Per menit</label><MoneyInput class="input" id="s-fine-min" bind:value={form.late_fine_per_minute} /></div>
    <p class="text-xs text-slate-500 sm:col-span-2">Dipotong di payroll bulanan (TELAT). Isi 0 bila tanpa denda. Toleransi telat diatur per shift di Organisasi.</p>
  </fieldset>
  <fieldset class="grid items-start gap-3 p-5 sm:grid-cols-2">
    <legend class="float-left mb-1 font-semibold sm:col-span-2">Presensi pulang otomatis</legend>
    <label class="clear-both flex items-start gap-2 text-sm sm:col-span-2"><input type="checkbox" class="mt-1" bind:checked={form.auto_checkout} /><span>Tutup presensi yang lupa pulang<span class="block text-xs font-normal normal-case text-slate-500">Jam pulang diisi dengan jam akhir shift.</span></span></label>
    <div><label class="label" for="s-grace">Tunggu setelah shift (menit)</label><input class="input" id="s-grace" type="number" min="0" max="720" bind:value={form.auto_checkout_grace_minutes} required /></div>
    <div><label class="label" for="s-max">Batas jam kerja (jam)</label><input class="input" id="s-max" type="number" min="1" max="24" bind:value={form.max_work_hours} required /></div>
  </fieldset>
  <div class="flex justify-end p-4"><button class="btn btn-primary" disabled={busy}>Simpan pengaturan</button></div>
</form>
