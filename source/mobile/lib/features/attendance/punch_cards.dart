import 'package:flutter/material.dart';
import 'package:geolocator/geolocator.dart';
import 'package:url_launcher/url_launcher.dart';

import '../../core/ui/format.dart';
import '../../core/ui/theme.dart';
import '../../core/ui/widgets.dart';

/// Hasil cek lokasi terhadap lokasi presensi terdekat.
class GpsCheck {
  GpsCheck(this.pos, List<Map<String, dynamic>> locs, {required this.workAnywhere}) {
    var best = double.infinity;
    for (final l in locs) {
      final d = Geolocator.distanceBetween(
        pos.latitude,
        pos.longitude,
        (l['latitude'] as num).toDouble(),
        (l['longitude'] as num).toDouble(),
      );
      if (d < best) {
        best = d;
        loc = l;
      }
    }
    distance = loc == null ? null : best;
  }

  final Position pos;
  final bool workAnywhere;
  Map<String, dynamic>? loc;
  double? distance;

  int? get radius => (loc?['radius_m'] as num?)?.toInt();
  bool get mocked => pos.isMocked;
  bool get inside => loc == null || distance! <= radius!;

  /// Boleh lanjut ke verifikasi wajah: lokasi asli dan (dalam radius atau bebas lokasi).
  bool get allowed => !mocked && (inside || workAnywhere);
}

String meters(double m) => m < 1000 ? '${m.toStringAsFixed(m < 100 ? 1 : 0)} m' : '${(m / 1000).toStringAsFixed(2)} km';

Future<void> openMaps(double lat, double lng) => launchUrl(
  Uri.parse('https://www.google.com/maps/search/?api=1&query=$lat,$lng'),
  mode: LaunchMode.externalApplication,
);

/// Kartu cek titik GPS saat lokasi palsu atau di luar radius: jarak, radius, koordinat, Refresh GPS, Buka Maps.
/// Mengembalikan posisi yang dipakai bila pengguna menekan lanjut, null bila batal.
Future<GpsCheck?> showGpsCheck(
  BuildContext context, {
  required ErayaTokens tokens,
  required GpsCheck initial,
  required Future<GpsCheck> Function() refresh,
}) => showDialog<GpsCheck>(
  context: context,
  builder: (_) => Theme(
    data: buildTheme(tokens),
    child: _GpsCheckDialog(initial: initial, refresh: refresh),
  ),
);

class _GpsCheckDialog extends StatefulWidget {
  const _GpsCheckDialog({required this.initial, required this.refresh});

  final GpsCheck initial;
  final Future<GpsCheck> Function() refresh;

  @override
  State<_GpsCheckDialog> createState() => _GpsCheckDialogState();
}

class _GpsCheckDialogState extends State<_GpsCheckDialog> {
  late GpsCheck _c = widget.initial;
  bool _busy = false;
  String? _error;

