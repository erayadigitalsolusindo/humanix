// Data & generator contoh kode untuk halaman dokumentasi REST API (/developers).
// Skema tanda tangan harus sama persis dengan source/backend/internal/extapi/sign.go.

export type Param = { name: string; in: 'query' | 'path' | 'body'; type: string; required?: boolean; desc: string };
export type Endpoint = {
  id: string;
  method: 'GET' | 'POST' | 'PUT' | 'DELETE';
  path: string; // tanpa base URL, termasuk /api/ext/v1
  title: string;
  desc: string;
  auth: 'HMAC' | 'Bearer';
  scope?: string;
  params: Param[];
  example: { query?: Record<string, string>; body?: unknown };
  status: number;
  response: unknown;
  errors?: string[];
  notes?: string[];
};
export type Group = { id: string; title: string; desc: string; endpoints: Endpoint[] };

const employeeExample = {
  id: '1fcb7342-c5df-449e-8cc6-f1734a0f8ef5',
  employee_no: 'PGW001',
  nik: '3374010101900001',
  name: 'Budi Santoso',
  email: 'budi@rs-contoh.id',
  phone: '081234567890',
  gender: 'male',
  birth_date: '1990-01-01',
  branch_name: 'RS Contoh Pusat',
  department_name: 'Instalasi Rawat Jalan',
  position_name: 'Perawat',
  shift_name: 'Pagi',
  employment_status: 'permanent',
  join_date: '2020-03-01',
  end_date: null,
  status: 'active',
  account_id: '3ea249a5-6f4e-45d3-9f25-70eaaaf268b3'
};

const sigErrors = ['HR-EXT-001', 'HR-EXT-003', 'HR-EXT-005', 'HR-EXT-007', 'HR-EXT-009', 'HR-EXT-010'];

