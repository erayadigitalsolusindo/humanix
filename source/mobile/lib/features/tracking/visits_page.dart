import 'dart:async';

import 'package:flutter/material.dart';
import 'package:geolocator/geolocator.dart';

import '../../core/network/api_client.dart';
import '../../core/session.dart';
import '../../core/ui/format.dart';
import '../../core/ui/theme.dart';
import '../../core/ui/widgets.dart';
import '../attendance/attendance_repository.dart';

/// Kunjungan klien saat live tracking: mulai/akhiri kunjungan pada sesi aktif.
class VisitsPage extends StatefulWidget {
  const VisitsPage({super.key});

  @override
  State<VisitsPage> createState() => _VisitsPageState();
}

class _VisitsPageState extends State<VisitsPage> {
  final _repo = AttendanceRepository();
  final _notes = TextEditingController();
  Map<String, dynamic>? _session;
  List<Map<String, dynamic>> _clients = const [];
  List<Map<String, dynamic>> _visits = const [];
  String? _clientId;
  bool _loading = true;
  bool _busy = false;
  String? _error;
  String? _message;
  Timer? _tick;

  @override
  void initState() {
    super.initState();
    _load();
    _tick = Timer.periodic(const Duration(seconds: 1), (_) {
      if (mounted && _openVisit != null) setState(() {});
    });
  }

  @override
  void dispose() {
    _tick?.cancel();
    _notes.dispose();
    super.dispose();
  }

  Map<String, dynamic>? get _openVisit {
    for (final v in _visits) {
      if (v['left_at'] == null) return v;
    }
    return null;
  }

  bool get _working => Session.punch.value == Punch.checkOut || Session.punch.value == Punch.onBreak;

