import 'dart:async';
import 'dart:convert';

import 'package:flutter/material.dart' show IconData, Icons;
import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:geolocator/geolocator.dart';

import '../../core/network/api_client.dart';
import '../../core/session.dart';
import '../../core/ui/format.dart';

/// Alasan istirahat (kunci API → label, ikon); sama dengan CHECK di migrasi 0017.
const breakReasons = <String, (String, IconData)>{
  'ibadah': ('Ibadah', Icons.mosque_outlined),
  'makan': ('Makan', Icons.restaurant_rounded),
  'pribadi': ('Pribadi', Icons.person_outline_rounded),
  'lainnya': ('Lainnya', Icons.more_horiz_rounded),
};

class AttendanceRepository {
  AttendanceRepository([ApiClient? api]) : _api = api ?? ApiClient();

  final ApiClient _api;

  Map<String, dynamic> _asMap(dynamic v) => (v as Map).cast<String, dynamic>();

  // Antrian presensi offline + salinan `today` terakhir, terenkripsi (selfie = data pribadi).
  // Kunci yang sama dihapus TokenStore.clear saat logout.
  static const _storage = FlutterSecureStorage();
  static const _kQueue = 'eraya_hr.att_queue';
  static const _kToday = 'eraya_hr.att_today';
  static Future<void>? _syncing;

  /// Pesan bila presensi offline ditolak server saat dikirim (mis. di luar radius); dibaca sekali oleh UI.
  static String? syncError;

  static bool isOffline(Object e) => e is ApiException && e.status == 0;

  Future<List<Map<String, dynamic>>> _queue() async {
    final raw = await _storage.read(key: _kQueue);
    return raw == null ? [] : (jsonDecode(raw) as List).map(_asMap).toList();
  }

  Future<void> _saveQueue(List<Map<String, dynamic>> q) =>
      q.isEmpty ? _storage.delete(key: _kQueue) : _storage.write(key: _kQueue, value: jsonEncode(q));

  Future<int> pendingCount() async => (await _queue()).length;

  /// Kirim antrian offline berurutan. Berhenti bila masih offline; item yang ditolak server dibuang.
  Future<void> sync() => _syncing ??= _sync().whenComplete(() => _syncing = null);

  Future<void> _sync() async {
    final q = await _queue();
    while (q.isNotEmpty) {
      final it = q.first;
      try {
        await _api.post('/api/mobile/v1/attendance/${it['kind']}', body: _asMap(it['body']));
      } on ApiException catch (e) {
        if (e.status == 0) break;
        // Sudah tercatat (409) = berhasil; selain itu tolak dan beri tahu pengguna.
        if (e.status != 409) {
          syncError =
              'Presensi offline ${it['kind'] == 'check-in' ? 'masuk' : 'pulang'} '
              '${timeOf(it['body']['captured_at'])} ditolak: ${e.message}';
        }
      }
      q.removeAt(0);
      await _saveQueue(q);
    }
  }

  /// Data hari ini. Offline: salinan terakhir (bila tanggalnya hari ini) + antrian, ditandai `offline: true`.
  Future<Map<String, dynamic>> today() async {
    await sync();
    try {
      final data = _asMap(await _api.get('/api/mobile/v1/attendance/today'));
      await _storage.write(key: _kToday, value: jsonEncode(data));
      Session.punch.value = Session.punchOf(data);
      return data;
    } on ApiException catch (e) {
      if (!isOffline(e)) rethrow;
      final raw = await _storage.read(key: _kToday);
      final cached = raw == null ? <String, dynamic>{} : _asMap(jsonDecode(raw));
      final date = ymd(DateTime.now());
      final data = <String, dynamic>{...cached, 'date': date, 'offline': true};
      var rec = cached['date'] == date && cached['record'] is Map ? {..._asMap(cached['record'])} : null;
      for (final it in await _queue()) {
        final at = it['body']['captured_at'];
        if (it['kind'] == 'check-in') {
          rec = {...?rec, 'check_in_at': at, 'pending': true};
        } else if (rec != null) {
          rec = {...rec, 'check_out_at': at, 'pending': true};
        }
      }
      data['record'] = rec;
      Session.punch.value = Session.punchOf(data);
      return data;
    }
  }

