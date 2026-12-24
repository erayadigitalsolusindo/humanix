<script lang="ts">
  // Bagan pohon organisasi: perusahaan → departemen → sub-departemen, jabatan di dalam kartu, klik untuk melihat anggota.
  import { onMount } from 'svelte';
  import { errText } from '#lib/act';
  import { auth } from '#lib/auth.svelte';
  import { activeEmployees, initials } from '#lib/employee';
  import { orgChart, type ChartDepartment, type ChartNode, type ChartPerson, type ChartPosition, type ChartRoleNode } from '#lib/orgChart';

  let { departments, positions, onclose }: { departments: ChartDepartment[]; positions: ChartPosition[]; onclose: () => void } = $props();

  const canPeople = auth.can('employees', 'view');
  let people = $state.raw<ChartPerson[]>([]);
  let loading = $state(canPeople);
  let error = $state('');
  // dept null = seluruh perusahaan; role null = semua jabatan di departemen itu.
  let picked = $state<{ dept: string | null; role: string | null } | null>(null);

  const modal = (el: HTMLDialogElement) => el.showModal();
  const tree = $derived(orgChart(departments, positions, people));
  const byId = $derived(new Map(people.map((p) => [p.id, p])));
  const reports = $derived(Map.groupBy(people, (p) => p.supervisor_id));
  const detail = $derived.by(() => {
    if (!picked) return null;
    if (picked.dept === null) return { name: auth.activeCompany?.name ?? 'Perusahaan', groups: [{ id: 'all', name: 'Semua karyawan', people }] };
    const n = find(tree, picked.dept);
    return n && { name: n.name, groups: picked.role === null ? n.roles : n.roles.filter((r) => r.id === picked!.role) };
  });
  function find(list: ChartNode[], id: string): ChartNode | undefined {
    for (const n of list) {
      const hit = n.id === id ? n : find(n.children, id);
      if (hit) return hit;
    }
  }
  const isPicked = (dept: string | null, role: string | null) => picked?.dept === dept && picked.role === role;
  const count = (n: number) => (loading ? '…' : canPeople && !error ? `${n} orang` : '');

  async function load() {
    loading = true;
    error = '';
    try {
      people = await activeEmployees<ChartPerson>();
    } catch (err) {
      error = errText(err, 'Gagal memuat karyawan.');
    } finally {
      loading = false;
    }
  }
  onMount(() => {
    if (canPeople) load();
  });

  // Bagan lebar: mulai dari tengah supaya perusahaan langsung terlihat.
  let area = $state<HTMLDivElement>();
  $effect(() => {
    if (!loading && area) area.scrollLeft = (area.scrollWidth - area.clientWidth) / 2;
  });
</script>