export const groups: Group[] = [
  {
    id: 'system',
    title: 'Sistem',
    desc: 'Cek koneksi, kredensial, dan tanda tangan Anda.',
    endpoints: [
      {
        id: 'ping',
        method: 'GET',
        path: '/api/ext/v1/ping',
        title: 'Ping & profil kredensial',
        desc: 'Panggilan pertama yang disarankan: memastikan Key ID, secret, jam server, dan IP Anda sudah benar. Tidak butuh scope.',
        auth: 'HMAC',
        params: [],
        example: {},
        status: 200,
        response: {
          status: 'ok',
          server_time: '2026-12-21T03:14:25Z',
          company: { id: 'df426439-7017-4eb8-ab6f-5c3198590cc4', name: 'RS Contoh' },
          client: { name: 'Aplikasi Anda', key_id: 'hk_YpYhUG9VGizTIfMc', scopes: ['auth.login', 'employees.read'], rate_limit: 120 }
        },
        errors: sigErrors
      }
    ]
  },
  {
    id: 'auth',
    title: 'Autentikasi Pengguna',
    desc: 'Login aplikasi lain memakai akun Eraya HR (single credential). Aplikasi Anda tetap mengelola sesinya sendiri.',
    endpoints: [
      {
        id: 'login',
        method: 'POST',
        path: '/api/ext/v1/auth/login',
        title: 'Verifikasi login pengguna',
        desc: 'Memeriksa username + kata sandi akun Eraya HR milik perusahaan pemilik kredensial. Bila benar, mengembalikan profil akun, peran, izin, dan data karyawan tertaut. Endpoint ini tidak membuat sesi/token Eraya HR.',
        auth: 'HMAC',
        scope: 'auth.login',
        params: [
          { name: 'username', in: 'body', type: 'string', required: true, desc: 'Email akun, atau nomor induk karyawan (employee_no / NIP) yang tertaut ke akun.' },
          { name: 'password', in: 'body', type: 'string', required: true, desc: 'Kata sandi akun Eraya HR (akun lokal; akun yang hanya memakai Eraya SSO tidak bisa).' },
          { name: 'totp', in: 'body', type: 'string', required: false, desc: 'Kode 6 digit aplikasi autentikator. Wajib bila akun mengaktifkan MFA.' }
        ],
        example: { body: { username: 'PGW001', password: 'RahasiaPegawai1!' } },
        status: 200,
        response: {
          authenticated: true,
          account: { id: '3ea249a5-6f4e-45d3-9f25-70eaaaf268b3', name: 'Budi Santoso', email: 'budi@rs-contoh.id' },
          role: 'employee',
          permissions: ['attendance:create', 'leave:create'],
          employee: employeeExample,
          login_at: '2026-12-21T03:15:02Z'
        },
        errors: ['HR-EXT-013', 'HR-EXT-020', 'HR-EXT-021', 'HR-EXT-022', 'HR-EXT-023', 'HR-EXT-024', 'HR-EXT-025'],
        notes: [
          'Username/kata sandi salah dan username tak dikenal sama-sama dijawab 401 HR-EXT-020 (tidak membocorkan akun mana yang ada).',
          '5 kali gagal untuk username yang sama dalam 15 menit → 429 HR-EXT-022 dengan header Retry-After. Login berhasil mengosongkan hitungan.',
          'Setiap percobaan (berhasil/gagal) dicatat di log aktivitas Eraya HR beserta IP pemanggil.',
          'employee bernilai null bila akun belum tertaut ke data karyawan.',
          'Akun ber-MFA tanpa totp → 401 HR-EXT-023 (details.mfa_required); minta kode ke pengguna lalu kirim ulang dengan totp. Satu kode hanya berlaku sekali.'
        ]
      }
    ]
  },
  {
    id: 'employees',
    title: 'Karyawan',
    desc: 'Master karyawan untuk sinkronisasi ke aplikasi Anda. Data sensitif (NPWP, rekening, BPJS, alamat) tidak pernah dikirim.',
    endpoints: [
      {
        id: 'employees-list',
        method: 'GET',
        path: '/api/ext/v1/employees',
        title: 'Daftar karyawan',
        desc: 'Daftar karyawan berurutan nama, dengan pencarian dan paginasi halaman.',
        auth: 'HMAC',
        scope: 'employees.read',
        params: [
          { name: 'q', in: 'query', type: 'string', desc: 'Cari nama, NIP (employee_no), email, atau NIK.' },
          { name: 'status', in: 'query', type: 'string', desc: 'active | inactive; kosong = semua.' },
          { name: 'department_id', in: 'query', type: 'uuid', desc: 'Saring per departemen.' },
          { name: 'page', in: 'query', type: 'integer', desc: 'Halaman, mulai 1 (bawaan 1).' },
          { name: 'limit', in: 'query', type: 'integer', desc: 'Baris per halaman, 1–200 (bawaan 50).' }
        ],
        example: { query: { q: 'budi', status: 'active', limit: '50' } },
        status: 200,
        response: { data: [employeeExample], total: 1, page: 1, limit: 50 },
        errors: ['HR-EXT-011', 'HR-EXT-013']
      },
      {
        id: 'employees-get',
        method: 'GET',
        path: '/api/ext/v1/employees/{id}',
        title: 'Detail karyawan',
        desc: 'Satu karyawan berdasarkan id (UUID).',
        auth: 'HMAC',
        scope: 'employees.read',
        params: [{ name: 'id', in: 'path', type: 'uuid', required: true, desc: 'id karyawan.' }],
        example: {},
        status: 200,
        response: { data: employeeExample },
        errors: ['HR-EXT-011', 'HR-EXT-014']
      }
    ]
  },
  {
    id: 'org',
    title: 'Organisasi',
    desc: 'Master struktur organisasi untuk dipetakan ke aplikasi Anda: cabang, departemen, jabatan, shift, dan hari libur.',
    endpoints: [
      {
        id: 'branches',
        method: 'GET',
        path: '/api/ext/v1/branches',
        title: 'Daftar cabang',
        desc: 'Semua cabang perusahaan, urut nama. Koordinat & radius geofence ikut bila diisi.',
        auth: 'HMAC',
        scope: 'org.read',
        params: [],
        example: {},
        status: 200,
        response: {
          data: [
            { id: '0b8f2a51-2f8e-4d6c-9a43-3f2c1d7e9a10', code: 'PST', name: 'RS Contoh Pusat', address: 'Jl. Contoh No. 1', timezone: 'Asia/Jakarta', is_active: true, created_at: '2026-01-02T01:00:00Z' }
          ]
        },
        errors: ['HR-EXT-011']
      },
      {
        id: 'departments',
        method: 'GET',
        path: '/api/ext/v1/departments',
        title: 'Daftar departemen',
        desc: 'Semua departemen. parent_id menunjuk departemen induk (null = puncak) untuk membentuk hierarki.',
        auth: 'HMAC',
        scope: 'org.read',
        params: [],
        example: {},
        status: 200,
        response: {
          data: [
            { id: '5d1c7b0e-7a0f-4f53-8f0e-2b6a4c9d1e22', parent_id: null, code: 'RJ', name: 'Instalasi Rawat Jalan', is_active: true, work_anywhere: false, created_at: '2026-01-02T01:00:00Z' }
          ]
        },
        errors: ['HR-EXT-011'],
        notes: ['Pakai id departemen sebagai department_id pada GET /employees.']
      },
      {
        id: 'positions',
        method: 'GET',
        path: '/api/ext/v1/positions',
        title: 'Daftar jabatan',
        desc: 'Semua jabatan; department_id bila jabatan melekat pada satu departemen.',
        auth: 'HMAC',
        scope: 'org.read',
        params: [],
        example: {},
        status: 200,
        response: {
          data: [
            { id: 'a7e3c2d1-4b5f-4e6a-8c9d-0e1f2a3b4c5d', department_id: '5d1c7b0e-7a0f-4f53-8f0e-2b6a4c9d1e22', code: 'PRW', name: 'Perawat', is_active: true, created_at: '2026-01-02T01:00:00Z' }
          ]
        },
        errors: ['HR-EXT-011']
      },
      {
        id: 'shifts',
        method: 'GET',
        path: '/api/ext/v1/shifts',
        title: 'Daftar shift',
        desc: 'Jadwal kerja: jam masuk/pulang (HH:MM, WIB), istirahat, toleransi telat, dan hari kerja.',
        auth: 'HMAC',
        scope: 'org.read',
        params: [],
        example: {},
        status: 200,
        response: {
          data: [
            {
              id: 'c4d5e6f7-1a2b-4c3d-9e8f-7a6b5c4d3e2f',
              name: 'Pagi',
              start_time: '07:00',
              end_time: '14:00',
              break_minutes: 30,
              late_tolerance_minutes: 5,
              crosses_midnight: false,
              work_days: [1, 2, 3, 4, 5, 6],
              is_active: true,
              created_at: '2026-01-02T01:00:00Z'
            }
          ]
        },
        errors: ['HR-EXT-011'],
        notes: ['work_days memakai hari ISO: 1 = Senin … 7 = Minggu.', 'crosses_midnight = true bila jam pulang melewati tengah malam (shift malam).']
      },
      {
        id: 'holidays',
        method: 'GET',
        path: '/api/ext/v1/holidays',
        title: 'Hari libur',
        desc: 'Hari libur perusahaan (nasional/cuti bersama yang dicatat HR), urut tanggal.',
        auth: 'HMAC',
        scope: 'org.read',
        params: [{ name: 'year', in: 'query', type: 'integer', desc: 'Tahun 2000–2100; kosong = semua tahun.' }],
        example: { query: { year: '2026' } },
        status: 200,
        response: { data: [{ id: 'e1f2a3b4-c5d6-4e7f-8a9b-0c1d2e3f4a5b', date: '2026-12-25', name: 'Hari Raya Natal' }] },
        errors: ['HR-EXT-011', 'HR-EXT-013']
      }
    ]
  },
  {
    id: 'attendance',
    title: 'Kehadiran',
    desc: 'Rekap presensi harian. Koordinat GPS dan skor wajah tidak dikirim.',
    endpoints: [
      {
        id: 'attendance-recap',
        method: 'GET',
        path: '/api/ext/v1/attendance',
        title: 'Rekap kehadiran',
        desc: 'Catatan presensi per karyawan per tanggal, urut tanggal terbaru lalu nama.',
        auth: 'HMAC',
        scope: 'attendance.read',
        params: [
          { name: 'from', in: 'query', type: 'date', required: true, desc: 'Tanggal awal YYYY-MM-DD (WIB).' },
          { name: 'to', in: 'query', type: 'date', required: true, desc: 'Tanggal akhir YYYY-MM-DD, maks 31 hari dari from.' },
          { name: 'employee_id', in: 'query', type: 'uuid', desc: 'Saring satu karyawan.' },
          { name: 'page', in: 'query', type: 'integer', desc: 'Halaman, mulai 1.' },
          { name: 'limit', in: 'query', type: 'integer', desc: 'Baris per halaman, 1–500 (bawaan 200).' }
        ],
        example: { query: { from: '2026-12-01', to: '2026-12-21' } },
        status: 200,
        response: {
          data: [
            {
              employee_id: '1fcb7342-c5df-449e-8cc6-f1734a0f8ef5',
              employee_name: 'Budi Santoso',
              department_name: 'Instalasi Rawat Jalan',
              date: '2026-12-21',
              shift_name: 'Pagi',
              check_in_at: '2026-12-21T07:02:11+07:00',
              check_in_status: 'late',
              late_minutes: 2,
              check_out_at: '2026-12-21T15:05:40+07:00',
              check_out_status: 'on_time',
              early_leave_minutes: 0,
              work_minutes: 423,
              location_name: 'Gedung Utama',
              source: 'mobile',
              wfh: false
            }
          ],
          page: 1,
          limit: 200,
          has_more: false,
          timezone: 'Asia/Jakarta'
        },
        errors: ['HR-EXT-011', 'HR-EXT-013'],
        notes: ['Ambil halaman berikutnya selama has_more = true.', 'source: mobile | mobile_offline | web | correction.']
      }
    ]
  },
  {
    id: 'leave',
    title: 'Cuti & Izin',
    desc: 'Jenis cuti, pengajuan cuti/izin per rentang tanggal, dan saldo cuti karyawan.',
    endpoints: [
      {
        id: 'leave-types',
        method: 'GET',
        path: '/api/ext/v1/leave-types',
        title: 'Jenis cuti',
        desc: 'Jenis cuti/izin beserta jatah hari per tahun.',
        auth: 'HMAC',
        scope: 'leave.read',
        params: [],
        example: {},
        status: 200,
        response: {
          data: [
            { id: 'f0e1d2c3-b4a5-4968-8776-655443322110', code: 'CT', name: 'Cuti Tahunan', annual_quota_days: 12, requires_attachment: false, is_active: true }
          ]
        },
        errors: ['HR-EXT-011']
      },
      {
        id: 'leave-requests',
        method: 'GET',
        path: '/api/ext/v1/leave-requests',
        title: 'Pengajuan cuti & izin',
        desc: 'Pengajuan yang tanggalnya beririsan dengan rentang from–to, urut tanggal mulai terbaru.',
        auth: 'HMAC',
        scope: 'leave.read',
        params: [
          { name: 'from', in: 'query', type: 'date', required: true, desc: 'Tanggal awal YYYY-MM-DD.' },
          { name: 'to', in: 'query', type: 'date', required: true, desc: 'Tanggal akhir YYYY-MM-DD, maks 92 hari dari from.' },
          { name: 'status', in: 'query', type: 'string', desc: 'pending | approved | rejected | cancelled; kosong = semua.' },
          { name: 'employee_id', in: 'query', type: 'uuid', desc: 'Saring satu karyawan.' },
          { name: 'page', in: 'query', type: 'integer', desc: 'Halaman, mulai 1.' },
          { name: 'limit', in: 'query', type: 'integer', desc: 'Baris per halaman, 1–500 (bawaan 200).' }
        ],
        example: { query: { from: '2026-12-01', to: '2026-12-31', status: 'approved' } },
        status: 200,
        response: {
          data: [
            {
              id: '9a8b7c6d-5e4f-4a3b-8c2d-1e0f9a8b7c6d',
              employee_id: '1fcb7342-c5df-449e-8cc6-f1734a0f8ef5',
              employee_name: 'Budi Santoso',
              leave_type_id: 'f0e1d2c3-b4a5-4968-8776-655443322110',
              leave_type_name: 'Cuti Tahunan',
              start_date: '2026-12-24',
              end_date: '2026-12-26',
              days: 3,
              reason: 'Acara keluarga',
              status: 'approved',
              created_at: '2026-12-10T02:00:00Z'
            }
          ],
          page: 1,
          limit: 200,
          has_more: false
        },
        errors: ['HR-EXT-011', 'HR-EXT-013'],
        notes: ['days = jumlah hari kalender dari start_date sampai end_date (inklusif).', 'review_note ikut bila penyetuju memberi catatan.']
      },
      {
        id: 'leave-balances',
        method: 'GET',
        path: '/api/ext/v1/employees/{id}/leave-balances',
        title: 'Saldo cuti karyawan',
        desc: 'Jatah, terpakai (pengajuan disetujui), dan sisa per jenis cuti untuk satu tahun.',
        auth: 'HMAC',
        scope: 'leave.read',
        params: [
          { name: 'id', in: 'path', type: 'uuid', required: true, desc: 'id karyawan.' },
          { name: 'year', in: 'query', type: 'integer', desc: 'Tahun; bawaan tahun berjalan (WIB).' }
        ],
        example: { query: { year: '2026' } },
        status: 200,
        response: {
          employee_id: '1fcb7342-c5df-449e-8cc6-f1734a0f8ef5',
          data: [{ leave_type_id: 'f0e1d2c3-b4a5-4968-8776-655443322110', code: 'CT', name: 'Cuti Tahunan', year: 2026, entitlement_days: 12, used_days: 5, remaining_days: 7 }]
        },
        errors: ['HR-EXT-011', 'HR-EXT-013', 'HR-EXT-014']
      }
    ]
  },
  {
    id: 'credentials',
    title: 'Kelola Kredensial',
    desc: 'Dipakai halaman admin Pengaturan → REST API (sesi login HR, bukan HMAC). Butuh izin settings:view / settings:edit.',
    endpoints: [
      {
        id: 'clients-list',
        method: 'GET',
        path: '/api/v1/api-clients',
        title: 'Daftar kredensial',
        desc: 'Semua kredensial perusahaan aktif; secret tidak pernah ikut.',
        auth: 'Bearer',
        scope: 'settings:view',
        params: [],
        example: {},
        status: 200,
        response: {
          items: [
            {
              id: '7c1e…',
              name: 'Aplikasi Anda',
              key_id: 'hk_YpYhUG9VGizTIfMc',
              scopes: ['auth.login'],
              allowed_ips: ['203.0.113.10/32'],
              rate_limit: 120,
              created_at: '2026-12-21T03:00:00Z',
              last_used_at: '2026-12-21T03:15:02Z',
              revoked_at: null
            }
          ],
          scopes: ['auth.login', 'employees.read', 'attendance.read', 'org.read', 'leave.read']
        }
      },
      {
        id: 'clients-create',
        method: 'POST',
        path: '/api/v1/api-clients',
        title: 'Buat kredensial',
        desc: 'Menerbitkan Key ID + secret. Secret polos hanya ada di respons ini.',
        auth: 'Bearer',
        scope: 'settings:edit',
        params: [
          { name: 'name', in: 'body', type: 'string', required: true, desc: 'Nama aplikasi, maks 100 karakter.' },
          { name: 'scopes', in: 'body', type: 'string[]', required: true, desc: 'auth.login, employees.read, attendance.read, org.read, leave.read.' },
          { name: 'allowed_ips', in: 'body', type: 'string[]', desc: 'IP atau CIDR; kosong = semua IP.' },
          { name: 'rate_limit', in: 'body', type: 'integer', desc: 'Permintaan per menit, 1–10000 (bawaan 120).' }
        ],
        example: { body: { name: 'Aplikasi Anda', scopes: ['auth.login'], allowed_ips: ['203.0.113.10'], rate_limit: 120 } },
        status: 201,
        response: { client: { id: '7c1e…', key_id: 'hk_YpYhUG9VGizTIfMc', name: 'Aplikasi Anda' }, secret: 'hs_…' }
      },
      {
        id: 'clients-update',
        method: 'PUT',
        path: '/api/v1/api-clients/{id}',
        title: 'Ubah kredensial',
        desc: 'Ganti nama, scope, allowlist IP, atau batas per menit. Berlaku seketika.',
        auth: 'Bearer',
        scope: 'settings:edit',
        params: [{ name: 'id', in: 'path', type: 'uuid', required: true, desc: 'id kredensial.' }],
        example: { body: { name: 'Aplikasi Anda', scopes: ['auth.login', 'employees.read'], allowed_ips: [], rate_limit: 300 } },
        status: 200,
        response: { id: '7c1e…', name: 'Aplikasi Anda', scopes: ['auth.login', 'employees.read'] }
      },
      {
        id: 'clients-rotate',
        method: 'POST',
        path: '/api/v1/api-clients/{id}/rotate',
        title: 'Ganti secret',
        desc: 'Menerbitkan secret baru; secret lama langsung tidak berlaku.',
        auth: 'Bearer',
        scope: 'settings:edit',
        params: [{ name: 'id', in: 'path', type: 'uuid', required: true, desc: 'id kredensial.' }],
        example: {},
        status: 200,
        response: { client: { id: '7c1e…' }, secret: 'hs_…' }
      },
      {
        id: 'clients-revoke',
        method: 'DELETE',
        path: '/api/v1/api-clients/{id}',
        title: 'Cabut kredensial',
        desc: 'Permanen. Permintaan berikutnya ditolak HR-EXT-006.',
        auth: 'Bearer',
        scope: 'settings:edit',
        params: [{ name: 'id', in: 'path', type: 'uuid', required: true, desc: 'id kredensial.' }],
        example: {},
        status: 204,
        response: null
      }
    ]
  }
];

