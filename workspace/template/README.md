# Template UI Eraya HR

Acuan visual untuk implementasi web admin (SvelteKit) dan mobile (Flutter), berdasarkan **Zenx Design System**.

## Isi folder

- `*.html` — satu file per fungsi (15 halaman web admin + 3 halaman mobile).
- `assets/input.css` — token desain, tema gelap/terang, dan class komponen (Tailwind v4).
- `assets/app.css` — hasil kompilasi `input.css` (dipakai oleh semua HTML).
- `assets/app.js` — interaksi kecil (ikon SVG, tema, sidebar, tab, modal, dropdown, toast, check-all, demo presensi wajah, jam).

## Cara melihat

Tanpa build tool apa pun:

```bash
cd workspace/template
python -m http.server 8210 --bind 127.0.0.1
# buka http://127.0.0.1:8210
```

Atau buka langsung file `index.html` di browser.

## Kompilasi CSS

Jika `input.css` berubah, kompilasi ulang:

```bash
cd workspace/template
bunx @tailwindcss/cli@4 -i assets/input.css -o assets/app.css --minify
```

Tailwind v4 memakai `@theme inline`, `@custom-variant dark`, dan toggle tema berbasis class (`.dark`).

## Konvensi

- Tema gelap biru tua sebagai bawaan (`<html class="dark">`), aksen ungu `#6c5ce7`.
- Tipografi Zenx: H1 30 · H2 24 · H3 20 · H4 18 · H5 16 · H6 14 · body 14 · button 12.
- Semua data fiktif; tidak memanggil API.
- Interaksi demo: `data-demo-form`, `data-toast`, `data-modal-open`, `data-tab`/`data-panel`, `data-theme-toggle`, `data-sidebar-toggle`, `data-check-all`, `data-scan-start`, `data-clock`.
- Ikon disisipkan oleh `app.js` dari atribut `data-icon="nama"`.

## Halaman

Web admin: `index`, `login`, `dashboard`, `employees`, `employee-detail`, `organization`, `attendance`, `leave`, `overtime`, `face-enrollment`, `payroll`, `payslip`, `loans`, `approvals`, `reports`, `settings-users`, `settings-payroll`, `settings-ias`.

Mobile (acuan Flutter): `mobile-login`, `mobile-presensi`, `mobile-ess`.

## Catatan

Template ini hanya acuan visual. Saat implementasi ke SvelteKit/Flutter, komponen dipindah ke komponen reusable dengan data nyata dari API.
