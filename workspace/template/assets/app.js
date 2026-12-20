/* Eraya HR — interaksi kecil untuk template HTML statis.
 * Tanpa dependensi. Semua fitur bersifat demo (tidak memanggil API).
 */
(function () {
  'use strict';

  /* ------------------------------------------------------------------ *
   * Ikon (stroke 24x24). Pakai: <i data-icon="nama"></i>
   * ------------------------------------------------------------------ */
  var S = 'fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"';
  var ICONS = {
    dashboard: '<svg viewBox="0 0 24 24" ' + S + '><rect x="3" y="3" width="7" height="9" rx="1.5"/><rect x="14" y="3" width="7" height="5" rx="1.5"/><rect x="14" y="12" width="7" height="9" rx="1.5"/><rect x="3" y="16" width="7" height="5" rx="1.5"/></svg>',
    users: '<svg viewBox="0 0 24 24" ' + S + '><circle cx="9" cy="8" r="3.5"/><path d="M2.5 20a6.5 6.5 0 0 1 13 0"/><path d="M16 5.2a3.5 3.5 0 0 1 0 6.6"/><path d="M18 14.5a6 6 0 0 1 3.5 5.5"/></svg>',
    building: '<svg viewBox="0 0 24 24" ' + S + '><rect x="4" y="3" width="10" height="18" rx="1.5"/><path d="M14 9h5a1.5 1.5 0 0 1 1.5 1.5V21"/><path d="M2.5 21h19"/><path d="M8 7h2M8 11h2M8 15h2"/></svg>',
    clock: '<svg viewBox="0 0 24 24" ' + S + '><circle cx="12" cy="12" r="9"/><path d="M12 7v5l3.5 2"/></svg>',
    calendar: '<svg viewBox="0 0 24 24" ' + S + '><rect x="3" y="5" width="18" height="16" rx="2"/><path d="M8 3v4M16 3v4M3 10h18"/><path d="M8 14h2M12 14h2M16 14h.01M8 17.5h2M12 17.5h2"/></svg>',
    timer: '<svg viewBox="0 0 24 24" ' + S + '><circle cx="12" cy="13" r="8"/><path d="M12 9.5V13l2.5 1.5"/><path d="M9 2.5h6"/><path d="M12 2.5V5"/></svg>',
    scan: '<svg viewBox="0 0 24 24" ' + S + '><path d="M3 8V5.5A2.5 2.5 0 0 1 5.5 3H8M16 3h2.5A2.5 2.5 0 0 1 21 5.5V8M21 16v2.5a2.5 2.5 0 0 1-2.5 2.5H16M8 21H5.5A2.5 2.5 0 0 1 3 18.5V16"/><circle cx="12" cy="10" r="3"/><path d="M7 17.5a5.5 5.5 0 0 1 10 0"/></svg>',
    wallet: '<svg viewBox="0 0 24 24" ' + S + '><path d="M3 7.5A2.5 2.5 0 0 1 5.5 5H18a2 2 0 0 1 2 2v1"/><rect x="3" y="7.5" width="18" height="13" rx="2.5"/><path d="M16 14h2"/><path d="M3 11h18"/></svg>',
    receipt: '<svg viewBox="0 0 24 24" ' + S + '><path d="M6 3h12a1 1 0 0 1 1 1v17l-3-2-2 2-2-2-2 2-2-2-3 2V4a1 1 0 0 1 1-1Z"/><path d="M9 8h6M9 12h6M9 16h3"/></svg>',
    coins: '<svg viewBox="0 0 24 24" ' + S + '><circle cx="9" cy="9" r="6"/><path d="M15.5 5.3a6 6 0 1 1-4.2 10.4"/><path d="M9 6.5v5M7.5 8h2.2a1.2 1.2 0 0 1 0 2.4H7.8a1.2 1.2 0 0 0 0 2.4h2.4"/></svg>',
    checkSquare: '<svg viewBox="0 0 24 24" ' + S + '><rect x="3" y="3" width="18" height="18" rx="3"/><path d="m8 12.5 2.8 2.8L16.5 9"/></svg>',
    chart: '<svg viewBox="0 0 24 24" ' + S + '><path d="M4 20V10M10 20V4M16 20v-7M22 20H2"/></svg>',
    shield: '<svg viewBox="0 0 24 24" ' + S + '><path d="M12 3 4.5 6v5.5c0 4.6 3.1 7.8 7.5 9.5 4.4-1.7 7.5-4.9 7.5-9.5V6L12 3Z"/><path d="m9 12 2.2 2.2L15.5 10"/></svg>',
    sliders: '<svg viewBox="0 0 24 24" ' + S + '><path d="M4 6h9M17 6h3M4 12h3M11 12h9M4 18h11M19 18h1"/><circle cx="15" cy="6" r="2"/><circle cx="9" cy="12" r="2"/><circle cx="17" cy="18" r="2"/></svg>',
    plug: '<svg viewBox="0 0 24 24" ' + S + '><path d="M9 3v5M15 3v5"/><path d="M6 8h12v3a6 6 0 0 1-12 0V8Z"/><path d="M12 17v4"/></svg>',
    layers: '<svg viewBox="0 0 24 24" ' + S + '><path d="m12 3 9 5-9 5-9-5 9-5Z"/><path d="m3 13 9 5 9-5"/></svg>',
    logout: '<svg viewBox="0 0 24 24" ' + S + '><path d="M9 21H5.5A2.5 2.5 0 0 1 3 18.5v-13A2.5 2.5 0 0 1 5.5 3H9"/><path d="M16 17l5-5-5-5"/><path d="M21 12H9"/></svg>',
    menu: '<svg viewBox="0 0 24 24" ' + S + '><path d="M4 6h16M4 12h16M4 18h16"/></svg>',
    search: '<svg viewBox="0 0 24 24" ' + S + '><circle cx="11" cy="11" r="7"/><path d="m20 20-3.5-3.5"/></svg>',
    bell: '<svg viewBox="0 0 24 24" ' + S + '><path d="M6 9a6 6 0 1 1 12 0c0 4 1.5 5.5 2 6.5H4c.5-1 2-2.5 2-6.5Z"/><path d="M10 19.5a2 2 0 0 0 4 0"/></svg>',
    sun: '<svg viewBox="0 0 24 24" ' + S + '><circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2 12h2M20 12h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4"/></svg>',
    moon: '<svg viewBox="0 0 24 24" ' + S + '><path d="M20 14.5A8.5 8.5 0 0 1 9.5 4a8.5 8.5 0 1 0 10.5 10.5Z"/></svg>',
    plus: '<svg viewBox="0 0 24 24" ' + S + '><path d="M12 5v14M5 12h14"/></svg>',
    download: '<svg viewBox="0 0 24 24" ' + S + '><path d="M12 4v11M7.5 10.5 12 15l4.5-4.5"/><path d="M4 20h16"/></svg>',
    upload: '<svg viewBox="0 0 24 24" ' + S + '><path d="M12 16V5M7.5 9.5 12 5l4.5 4.5"/><path d="M4 20h16"/></svg>',
    filter: '<svg viewBox="0 0 24 24" ' + S + '><path d="M4 5h16l-6 7.5V19l-4 2v-8.5L4 5Z"/></svg>',
    chevronRight: '<svg viewBox="0 0 24 24" ' + S + '><path d="m9 5 7 7-7 7"/></svg>',
    chevronDown: '<svg viewBox="0 0 24 24" ' + S + '><path d="m5 9 7 7 7-7"/></svg>',
    chevronLeft: '<svg viewBox="0 0 24 24" ' + S + '><path d="m15 5-7 7 7 7"/></svg>',
    x: '<svg viewBox="0 0 24 24" ' + S + '><path d="M6 6l12 12M18 6 6 18"/></svg>',
    check: '<svg viewBox="0 0 24 24" ' + S + '><path d="m5 12.5 4.5 4.5L19 7"/></svg>',
    alert: '<svg viewBox="0 0 24 24" ' + S + '><circle cx="12" cy="12" r="9"/><path d="M12 8v5M12 16.5h.01"/></svg>',
    info: '<svg viewBox="0 0 24 24" ' + S + '><circle cx="12" cy="12" r="9"/><path d="M12 11v5M12 7.5h.01"/></svg>',
    printer: '<svg viewBox="0 0 24 24" ' + S + '><path d="M7 8V3h10v5"/><rect x="3" y="8" width="18" height="9" rx="2"/><path d="M7 14h10v7H7z"/></svg>',
    send: '<svg viewBox="0 0 24 24" ' + S + '><path d="m21 3-9.5 9.5"/><path d="M21 3 14 21l-2.5-8.5L3 10l18-7Z"/></svg>',
    refresh: '<svg viewBox="0 0 24 24" ' + S + '><path d="M20 11a8 8 0 0 0-14.5-4.5L4 8"/><path d="M4 4v4h4"/><path d="M4 13a8 8 0 0 0 14.5 4.5L20 16"/><path d="M20 20v-4h-4"/></svg>',
    pin: '<svg viewBox="0 0 24 24" ' + S + '><path d="M12 21s7-5.6 7-11a7 7 0 1 0-14 0c0 5.4 7 11 7 11Z"/><circle cx="12" cy="10" r="2.5"/></svg>',
    camera: '<svg viewBox="0 0 24 24" ' + S + '><path d="M4 8h3l1.5-2h7L17 8h3a1 1 0 0 1 1 1v10a1 1 0 0 1-1 1H4a1 1 0 0 1-1-1V9a1 1 0 0 1 1-1Z"/><circle cx="12" cy="13.5" r="3.5"/></svg>',
    lock: '<svg viewBox="0 0 24 24" ' + S + '><rect x="4" y="10" width="16" height="11" rx="2.5"/><path d="M8 10V7a4 4 0 0 1 8 0v3"/><path d="M12 14.5v2.5"/></svg>',
    eye: '<svg viewBox="0 0 24 24" ' + S + '><path d="M2 12s3.6-7 10-7 10 7 10 7-3.6 7-10 7-10-7-10-7Z"/><circle cx="12" cy="12" r="3"/></svg>',
    more: '<svg viewBox="0 0 24 24" ' + S + '><circle cx="5" cy="12" r="1.2"/><circle cx="12" cy="12" r="1.2"/><circle cx="19" cy="12" r="1.2"/></svg>',
    edit: '<svg viewBox="0 0 24 24" ' + S + '><path d="M4 20h4L19.5 8.5a2.1 2.1 0 0 0-3-3L5 17v3Z"/><path d="m14.5 7 3 3"/></svg>',
    trash: '<svg viewBox="0 0 24 24" ' + S + '><path d="M4 7h16M9 7V4.5h6V7M6.5 7l1 13h9l1-13"/><path d="M10 11v5M14 11v5"/></svg>',
    arrowRight: '<svg viewBox="0 0 24 24" ' + S + '><path d="M4 12h16M14 6l6 6-6 6"/></svg>',
    wifiOff: '<svg viewBox="0 0 24 24" ' + S + '><path d="M3 3l18 18"/><path d="M8.5 15.5a5 5 0 0 1 7 0"/><path d="M5 12a10 10 0 0 1 3-2M19 12a10 10 0 0 0-8-2.8"/><circle cx="12" cy="19" r=".8" fill="currentColor"/></svg>',
    home: '<svg viewBox="0 0 24 24" ' + S + '><path d="m3 11 9-8 9 8"/><path d="M5 9.5V20h14V9.5"/><path d="M10 20v-6h4v6"/></svg>',
    user: '<svg viewBox="0 0 24 24" ' + S + '><circle cx="12" cy="8" r="4"/><path d="M4.5 21a7.5 7.5 0 0 1 15 0"/></svg>'
  };

  function renderIcons(root) {
    (root || document).querySelectorAll('[data-icon]').forEach(function (el) {
      if (el.getAttribute('data-icon-done')) return;
      var svg = ICONS[el.getAttribute('data-icon')];
      if (!svg) return;
      el.innerHTML = svg;
      el.setAttribute('data-icon-done', '1');
    });
  }

  /* ------------------------------------------------------------------ *
   * Tema gelap / terang
   * ------------------------------------------------------------------ */
  function initTheme() {
    try {
      if (localStorage.getItem('eraya-theme') === 'light') {
        document.documentElement.classList.remove('dark');
      }
    } catch (e) {}

    document.addEventListener('click', function (ev) {
      var btn = ev.target.closest('[data-theme-toggle]');
      if (!btn) return;
      var dark = document.documentElement.classList.toggle('dark');
      try {
        localStorage.setItem('eraya-theme', dark ? 'dark' : 'light');
      } catch (e) {}
    });

    // Tombol tema ganda (ikon matahari/bulan) memakai atribut, bukan data-icon.
    document.querySelectorAll('[data-theme-toggle]').forEach(function (btn) {
      if (btn.querySelector('[data-theme-icon]')) return;
      btn.innerHTML = '<i data-icon="sun" data-theme-icon="sun"></i><i data-icon="moon" data-theme-icon="moon"></i>';
    });
  }

  /* ------------------------------------------------------------------ *
   * Sidebar mobile
   * ------------------------------------------------------------------ */
  function initSidebar() {
    var sidebar = document.getElementById('sidebar');
    var backdrop = document.getElementById('sidebar-backdrop');
    if (!sidebar || !backdrop) return;

    function setOpen(open) {
      sidebar.classList.toggle('-translate-x-full', !open);
      backdrop.classList.toggle('hidden', !open);
    }

    document.addEventListener('click', function (ev) {
      if (ev.target.closest('[data-sidebar-toggle]')) setOpen(sidebar.classList.contains('-translate-x-full'));
      if (ev.target.closest('[data-sidebar-backdrop]')) setOpen(false);
    });
  }

  /* ------------------------------------------------------------------ *
   * Tab: <button data-tab="kunci"> dan <div data-panel="kunci">
   * ------------------------------------------------------------------ */
  function initTabs() {
    document.addEventListener('click', function (ev) {
      var tab = ev.target.closest('[data-tab]');
      if (!tab) return;
      var scope = tab.closest('[data-tabs]') || document;
      var key = tab.getAttribute('data-tab');
      scope.querySelectorAll('[data-tab]').forEach(function (t) {
        t.classList.toggle('active', t === tab);
      });
      scope.querySelectorAll('[data-panel]').forEach(function (panel) {
        panel.classList.toggle('hidden', panel.getAttribute('data-panel') !== key);
      });
    });
  }

  /* ------------------------------------------------------------------ *
   * Modal: [data-modal-open="#id"] dan [data-modal-close]
   * ------------------------------------------------------------------ */
  function openModal(id) {
    var modal = document.getElementById(id);
    if (!modal) return;
    modal.classList.remove('hidden');
    modal.classList.add('flex');
    document.body.style.overflow = 'hidden';
  }

  function closeModal(modal) {
    if (!modal) return;
    modal.classList.add('hidden');
    modal.classList.remove('flex');
    document.body.style.overflow = '';
  }

  function initModals() {
    document.addEventListener('click', function (ev) {
      var opener = ev.target.closest('[data-modal-open]');
      if (opener) {
        ev.preventDefault();
        openModal(opener.getAttribute('data-modal-open').replace('#', ''));
        return;
      }
      var closer = ev.target.closest('[data-modal-close]');
      if (closer) {
        closeModal(closer.closest('[data-modal]'));
        return;
      }
      if (ev.target.matches('[data-modal]')) closeModal(ev.target);
    });

    document.addEventListener('keydown', function (ev) {
      if (ev.key !== 'Escape') return;
      document.querySelectorAll('[data-modal]:not(.hidden)').forEach(closeModal);
      document.querySelectorAll('[data-dropdown-menu]:not(.hidden)').forEach(function (m) {
        m.classList.add('hidden');
      });
    });
  }

  /* ------------------------------------------------------------------ *
   * Dropdown: <div data-dropdown> ... [data-dropdown-toggle] + [data-dropdown-menu]
   * ------------------------------------------------------------------ */
  function initDropdowns() {
    document.addEventListener('click', function (ev) {
      var toggle = ev.target.closest('[data-dropdown-toggle]');
      document.querySelectorAll('[data-dropdown-menu]').forEach(function (menu) {
        var owner = toggle && toggle.closest('[data-dropdown]');
        if (!menu.contains(owner)) menu.classList.add('hidden');
      });
      if (!toggle) return;
      var wrap = toggle.closest('[data-dropdown]');
      var menu = wrap && wrap.querySelector('[data-dropdown-menu]');
      if (menu) menu.classList.toggle('hidden');
    });
  }

  /* ------------------------------------------------------------------ *
   * Toast
   * ------------------------------------------------------------------ */
  function toast(message, type) {
    var root = document.getElementById('toast-root');
    if (!root) {
      root = document.createElement('div');
      root.id = 'toast-root';
      root.className = 'fixed bottom-5 right-5 z-[60] flex flex-col gap-2';
      document.body.appendChild(root);
    }
    var el = document.createElement('div');
    el.className = 'toast animate-in pointer-events-auto';
    var icon = type === 'danger' ? 'alert' : type === 'info' ? 'info' : 'check';
    var color = type === 'danger' ? 'text-danger' : type === 'info' ? 'text-info' : 'text-success';
    el.innerHTML = '<i data-icon="' + icon + '" class="' + color + '"></i><span></span>';
    el.querySelector('span').textContent = message;
    renderIcons(el);
    root.appendChild(el);
    setTimeout(function () {
      el.style.opacity = '0';
      el.style.transition = 'opacity .2s';
      setTimeout(function () {
        el.remove();
      }, 220);
    }, 3000);
  }
  window.erayaToast = toast;

  function initToastsAndDemoForms() {
    document.addEventListener('click', function (ev) {
      var t = ev.target.closest('[data-toast]');
      if (t) toast(t.getAttribute('data-toast'), t.getAttribute('data-toast-type') || 'success');

      var p = ev.target.closest('[data-print]');
      if (p) window.print();
    });

    document.addEventListener('submit', function (ev) {
      var form = ev.target.closest('[data-demo-form]');
      if (!form) return;
      ev.preventDefault();
      toast(form.getAttribute('data-demo-form') || 'Data tersimpan (demo), belum terhubung ke API.', 'success');
      var modal = form.closest('[data-modal]');
      if (modal) closeModal(modal);
    });
  }

  /* ------------------------------------------------------------------ *
   * Pilih semua checkbox di tabel
   * ------------------------------------------------------------------ */
  function initCheckAll() {
    document.addEventListener('change', function (ev) {
      var all = ev.target.closest('[data-check-all]');
      if (!all) return;
      var wrap = all.closest('table') || document;
      wrap.querySelectorAll('input[type="checkbox"][data-row-check]').forEach(function (cb) {
        cb.checked = all.checked;
      });
    });
  }

  /* ------------------------------------------------------------------ *
   * Demo presensi wajah (mobile-presensi.html):
   * [data-scan-start] menjalankan urutan liveness lalu menampilkan sukses.
   * ------------------------------------------------------------------ */
  function initFaceScan() {
    var btn = document.querySelector('[data-scan-start]');
    if (!btn) return;
    var steps = ['Hadapkan wajah ke kamera', 'Kedipkan mata 2 kali', 'Tolehkan kepala ke kanan', 'Senyum sebentar', 'Memverifikasi wajah...'];
    var label = document.querySelector('[data-scan-label]');
    var result = document.querySelector('[data-scan-result]');
    var guide = document.querySelector('[data-scan-guide]');
    var step = 0;
    var busy = false;

    btn.addEventListener('click', function () {
      if (busy) return;
      busy = true;
      btn.disabled = true;
      btn.classList.add('opacity-60');
      if (guide) guide.classList.add('hidden');
      if (result) result.classList.add('hidden');
      if (label) label.textContent = steps[0];

      var timer = setInterval(function () {
        step += 1;
        if (step < steps.length) {
          if (label) label.textContent = steps[step];
          return;
        }
        clearInterval(timer);
        busy = false;
        btn.disabled = false;
        btn.classList.remove('opacity-60');
        step = 0;
        if (label) label.textContent = 'Wajah terverifikasi';
        if (result) result.classList.remove('hidden');
      }, 900);
    });
  }

  /* ------------------------------------------------------------------ *
   * Jam berjalan (mobile-presensi.html)
   * ------------------------------------------------------------------ */
  function initClock() {
    var el = document.querySelector('[data-clock]');
    if (!el) return;
    function tick() {
      var now = new Date();
      el.textContent = now.toLocaleTimeString('id-ID', { hour: '2-digit', minute: '2-digit', second: '2-digit' }).replace(/\./g, ':');
    }
    tick();
    setInterval(tick, 1000);
  }

  function init() {
    renderIcons();
    initTheme();
    renderIcons();
    initSidebar();
    initTabs();
    initModals();
    initDropdowns();
    initToastsAndDemoForms();
    initCheckAll();
    initFaceScan();
    initClock();
  }

  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', init);
  } else {
    init();
  }
})();