  Future<void> _load() async {
    final syncErr = AttendanceRepository.visitSyncError;
    if (syncErr != null) AttendanceRepository.visitSyncError = null;
    try {
      final r = await Future.wait([_repo.activeTrackingSession(), _repo.clients()]);
      final sess = r[0] is Map ? (r[0] as Map).cast<String, dynamic>() : null;
      var visits = <Map<String, dynamic>>[];
      if (sess != null) {
        try {
          visits = await _repo.myVisits(sessionId: '${sess['id']}');
        } catch (_) {
          // Kunjungan belum tersedia (offline); tampilkan data kosong.
        }
      }
      final clients = (r[1] as List)
          .map((e) => (e as Map).cast<String, dynamic>())
          .where((c) => c['is_active'] != false)
          .toList();
      if (!mounted) return;
      setState(() {
        _session = sess;
        _clients = clients;
        _visits = visits;
        if (_clientId == null && clients.isNotEmpty) _clientId = '${clients.first['id']}';
        _error = syncErr;
      });
    } on ApiException catch (e) {
      if (mounted) setState(() => _error = e.message);
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  Future<void> _run(Future<String?> Function() f, [String? ok]) async {
    setState(() {
      _busy = true;
      _error = null;
      _message = null;
    });
    try {
      final res = await f();
      await _load();
      if (mounted && (res ?? ok) != null) setState(() => _message = res ?? ok);
    } on ApiException catch (e) {
      if (mounted) setState(() => _error = e.message);
    } catch (_) {
      if (mounted) setState(() => _error = 'Terjadi kesalahan. Coba lagi.');
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Future<void> _startSession() => _run(() async {
    final id = await _repo.ensureTrackingSession();
    if (id == null) {
      throw ApiException(0, 'HR-NET-001', 'Gagal memulai sesi live tracking. Periksa koneksi internet.');
    }
    return null;
  }, 'Sesi live tracking dimulai.');

  Future<void> _startVisit() async {
    final cid = _clientId;
    if (cid == null || cid.isEmpty) {
      setState(() => _error = 'Pilih klien dulu.');
      return;
    }
    var clientName = '';
    for (final c in _clients) {
      if ('${c['id']}' == cid) {
        clientName = '${c['name'] ?? ''}';
        break;
      }
    }
    await _run(() async {
      double? lat;
      double? lng;
      try {
        final pos = await Geolocator.getCurrentPosition(
          locationSettings: const LocationSettings(accuracy: LocationAccuracy.medium),
        );
        lat = pos.latitude;
        lng = pos.longitude;
      } catch (_) {
        // Lokasi opsional; kunjungan tetap tercatat.
      }
      final res = await _repo.startVisit(
        cid,
        clientName: clientName,
        latitude: lat,
        longitude: lng,
        notes: _notes.text.trim(),
      );
      _notes.clear();
      return res['queued'] == true
          ? 'Kunjungan disimpan offline dan dikirim otomatis saat online.'
          : null;
    }, 'Kunjungan dimulai.');
  }

  Future<void> _endVisit(String id) => _run(() async {
    final res = await _repo.endVisit(id);
    return res['queued'] == true
        ? 'Akhir kunjungan disimpan offline dan dikirim otomatis saat online.'
        : null;
  }, 'Kunjungan selesai.');

  String _elapsed(Map<String, dynamic> visit) {
    final start = parseLocal(visit['arrived_at']) ?? DateTime.now();
    final mins = DateTime.now().difference(start).inMinutes;
    return durationHm(mins < 0 ? 0 : mins);
  }

  @override
  Widget build(BuildContext context) {
    final t = context.tk;
    final session = _session;
    final open = _openVisit;
    return SubPage(
      title: 'Kunjungan klien',
      kicker: 'Live tracking',
      onRefresh: _load,
      children: [
        if (_message != null) Banner2(_message!, kind: StatusKind.ok),
        if (_error != null) Banner2(_error!),
        if (_loading)
          const Loading()
        else ...[
          if (session == null)
            AppCard(
              padding: const EdgeInsets.all(16),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Row(
                    children: [
                      const IconTile(Icons.location_on_outlined),
                      const SizedBox(width: 12),
                      Expanded(
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            const Text('Live tracking belum aktif', style: titleMd),
                            const SizedBox(height: 2),
                            Text(
                              _working
                                  ? 'Mulai sesi agar lokasi dan kunjungan klien tercatat.'
                                  : 'Sesi live tracking berjalan otomatis setelah Anda absen masuk.',
                              style: mutedSm(context),
                            ),
                          ],
                        ),
                      ),
                    ],
                  ),
                  if (_working) ...[
                    const SizedBox(height: 12),
                    PrimaryButton(
                      'Mulai sesi tracking',
                      icon: Icons.play_arrow_rounded,
                      busy: _busy,
                      onPressed: _startSession,
                    ),
                  ],
                ],
              ),
            )
          else ...[
            AppCard(
              padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 12),
              child: Row(
                children: [
                  const IconTile(Icons.route_outlined),
                  const SizedBox(width: 12),
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        const Text('Sesi tracking aktif', style: titleSm),
                        const SizedBox(height: 2),
                        Text(
                          'Mulai ${timeOf(session['start_at'])} · '
                          '${((session['distance_m'] as num? ?? 0) / 1000).toStringAsFixed(2)} km · '
                          '${session['visit_count'] ?? _visits.length} kunjungan',
                          style: mutedXs(context),
                        ),
                      ],
                    ),
                  ),
                  session['offline'] == true
                      ? const StatusPill(StatusKind.warn, 'Offline')
                      : const StatusPill(StatusKind.ok, 'Aktif'),
                ],
              ),
            ),
            const SizedBox(height: 10),
            if (open != null)
              AppCard(
                padding: const EdgeInsets.all(16),
                borderColor: t.ember.withValues(alpha: .4),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      'SEDANG BERKUNJUNGAN',
                      style: mutedXs(context).copyWith(fontWeight: FontWeight.w700, color: t.ember),
                    ),
                    const SizedBox(height: 4),
                    Text('${open['client_name'] ?? 'Klien'}', style: titleMd),
                    const SizedBox(height: 2),
                    Text(
                      'Tiba ${timeOf(open['arrived_at'])} · durasi ${_elapsed(open)}'
                      '${'${open['notes'] ?? ''}'.isNotEmpty ? ' · ${open['notes']}' : ''}',
                      style: mutedSm(context),
                    ),
                    if (open['pending'] == true) ...[
                      const SizedBox(height: 8),
                      const StatusPill(StatusKind.warn, 'Menunggu dikirim'),
                    ],
                    const SizedBox(height: 12),
                    PrimaryButton(
                      'Akhiri kunjungan',
                      icon: Icons.stop_rounded,
                      busy: _busy,
                      onPressed: () => _endVisit('${open['id']}'),
                    ),
                  ],
                ),
              )
            else
              AppCard(
                padding: const EdgeInsets.all(16),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    const Text('Mulai kunjungan', style: titleMd),
                    const SizedBox(height: 10),
                    if (_clients.isEmpty)
                      const EmptyNote(
                        'Belum ada klien aktif. Minta HR menambahkan klien di web.',
                        icon: Icons.storefront_outlined,
                      )
                    else ...[
                      DropdownButtonFormField<String>(
                        initialValue: _clients.any((c) => '${c['id']}' == _clientId) ? _clientId : '${_clients.first['id']}',
                        decoration: const InputDecoration(labelText: 'Klien'),
                        items: [
                          for (final c in _clients)
                            DropdownMenuItem(value: '${c['id']}', child: Text('${c['name']}')),
                        ],
                        onChanged: _busy ? null : (v) => setState(() => _clientId = v),
                      ),
                      const SizedBox(height: 10),
                      TextField(
                        controller: _notes,
                        maxLength: 500,
                        decoration: const InputDecoration(labelText: 'Catatan kunjungan (opsional)'),
                      ),
                      const SizedBox(height: 8),
                      PrimaryButton(
                        'Mulai kunjungan',
                        icon: Icons.location_on_outlined,
                        busy: _busy,
                        onPressed: _startVisit,
                      ),
                    ],
                  ],
                ),
              ),
            const SectionLabel('Kunjungan sesi ini'),
            if (_visits.isEmpty)
              const EmptyNote('Belum ada kunjungan pada sesi ini.', icon: Icons.storefront_outlined)
            else
              for (final (i, v) in _visits.reversed.toList().indexed) ...[
                if (i > 0) const SizedBox(height: 8),
                RowCard(
                  leading: IconTile(
                    Icons.storefront_outlined,
                    bg: v['left_at'] == null ? t.ember.withValues(alpha: .14) : null,
                  ),
                  title: '${v['client_name'] ?? 'Klien'}',
                  subtitle:
                      '${timeOf(v['arrived_at'])} – ${v['left_at'] == null ? 'berjalan' : timeOf(v['left_at'])}'
                      '${'${v['notes'] ?? ''}'.isNotEmpty ? ' · ${v['notes']}' : ''}',
                  trailing: v['pending'] == true
                      ? const StatusPill(StatusKind.warn, 'Menunggu')
                      : v['left_at'] == null
                      ? StatusPill(StatusKind.ok, _elapsed(v))
                      : Text(
                          '${v['duration_min'] ?? 0} mnt',
                          style: const TextStyle(fontWeight: FontWeight.w700, fontSize: 12, fontFeatures: tabular),
                        ),
                ),
              ],
          ],
        ],
      ],
    );
  }
}