  Future<void> _refresh() async {
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      final c = await widget.refresh();
      if (mounted) setState(() => _c = c);
    } catch (e) {
      if (mounted) setState(() => _error = '$e');
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final t = context.tk;
    final c = _c;
    final (IconData icon, Color color, String title) = c.mocked
        ? (Icons.gpp_bad_rounded, t.fail, 'Lokasi Palsu Terdeteksi')
        : c.loc == null
        ? (Icons.verified_user_rounded, t.ok, 'Bebas Lokasi')
        : c.inside
        ? (Icons.verified_user_rounded, t.ok, 'Titik Ditemukan (Dalam Radius)')
        : c.workAnywhere
        ? (Icons.home_work_rounded, t.ok, 'Work From Home (Luar Radius)')
        : (Icons.gpp_maybe_rounded, t.fail, 'Di Luar Radius');
    final coord = '${c.pos.latitude.toStringAsFixed(6)}, ${c.pos.longitude.toStringAsFixed(6)}';
    return Dialog(
      insetPadding: const EdgeInsets.symmetric(horizontal: 16, vertical: 24),
      backgroundColor: Colors.transparent,
      child: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Container(
            padding: const EdgeInsets.fromLTRB(18, 20, 18, 16),
            decoration: BoxDecoration(
              color: t.card,
              borderRadius: BorderRadius.circular(22),
              border: Border.all(color: color, width: 1.5),
            ),
            child: Column(
              children: [
                Icon(icon, size: 52, color: color),
                const SizedBox(height: 10),
                Text(
                  title,
                  textAlign: TextAlign.center,
                  style: TextStyle(color: color, fontSize: 17, fontWeight: FontWeight.w800),
                ),
                const SizedBox(height: 10),
                if (c.mocked)
                  Text(
                    'Aplikasi lokasi palsu (fake GPS) terdeteksi. Matikan aplikasi tersebut lalu tekan Refresh GPS.',
                    textAlign: TextAlign.center,
                    style: mutedSm(context),
                  )
                else if (c.loc != null) ...[
                  Text('${c.loc!['name']}', style: const TextStyle(fontWeight: FontWeight.w800, fontSize: 14)),
                  if (!c.inside && !c.workAnywhere)
                    Padding(
                      padding: const EdgeInsets.only(top: 4),
                      child: Text(
                        'Mendekatlah ke lokasi presensi, lalu tekan Refresh GPS.',
                        textAlign: TextAlign.center,
                        style: mutedXs(context),
                      ),
                    ),
                  Padding(
                    padding: const EdgeInsets.symmetric(vertical: 14),
                    child: Divider(height: 1, color: t.line),
                  ),
                  Row(
                    children: [
                      _stat(context, 'Jarak Anda', meters(c.distance!)),
                      _stat(context, 'Batas Radius', '${c.radius} m'),
                    ],
                  ),
                  const SizedBox(height: 12),
                ],
                Text('GPS Anda: $coord', style: mutedXs(context).copyWith(fontFeatures: tabular)),
                if (c.loc != null)
                  Text(
                    'Titik Lokasi: ${(c.loc!['latitude'] as num).toStringAsFixed(6)}, ${(c.loc!['longitude'] as num).toStringAsFixed(6)}',
                    style: mutedXs(context).copyWith(fontFeatures: tabular),
                  ),
                Text('Akurasi ±${c.pos.accuracy.round()} m', style: mutedXs(context)),
                if (_error != null) Padding(padding: const EdgeInsets.only(top: 10), child: Banner2(_error!)),
                const SizedBox(height: 16),
                Row(
                  children: [
                    Expanded(
                      child: PrimaryButton(
                        'Refresh GPS',
                        icon: Icons.refresh_rounded,
                        ghost: true,
                        busy: _busy,
                        height: 46,
                        onPressed: _busy ? null : _refresh,
                      ),
                    ),
                    const SizedBox(width: 10),
                    Expanded(
                      child: PrimaryButton(
                        'Buka Maps',
                        icon: Icons.map_outlined,
                        ghost: true,
                        height: 46,
                        onPressed: () => openMaps(c.pos.latitude, c.pos.longitude),
                      ),
                    ),
                  ],
                ),
                const SizedBox(height: 10),
                PrimaryButton(
                  'Lanjut Liveness Detection',
                  icon: Icons.face_retouching_natural_rounded,
                  onPressed: c.allowed && !_busy ? () => Navigator.pop(context, c) : null,
                ),
              ],
            ),
          ),
          TextButton(onPressed: () => Navigator.pop(context), child: const Text('Batal')),
        ],
      ),
    );
  }

  Widget _stat(BuildContext context, String label, String value) => Expanded(
    child: Column(
      children: [
        Text(label, style: mutedXs(context)),
        const SizedBox(height: 4),
        Text(
          value,
          style: const TextStyle(fontWeight: FontWeight.w800, fontSize: 15, fontFeatures: tabular),
        ),
      ],
    ),
  );
}

