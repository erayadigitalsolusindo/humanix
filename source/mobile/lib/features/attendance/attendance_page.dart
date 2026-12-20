import 'dart:convert';
import 'dart:typed_data';

import 'package:flutter/material.dart';
import 'package:geolocator/geolocator.dart';
import 'package:image_picker/image_picker.dart';

import '../../core/network/api_client.dart';
import 'attendance_repository.dart';
import 'history_page.dart';

class AttendancePage extends StatefulWidget {
  const AttendancePage({super.key});

  @override
  State<AttendancePage> createState() => _AttendancePageState();
}

class _AttendancePageState extends State<AttendancePage> {
  final _repo = AttendanceRepository();
  final _picker = ImagePicker();

  Map<String, dynamic>? _today;
  bool _loading = true;
  bool _busy = false;
  String? _error;
  String? _message;
  String? _action;

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    setState(() {
      _loading = true;
      _error = null;
    });
    try {
      final data = await _repo.today();
      if (mounted) setState(() => _today = data);
    } on ApiException catch (e) {
      if (mounted) setState(() => _error = e.message);
    } catch (_) {
      if (mounted) setState(() => _error = 'Gagal memuat data presensi.');
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  Future<Position> _position() async {
    if (!await Geolocator.isLocationServiceEnabled()) {
      throw const _FlowError('Layanan lokasi (GPS) tidak aktif. Aktifkan lalu coba lagi.');
    }
    var perm = await Geolocator.checkPermission();
    if (perm == LocationPermission.denied) {
      perm = await Geolocator.requestPermission();
    }
    if (perm == LocationPermission.denied || perm == LocationPermission.deniedForever) {
      throw const _FlowError('Izin lokasi ditolak. Buka pengaturan aplikasi untuk mengizinkan lokasi.');
    }
    return Geolocator.getCurrentPosition(
      locationSettings: const LocationSettings(accuracy: LocationAccuracy.high),
    );
  }

  Future<String> _selfie() async {
    final file = await _picker.pickImage(
      source: ImageSource.camera,
      preferredCameraDevice: CameraDevice.front,
      imageQuality: 60,
      maxWidth: 720,
    );
    if (file == null) {
      throw const _FlowError('Selfie dibatalkan.');
    }
    final Uint8List bytes = await file.readAsBytes();
    if (bytes.isEmpty) {
      throw const _FlowError('Foto selfie gagal diambil.');
    }
    return 'data:image/jpeg;base64,${base64Encode(bytes)}';
  }

  Future<void> _punch(bool isCheckIn) async {
    setState(() {
      _busy = true;
      _error = null;
      _message = null;
      _action = isCheckIn ? 'Mengambil lokasi & selfie…' : 'Mengambil lokasi & selfie…';
    });
    try {
      final pos = await _position();
      final selfie = await _selfie();
      setState(() => _action = 'Mengirim presensi…');
      final body = {
        'latitude': pos.latitude,
        'longitude': pos.longitude,
        'accuracy_m': pos.accuracy,
        'selfie': selfie,
      };
      final rec = isCheckIn ? await _repo.checkIn(body) : await _repo.checkOut(body);
      final late = rec['late_minutes'] as int? ?? 0;
      final early = rec['early_leave_minutes'] as int? ?? 0;
      if (mounted) {
        setState(() {
          _message = isCheckIn
              ? (late > 0 ? 'Presensi masuk tercatat. Terlambat $late menit.' : 'Presensi masuk tercatat tepat waktu.')
              : (early > 0 ? 'Presensi pulang tercatat. Pulang cepat $early menit.' : 'Presensi pulang tercatat.');
        });
      }
      await _load();
    } on _FlowError catch (e) {
      if (mounted) setState(() => _error = e.message);
    } on ApiException catch (e) {
      if (mounted) setState(() => _error = e.message);
    } catch (_) {
      if (mounted) setState(() => _error = 'Presensi gagal. Coba lagi.');
    } finally {
      if (mounted) {
        setState(() {
          _busy = false;
          _action = null;
        });
      }
    }
  }

  String _time(Object? iso) {
    if (iso == null) return '—';
    final dt = DateTime.tryParse(iso.toString())?.toLocal();
    if (dt == null) return '—';
    return '${dt.hour.toString().padLeft(2, '0')}:${dt.minute.toString().padLeft(2, '0')}';
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final rec = _today?['record'] is Map ? (_today!['record'] as Map).cast<String, dynamic>() : null;
    final shift = _today?['shift'] is Map ? (_today!['shift'] as Map).cast<String, dynamic>() : null;
    final locs = (_today?['locations'] as List?) ?? const [];
    final checkedIn = rec?['check_in_at'] != null;
    final checkedOut = rec?['check_out_at'] != null;

    return Scaffold(
      appBar: AppBar(
        title: const Text('Presensi'),
        actions: [
          IconButton(
            tooltip: 'Riwayat',
            icon: const Icon(Icons.history),
            onPressed: () => Navigator.of(context).push(MaterialPageRoute(builder: (_) => const HistoryPage())),
          ),
        ],
      ),
      body: RefreshIndicator(
        onRefresh: _load,
        child: ListView(
          padding: const EdgeInsets.all(16),
          children: [
            if (_loading)
              const Padding(padding: EdgeInsets.all(24), child: Center(child: CircularProgressIndicator()))
            else ...[
              Card(
                child: Padding(
                  padding: const EdgeInsets.all(20),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text('Hari ini', style: theme.textTheme.labelMedium),
                      const SizedBox(height: 4),
                      Text(
                        '${_today?['date'] ?? '-'}',
                        style: theme.textTheme.titleMedium?.copyWith(fontWeight: FontWeight.w800),
                      ),
                      const SizedBox(height: 8),
                      Text(
                        shift == null
                            ? 'Shift belum diatur untuk akun ini.'
                            : 'Shift ${shift['name']} · ${shift['start_time']}–${shift['end_time']}',
                        style: theme.textTheme.bodySmall,
                      ),
                      const Divider(height: 28),
                      Row(
                        children: [
                          Expanded(
                            child: _PunchInfo(
                              label: 'Masuk',
                              value: _time(rec?['check_in_at']),
                              note: rec?['check_in_status'] == 'late'
                                  ? 'Terlambat ${rec?['late_minutes']} menit'
                                  : (checkedIn ? 'Tepat waktu' : 'Belum presensi'),
                            ),
                          ),
                          Expanded(
                            child: _PunchInfo(
                              label: 'Pulang',
                              value: _time(rec?['check_out_at']),
                              note: rec?['check_out_status'] == 'early_leave'
                                  ? 'Pulang cepat ${rec?['early_leave_minutes']} menit'
                                  : (checkedOut ? 'Selesai' : 'Belum presensi'),
                            ),
                          ),
                        ],
                      ),
                    ],
                  ),
                ),
              ),
              const SizedBox(height: 16),
              if (_error != null)
                Padding(
                  padding: const EdgeInsets.only(bottom: 12),
                  child: Container(
                    padding: const EdgeInsets.all(12),
                    decoration: BoxDecoration(
                      color: const Color(0xFFEB5757).withValues(alpha: 0.15),
                      borderRadius: BorderRadius.circular(12),
                    ),
                    child: Text(_error!, style: const TextStyle(color: Color(0xFFEB5757))),
                  ),
                ),
              if (_message != null)
                Padding(
                  padding: const EdgeInsets.only(bottom: 12),
                  child: Container(
                    padding: const EdgeInsets.all(12),
                    decoration: BoxDecoration(
                      color: const Color(0xFF27AE60).withValues(alpha: 0.15),
                      borderRadius: BorderRadius.circular(12),
                    ),
                    child: Text(_message!, style: const TextStyle(color: Color(0xFF27AE60))),
                  ),
                ),
              FilledButton.icon(
                onPressed: _busy || checkedIn ? null : () => _punch(true),
                icon: const Icon(Icons.login),
                label: Text(checkedIn ? 'Sudah presensi masuk' : 'Presensi Masuk'),
              ),
              const SizedBox(height: 12),
              OutlinedButton.icon(
                onPressed: _busy || !checkedIn || checkedOut ? null : () => _punch(false),
                icon: const Icon(Icons.logout),
                label: Text(checkedOut ? 'Sudah presensi pulang' : 'Presensi Pulang'),
              ),
              if (_busy)
                Padding(
                  padding: const EdgeInsets.only(top: 12),
                  child: Row(
                    children: [
                      const SizedBox(width: 18, height: 18, child: CircularProgressIndicator(strokeWidth: 2)),
                      const SizedBox(width: 10),
                      Text(_action ?? 'Memproses…', style: theme.textTheme.bodySmall),
                    ],
                  ),
                ),
              const SizedBox(height: 16),
              Card(
                child: Padding(
                  padding: const EdgeInsets.all(16),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text('Validasi lokasi', style: theme.textTheme.titleSmall?.copyWith(fontWeight: FontWeight.w700)),
                      const SizedBox(height: 6),
                      Text(
                        locs.isEmpty
                            ? 'Belum ada lokasi presensi (geofence) yang diatur HR. Presensi diizinkan dari lokasi mana pun.'
                            : 'Presensi harus berada dalam radius ${locs.first['radius_m']} m dari lokasi ${locs.first['name']}. Selfie wajib diambil langsung dari kamera.',
                        style: theme.textTheme.bodySmall,
                      ),
                    ],
                  ),
                ),
              ),
            ],
          ],
        ),
      ),
    );
  }
}

class _FlowError implements Exception {
  const _FlowError(this.message);
  final String message;
}

class _PunchInfo extends StatelessWidget {
  const _PunchInfo({required this.label, required this.value, required this.note});

  final String label;
  final String value;
  final String note;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(label, style: theme.textTheme.labelMedium),
        const SizedBox(height: 2),
        Text(value, style: theme.textTheme.headlineSmall?.copyWith(fontWeight: FontWeight.w800)),
        Text(note, style: theme.textTheme.bodySmall),
      ],
    );
  }
}
