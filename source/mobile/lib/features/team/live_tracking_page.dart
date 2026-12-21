import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_map/flutter_map.dart';
import 'package:latlong2/latlong.dart';
import 'package:url_launcher/url_launcher.dart';

import '../../core/network/api_client.dart';
import '../../core/ui/format.dart';
import '../../core/ui/theme.dart';
import '../../core/ui/widgets.dart';
import '../attendance/attendance_repository.dart';

/// Live tracking: posisi terakhir karyawan yang sedang bekerja (`GET /api/v1/attendance/live`).
/// Posisi dikirim aplikasi karyawan tiap 5 menit selama sudah absen masuk dan belum pulang.
class LiveTrackingPage extends StatefulWidget {
  const LiveTrackingPage({super.key});

  @override
  State<LiveTrackingPage> createState() => _LiveTrackingPageState();
}

class _LiveTrackingPageState extends State<LiveTrackingPage> {
  final _repo = AttendanceRepository();
  List<Map<String, dynamic>> _people = const [];
  List<Map<String, dynamic>> _locs = const [];
  bool _loading = true;
  String? _error;
  late final Timer _auto;
  final _map = MapController();
  bool _fitted = false;

  @override
  void initState() {
    super.initState();
    _load();
    _auto = Timer.periodic(const Duration(minutes: 1), (_) => _load());
  }

  @override
  void dispose() {
    _auto.cancel();
    super.dispose();
  }

  Future<void> _load() async {
    try {
      final r = await Future.wait([_repo.live(), _repo.today()]);
      if (!mounted) return;
      setState(() {
        _people = r[0] as List<Map<String, dynamic>>;
        _locs = (((r[1] as Map)['locations'] as List?) ?? const [])
            .map((e) => (e as Map).cast<String, dynamic>())
            .toList();
        _error = null;
      });
      if (!_fitted) WidgetsBinding.instance.addPostFrameCallback((_) => _fit());
    } on ApiException catch (e) {
      if (mounted) setState(() => _error = e.message);
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  static (StatusKind, String) _status(Map<String, dynamic> p) {
    if (p['on_break'] == true) return (StatusKind.waiting, 'Istirahat');
    return switch (p['status']) {
      'on_site' => (StatusKind.ok, 'Di lokasi'),
      'off_site' => (StatusKind.warn, 'Luar area'),
      'active' => (StatusKind.ok, 'Aktif'),
      'stale' => (StatusKind.fail, 'Sinyal hilang'),
      _ => (StatusKind.fail, 'Belum ada posisi'),
    };
  }

  static String _initials(String name) {
    final w = name.trim().split(RegExp(r'\s+')).where((e) => e.isNotEmpty).toList();
    return w.take(2).map((e) => e[0].toUpperCase()).join();
  }

  String _subtitle(Map<String, dynamic> p) {
    final at = parseLocal(p['captured_at']);
    if (at == null) return 'Masuk ${timeOf(p['check_in_at'])} · posisi belum terkirim';
    final ago = DateTime.now().difference(at).inMinutes;
    final where = '${p['location_name'] ?? ''}'.isEmpty
        ? ''
        : '${p['location_name']} · ${thousands((p['distance_m'] as num? ?? 0).round())} m · ';
    return '$where${ago < 1 ? 'baru saja' : '$ago mnt lalu'}';
  }

  static LatLng? _at(Map<String, dynamic> m) =>
      m['latitude'] == null ? null : LatLng((m['latitude'] as num).toDouble(), (m['longitude'] as num).toDouble());

  /// Arahkan peta agar semua karyawan dan lokasi presensi terlihat (sekali, saat data pertama tiba).
  void _fit() {
    if (!mounted) return;
    final pts = [..._people.map(_at), ..._locs.map(_at)].whereType<LatLng>().toList();
    if (pts.isEmpty) return;
    _fitted = true;
    _map.fitCamera(
      CameraFit.coordinates(
        coordinates: pts,
        padding: EdgeInsets.fromLTRB(48, MediaQuery.paddingOf(context).top + 80, 48, 48),
        maxZoom: 17,
      ),
    );
  }

  Future<void> _openMap(Map<String, dynamic> p) async {
    if (p['latitude'] == null) return;
    final uri = Uri.parse('https://www.google.com/maps/search/?api=1&query=${p['latitude']},${p['longitude']}');
    await launchUrl(uri, mode: LaunchMode.externalApplication);
  }

  @override
  Widget build(BuildContext context) {
    final t = context.tk;
    final pad = MediaQuery.paddingOf(context);
    return Scaffold(
      body: LayoutBuilder(
        builder: (context, c) {
          final mapH = c.maxHeight * .62;
          return Stack(
            children: [
              Positioned(
                left: 0,
                right: 0,
                top: 0,
                height: mapH,
                child: FlutterMap(
                  mapController: _map,
                  // Awal: seluruh Indonesia sampai data posisi tiba.
                  options: const MapOptions(initialCenter: LatLng(-2.5, 118), initialZoom: 4.5),
                  children: [
                    TileLayer(
                      urlTemplate: 'https://tile.openstreetmap.org/{z}/{x}/{y}.png',
                      userAgentPackageName: 'id.eraya.eraya_hr_mobile',
                    ),
                    CircleLayer(
                      circles: [
                        for (final l in _locs)
                          CircleMarker(
                            point: _at(l)!,
                            radius: (l['radius_m'] as num).toDouble(),
                            useRadiusInMeter: true,
                            color: t.ember.withValues(alpha: .15),
                            borderColor: t.ember,
                            borderStrokeWidth: 1.5,
                          ),
                      ],
                    ),
                    MarkerLayer(
                      markers: [
                        for (final p in _people)
                          if (_at(p) != null)
                            Marker(
                              point: _at(p)!,
                              width: 44,
                              height: 42,
                              child: GestureDetector(
                                onTap: () => _openMap(p),
                                child: _Pin(initial: _initials('${p['name']}'), kind: _status(p).$1),
                              ),
                            ),
                      ],
                    ),
                    SimpleAttributionLayer.singleLink(text: '© OpenStreetMap contributors'),
                  ],
                ),
              ),
              Positioned(
                top: pad.top + 8,
                left: 18,
                right: 18,
                child: Row(
                  children: [
                    IconBtn(
                      Icons.arrow_back_rounded,
                      tooltip: 'Kembali',
                      onTap: () => Navigator.of(context).maybePop(),
                    ),
                    const Spacer(),
                    Container(
                      padding: const EdgeInsets.symmetric(horizontal: 11, vertical: 7),
                      decoration: BoxDecoration(
                        color: t.card,
                        borderRadius: BorderRadius.circular(12),
                        border: Border.all(color: t.line),
                      ),
                      child: Text(
                        'Sedang bekerja · ${_people.length}',
                        style: const TextStyle(fontSize: 12, fontWeight: FontWeight.w600),
                      ),
                    ),
                    const Spacer(),
                    IconBtn(Icons.refresh_rounded, tooltip: 'Muat ulang', onTap: _load),
                  ],
                ),
              ),
              DraggableScrollableSheet(
                initialChildSize: .42,
                minChildSize: .2,
                maxChildSize: .9,
                snap: true,
                builder: (context, scroll) => Container(
                  decoration: BoxDecoration(
                    color: t.coal,
                    borderRadius: const BorderRadius.vertical(top: Radius.circular(26)),
                    boxShadow: [
                      BoxShadow(
                        color: Colors.black.withValues(alpha: t.isLight ? .18 : .4),
                        blurRadius: 30,
                        offset: const Offset(0, -12),
                        spreadRadius: -14,
                      ),
                    ],
                  ),
                  child: RefreshIndicator(
                    onRefresh: _load,
                    child: ListView(
                      controller: scroll,
                      padding: EdgeInsets.fromLTRB(16, 10, 16, 24 + pad.bottom),
                      children: [
                        Center(
                          child: Container(
                            width: 40,
                            height: 4,
                            margin: const EdgeInsets.only(bottom: 12),
                            decoration: BoxDecoration(color: t.line, borderRadius: BorderRadius.circular(4)),
                          ),
                        ),
                        if (_error != null) Banner2(_error!),
                        if (_loading) const Loading(),
                        if (!_loading && _people.isEmpty) const EmptyNote('Belum ada karyawan yang sedang bekerja.'),
                        for (final p in _people)
                          Padding(
                            padding: const EdgeInsets.only(bottom: 8),
                            child: RowCard(
                              padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 10),
                              onTap: _at(p) == null ? null : () => _map.move(_at(p)!, 17),
                              leading: WhoAvatar(_initials('${p['name']}')),
                              title: '${p['name']}',
                              subtitle: _subtitle(p),
                              trailing: StatusPill(_status(p).$1, _status(p).$2),
                            ),
                          ),
                        Padding(
                          padding: const EdgeInsets.only(top: 4),
                          child: Text(
                            'Posisi hanya dikirim setelah absen masuk dan sebelum pulang, saat aplikasi terbuka. Ketuk nama untuk menuju posisinya, ketuk pin untuk membuka Google Maps.',
                            style: mutedSm(context),
                          ),
                        ),
                      ],
                    ),
                  ),
                ),
              ),
            ],
          );
        },
      ),
    );
  }
}

class _Pin extends StatelessWidget {
  const _Pin({required this.initial, required this.kind});

