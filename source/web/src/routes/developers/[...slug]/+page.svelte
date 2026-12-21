<script lang="ts">
  import { onMount } from 'svelte';
  import { goto } from '$app/navigation';
  import { page } from '$app/state';
  import { API_BASE } from '#lib/tokens';
  import {
    canonicalQuery,
    errorCodes,
    groups,
    hmacHex,
    languages,
    sample,
    sha256Hex,
    type Endpoint,
    type Lang
  } from '#lib/devdocs';

  const guides = [
    { slug: '', title: 'Ikhtisar' },
    { slug: 'quickstart', title: 'Mulai Cepat' },
    { slug: 'auth', title: 'Autentikasi HMAC' },
    { slug: 'playground', title: 'Signature Playground' },
    { slug: 'errors', title: 'Kode Galat' },
    { slug: 'limits', title: 'Batas & Keamanan' },
    { slug: 'conventions', title: 'Konvensi Data' },
    { slug: 'khanza', title: 'Integrasi SIMRS Khanza' }
  ];

  let slug = $derived(page.params.slug ?? '');
  let group = $derived(slug.startsWith('api/') ? groups.find((g) => g.id === slug.slice(4)) : undefined);
  let base = $state('https://hr.erayadigital.co.id');
  let light = $state(false);
  let lang = $state<Lang>('cURL');
  let search = $state('');
  let open = $state<Record<string, boolean>>({});
  let copied = $state('');
  let navOpen = $state(false);

  let total = groups.reduce((n, g) => n + g.endpoints.length, 0);
  let hits = $derived(
    search.trim()
      ? groups.flatMap((g) =>
          g.endpoints
            .filter((e) => `${e.method} ${e.path} ${e.title}`.toLowerCase().includes(search.trim().toLowerCase()))
            .map((e) => ({ g, e }))
        )
      : []
  );

  onMount(() => {
    base = API_BASE || location.origin;
    try {
      light = localStorage.getItem('eraya-dev-theme') === 'light';
      const l = localStorage.getItem('eraya-dev-lang') as Lang | null;
      if (l && languages.includes(l)) lang = l;
    } catch {
      /* abaikan */
    }
  });

  $effect(() => {
    // Buka endpoint pertama tiap grup secara bawaan.
    if (group && open[group.endpoints[0].id] === undefined) open[group.endpoints[0].id] = true;
  });

  function setLang(l: Lang) {
    lang = l;
    try {
      localStorage.setItem('eraya-dev-lang', l);
    } catch {
      /* abaikan */
    }
  }

  function toggleTheme() {
    light = !light;
    try {
      localStorage.setItem('eraya-dev-theme', light ? 'light' : 'dark');
    } catch {
      /* abaikan */
    }
  }

  async function copy(id: string, text: string) {
    await navigator.clipboard.writeText(text);
    copied = id;
    setTimeout(() => copied === id && (copied = ''), 1500);
  }

  function go(to: string, anchor = '') {
    navOpen = false;
    search = '';
    void goto(`/developers${to ? '/' + to : ''}${anchor ? '#' + anchor : ''}`);
    if (anchor) open[anchor] = true;
    if (!anchor) scrollTo({ top: 0 });
  }

  const errMap = Object.fromEntries(errorCodes.map((x) => [x[1], x]));
  const pretty = (v: unknown) => JSON.stringify(v, null, 2);

  // ---------- playground ----------
  const vector = {
    secret: 'sk_test_0123456789abcdef',
    method: 'GET',
    path: '/ext/v1/items',
    query: 'outlet_id=a b\nfrom=2026-10-01\nto=2026-10-31',
    body: '',
    ts: '1760000000',
    nonce: 'nonce-0123456789abcdef'
  };
  let pg = $state({
    secret: 'hs_contoh_secret_jangan_dipakai',
    method: 'POST',
    path: '/api/ext/v1/auth/login',
    query: '',
    body: '{"username":"PGW001","password":"RahasiaPegawai1!"}',
    ts: String(Math.floor(Date.now() / 1000)),
    nonce: crypto.randomUUID() as string
  });
  let pgOut = $state({ canonical: '', bodyHash: '', signature: '' });
  $effect(() => {
    const p = { ...pg };
    const pairs = p.query
      .split('\n')
      .map((l) => l.trim())
      .filter(Boolean)
      .map((l) => {
        const i = l.indexOf('=');
        return (i < 0 ? [l, ''] : [l.slice(0, i), l.slice(i + 1)]) as [string, string];
      });
    void (async () => {
      const bodyHash = await sha256Hex(p.body);
      const canonical = ['HMAC-SHA256', p.method.toUpperCase(), p.path, canonicalQuery(pairs), p.ts, p.nonce, bodyHash].join('\n');
      pgOut = { canonical, bodyHash, signature: await hmacHex(p.secret, canonical) };
    })();
  });
</script>

<svelte:head><title>Eraya HR API · Dokumentasi</title></svelte:head>