export const errorCodes: [number, string, string][] = [
  [401, 'HR-EXT-001', 'Salah satu header X-Api-* tidak dikirim.'],
  [401, 'HR-EXT-002', 'X-Api-Timestamp bukan detik unix.'],
  [401, 'HR-EXT-003', 'Selisih jam lebih dari 5 menit. Sinkronkan jam server (NTP).'],
  [401, 'HR-EXT-004', 'X-Api-Nonce bukan 16–64 karakter [A-Za-z0-9_-].'],
  [401, 'HR-EXT-005', 'Key ID tidak dikenal atau tanda tangan tidak cocok. Periksa string kanonik, secret, dan body yang di-hash.'],
  [401, 'HR-EXT-006', 'Kredensial sudah dicabut.'],
  [403, 'HR-EXT-007', 'IP pemanggil tidak ada di allowlist kredensial (IP terlihat ada di error.details.ip).'],
  [413, 'HR-EXT-008', 'Body melebihi 1 MB.'],
  [401, 'HR-EXT-009', 'Nonce sudah pernah dipakai (replay). Buat nonce baru untuk setiap permintaan.'],
  [429, 'HR-EXT-010', 'Batas permintaan per menit terlampaui. Tunggu sesuai header Retry-After.'],
  [403, 'HR-EXT-011', 'Kredensial tidak punya scope untuk endpoint ini.'],
  [503, 'HR-EXT-012', 'Layanan pendukung sementara tidak tersedia. Ulangi sebentar lagi.'],
  [400, 'HR-EXT-013', 'Data tidak valid; rincian per field ada di error.details.fields.'],
  [404, 'HR-EXT-014', 'Data tidak ditemukan.'],
  [401, 'HR-EXT-020', 'Login gagal: username atau kata sandi salah.'],
  [403, 'HR-EXT-021', 'Login gagal: akun bukan anggota perusahaan pemilik kredensial.'],
  [429, 'HR-EXT-022', 'Login dikunci sementara: 5 kali gagal dalam 15 menit untuk username yang sama (atau 5 kode MFA salah).'],
  [401, 'HR-EXT-023', 'Akun memakai MFA: sertakan totp (kode 6 digit aplikasi autentikator).'],
  [401, 'HR-EXT-024', 'Kode autentikator (totp) salah atau sudah dipakai.'],
  [403, 'HR-EXT-025', 'Login gagal: akun tidak punya akses aplikasi Eraya HR.'],
  [400, 'HR-REQ-001', 'Body bukan satu objek JSON yang valid, atau berisi field tak dikenal.'],
  [500, 'HR-INT-001', 'Galat server. Ulangi; bila berlanjut hubungi admin Eraya HR.']
];

