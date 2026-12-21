import 'package:flutter/material.dart';
import 'package:permission_handler/permission_handler.dart';

import '../../core/ui/theme.dart';
import '../../core/ui/widgets.dart';

/// Akun → Perizinan Akses: karyawan melihat dan memberi izin perangkat sendiri, beserta alasannya.
/// Mencabut izin hanya bisa lewat Pengaturan Android, jadi sakelar "mati" membuka pengaturan aplikasi.
class PermissionsPage extends StatefulWidget {
  const PermissionsPage({super.key});

  @override
  State<PermissionsPage> createState() => _PermissionsPageState();
}

class _PermissionsPageState extends State<PermissionsPage> with WidgetsBindingObserver {
  static final _items = <(Permission?, IconData, String, String)>[
    (Permission.camera, Icons.photo_camera_outlined, 'Kamera', 'Selfie dan verifikasi wajah saat absen.'),
    (
      Permission.locationWhenInUse,
      Icons.location_on_outlined,
      'Lokasi',
      'Cek radius saat absen, dan bagikan lokasi ke atasan setiap ±5 menit hanya sejak absen masuk sampai absen pulang.',
    ),
    (
      Permission.notification,
      Icons.notifications_none_rounded,
      'Notifikasi',
      'Tanda tetap di bilah notifikasi selama lokasi dibagikan.',
    ),
    // Tanpa izin: image_picker memakai pemilih foto Android; READ_MEDIA_IMAGES ditolak kebijakan Google Play.
    (
      null,
      Icons.photo_library_outlined,
      'Galeri',
      'Foto profil, nota reimbursement, dan bukti koreksi. Hanya foto yang Anda pilih yang dibaca, tanpa akses ke seluruh galeri.',
    ),
  ];

  final _status = <Permission, PermissionStatus>{};

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addObserver(this);
    _load();
  }

  @override
  void dispose() {
    WidgetsBinding.instance.removeObserver(this);
    super.dispose();
  }

  // Kembali dari Pengaturan Android: status izin mungkin berubah.
  @override
  void didChangeAppLifecycleState(AppLifecycleState s) {
    if (s == AppLifecycleState.resumed) _load();
  }

  Future<void> _load() async {
    for (final (p, _, _, _) in _items) {
      if (p != null) _status[p] = await p.status;
    }
    if (mounted) setState(() {});
  }

  Future<void> _toggle(Permission p, bool on) async {
    if (!on) {
      ScaffoldMessenger.of(context)
          .showSnackBar(const SnackBar(content: Text('Matikan izin di Pengaturan aplikasi → Izin.')));
      await openAppSettings();
      return;
    }
    final s = await p.request();
    // Sudah ditolak permanen: Android tidak menampilkan dialog lagi, arahkan ke pengaturan.
    if (s.isPermanentlyDenied) await openAppSettings();
    await _load();
  }

  @override
  Widget build(BuildContext context) {
    final t = context.tk;
    return SubPage(
      title: 'Perizinan Akses',
      onRefresh: _load,
      children: [
        Text(
          'Eraya HR hanya memakai izin di bawah untuk presensi. Anda bisa memberi atau mencabutnya kapan saja.',
          style: mutedSm(context),
        ),
        const SizedBox(height: 12),
        AppCard(
          padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 4),
          child: Column(
            children: [
              for (final (i, (p, icon, title, why)) in _items.indexed)
                Container(
                  padding: const EdgeInsets.symmetric(vertical: 12),
                  decoration: BoxDecoration(
                    border: i == _items.length - 1 ? null : Border(bottom: BorderSide(color: t.line)),
                  ),
                  child: Row(
                    children: [
                      IconTile(icon),
                      const SizedBox(width: 12),
                      Expanded(
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            Text(title, style: const TextStyle(fontWeight: FontWeight.w700, fontSize: 14)),
                            const SizedBox(height: 2),
                            Text(why, style: mutedXs(context)),
                          ],
                        ),
                      ),
                      const SizedBox(width: 8),
                      if (p == null)
                        const NeutralPill('Tanpa izin')
                      else
                        Switch(
                          value: _status[p]?.isGranted ?? false,
                          onChanged: _status[p] == null ? null : (on) => _toggle(p, on),
                        ),
                    ],
                  ),
                ),
            ],
          ),
        ),
      ],
    );
  }
}