/// Popup hasil absen: jam, status, lokasi, wajah.
Future<void> showPunchResult(
  BuildContext context, {
  required ErayaTokens tokens,
  required bool isCheckIn,
  required Map<String, dynamic> record,
  required GpsCheck gps,
  required bool faceVerified,
}) => showDialog<void>(
  context: context,
  barrierDismissible: false,
  builder: (ctx) => Theme(
    data: buildTheme(tokens),
    child: Builder(
      builder: (ctx) {
        final t = ctx.tk;
        final queued = record['queued'] == true;
        final late = record['late_minutes'] as int? ?? 0;
        final early = record['early_leave_minutes'] as int? ?? 0;
        final at = isCheckIn ? record['check_in_at'] : record['check_out_at'];
        final (StatusKind kind, String status) = queued
            ? (StatusKind.waiting, 'Menunggu koneksi')
            : isCheckIn
            ? (late > 0 ? (StatusKind.warn, 'Terlambat $late menit') : (StatusKind.ok, 'Tepat waktu'))
            : (early > 0 ? (StatusKind.warn, 'Pulang cepat $early menit') : (StatusKind.ok, 'Sesuai jadwal'));
        final color = queued ? t.info : t.ok;
        Widget row(IconData i, String label, String value) => Padding(
          padding: const EdgeInsets.symmetric(vertical: 6),
          child: Row(
            children: [
              Icon(i, size: 18, color: t.muted),
              const SizedBox(width: 10),
              Text(label, style: mutedSm(ctx)),
              const Spacer(),
              Flexible(
                child: Text(
                  value,
                  textAlign: TextAlign.right,
                  style: const TextStyle(fontWeight: FontWeight.w700, fontSize: 13, fontFeatures: tabular),
                ),
              ),
            ],
          ),
        );
        return Dialog(
          insetPadding: const EdgeInsets.symmetric(horizontal: 16, vertical: 24),
          backgroundColor: t.card,
          shape: RoundedRectangleBorder(
            borderRadius: BorderRadius.circular(22),
            side: BorderSide(color: color, width: 1.5),
          ),
          child: Padding(
            padding: const EdgeInsets.fromLTRB(18, 22, 18, 14),
            child: Column(
              mainAxisSize: MainAxisSize.min,
              children: [
                Icon(queued ? Icons.cloud_upload_outlined : Icons.check_circle_rounded, size: 56, color: color),
                const SizedBox(height: 10),
                Text(
                  queued
                      ? 'Absen ${isCheckIn ? 'Masuk' : 'Pulang'} Disimpan Offline'
                      : 'Absen ${isCheckIn ? 'Masuk' : 'Pulang'} Berhasil',
                  textAlign: TextAlign.center,
                  style: TextStyle(color: color, fontSize: 17, fontWeight: FontWeight.w800),
                ),
                const SizedBox(height: 4),
                Text(
                  queued ? timeOf(record['captured_at']) : timeOf(at),
                  style: const TextStyle(fontSize: 32, fontWeight: FontWeight.w800, fontFeatures: tabular),
                ),
                const SizedBox(height: 4),
                StatusPill(kind, status),
                Padding(
                  padding: const EdgeInsets.symmetric(vertical: 12),
                  child: Divider(height: 1, color: t.line),
                ),
                row(
                  Icons.place_outlined,
                  'Lokasi',
                  gps.loc == null
                      ? 'Bebas lokasi'
                      : gps.inside
                      ? '${gps.loc!['name']}'
                      : 'WFH',
                ),
                if (gps.distance != null) row(Icons.straighten_rounded, 'Jarak', meters(gps.distance!)),
                row(
                  Icons.face_rounded,
                  'Wajah',
                  faceVerified ? (queued ? 'Diverifikasi saat terkirim' : 'Terverifikasi') : 'Selfie',
                ),
                if (queued)
                  Padding(
                    padding: const EdgeInsets.only(top: 8),
                    child: Text(
                      'Presensi dikirim otomatis saat koneksi kembali.',
                      textAlign: TextAlign.center,
                      style: mutedXs(ctx),
                    ),
                  ),
                const SizedBox(height: 14),
                PrimaryButton('Selesai', icon: Icons.check_rounded, onPressed: () => Navigator.pop(ctx)),
              ],
            ),
          ),
        );
      },
    ),
  ),
);