  final String initial;
  final StatusKind kind;

  @override
  Widget build(BuildContext context) {
    final t = context.tk;
    final (fg, bg) = switch (kind) {
      StatusKind.ok => (t.ok, t.card),
      StatusKind.warn => (t.warn, t.card),
      StatusKind.fail => (t.fail, t.card),
      StatusKind.sos => (Colors.white, t.bad),
      StatusKind.waiting => (t.cream, t.card),
    };
    return SizedBox(
      width: 44,
      height: 42,
      child: Stack(
        clipBehavior: Clip.none,
        children: [
          Container(
            width: 36,
            height: 36,
            alignment: Alignment.center,
            decoration: BoxDecoration(
              color: t.card,
              shape: BoxShape.circle,
              border: Border.all(color: kind == StatusKind.sos ? t.bad : t.cream, width: 2),
              boxShadow: [
                if (kind == StatusKind.sos) BoxShadow(color: t.bad.withValues(alpha: .25), spreadRadius: 6),
                BoxShadow(
                  color: Colors.black.withValues(alpha: .45),
                  blurRadius: 14,
                  offset: const Offset(0, 6),
                  spreadRadius: -4,
                ),
              ],
            ),
            child: Text(initial, style: const TextStyle(fontSize: 12, fontWeight: FontWeight.w800)),
          ),
          Positioned(
            right: 2,
            bottom: 0,
            child: Container(
              width: 18,
              height: 18,
              decoration: BoxDecoration(
                color: bg,
                shape: BoxShape.circle,
                boxShadow: [BoxShadow(color: t.card, spreadRadius: 2)],
              ),
              child: Icon(
                kind == StatusKind.waiting ? Icons.arrow_forward_rounded : StatusPill.iconFor(kind),
                size: 11,
                color: fg,
              ),
            ),
          ),
        ],
      ),
    );
  }
}
