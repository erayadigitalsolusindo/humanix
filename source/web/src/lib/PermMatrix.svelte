<script lang="ts" module>
  export type MatrixRole = { id: string; label: string; desc?: string; members?: number; locked?: string; permissions: string[] };
  export type MatrixGroup = { key: string; label: string; leaves: { key: string; label: string; acts: string[] }[] };
</script>

<script lang="ts">
  import type { Snippet } from 'svelte';

  // Matriks hak akses bergaya IAS (/settings/members), dipakai peran HR dan peran IAS.
  // Izin = "kunci:aksi". locked = alasan peran tidak bisa diubah.
  let {
    roles,
    tree,
    selected = $bindable(''),
    rename = false,
    onsave,
    nav,
    tools
  }: {
    roles: MatrixRole[];
    tree: MatrixGroup[];
    selected?: string;
    rename?: boolean;
    onsave: (id: string, permissions: string[], label: string) => Promise<boolean>; // true = tersimpan
    nav?: Snippet;
    tools?: Snippet<[MatrixRole]>;
  } = $props();

  const ACTIONS: [string, string, string][] = [['view', 'Lihat', 'eye'], ['create', 'Tambah', 'plus'], ['edit', 'Ubah', 'pencil'], ['delete', 'Hapus', 'trash-2'], ['approve', 'Setujui', 'check']];

  let edits = $state<Record<string, { label: string; perms: Set<string> }>>({}); // perubahan yang belum disimpan, per peran
  let collapsed = $state<Set<string>>(new Set());
  let find = $state('');
  let busy = $state(false);

  const cur = $derived(roles.find((r) => r.id === selected) ?? roles[0]);
  const rowKeys = (l: MatrixGroup['leaves'][number]) => l.acts.map((a) => `${l.key}:${a}`);
  const groupKeys = (g: MatrixGroup) => g.leaves.flatMap(rowKeys);
  const valid = $derived(new Set(tree.flatMap(groupKeys)));
  // Izin di luar katalog (mis. modul induk atau aksi lama) tidak ditampilkan dan tidak ikut disimpan.
  const base = (r: MatrixRole) => new Set(r.permissions.filter((k) => valid.has(k)));
  const sel = (r: MatrixRole) => edits[r.id]?.perms ?? base(r);
  const single = (g: MatrixGroup) => g.leaves.length === 1 && g.leaves[0].key === g.key;
  const has = (text: string) => text.toLowerCase().includes(find.trim().toLowerCase());
  const shown = $derived(tree.map((g) => (has(g.label) ? g : { ...g, leaves: g.leaves.filter((l) => has(l.label)) })).filter((g) => g.leaves.length));

  function tri(r: MatrixRole, keys: string[]) {
    const s = sel(r);
    const n = keys.filter((k) => s.has(k)).length;
    return n === 0 ? 0 : n === keys.length ? 2 : 1;
  }

  const edit = (r: MatrixRole) => edits[r.id] ?? { label: r.label, perms: base(r) };

  function setKeys(r: MatrixRole, keys: string[], on: boolean) {
    const e = edit(r);
    const perms = new Set(e.perms);
    for (const k of keys) if (on) perms.add(k); else perms.delete(k);
    edits[r.id] = { ...e, perms };
  }

  function toggleOpen(k: string) {
    const s = new Set(collapsed);
    if (!s.delete(k)) s.add(k);
    collapsed = s;
  }

  async function save(r: MatrixRole) {
    const e = edit(r);
    busy = true;
    try {
      if (await onsave(r.id, [...e.perms], e.label.trim())) delete edits[r.id];
    } finally {
      busy = false;
    }
  }
</script>