  /// Presensi masuk/pulang. Tanpa koneksi: disimpan di antrian dengan waktu rekam perangkat,
  /// dikirim otomatis saat online. Hasil berisi `queued: true` bila masuk antrian.
  Future<Map<String, dynamic>> punch(bool isCheckIn, Map<String, dynamic> body) async {
    final kind = isCheckIn ? 'check-in' : 'check-out';
    try {
      // Antrian lama dulu agar urutan masuk → pulang terjaga.
      if (await pendingCount() > 0) throw ApiException(0, 'HR-NET-001', 'antrian');
      return _asMap(await _api.post('/api/mobile/v1/attendance/$kind', body: body));
    } on ApiException catch (e) {
      if (!isOffline(e)) rethrow;
      final q = await _queue();
      final at = DateTime.now().toUtc().toIso8601String();
      q.add({
        'kind': kind,
        'body': {...body, 'captured_at': at},
      });
      await _saveQueue(q);
      unawaited(sync());
      return {'queued': true, 'captured_at': at};
    }
  }

  /// Mulai istirahat: [reason] = ibadah | makan | pribadi | lainnya. Butuh koneksi.
  Future<Map<String, dynamic>> startBreak(String reason) async {
    final b = _asMap(await _api.post('/api/mobile/v1/attendance/break-start', body: {'reason': reason}));
    Session.punch.value = Punch.onBreak;
    return b;
  }

  Future<Map<String, dynamic>> endBreak() async {
    final b = _asMap(await _api.post('/api/mobile/v1/attendance/break-end'));
    Session.punch.value = Punch.checkOut;
    return b;
  }

  /// Live tracking: kirim satu posisi (server menolak di luar jam kerja atau bila lokasi palsu). Gagal diabaikan.
  Future<void> postLocation(Position pos) async {
    try {
      await _api.post('/api/mobile/v1/attendance/location', body: {
        'latitude': pos.latitude,
        'longitude': pos.longitude,
        'accuracy_m': pos.accuracy,
        'is_mocked': pos.isMocked,
      });
    } catch (_) {}
  }

  /// Sesi live tracking aktif milik sendiri (null bila belum mulai).
  Future<Map<String, dynamic>?> activeTrackingSession() async {
    try {
      final data = _asMap(await _api.get('/api/mobile/v1/me/tracking/active'));
      final s = data['session'];
      return s is Map ? _asMap(s) : null;
    } catch (_) {
      return null;
    }
  }

  /// Klien aktif perusahaan untuk kunjungan lapangan.
  Future<List<Map<String, dynamic>>> clients() async => itemsOf(await _api.get('/api/v1/clients'));

  /// Kunjungan pada satu sesi tracking (dari rute sesi).
  Future<List<Map<String, dynamic>>> sessionVisits(String sessionId) async {
    final data = _asMap(await _api.get('/api/v1/tracking/sessions/$sessionId/route'));
    return ((data['visits'] as List?) ?? const []).map(_asMap).toList();
  }

  /// Live tracking F4: ambil id sesi aktif milik sendiri, atau mulai sesi baru.
  Future<String?> ensureTrackingSession() async {
    try {
      final cur = await _api.get('/api/mobile/v1/me/tracking/active');
      final s = cur is Map ? cur['session'] : null;
      if (s is Map && s['id'] != null) return s['id'].toString();
      final created = await _api.post('/api/mobile/v1/tracking/sessions');
      return created is Map && created['id'] != null ? created['id'].toString() : null;
    } on ApiException catch (e) {
      if (e.status == 409) {
        try {
          final cur = await _api.get('/api/mobile/v1/me/tracking/active');
          final s = cur is Map ? cur['session'] : null;
          if (s is Map && s['id'] != null) return s['id'].toString();
        } catch (_) {}
      }
      return null;
    } catch (_) {
      return null;
    }
  }