// ---------- tanda tangan (browser, WebCrypto) ----------

const enc = (s: string) =>
  encodeURIComponent(s)
    .replace(/%20/g, '+')
    .replace(/[!'()*]/g, (c) => '%' + c.charCodeAt(0).toString(16).toUpperCase());

/** Sama dengan CanonicalQuery di backend: urut nama lalu nilai, QueryEscape (spasi = +). */
export function canonicalQuery(pairs: [string, string][]): string {
  return [...pairs]
    .sort((a, b) => (a[0] === b[0] ? (a[1] < b[1] ? -1 : a[1] > b[1] ? 1 : 0) : a[0] < b[0] ? -1 : 1))
    .map(([k, v]) => enc(k) + '=' + enc(v))
    .join('&');
}

const hex = (buf: ArrayBuffer) => [...new Uint8Array(buf)].map((b) => b.toString(16).padStart(2, '0')).join('');

export async function sha256Hex(s: string) {
  return hex(await crypto.subtle.digest('SHA-256', new TextEncoder().encode(s)));
}

export async function hmacHex(secret: string, msg: string) {
  const key = await crypto.subtle.importKey('raw', new TextEncoder().encode(secret), { name: 'HMAC', hash: 'SHA-256' }, false, ['sign']);
  return hex(await crypto.subtle.sign('HMAC', key, new TextEncoder().encode(msg)));
}

// ---------- contoh kode ----------

export const languages = ['cURL', 'Node.js', 'Python', 'PHP', 'Go', 'Java'] as const;
export type Lang = (typeof languages)[number];

type Call = { method: string; path: string; query?: Record<string, string>; body?: unknown };

const json = (v: unknown) => JSON.stringify(v);
const examplePath = (p: string) => p.replace('{id}', '1fcb7342-c5df-449e-8cc6-f1734a0f8ef5');

export function sample(lang: Lang, base: string, c: Call): string {
  const path = examplePath(c.path);
  const q = c.query ?? {};
  const qStr = canonicalQuery(Object.entries(q));
  const body = c.body === undefined ? '' : json(c.body);
  switch (lang) {
    case 'cURL':
      return `#!/usr/bin/env bash
# Butuh: curl dan openssl. Isi API_KEY_ID dan API_SECRET dari Pengaturan → REST API.
KEY_ID="\${API_KEY_ID:?}"; SECRET="\${API_SECRET:?}"
METHOD="${c.method}"
URL_PATH="${path}"
QUERY="${qStr}"               # parameter diurutkan menurut nama lalu nilai
BODY='${body}'

TS=$(date +%s)
NONCE=$(openssl rand -hex 16)
BODY_HASH=$(printf '%s' "$BODY" | openssl dgst -sha256 -hex | sed 's/^.* //')
STRING_TO_SIGN=$(printf 'HMAC-SHA256\\n%s\\n%s\\n%s\\n%s\\n%s\\n%s' "$METHOD" "$URL_PATH" "$QUERY" "$TS" "$NONCE" "$BODY_HASH")
SIGNATURE=$(printf '%s' "$STRING_TO_SIGN" | openssl dgst -sha256 -hmac "$SECRET" -hex | sed 's/^.* //')

curl -sS -X "$METHOD" "${base}$URL_PATH\${QUERY:+?$QUERY}" \\
  -H "X-Api-Key: $KEY_ID" \\
  -H "X-Api-Timestamp: $TS" \\
  -H "X-Api-Nonce: $NONCE" \\
  -H "X-Api-Signature: $SIGNATURE" \\
  -H "Accept: application/json"${body ? ` \\
  -H "Content-Type: application/json" \\
  --data-raw "$BODY"` : ''}`;
    case 'Node.js':
      return `// Node.js 18+ (fetch bawaan). Simpan kredensial di environment server, bukan di kode.
import crypto from 'node:crypto';

const BASE_URL = '${base}';
const KEY_ID = process.env.API_KEY_ID;
const SECRET = process.env.API_SECRET;

const enc = (s) =>
  encodeURIComponent(s).replace(/%20/g, '+').replace(/[!'()*]/g, (c) => '%' + c.charCodeAt(0).toString(16).toUpperCase());

// Parameter diurutkan menurut nama lalu nilai; spasi menjadi +.
function canonicalQuery(params) {
  return Object.entries(params)
    .flatMap(([k, v]) => [].concat(v).map((x) => [k, String(x)]))
    .sort((a, b) => (a[0] === b[0] ? (a[1] < b[1] ? -1 : a[1] > b[1] ? 1 : 0) : a[0] < b[0] ? -1 : 1))
    .map(([k, v]) => enc(k) + '=' + enc(v))
    .join('&');
}

async function erayaRequest(method, path, params = {}, body) {
  const query = canonicalQuery(params);
  const raw = body === undefined ? '' : JSON.stringify(body);
  const ts = String(Math.floor(Date.now() / 1000));
  const nonce = crypto.randomUUID();
  const bodyHash = crypto.createHash('sha256').update(raw).digest('hex');
  const toSign = ['HMAC-SHA256', method, path, query, ts, nonce, bodyHash].join('\\n');
  const signature = crypto.createHmac('sha256', SECRET).update(toSign).digest('hex');

  const res = await fetch(BASE_URL + path + (query ? '?' + query : ''), {
    method,
    headers: {
      'X-Api-Key': KEY_ID,
      'X-Api-Timestamp': ts,
      'X-Api-Nonce': nonce,
      'X-Api-Signature': signature,
      Accept: 'application/json',
      ...(raw && { 'Content-Type': 'application/json' })
    },
    body: raw || undefined
  });
  const data = res.status === 204 ? null : await res.json();
  if (!res.ok) throw Object.assign(new Error(data?.error?.message ?? res.statusText), { status: res.status, code: data?.error?.code });
  return data;
}

const result = await erayaRequest('${c.method}', '${path}', ${json(q)}${body ? `, ${body}` : ''});
console.log(result);`;
    case 'Python':
      return `# Python 3.8+, hanya pustaka standar.
import hashlib, hmac, json, os, time, uuid, urllib.error, urllib.parse, urllib.request

BASE_URL = "${base}"
KEY_ID = os.environ["API_KEY_ID"]
SECRET = os.environ["API_SECRET"]


def canonical_query(params):
    """Urut nama lalu nilai; nama & nilai di-encode seperti QueryEscape (spasi = +)."""
    pairs = sorted((str(k), str(x)) for k, v in params.items() for x in (v if isinstance(v, list) else [v]))
    return "&".join(urllib.parse.quote_plus(k, safe="") + "=" + urllib.parse.quote_plus(v, safe="") for k, v in pairs)


def eraya_request(method, path, params=None, body=None):
    query = canonical_query(params or {})
    raw = b"" if body is None else json.dumps(body, separators=(",", ":")).encode()
    ts = str(int(time.time()))
    nonce = uuid.uuid4().hex
    to_sign = "\\n".join(["HMAC-SHA256", method, path, query, ts, nonce, hashlib.sha256(raw).hexdigest()])
    signature = hmac.new(SECRET.encode(), to_sign.encode(), hashlib.sha256).hexdigest()
    headers = {
        "X-Api-Key": KEY_ID,
        "X-Api-Timestamp": ts,
        "X-Api-Nonce": nonce,
        "X-Api-Signature": signature,
        "Accept": "application/json",
    }
    if raw:
        headers["Content-Type"] = "application/json"
    req = urllib.request.Request(BASE_URL + path + ("?" + query if query else ""), data=raw or None, method=method, headers=headers)
    try:
        with urllib.request.urlopen(req, timeout=15) as res:
            return json.loads(res.read() or b"null")
    except urllib.error.HTTPError as e:
        raise RuntimeError(f"{e.code}: {e.read().decode()}") from None


print(eraya_request("${c.method}", "${path}", ${pyLiteral(q)}${body ? `, ${pyLiteral(c.body)}` : ''}))`;
    case 'PHP':
      return `<?php
// PHP 7.4+ dengan ekstensi curl.
const BASE_URL = '${base}';

function erayaEnc(string $s): string
{
    return str_replace('%20', '+', rawurlencode($s));
}

// Urut nama lalu nilai; spasi menjadi +.
function erayaCanonicalQuery(array $params): string
{
    $pairs = [];
    foreach ($params as $k => $v) {
        foreach ((array) $v as $x) {
            $pairs[] = [(string) $k, (string) $x];
        }
    }
    usort($pairs, fn($a, $b) => strcmp($a[0], $b[0]) ?: strcmp($a[1], $b[1]));
    return implode('&', array_map(fn($p) => erayaEnc($p[0]) . '=' . erayaEnc($p[1]), $pairs));
}

function erayaRequest(string $method, string $path, array $params = [], $body = null): ?array
{
    $query = erayaCanonicalQuery($params);
    $raw = $body === null ? '' : json_encode($body, JSON_UNESCAPED_SLASHES | JSON_UNESCAPED_UNICODE);
    $ts = (string) time();
    $nonce = bin2hex(random_bytes(16));
    $toSign = implode("\\n", ['HMAC-SHA256', $method, $path, $query, $ts, $nonce, hash('sha256', $raw)]);
    $signature = hash_hmac('sha256', $toSign, getenv('API_SECRET'));

    $headers = [
        'X-Api-Key: ' . getenv('API_KEY_ID'),
        'X-Api-Timestamp: ' . $ts,
        'X-Api-Nonce: ' . $nonce,
        'X-Api-Signature: ' . $signature,
        'Accept: application/json',
    ];
    $ch = curl_init(BASE_URL . $path . ($query !== '' ? '?' . $query : ''));
    curl_setopt_array($ch, [CURLOPT_CUSTOMREQUEST => $method, CURLOPT_RETURNTRANSFER => true, CURLOPT_TIMEOUT => 15]);
    if ($raw !== '') {
        $headers[] = 'Content-Type: application/json';
        curl_setopt($ch, CURLOPT_POSTFIELDS, $raw);
    }
    curl_setopt($ch, CURLOPT_HTTPHEADER, $headers);
    $res = curl_exec($ch);
    $status = curl_getinfo($ch, CURLINFO_HTTP_CODE);
    curl_close($ch);
    $data = json_decode((string) $res, true);
    if ($status >= 400) {
        throw new RuntimeException(($data['error']['code'] ?? $status) . ': ' . ($data['error']['message'] ?? $res));
    }
    return $data;
}

print_r(erayaRequest('${c.method}', '${path}', ${phpLiteral(q)}${body ? `, ${phpLiteral(c.body)}` : ''}));`;
    case 'Go':
      return `package main

import (
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
)

const baseURL = "${base}"

// canonicalQuery: urut nama lalu nilai, url.QueryEscape (spasi = +).
func canonicalQuery(v url.Values) string {
	var pairs [][2]string
	for k, vs := range v {
		for _, x := range vs {
			pairs = append(pairs, [2]string{k, x})
		}
	}
	sort.Slice(pairs, func(i, j int) bool {
		if pairs[i][0] != pairs[j][0] {
			return pairs[i][0] < pairs[j][0]
		}
		return pairs[i][1] < pairs[j][1]
	})
	out := make([]string, len(pairs))
	for i, p := range pairs {
		out[i] = url.QueryEscape(p[0]) + "=" + url.QueryEscape(p[1])
	}
	return strings.Join(out, "&")
}

func erayaRequest(method, path string, params url.Values, body []byte) (int, []byte, error) {
	query := canonicalQuery(params)
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	nb := make([]byte, 16)
	rand.Read(nb)
	nonce := hex.EncodeToString(nb)
	bh := sha256.Sum256(body)
	toSign := strings.Join([]string{"HMAC-SHA256", method, path, query, ts, nonce, hex.EncodeToString(bh[:])}, "\\n")
	m := hmac.New(sha256.New, []byte(os.Getenv("API_SECRET")))
	m.Write([]byte(toSign))

	u := baseURL + path
	if query != "" {
		u += "?" + query
	}
	req, err := http.NewRequest(method, u, bytes.NewReader(body))
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("X-Api-Key", os.Getenv("API_KEY_ID"))
	req.Header.Set("X-Api-Timestamp", ts)
	req.Header.Set("X-Api-Nonce", nonce)
	req.Header.Set("X-Api-Signature", hex.EncodeToString(m.Sum(nil)))
	req.Header.Set("Accept", "application/json")
	if len(body) > 0 {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := (&http.Client{Timeout: 15 * time.Second}).Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	return res.StatusCode, b, err
}

func main() {
	status, body, err := erayaRequest("${c.method}", "${path}", ${goValues(q)}, ${body ? `[]byte(\`${body}\`)` : 'nil'})
	if err != nil {
		panic(err)
	}
	fmt.Println(status, string(body))
}`;
    case 'Java':
      return `// Java 8+ tanpa pustaka tambahan (cocok juga untuk aplikasi desktop).
import java.io.ByteArrayOutputStream;
import java.io.InputStream;
import java.io.OutputStream;
import java.net.HttpURLConnection;
import java.net.URL;
import java.net.URLEncoder;
import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.util.*;
import javax.crypto.Mac;
import javax.crypto.spec.SecretKeySpec;

public class ErayaHrClient {
    private final String baseUrl, keyId, secret;

    public ErayaHrClient(String baseUrl, String keyId, String secret) {
        this.baseUrl = baseUrl;
        this.keyId = keyId;
        this.secret = secret;
    }

    static String enc(String s) throws Exception {
        // Setara url.QueryEscape Go: spasi = +, * di-encode, ~ tidak.
        return URLEncoder.encode(s, "UTF-8").replace("*", "%2A").replace("%7E", "~");
    }

    static String hex(byte[] b) {
        StringBuilder sb = new StringBuilder();
        for (byte x : b) sb.append(String.format("%02x", x));
        return sb.toString();
    }

    static String canonicalQuery(Map<String, String> params) throws Exception {
        List<String[]> pairs = new ArrayList<String[]>();
        for (Map.Entry<String, String> e : params.entrySet()) pairs.add(new String[] {e.getKey(), e.getValue()});
        Collections.sort(pairs, (a, b) -> a[0].equals(b[0]) ? a[1].compareTo(b[1]) : a[0].compareTo(b[0]));
        StringBuilder sb = new StringBuilder();
        for (String[] p : pairs) {
            if (sb.length() > 0) sb.append('&');
            sb.append(enc(p[0])).append('=').append(enc(p[1]));
        }
        return sb.toString();
    }

    /** Mengirim permintaan bertanda tangan. Hasil: [0] = status HTTP, [1] = body JSON. */
    public String[] request(String method, String path, Map<String, String> params, String jsonBody) throws Exception {
        String query = canonicalQuery(params == null ? new HashMap<String, String>() : params);
        byte[] raw = jsonBody == null ? new byte[0] : jsonBody.getBytes(StandardCharsets.UTF_8);
        String ts = String.valueOf(System.currentTimeMillis() / 1000L);
        String nonce = UUID.randomUUID().toString().replace("-", "");
        String bodyHash = hex(MessageDigest.getInstance("SHA-256").digest(raw));
        String toSign = "HMAC-SHA256\\n" + method + "\\n" + path + "\\n" + query + "\\n" + ts + "\\n" + nonce + "\\n" + bodyHash;
        Mac mac = Mac.getInstance("HmacSHA256");
        mac.init(new SecretKeySpec(secret.getBytes(StandardCharsets.UTF_8), "HmacSHA256"));
        String signature = hex(mac.doFinal(toSign.getBytes(StandardCharsets.UTF_8)));

        HttpURLConnection c = (HttpURLConnection) new URL(baseUrl + path + (query.isEmpty() ? "" : "?" + query)).openConnection();
        c.setRequestMethod(method);
        c.setConnectTimeout(10000);
        c.setReadTimeout(15000);
        c.setRequestProperty("X-Api-Key", keyId);
        c.setRequestProperty("X-Api-Timestamp", ts);
        c.setRequestProperty("X-Api-Nonce", nonce);
        c.setRequestProperty("X-Api-Signature", signature);
        c.setRequestProperty("Accept", "application/json");
        if (raw.length > 0) {
            c.setDoOutput(true);
            c.setRequestProperty("Content-Type", "application/json");
            OutputStream os = c.getOutputStream();
            os.write(raw);
            os.close();
        }
        int status = c.getResponseCode();
        InputStream in = status >= 400 ? c.getErrorStream() : c.getInputStream();
        ByteArrayOutputStream out = new ByteArrayOutputStream();
        if (in != null) {
            byte[] buf = new byte[4096];
            int n;
            while ((n = in.read(buf)) > 0) out.write(buf, 0, n);
            in.close();
        }
        return new String[] {String.valueOf(status), out.toString("UTF-8")};
    }

    public static void main(String[] args) throws Exception {
        ErayaHrClient hr = new ErayaHrClient("${base}", System.getenv("API_KEY_ID"), System.getenv("API_SECRET"));
        Map<String, String> params = new HashMap<String, String>();${Object.entries(q)
          .map(([k, v]) => `\n        params.put(${json(k)}, ${json(v)});`)
          .join('')}
        String[] res = hr.request("${c.method}", "${path}", params, ${body ? json(body) : 'null'});
        System.out.println(res[0] + " " + res[1]);
    }
}`;
  }
}

function pyLiteral(v: unknown): string {
  return JSON.stringify(v, null, 0)
    .replace(/\btrue\b/g, 'True')
    .replace(/\bfalse\b/g, 'False')
    .replace(/\bnull\b/g, 'None');
}

function phpLiteral(v: unknown): string {
  if (Array.isArray(v)) return '[' + v.map(phpLiteral).join(', ') + ']';
  if (v && typeof v === 'object')
    return '[' + Object.entries(v).map(([k, x]) => `'${k}' => ${phpLiteral(x)}`).join(', ') + ']';
  if (typeof v === 'string') return `'${v.replace(/\\/g, '\\\\').replace(/'/g, "\\'")}'`;
  return v === null ? 'null' : String(v);
}

function goValues(q: Record<string, string>): string {
  const e = Object.entries(q);
  if (!e.length) return 'nil';
  return 'url.Values{' + e.map(([k, v]) => `${json(k)}: {${json(v)}}`).join(', ') + '}';
}