{#snippet role(dept: string, r: ChartRoleNode)}
  <div class="role">
    <button type="button" data-noicon aria-pressed={isPicked(dept, r.id)} onclick={() => (picked = { dept, role: r.id })}
      class="flex w-full items-start justify-between gap-3 px-3 py-1.5 text-left text-sm leading-5 hover:bg-slate-100 {isPicked(dept, r.id) ? 'bg-primary-100 font-medium' : ''}">
      <span class="normal-case {r.id ? '' : 'text-slate-500'}">{r.name}</span>
      <span class="shrink-0 text-xs normal-case leading-5 text-slate-500">{!loading && canPeople && !error && !r.people.length ? 'kosong' : count(r.people.length)}</span>
    </button>
    {#if r.children.length}<div class="subs">{#each r.children as c (c.id)}{@render role(dept, c)}{/each}</div>{/if}
  </div>
{/snippet}

{#snippet branch(n: ChartNode)}
  <li>
    <div class="node overflow-hidden rounded-xl border bg-white text-left shadow-sm {picked?.dept === n.id ? 'border-primary-600' : 'border-slate-200'}">
      <button type="button" data-noicon aria-pressed={isPicked(n.id, null)} onclick={() => (picked = { dept: n.id, role: null })}
        class="flex w-full items-center justify-between gap-3 px-3 py-2.5 text-left hover:bg-primary-100 {isPicked(n.id, null) ? 'bg-primary-100' : 'bg-primary-50'}">
        <span class="text-sm font-semibold normal-case text-primary-900">{n.name}</span>
        <span class="shrink-0 text-xs normal-case text-slate-500">{count(n.people.length)}</span>
      </button>
      {#if n.roleTree.length}<div class="border-t border-slate-100 py-1">{#each n.roleTree as r (r.id)}{@render role(n.id, r)}{/each}</div>{/if}
    </div>
    {#if n.children.length}<ul>{#each n.children as c (c.id)}{@render branch(c)}{/each}</ul>{/if}
  </li>
{/snippet}

<dialog {@attach modal} aria-labelledby="oc-title" class="m-auto h-[92vh] max-h-none w-[96vw] max-w-none overflow-hidden rounded-2xl border border-slate-200 bg-white p-0 text-slate-800 shadow-2xl backdrop:bg-slate-950/40" {onclose}>
  <div class="flex h-full flex-col">
    <header class="flex items-start justify-between gap-3 border-b border-slate-200 px-5 py-3">
      <div>
        <h2 id="oc-title" class="font-semibold">Struktur organisasi</h2>
        <p class="text-sm text-slate-500">Klik departemen atau jabatan untuk melihat anggotanya.</p>
      </div>
      <button class="btn btn-ghost btn-icon" data-noicon aria-label="Tutup" onclick={onclose}><i class="icon-x" aria-hidden="true"></i></button>
    </header>
    {#if error}<p class="border-b border-slate-200 px-5 py-2 text-sm text-danger" role="alert">{error} <button class="btn btn-outline btn-sm ml-2" onclick={load}>Muat ulang</button></p>{/if}

    <div class="flex min-h-0 flex-1 flex-col lg:flex-row">
      <div bind:this={area} class="min-h-0 min-w-0 flex-1 overflow-auto bg-slate-50 p-6" aria-busy={loading}>
        <ul class="tree mx-auto w-max">
          <li>
            <button type="button" data-noicon aria-pressed={isPicked(null, null)} onclick={() => (picked = { dept: null, role: null })} class="node rounded-xl bg-primary-800 px-4 py-3 text-center text-[#fff] shadow-sm hover:opacity-90">
              <span class="block text-sm font-semibold normal-case">{auth.activeCompany?.name ?? 'Perusahaan'}</span>
              <span class="block text-xs normal-case opacity-80">{count(people.length)}</span>
            </button>
            {#if tree.length}<ul>{#each tree as n (n.id)}{@render branch(n)}{/each}</ul>{/if}
          </li>
        </ul>
        {#if !tree.length && !loading}<p class="mt-6 text-center text-sm text-slate-500">Belum ada departemen. Tambahkan dulu di tab Departemen.</p>{/if}
      </div>

      {#if detail}
        <aside class="max-h-[45%] shrink-0 overflow-y-auto border-t border-slate-200 p-4 lg:max-h-none lg:w-80 lg:border-l lg:border-t-0" aria-live="polite">
          <h3 class="font-semibold normal-case">{detail.name}</h3>
          {#if !canPeople}
            <p class="mt-2 text-sm text-slate-500">Peran Anda tidak memiliki izin melihat data karyawan.</p>
          {:else if loading}
            <p class="mt-2 text-sm text-slate-500">Memuat…</p>
          {:else if !error}
            {#each detail.groups as g (g.id)}
              <h4 class="mt-4 flex justify-between text-sm font-medium normal-case">{g.name}<span class="font-normal text-slate-500">{g.people.length} orang</span></h4>
              {#each g.people as p (p.id)}
                {@const boss = p.supervisor_id ? byId.get(p.supervisor_id) : undefined}
                {@const under = reports.get(p.id)?.length ?? 0}
                <div class="flex items-center gap-3 border-t border-slate-100 py-2">
                  <span class="flex h-8 w-8 shrink-0 items-center justify-center rounded-full bg-primary-100 text-xs font-semibold text-primary-900" aria-hidden="true">{initials(p.name)}</span>
                  <div class="min-w-0 text-sm">
                    <a class="block truncate font-medium hover:underline" href="/employees/{p.id}">{p.name}</a>
                    <p class="text-xs text-slate-500">{boss ? `Atasan: ${boss.name}` : 'Tanpa atasan langsung'}{under ? ` · membawahi ${under} orang` : ''}</p>
                  </div>
                </div>
              {:else}
                <p class="border-t border-slate-100 py-2 text-sm text-slate-500">Belum ada karyawan aktif.</p>
              {/each}
            {:else}
              <p class="mt-2 text-sm text-slate-500">Belum ada jabatan atau karyawan aktif.</p>
            {/each}
          {/if}
        </aside>
      {/if}
    </div>
  </div>
</dialog>

<style>
  /* Garis kendali: batang turun dari induk, garis mendatar antar saudara, batang turun ke tiap anak. */
  .tree, .tree ul { display: flex; justify-content: center; list-style: none; margin: 0; padding: 0; }
  .tree { margin-inline: auto; }
  /* margin, bukan padding: dreams.css memaksa padding ul = 0. */
  .tree ul { position: relative; margin-top: 1.5rem; }
  .tree ul::before { content: ''; position: absolute; top: -1.5rem; left: 50%; height: 1.5rem; border-left: 2px solid var(--color-primary-400); transform: translateX(-1px); }
  .tree li { position: relative; display: flex; flex-direction: column; align-items: center; margin: 0; padding: 0; }
  .tree ul > li { padding: 1.5rem 0.75rem 0; }
  .tree ul > li::before { content: ''; position: absolute; top: 0; left: 50%; height: 1.5rem; border-left: 2px solid var(--color-primary-400); transform: translateX(-1px); }
  .tree ul > li:not(:only-child)::after { content: ''; position: absolute; top: -1px; left: 0; right: 0; border-top: 2px solid var(--color-primary-400); }
  .tree ul > li:first-child::after { left: calc(50% - 1px); }
  .tree ul > li:last-child::after { right: calc(50% - 1px); }
  .node { width: max-content; min-width: 14rem; max-width: 22rem; }
  /* Jenjang jabatan di dalam kartu: garis turun di kiri, siku ke tiap jabatan bawahan. */
  .subs { margin-left: 1.1rem; }
  .subs > .role { position: relative; padding-left: 0.5rem; }
  .subs > .role::before { content: ''; position: absolute; top: 0; bottom: 0; left: 0; border-left: 2px solid var(--color-primary-300); }
  .subs > .role:last-child::before { bottom: auto; height: 1rem; }
  .subs > .role::after { content: ''; position: absolute; top: 1rem; left: 0; width: 0.75rem; border-top: 2px solid var(--color-primary-300); }
</style>