  /// Akhiri sesi live tracking (dipanggil saat pulang/logout). Gagal diabaikan.
  Future<void> endTrackingSession(String id) async {
    try {
      await _api.request('PATCH', '/api/mobile/v1/tracking/sessions/$id');
    } catch (_) {}
  }

  /// Kirim titik rute ke sesi live tracking (batch satu titik). Gagal diabaikan.
  Future<void> postTrackingPoint(String sessionId, Position pos) async {
    try {
      await _api.post('/api/mobile/v1/tracking/sessions/$sessionId/points', body: {
        'points': [
          {
            'latitude': pos.latitude,
            'longitude': pos.longitude,
            'accuracy_m': pos.accuracy,
            'speed_mps': pos.speed,
            'heading': pos.heading,
            'is_mocked': pos.isMocked,
            'recorded_at': DateTime.now().toUtc().toIso8601String(),
          }
        ]
      });
    } catch (_) {}
  }

  /// Mulai kunjungan klien pada sesi aktif; satu kunjungan terbuka per karyawan.
  Future<Map<String, dynamic>> startVisit(String clientId, {double? latitude, double? longitude, String? notes}) async {
    final data = await _api.post('/api/mobile/v1/tracking/visits', body: {
      'client_id': clientId,
      'latitude': ?latitude,
      'longitude': ?longitude,
      if (notes != null && notes.isNotEmpty) 'notes': notes,
    });
    return _asMap(data);
  }

  /// Akhiri kunjungan klien (server menghitung durasi menit).
  Future<Map<String, dynamic>> endVisit(String visitId) async =>
      _asMap(await _api.post('/api/mobile/v1/tracking/visits/$visitId/end'));

  /// Status pendaftaran wajah milik sendiri; disimpan di [Session.faceEnrolled] untuk dipakai saat offline.
  Future<bool> faceEnrolled() async {
    final v = _asMap(await _api.get('/api/mobile/v1/me/face'))['enrolled'] == true;
    Session.faceEnrolled = v;
    return v;
  }

  /// Daftarkan wajah (embedding rata-rata) dengan persetujuan data biometrik.
  Future<void> enrollFace(List<double> embedding) async {
    await _api.request('PUT', '/api/mobile/v1/me/face', body: {'embedding': embedding, 'consent': true});
    Session.faceEnrolled = true;
  }

  Future<void> deleteFace() async {
    await _api.delete('/api/mobile/v1/me/face');
    Session.faceEnrolled = false;
  }

  /// Posisi terakhir tim yang sedang bekerja (atasan/HR).
  Future<List<Map<String, dynamic>>> live() async => itemsOf(await _api.get('/api/v1/attendance/live'));

  /// Riwayat presensi sendiri: rentang [from]..[to] (YYYY-MM-DD, maks 92 hari) atau [month] (YYYY-MM).
  Future<List<Map<String, dynamic>>> history({String? month, String? from, String? to}) async {
    final query = from != null && to != null
        ? '?from=$from&to=$to'
        : month == null || month.isEmpty
        ? ''
        : '?month=$month';
    final data = _asMap(await _api.get('/api/mobile/v1/me/attendance$query'));
    return ((data['items'] as List?) ?? const []).map(_asMap).toList();
  }

  /// Kalender bulan sendiri: {month, days: [{date, kind: workday|weekend|holiday, holiday_name?, leave_type?}]}.
  Future<List<Map<String, dynamic>>> calendar(String month) async {
    final data = _asMap(await _api.get('/api/mobile/v1/me/calendar?month=$month'));
    return ((data['days'] as List?) ?? const []).map(_asMap).toList();
  }
}
