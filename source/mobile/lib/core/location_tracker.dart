import 'dart:async';
import 'dart:io';

import 'package:geolocator/geolocator.dart';

import '../features/attendance/attendance_repository.dart';
import 'session.dart';

/// Live tracking selama jam kerja: aktif sejak absen masuk sampai absen pulang/logout.
/// Android memakai foreground service lokasi (notifikasi tetap), jadi tetap jalan saat aplikasi di latar belakang.
class LocationTracker {
  static StreamSubscription<Position>? _sub;
  static DateTime? _lastSent;
  static String? _sessionId;
  static bool _startingSession = false;
  static const interval = Duration(minutes: 5);

  static bool get _working => Session.punch.value == Punch.checkOut || Session.punch.value == Punch.onBreak;

  /// Panggil saat status presensi berubah. Cukup izin "saat aplikasi digunakan": foreground service
  /// yang dimulai saat aplikasi terbuka tetap boleh membaca lokasi di latar belakang (tanpa izin "selalu").
  static Future<void> sync() async {
    if (!_working) return stop();
    await _start();
    await _ensureSession();
  }

  // Live tracking F4: sesi server aktif selama jam kerja; titik rute dikirim ke sesi ini.
  static Future<void> _ensureSession() async {
    if (_sessionId != null || _startingSession) return;
    _startingSession = true;
    try {
      _sessionId = await AttendanceRepository().ensureTrackingSession();
    } finally {
      _startingSession = false;
    }
  }

  static Future<void> _start() async {
    if (_sub != null) return;
    try {
      if (!await Geolocator.isLocationServiceEnabled()) return;
      final perm = await Geolocator.checkPermission();
      if (perm != LocationPermission.always && perm != LocationPermission.whileInUse) return;
      final LocationSettings settings = Platform.isAndroid
          ? AndroidSettings(
              accuracy: LocationAccuracy.high,
              intervalDuration: interval,
              foregroundNotificationConfig: const ForegroundNotificationConfig(
                notificationTitle: 'Eraya HR · jam kerja',
                notificationText: 'Lokasi dibagikan ke atasan sampai Anda absen pulang.',
                enableWakeLock: true,
                setOngoing: true,
              ),
            )
          : const LocationSettings(accuracy: LocationAccuracy.high, distanceFilter: 50);
      _sub = Geolocator.getPositionStream(locationSettings: settings).listen(_onPosition, onError: (_) => stop());
    } catch (_) {
      await stop();
    }
  }

  static void _onPosition(Position p) {
    final now = DateTime.now();
    // Jaga jeda ±5 menit walau sistem mengirim posisi lebih sering.
    if (_lastSent != null && now.difference(_lastSent!) < interval - const Duration(seconds: 30)) return;
    _lastSent = now;
    final repo = AttendanceRepository();
    repo.postLocation(p);
    final sid = _sessionId;
    if (sid != null) {
      repo.postTrackingPoint(sid, p);
    } else {
      unawaited(_ensureSession().then((_) {
        final id = _sessionId;
        if (id != null) repo.postTrackingPoint(id, p);
      }));
    }
  }

  static Future<void> stop() async {
    await _sub?.cancel();
    _sub = null;
    _lastSent = null;
    final sid = _sessionId;
    _sessionId = null;
    if (sid != null) await AttendanceRepository().endTrackingSession(sid);
  }
}