{#snippet box(r: MatrixRole, keys: string[], label: string)}
  {#if keys.length}
    {@const s = tri(r, keys)}
    <input type="checkbox" aria-label={label} checked={s === 2} indeterminate={s === 1} disabled={!!r.locked || busy} onchange={() => setKeys(r, keys, s !== 2)} />
  {:else}
    <span class="text-slate-300" aria-hidden="true">–</span>
  {/if}
{/snippet}

{#if cur}
  <div class="mt-4 grid items-start gap-4 lg:grid-cols-[16rem_1fr]">
    <div class="space-y-2">
      {#each roles as r (r.id)}
        {@const n = sel(r).size}
        <button
          type="button"
          data-noicon
          aria-pressed={cur.id === r.id}
          class="w-full rounded-xl border bg-white p-3 text-left hover:border-primary-400 {cur.id === r.id ? 'border-primary-600 ring-1 ring-primary-600' : 'border-slate-200'}"
          onclick={() => (selected = r.id)}
        >
          <span class="flex items-center justify-between gap-2">
            <span class="truncate font-medium">{r.label}</span>
            {#if edits[r.id]}<span class="h-2 w-2 flex-none rounded-full bg-amber-500" title="Belum disimpan"></span>{:else if r.locked}<i class="icon-lock text-slate-400" title={r.locked}></i>{/if}
          </span>
          <span class="mt-1 flex items-center justify-between text-xs normal-case text-slate-500">
            <span>{r.members === undefined ? '' : `${r.members} anggota`}</span><span>{n}/{valid.size} izin</span>
          </span>
          <span class="mt-1.5 block h-1 overflow-hidden rounded bg-slate-100"><span class="block h-full bg-primary-500" style="width:{Math.round((n / (valid.size || 1)) * 100)}%"></span></span>
        </button>
      {/each}
      {@render nav?.()}
    </div>

    <form class="min-w-0 rounded-xl border border-slate-200 bg-white" onsubmit={(e) => { e.preventDefault(); save(cur); }}>
      <div class="sticky top-0 z-10 flex flex-wrap items-center gap-2 rounded-t-xl border-b border-slate-200 bg-white p-3">
        <div class="min-w-48 flex-1">
          {#if rename && !cur.locked}
            <input
              class="input max-w-xs font-semibold"
              aria-label="Nama peran"
              title="Nama peran yang tampil di aplikasi"
              minlength="2"
              maxlength="50"
              required
              value={edit(cur).label}
              oninput={(e) => (edits[cur.id] = { ...edit(cur), label: e.currentTarget.value })}
            />
          {:else}
            <h2 class="font-semibold">{cur.label}</h2>
          {/if}
          {#if cur.desc}<p class="mt-1 text-xs text-slate-500">{cur.desc}</p>{/if}
        </div>
        <div class="relative">
          <i class="icon-search absolute left-2.5 top-2.5 text-slate-400" aria-hidden="true"></i>
          <input type="search" class="input w-44 !pl-8" placeholder="Cari menu…" aria-label="Cari menu" data-nofl bind:value={find} />
        </div>
        {#if cur.locked}
          <span class="flex items-center gap-1 rounded-lg bg-slate-100 px-3 py-1.5 text-xs text-slate-600"><i class="icon-lock" aria-hidden="true"></i>{cur.locked}</span>
        {:else}
          {@render tools?.(cur)}
          {#if edits[cur.id]}
            <button type="button" class="btn btn-outline" disabled={busy} onclick={() => delete edits[cur.id]}>Batal</button>
            <button class="btn btn-primary" disabled={busy}>{busy ? 'Menyimpan…' : 'Simpan'}</button>
          {/if}
        {/if}
      </div>
      <div class="overflow-x-auto">
        <table class="w-full text-sm" data-nofilter>
          <thead class="bg-slate-50 text-xs text-slate-500">
            <tr>
              <th class="px-3 py-2 text-left">Menu</th>
              {#each ACTIONS as [a, label, icon] (a)}<th class="w-20 px-2 py-2 text-center"><i class="icon-{icon} mr-1" aria-hidden="true"></i>{label}</th>{/each}
              <th class="w-16 px-2 py-2 text-center">Semua</th>
            </tr>
          </thead>
          <tbody>
            {#each shown as g (g.key)}
              {@const all = groupKeys(g)}
              <tr class="border-t border-slate-200 bg-slate-50 font-medium">
                <td class="px-3 py-2">
                  <div class="flex items-center gap-2">
                    {#if single(g)}<span class="w-5"></span>{:else}
                      <button type="button" data-noicon class="grid h-5 w-5 place-items-center rounded hover:bg-slate-200" aria-label="Buka/tutup {g.label}" aria-expanded={!collapsed.has(g.key)} onclick={() => toggleOpen(g.key)}><i class="icon-chevron-down transition {collapsed.has(g.key) ? '-rotate-90' : ''}"></i></button>
                    {/if}
                    {g.label}
                    <span class="rounded-full bg-white px-2 text-[10px] font-normal text-slate-500 ring-1 ring-slate-200">{all.filter((k) => sel(cur).has(k)).length}/{all.length}</span>
                  </div>
                </td>
                {#each ACTIONS as [a, label] (a)}<td class="px-2 text-center">{@render box(cur, all.filter((k) => k.endsWith(`:${a}`)), `${g.label}: ${label}`)}</td>{/each}
                <td class="px-2 text-center">{@render box(cur, all, `${g.label}: semua`)}</td>
              </tr>
              {#if !single(g) && !collapsed.has(g.key)}
                {#each g.leaves as l (l.key)}
                  <tr class="border-t border-slate-200 hover:bg-slate-50">
                    <td class="py-1.5 pl-10 pr-3 text-slate-700">{l.label}</td>
                    {#each ACTIONS as [a, label] (a)}<td class="px-2 text-center">{@render box(cur, l.acts.includes(a) ? [`${l.key}:${a}`] : [], `${l.label}: ${label}`)}</td>{/each}
                    <td class="px-2 text-center">{@render box(cur, rowKeys(l), `${l.label}: semua`)}</td>
                  </tr>
                {/each}
              {/if}
            {:else}
              <tr><td colspan="7" class="px-3 py-8 text-center text-slate-400">Tidak ada menu yang cocok.</td></tr>
            {/each}
          </tbody>
        </table>
      </div>
    </form>
  </div>
{/if}