{#snippet code(id: string, label: string, text: string)}
  <div class="code">
    <div class="code-head">
      <span class="dots"><i></i><i></i><i></i></span>
      <span class="code-label">{label}</span>
      <button class="copy" onclick={() => copy(id, text)}>{copied === id ? 'Tersalin' : 'Salin'}</button>
    </div>
    <pre><code>{text}</code></pre>
  </div>
{/snippet}

{#snippet langCode(id: string, e: { method: string; path: string; query?: Record<string, string>; body?: unknown })}
  <div class="code">
    <div class="code-head">
      <span class="dots"><i></i><i></i><i></i></span>
      <div class="tabs">
        {#each languages as l (l)}
          <button class={{ active: lang === l }} onclick={() => setLang(l)}>{l}</button>
        {/each}
      </div>
      <button class="copy" onclick={() => copy(id, sample(lang, base, e))}>{copied === id ? 'Tersalin' : 'Salin'}</button>
    </div>
    <pre><code>{sample(lang, base, e)}</code></pre>
  </div>
{/snippet}

{#snippet endpoint(e: Endpoint)}
  <section class="ep" id={e.id}>
    <button class="ep-head" onclick={() => (open[e.id] = !open[e.id])} aria-expanded={!!open[e.id]}>
      <span class="method m-{e.method.toLowerCase()}">{e.method}</span>
      <code class="ep-path">{e.path}</code>
      <span class="ep-title">{e.title}</span>
      <span class="chev">{open[e.id] ? '▴' : '▾'}</span>
    </button>
    {#if open[e.id]}
      <div class="ep-body">
        <div>
          <h3>{e.title}</h3>
          <p class="muted">{e.desc}</p>
          <div class="chips">
            <span class="chip chip-accent">{e.auth === 'HMAC' ? 'HMAC' : 'Bearer (sesi HR)'}</span>
            {#if e.scope}<span class="chip">{e.auth === 'HMAC' ? 'scope' : 'izin'}: <code>{e.scope}</code></span>{/if}
          </div>
          {#if e.params.length}
            <h4>Parameter</h4>
            <div class="tbl">
              <table>
                <thead><tr><th>Nama</th><th>Di</th><th>Tipe</th><th>Keterangan</th></tr></thead>
                <tbody>
                  {#each e.params as p (p.name)}
                    <tr>
                      <td><code>{p.name}</code>{#if p.required}<span class="req">wajib</span>{/if}</td>
                      <td class="muted">{p.in}</td>
                      <td class="muted mono">{p.type}</td>
                      <td>{p.desc}</td>
                    </tr>
                  {/each}
                </tbody>
              </table>
            </div>
          {/if}
          {#if e.errors?.length}
            <h4>Galat khusus</h4>
            <ul class="list">
              {#each e.errors as c (c)}
                <li><code>{c}</code> <span class="muted">({errMap[c]?.[0]})</span> — {errMap[c]?.[2]}</li>
              {/each}
            </ul>
          {/if}
          {#if e.notes?.length}
            <h4>Catatan</h4>
            <ul class="list">
              {#each e.notes as n (n)}<li>{n}</li>{/each}
            </ul>
          {/if}
        </div>
        <div class="stack">
          {#if e.auth === 'HMAC'}
            {@render langCode(e.id + '-code', { method: e.method, path: e.path, query: e.example.query, body: e.example.body })}
          {:else}
            {@render code(e.id + '-code', 'cURL (Bearer)', `curl -sS -X ${e.method} "${base}${e.path}" \\\n  -H "Authorization: Bearer $ACCESS_TOKEN"${e.example.body ? ` \\\n  -H "Content-Type: application/json" \\\n  -d '${JSON.stringify(e.example.body)}'` : ''}`)}
          {/if}
          <p class="resp-label">Contoh respons <span class="chip chip-ok">{e.status}</span></p>
          {@render code(e.id + '-resp', 'application/json', e.response === null ? '(tanpa body)' : pretty(e.response))}
        </div>
      </div>
    {/if}
  </section>
{/snippet}

<div class={["dev", { light }]}>
  <header class="top">
    <button class="burger" aria-label="Menu" onclick={() => (navOpen = !navOpen)}>☰</button>
    <a class="brand" href="/developers" onclick={(ev) => { ev.preventDefault(); go(''); }}>
      <span class="logo">E</span> Eraya HR API
    </a>
    <span class="pill">API Documentation</span>
    <div class="search">
      <input type="search" placeholder="Cari endpoint…" bind:value={search} aria-label="Cari endpoint" />
      {#if hits.length}
        <div class="hits">
          {#each hits as h (h.e.id)}
            <button onclick={() => go('api/' + h.g.id, h.e.id)}>
              <span class="method m-{h.e.method.toLowerCase()}">{h.e.method}</span>
              <code>{h.e.path}</code>
              <span class="muted">{h.e.title}</span>
            </button>
          {/each}
        </div>
      {/if}
    </div>
    <span class="pill mono base" title="Base URL">{base}</span>
    <button class="icon-btn" aria-label="Ganti tema" onclick={toggleTheme}>{light ? '☾' : '☀'}</button>
  </header>

  <div class="shell">
    <nav class={["side", { open: navOpen }]} aria-label="Menu">
      <p class="side-h">Panduan</p>
      {#each guides as g (g.slug)}
        <button class={["side-link", { active: slug === g.slug }]} onclick={() => go(g.slug)}>{g.title}</button>
      {/each}
      <p class="side-h">Referensi API</p>
      {#each groups as g (g.id)}
        <button class={["side-link", { active: slug === 'api/' + g.id }]} onclick={() => go('api/' + g.id)}>
          {g.title} <span class="count">{g.endpoints.length}</span>
        </button>
      {/each}
    </nav>

    <main class="main">
      {#if group}
        <h1>{group.title}</h1>
        <p class="lead">{group.desc} <span class="chip">{group.endpoints.length} endpoint</span></p>
        {#each group.endpoints as e (e.id)}{@render endpoint(e)}{/each}
      {:else if slug === ''}
        <p class="eyebrow"><span class="dot"></span> REST API · JSON · HMAC-SHA256</p>
        <h1 class="hero">Eraya HR API<br /><span class="grad">Hubungkan aplikasi Anda dengan data SDM yang aman.</span></h1>
        <p class="lead">
          Satu API untuk aplikasi lain — SIMRS Khanza, ERP, portal internal — memakai akun Eraya HR untuk login, membaca master karyawan, dan rekap kehadiran.
        </p>
        <div class="row">
          <button class="btn-primary" onclick={() => go('quickstart')}>Mulai Cepat</button>
          <button class="btn-outline" onclick={() => go('auth')}>Autentikasi HMAC</button>
          <button class="btn-outline" onclick={() => go('khanza')}>Integrasi Khanza</button>
        </div>
        <div class="stats">
          <div><b>{total}</b><span>Endpoint</span></div>
          <div><b>{groups.length}</b><span>Modul</span></div>
          <div><b>HMAC</b><span>Setiap permintaan ditandatangani</span></div>
        </div>
        {@render code('hero-req', 'request', `curl -sS "${base}/api/ext/v1/employees?q=budi" \\\n  -H "X-Api-Key: hk_7q2k…" \\\n  -H "X-Api-Timestamp: 1766300000" \\\n  -H "X-Api-Nonce: 3f9c0d2e…e1" \\\n  -H "X-Api-Signature: 4bc13d…1366"`)}
        {@render code('hero-resp', 'response', pretty({ data: [{ employee_no: 'PGW001', name: 'Budi Santoso', department_name: 'Instalasi Rawat Jalan', status: 'active' }], total: 1, page: 1, limit: 50 }))}
        <h2>Ikhtisar</h2>
        <div class="cards">
          <div class="card"><b>REST + JSON</b><p>Resource berbasis path, metode HTTP standar, body JSON, dan kode status yang benar.</p></div>
          <div class="card"><b>Tanda tangan HMAC</b><p>Setiap permintaan ditandatangani secret Anda. Body, path, query, dan waktu terlindung dari perubahan dan replay.</p></div>
          <div class="card"><b>IP allowlist</b><p>Kredensial bisa dibatasi ke IP/CIDR server Anda. Secret yang bocor tidak berguna dari tempat lain.</p></div>
          <div class="card"><b>Scope per kredensial</b><p>Setiap kredensial milik satu perusahaan dan hanya bisa memanggil endpoint sesuai scope-nya.</p></div>
        </div>
        <h2>Autentikasi HMAC</h2>
        {@render langCode('ov-code', { method: 'GET', path: '/api/ext/v1/ping' })}
      {:else if slug === 'quickstart'}
        <h1>Mulai Cepat</h1>
        <p class="lead">Empat langkah dari nol sampai panggilan pertama.</p>
        <ol class="steps">
          <li><b>Minta kredensial.</b> Admin HR membuka <em>Pengaturan → REST API</em> di Eraya HR, membuat kredensial dengan scope yang perlu, lalu memberikan Key ID (<code>hk_…</code>) dan Secret (<code>hs_…</code>). Secret hanya tampil sekali; simpan di environment/konfigurasi server, jangan di kode sumber.</li>
          <li><b>Daftarkan IP server.</b> Berikan IP publik server Anda (CIDR boleh). Permintaan dari IP lain ditolak 403 <code>HR-EXT-007</code>. Kosong = semua IP (tidak disarankan untuk produksi).</li>
          <li><b>Tandatangani permintaan.</b> Susun string kanonik, hitung HMAC-SHA256 dengan secret, kirim empat header <code>X-Api-*</code>. Pakai <button class="link" onclick={() => go('playground')}>playground</button> dan vektor uji untuk memeriksa implementasi Anda.</li>
          <li><b>Panggil endpoint.</b> Kirim ke Base URL + path endpoint (mis. <code>/api/ext/v1/ping</code>). Contoh kode siap salin ada di setiap endpoint.</li>
        </ol>
        {@render langCode('qs-code', { method: 'GET', path: '/api/ext/v1/ping' })}
      {:else if slug === 'auth'}
        <h1>Autentikasi HMAC</h1>
        <p class="lead">Setiap permintaan ke <code>/api/ext/v1</code> membawa empat header. Server menghitung ulang tanda tangan dari apa yang diterimanya; beda satu karakter, permintaan ditolak.</p>
        <h2>Header wajib</h2>
        <div class="tbl">
          <table>
            <thead><tr><th>Header</th><th>Nilai</th></tr></thead>
            <tbody>
              <tr><td><code>X-Api-Key</code></td><td>Key ID kredensial (diawali <code>hk_</code>).</td></tr>
              <tr><td><code>X-Api-Timestamp</code></td><td>Waktu sekarang dalam detik unix. Toleransi ±5 menit — sinkronkan jam server (NTP).</td></tr>
              <tr><td><code>X-Api-Nonce</code></td><td>String acak 16–64 karakter <code>[A-Za-z0-9_-]</code>, unik per permintaan. Nonce yang dipakai ulang ditolak (<code>HR-EXT-009</code>).</td></tr>
              <tr><td><code>X-Api-Signature</code></td><td>HMAC-SHA256 dari string kanonik, heksadesimal huruf kecil (64 karakter).</td></tr>
            </tbody>
          </table>
        </div>
        <h2>String kanonik</h2>
        <p>Tujuh baris dipisah newline (<code>\n</code>), tanpa newline di akhir:</p>
        <div class="tbl">
          <table>
            <tbody>
              <tr><td>1</td><td><code>HMAC-SHA256</code></td><td>Konstanta HMAC-SHA256</td></tr>
              <tr><td>2</td><td><code>METHOD</code></td><td>Metode HTTP huruf besar</td></tr>
              <tr><td>3</td><td><code>PATH</code></td><td>Path persis seperti dikirim, termasuk <code>/api/ext/v1</code>, tanpa query</td></tr>
              <tr><td>4</td><td><code>QUERY</code></td><td>Query kanonik: parameter diurutkan menurut nama lalu nilai, nama & nilai di-encode seperti <code>QueryEscape</code> (spasi menjadi <code>+</code>). Kosong bila tanpa query</td></tr>
              <tr><td>5</td><td><code>TIMESTAMP</code></td><td>Nilai header X-Api-Timestamp</td></tr>
              <tr><td>6</td><td><code>NONCE</code></td><td>Nilai header X-Api-Nonce</td></tr>
              <tr><td>7</td><td><code>BODY_SHA256</code></td><td>SHA-256 heks dari body mentah (body kosong tetap di-hash)</td></tr>
            </tbody>
          </table>
        </div>
        {@render code('formula', 'formula', 'signature = hex( HMAC-SHA256( secret, canonical_string ) )')}
        <h2>Vektor uji</h2>
        <p>Hitung tanda tangan input di bawah dengan kode Anda. Hasilnya harus sama persis; bila sama, implementasi Anda benar. (Skema ini identik dengan ARUS API, jadi klien ARUS yang sudah ada bisa dipakai ulang.)</p>
        {@render code('tv-secret', 'secret', vector.secret)}
        {@render code('tv-sts', 'string-to-sign', `HMAC-SHA256\nGET\n/ext/v1/items\nfrom=2026-10-01&outlet_id=a+b&to=2026-10-31\n1760000000\nnonce-0123456789abcdef\ne3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855`)}
        {@render code('tv-sig', 'X-Api-Signature', '79474419417fd5fba4e79c8dbd1a0774fadd3ff0980c72ddf159bbbfeecae56a')}
        <button class="btn-outline" onclick={() => { pg = { ...vector }; go('playground'); }}>Verifikasi di browser</button>
        <h2>Contoh lengkap</h2>
        {@render langCode('auth-code', { method: 'GET', path: '/api/ext/v1/employees', query: { q: 'budi santoso', limit: '20' } })}
      {:else if slug === 'playground'}
        <h1>Signature Playground</h1>
        <p class="lead">Susun permintaan dan lihat string kanonik serta tanda tangannya secara langsung. Semua dihitung di browser Anda; secret tidak dikirim ke mana pun.</p>
        <div class="pg">
          <div class="form">
            <label>Secret (uji)<input bind:value={pg.secret} /></label>
            <div class="two">
              <label>Metode
                <select bind:value={pg.method}>{#each ['GET', 'POST', 'PUT', 'DELETE'] as m (m)}<option>{m}</option>{/each}</select>
              </label>
              <label>Path<input bind:value={pg.path} /></label>
            </div>
            <label>Query (satu per baris: nama=nilai)<textarea rows="3" bind:value={pg.query}></textarea></label>
            <label>Body JSON<textarea rows="4" bind:value={pg.body}></textarea></label>
            <div class="two">
              <label>Timestamp<input bind:value={pg.ts} /></label>
              <label>Nonce<input bind:value={pg.nonce} /></label>
            </div>
            <div class="row">
              <button class="btn-outline" onclick={() => (pg.ts = String(Math.floor(Date.now() / 1000)))}>Sekarang</button>
              <button class="btn-outline" onclick={() => (pg.nonce = crypto.randomUUID())}>Nonce baru</button>
              <button class="btn-outline" onclick={() => (pg = { ...vector })}>Muat vektor uji</button>
            </div>
          </div>
          <div class="stack">
            {@render code('pg-sts', 'string-to-sign', pgOut.canonical)}
            {@render code('pg-hash', 'body sha256', pgOut.bodyHash)}
            {@render code('pg-sig', 'X-Api-Signature', pgOut.signature)}
            {#if pg.secret === vector.secret && pg.ts === vector.ts}
              <p class="muted">{pgOut.signature === '79474419417fd5fba4e79c8dbd1a0774fadd3ff0980c72ddf159bbbfeecae56a' ? '✓ Cocok dengan vektor uji.' : 'Belum cocok dengan vektor uji.'}</p>
            {/if}
          </div>
        </div>
      {:else if slug === 'errors'}
        <h1>Kode Galat</h1>
        <p class="lead">Semua galat berupa JSON dengan status HTTP yang sesuai. Tampilkan <code>error.message</code> (bahasa Indonesia) ke pengguna; percabangkan logika berdasarkan <code>error.code</code>.</p>
        {@render code('err-shape', 'application/json', pretty({ error: { code: 'HR-EXT-005', message: 'Kredensial atau tanda tangan tidak valid.', details: {} } }))}
        <div class="tbl">
          <table>
            <thead><tr><th>Status</th><th>Kode</th><th>Arti</th></tr></thead>
            <tbody>
              {#each errorCodes as [s, c, m] (c)}
                <tr><td class="mono">{s}</td><td><code>{c}</code></td><td>{m}</td></tr>
              {/each}
            </tbody>
          </table>
        </div>
      {:else if slug === 'limits'}
        <h1>Batas & Keamanan</h1>
        <dl class="dl">
          <dt>IP allowlist</dt><dd>Kredensial bisa dibatasi ke IP/CIDR tertentu (IPv4 & IPv6). Bila IP server berubah, minta admin HR memperbaruinya sebelum pindah.</dd>
          <dt>Batas permintaan</dt><dd>Per kredensial per menit, diatur admin (bawaan 120). Melebihi batas → 429 <code>HR-EXT-010</code> dengan header <code>Retry-After</code> (detik).</dd>
          <dt>Penguncian login</dt><dd>5 kali login gagal untuk username yang sama dalam 15 menit → 429 <code>HR-EXT-022</code>.</dd>
          <dt>Ukuran body</dt><dd>Maksimal 1 MB per permintaan.</dd>
          <dt>Replay</dt><dd>Nonce disimpan ±11 menit; timestamp di luar ±5 menit ditolak. Jangan mengirim ulang permintaan yang sama persis — buat nonce & tanda tangan baru saat retry.</dd>
          <dt>Rotasi secret</dt><dd>Admin bisa mengganti secret kapan saja (secret lama langsung tidak berlaku) atau mencabut kredensial permanen.</dd>
          <dt>Scope</dt><dd>Dicek setiap permintaan; perubahan scope oleh admin berlaku seketika.</dd>
          <dt>HTTPS</dt><dd>Wajib di produksi, terutama untuk <code>/auth/login</code> yang membawa kata sandi pengguna.</dd>
          <dt>Audit</dt><dd>Pembuatan, perubahan, rotasi, pencabutan kredensial, dan setiap percobaan login eksternal tercatat di log aktivitas Eraya HR.</dd>
        </dl>
      {:else if slug === 'conventions'}
        <h1>Konvensi Data</h1>
        <ul class="list">
          <li>Semua id berupa UUID.</li>
          <li>Tanggal <code>YYYY-MM-DD</code> menurut zona perusahaan (Asia/Jakarta); waktu lengkap RFC 3339 dengan offset (mis. <code>2026-12-21T07:02:11+07:00</code>).</li>
          <li>Nominal uang (bila ada) berupa bilangan bulat rupiah.</li>
          <li>Durasi dalam menit (<code>late_minutes</code>, <code>work_minutes</code>).</li>
          <li>Daftar memakai paginasi halaman: <code>page</code> + <code>limit</code>; respons memuat <code>total</code> atau <code>has_more</code>.</li>
          <li>Field kosong dikirim sebagai string kosong atau <code>null</code>, tidak dihilangkan.</li>
          <li>Galat: <code>{'{ "error": { "code": "...", "message": "...", "details": { "fields": { } } } }'}</code>.</li>
          <li>Data sensitif (NPWP, rekening bank, BPJS, alamat, koordinat GPS, data wajah) tidak tersedia lewat API eksternal.</li>
        </ul>
      {:else if slug === 'khanza'}
        <h1>Integrasi SIMRS Khanza</h1>
        <p class="lead">Pengguna Khanza login memakai username & kata sandi Eraya HR. Form login Khanza meneruskan isian ke Eraya HR; bila sah, Khanza membuka aplikasinya seperti biasa. Satu akun, satu kata sandi untuk HR dan SIMRS.</p>
        <h2>Alur</h2>
        {@render code('kz-flow', 'alur', `Pengguna ──(username + password)──▶ Form login Khanza
Khanza ──POST /api/ext/v1/auth/login (HMAC)──▶ Eraya HR
Eraya HR ──200 {account, role, employee}──▶ Khanza → buka menu utama
Eraya HR ──401/403/429 {error.message}──▶ Khanza → tampilkan pesan`)}
        <ol class="steps">
          <li><b>Buat kredensial</b> di Eraya HR: <em>Pengaturan → REST API</em>, nama "SIMRS Khanza", scope <code>auth.login</code> (tambah <code>employees.read</code> bila ingin sinkron data pegawai), isi IP publik jaringan RS.</li>
          <li><b>Simpan Key ID, Secret, dan Base URL</b> di berkas konfigurasi Khanza (di samping konfigurasi database), bukan di kode sumber.</li>
          <li><b>Tambahkan kelas</b> <code>ErayaHrClient</code> (tab Java pada contoh di bawah, Java 8, tanpa pustaka tambahan) ke proyek Khanza.</li>
          <li><b>Di tombol login</b>, panggil <code>/api/ext/v1/auth/login</code>. Status 200 → pengguna sah; cocokkan <code>employee.employee_no</code> (NIP) dengan kode pegawai/user di Khanza untuk menentukan hak akses, lalu lanjutkan proses login Khanza. Status lain → tampilkan <code>error.message</code>.</li>
          <li><b>Samakan NIP</b>: isi kolom <em>No. Induk</em> karyawan di Eraya HR sama dengan kode pegawai di Khanza, dan tautkan akun HR ke karyawan (email sama) agar <code>employee</code> tidak null.</li>
        </ol>
        <h2>Contoh di form login Khanza (Java 8)</h2>
        {@render code('kz-java', 'Java', `// Dipanggil dari aksi tombol "Login" form login Khanza.
// HR_BASE_URL, HR_KEY_ID, HR_SECRET dibaca dari berkas konfigurasi Khanza.
private boolean loginErayaHr(String username, String password) {
    try {
        ErayaHrClient hr = new ErayaHrClient(HR_BASE_URL, HR_KEY_ID, HR_SECRET);
        String body = "{\\"username\\":" + jsonString(username) + ",\\"password\\":" + jsonString(password) + "}";
        String[] res = hr.request("POST", "/api/ext/v1/auth/login", null, body);
        if ("200".equals(res[0])) {
            // res[1] berisi {"authenticated":true,"account":{...},"role":"...","employee":{"employee_no":"PGW001",...}}
            // Ambil employee.employee_no dengan pustaka JSON yang sudah ada di proyek,
            // lalu cari user Khanza dengan kode yang sama untuk hak aksesnya.
            return true;
        }
        // 401 = username/kata sandi salah, 403 = bukan anggota perusahaan, 429 = terkunci sementara
        javax.swing.JOptionPane.showMessageDialog(null, pesanGalat(res[1]));
    } catch (Exception e) {
        javax.swing.JOptionPane.showMessageDialog(null, "Server Eraya HR tidak dapat dihubungi: " + e.getMessage());
    }
    return false;
}

// Escape minimal string JSON (kutip, backslash, karakter kontrol).
static String jsonString(String s) {
    StringBuilder sb = new StringBuilder("\\"");
    for (char ch : s.toCharArray()) {
        if (ch == '"' || ch == '\\\\') sb.append('\\\\').append(ch);
        else if (ch < 0x20) sb.append(String.format("\\\\u%04x", (int) ch));
        else sb.append(ch);
    }
    return sb.append('"').toString();
}

// Ambil error.message dari body galat tanpa pustaka JSON.
static String pesanGalat(String json) {
    java.util.regex.Matcher m = java.util.regex.Pattern.compile("\\"message\\"\\\\s*:\\\\s*\\"([^\\"]*)\\"").matcher(json);
    return m.find() ? m.group(1) : "Login gagal.";
}`)}
        <h2>Kelas klien & endpoint login</h2>
        {@render langCode('kz-login', { method: 'POST', path: '/api/ext/v1/auth/login', body: { username: 'PGW001', password: 'RahasiaPegawai1!' } })}
        <h2>Catatan keamanan</h2>
        <ul class="list">
          <li>Khanza berjalan di banyak PC, sehingga secret ikut tersimpan di tiap PC. Batasi risikonya: scope hanya <code>auth.login</code>, isi IP allowlist dengan IP publik RS, dan ganti secret bila ada PC yang hilang/keluar.</li>
          <li>Wajib HTTPS: kata sandi pengguna dikirim di body.</li>
          <li>Tentukan perilaku saat Eraya HR tidak bisa dihubungi: tolak login (paling aman) atau sementara jatuh ke login lokal Khanza.</li>
          <li>Endpoint ini memverifikasi kredensial, bukan berbagi sesi: login di aplikasi web Eraya HR tidak otomatis membuka sesi di Khanza desktop. Pengguna cukup memakai username & kata sandi yang sama.</li>
        </ul>
      {:else}
        <h1>Halaman tidak ditemukan</h1>
        <button class="btn-outline" onclick={() => go('')}>Kembali ke ikhtisar</button>
      {/if}

      <footer class="foot">Eraya HR · REST API eksternal <code>/api/ext/v1</code> · Kontrak lengkap: <code>source/backend/api/openapi.yaml</code></footer>
    </main>
  </div>
</div>

<style>
  .dev {
    --bg: #0a1020;
    --panel: #0f172a;
    --panel-2: #131c31;
    --line: #1f2a40;
    --ink: #e5ecf6;
    --muted: #93a1b8;
    --accent: #22d3ee;
    --accent-2: #60a5fa;
    --code-bg: #0b1222;
    min-height: 100vh;
    background:
      radial-gradient(circle at 1px 1px, rgba(148, 163, 184, 0.07) 1px, transparent 0) 0 0 / 22px 22px,
      var(--bg);
    color: var(--ink);
    font-size: 14px;
  }
  .dev.light {
    --bg: #f6f8fc;
    --panel: #ffffff;
    --panel-2: #f1f5fb;
    --line: #dfe6f1;
    --ink: #142036;
    --muted: #5b6b85;
    --accent: #0891b2;
    --accent-2: #2563eb;
    --code-bg: #0f172a;
  }
  .mono,
  code,
  pre {
    font-family: 'JetBrains Mono', ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  }
  code {
    font-size: 0.86em;
    background: var(--panel-2);
    border: 1px solid var(--line);
    border-radius: 6px;
    padding: 1px 6px;
  }
  .muted {
    color: var(--muted);
  }
  .top {
    position: sticky;
    top: 0;
    z-index: 30;
    display: flex;
    align-items: center;
    gap: 12px;
    height: 56px;
    padding: 0 16px;
    border-bottom: 1px solid var(--line);
    background: color-mix(in srgb, var(--bg) 88%, transparent);
    backdrop-filter: blur(8px);
  }
  .brand {
    display: flex;
    align-items: center;
    gap: 8px;
    font-weight: 800;
  }
  .logo {
    display: grid;
    place-items: center;
    width: 28px;
    height: 28px;
    border-radius: 8px;
    background: linear-gradient(135deg, var(--accent), var(--accent-2));
    color: #04121c;
    font-weight: 900;
  }
  .pill {
    border: 1px solid var(--line);
    border-radius: 999px;
    padding: 3px 10px;
    font-size: 11px;
    color: var(--muted);
    white-space: nowrap;
  }
  .search {
    position: relative;
    flex: 1;
    max-width: 420px;
    margin: 0 auto;
  }
  .search input {
    width: 100%;
    background: var(--panel);
    border: 1px solid var(--line);
    border-radius: 10px;
    padding: 7px 12px;
    color: var(--ink);
  }
  .hits {
    position: absolute;
    top: 40px;
    left: 0;
    right: 0;
    background: var(--panel);
    border: 1px solid var(--line);
    border-radius: 10px;
    padding: 6px;
    box-shadow: 0 20px 50px -20px #000;
  }
  .hits button {
    display: flex;
    gap: 8px;
    align-items: center;
    width: 100%;
    padding: 6px 8px;
    border-radius: 8px;
    text-align: left;
  }
  .hits button:hover {
    background: var(--panel-2);
  }
  .icon-btn,
  .burger {
    border: 1px solid var(--line);
    border-radius: 8px;
    width: 32px;
    height: 32px;
  }
  .burger {
    display: none;
  }
  .shell {
    display: grid;
    grid-template-columns: 250px 1fr;
  }
  .side {
    position: sticky;
    top: 56px;
    height: calc(100vh - 56px);
    overflow-y: auto;
    padding: 18px 12px;
    border-right: 1px solid var(--line);
  }
  .side-h {
    margin: 14px 8px 6px;
    font-size: 10px;
    font-weight: 700;
    letter-spacing: 0.14em;
    text-transform: uppercase;
    color: var(--muted);
  }
  .side-link {
    display: flex;
    justify-content: space-between;
    width: 100%;
    padding: 7px 10px;
    border-radius: 8px;
    color: var(--muted);
    text-align: left;
  }
  .side-link:hover {
    color: var(--ink);
  }
  .side-link.active {
    background: color-mix(in srgb, var(--accent) 14%, transparent);
    color: var(--ink);
    box-shadow: inset 2px 0 0 var(--accent);
  }
  .count {
    font-size: 11px;
    color: var(--muted);
  }
  .main {
    min-width: 0;
    max-width: 1180px;
    padding: 32px 40px 60px;
  }
  h1 {
    font-size: 28px;
    font-weight: 800;
    letter-spacing: -0.02em;
  }
  h1.hero {
    font-size: 40px;
    line-height: 1.12;
  }
  .grad {
    background: linear-gradient(90deg, var(--accent), var(--accent-2));
    -webkit-background-clip: text;
    background-clip: text;
    color: transparent;
  }
  h2 {
    margin: 32px 0 12px;
    font-size: 18px;
    font-weight: 700;
  }
  h3 {
    font-size: 16px;
    font-weight: 700;
  }
  h4 {
    margin: 18px 0 8px;
    font-weight: 700;
  }
  .lead {
    margin: 8px 0 20px;
    color: var(--muted);
    max-width: 760px;
    line-height: 1.6;
  }
  .eyebrow {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    margin-bottom: 14px;
    border: 1px solid var(--line);
    border-radius: 999px;
    padding: 4px 12px;
    font-size: 11px;
    color: var(--muted);
  }
  .dot {
    width: 7px;
    height: 7px;
    border-radius: 99px;
    background: #22c55e;
  }
  .row {
    display: flex;
    flex-wrap: wrap;
    gap: 10px;
    margin: 12px 0;
  }
  .btn-primary,
  .btn-outline {
    border-radius: 10px;
    padding: 9px 16px;
    font-weight: 600;
  }
  .btn-primary {
    background: var(--accent);
    color: #04121c;
  }
  .btn-outline {
    border: 1px solid color-mix(in srgb, var(--accent) 55%, var(--line));
    color: var(--accent);
  }
  .link {
    color: var(--accent);
    text-decoration: underline;
  }
  .stats {
    display: flex;
    gap: 12px;
    margin: 20px 0;
  }
  .stats div {
    display: grid;
    border: 1px solid var(--line);
    background: var(--panel);
    border-radius: 12px;
    padding: 12px 16px;
  }
  .stats b {
    color: var(--accent);
    font-size: 20px;
    font-family: 'JetBrains Mono', ui-monospace, monospace;
  }
  .stats span {
    font-size: 12px;
    color: var(--muted);
  }
  .cards {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(220px, 1fr));
    gap: 12px;
  }
  .card {
    border: 1px solid var(--line);
    background: var(--panel);
    border-radius: 12px;
    padding: 16px;
  }
  .card p {
    margin-top: 6px;
    color: var(--muted);
    line-height: 1.5;
  }
  .code {
    margin: 12px 0;
    border: 1px solid var(--line);
    border-radius: 12px;
    background: var(--code-bg);
    overflow: hidden;
    color: #d7e3f4;
  }
  .code-head {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 8px 12px;
    border-bottom: 1px solid #1c2740;
  }
  .dots {
    display: flex;
    gap: 5px;
  }
  .dots i {
    width: 9px;
    height: 9px;
    border-radius: 99px;
    background: #ef4444;
  }
  .dots i:nth-child(2) {
    background: #f59e0b;
  }
  .dots i:nth-child(3) {
    background: #22c55e;
  }
  .code-label {
    font-size: 12px;
    color: #93a1b8;
    font-family: 'JetBrains Mono', ui-monospace, monospace;
  }
  .tabs {
    display: flex;
    gap: 2px;
    overflow-x: auto;
  }
  .tabs button {
    padding: 3px 10px;
    border-radius: 6px;
    font-size: 12px;
    color: #93a1b8;
  }
  .tabs button.active {
    background: rgba(34, 211, 238, 0.15);
    color: #67e8f9;
  }
  .copy {
    margin-left: auto;
    border: 1px solid #263450;
    border-radius: 6px;
    padding: 2px 10px;
    font-size: 12px;
    color: #c6d3e6;
  }
  pre {
    margin: 0;
    padding: 14px 16px;
    overflow: auto;
    max-height: 520px;
    font-size: 12.5px;
    line-height: 1.6;
  }
  pre code {
    background: none;
    border: 0;
    padding: 0;
    font-size: inherit;
  }
  .tbl {
    overflow-x: auto;
    border: 1px solid var(--line);
    border-radius: 12px;
  }
  table {
    width: 100%;
    border-collapse: collapse;
  }
  th {
    text-align: left;
    font-size: 11px;
    text-transform: uppercase;
    letter-spacing: 0.08em;
    color: var(--muted);
    background: var(--panel-2);
  }
  th,
  td {
    padding: 9px 12px;
    border-bottom: 1px solid var(--line);
    vertical-align: top;
  }
  tr:last-child td {
    border-bottom: 0;
  }
  .req {
    margin-left: 6px;
    font-size: 10px;
    color: #f59e0b;
  }
  .ep {
    margin: 14px 0;
    border: 1px solid var(--line);
    border-radius: 14px;
    background: var(--panel);
  }
  .ep-head {
    display: flex;
    align-items: center;
    gap: 12px;
    width: 100%;
    padding: 12px 16px;
    text-align: left;
  }
  .ep-path {
    background: none;
    border: 0;
    font-weight: 600;
  }
  .ep-title {
    margin-left: auto;
    color: var(--muted);
    font-size: 13px;
  }
  .chev {
    color: var(--muted);
  }
  .ep-body {
    display: grid;
    grid-template-columns: minmax(0, 1fr) minmax(0, 1.1fr);
    gap: 24px;
    padding: 4px 16px 18px;
    border-top: 1px solid var(--line);
  }
  .ep-body > div:first-child {
    padding-top: 14px;
  }
  .method {
    display: inline-block;
    min-width: 58px;
    text-align: center;
    border-radius: 6px;
    padding: 2px 8px;
    font-size: 11px;
    font-weight: 800;
    font-family: 'JetBrains Mono', ui-monospace, monospace;
  }
  .m-get {
    background: rgba(34, 197, 94, 0.15);
    color: #4ade80;
  }
  .m-post {
    background: rgba(34, 211, 238, 0.15);
    color: #22d3ee;
  }
  .m-put {
    background: rgba(245, 158, 11, 0.15);
    color: #fbbf24;
  }
  .m-delete {
    background: rgba(239, 68, 68, 0.15);
    color: #f87171;
  }
  .chips {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
    margin: 12px 0;
  }
  .chip {
    border: 1px solid var(--line);
    border-radius: 999px;
    padding: 2px 10px;
    font-size: 11px;
    color: var(--muted);
  }
  .chip-accent {
    color: var(--accent);
    border-color: color-mix(in srgb, var(--accent) 45%, var(--line));
  }
  .chip-ok {
    color: #4ade80;
  }
  .resp-label {
    margin-top: 6px;
    font-size: 12px;
    color: var(--muted);
  }
  .stack {
    min-width: 0;
  }
  .list {
    display: grid;
    gap: 6px;
    padding-left: 18px;
    list-style: disc;
    line-height: 1.6;
  }
  .steps {
    display: grid;
    gap: 12px;
    padding-left: 20px;
    list-style: decimal;
    line-height: 1.6;
    max-width: 820px;
  }
  .dl {
    display: grid;
    grid-template-columns: 180px 1fr;
    gap: 12px 20px;
    max-width: 860px;
    line-height: 1.6;
  }
  .dl dt {
    font-weight: 700;
  }
  .dl dd {
    color: var(--muted);
  }
  .pg {
    display: grid;
    grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
    gap: 24px;
  }
  .form {
    display: grid;
    gap: 12px;
    align-content: start;
  }
  .form label {
    display: grid;
    gap: 4px;
    font-size: 12px;
    color: var(--muted);
  }
  .form input,
  .form select,
  .form textarea {
    background: var(--panel);
    border: 1px solid var(--line);
    border-radius: 8px;
    padding: 8px 10px;
    color: var(--ink);
    font-family: 'JetBrains Mono', ui-monospace, monospace;
    font-size: 13px;
  }
  .two {
    display: grid;
    grid-template-columns: 140px 1fr;
    gap: 10px;
  }
  .foot {
    margin-top: 48px;
    padding-top: 16px;
    border-top: 1px solid var(--line);
    font-size: 12px;
    color: var(--muted);
  }
  @media (max-width: 960px) {
    .shell {
      grid-template-columns: 1fr;
    }
    .side {
      position: fixed;
      z-index: 20;
      left: 0;
      width: 260px;
      background: var(--bg);
      transform: translateX(-100%);
      transition: transform 0.2s;
    }
    .side.open {
      transform: none;
    }
    .burger {
      display: block;
    }
    .base,
    .pill {
      display: none;
    }
    .main {
      padding: 24px 16px;
    }
    .ep-body,
    .pg {
      grid-template-columns: 1fr;
    }
    h1.hero {
      font-size: 30px;
    }
  }
</style>
