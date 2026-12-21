import 'dart:async';
import 'dart:convert';
import 'dart:math';

import 'package:flutter/material.dart' show IconData, Icons;
import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:geolocator/geolocator.dart';

import '../../core/attendance_reminder.dart';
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
  static const _kVisitQueue = 'eraya_hr.visit_queue';
  static const _kVisitCache = 'eraya_hr.visit_cache';
  static Future<void>? _syncing;
  static Future<void>? _syncingVisits;

  /// Pesan bila presensi offline ditolak server saat dikirim (mis. di luar radius); dibaca sekali oleh UI.
  static String? syncError;

  /// Pesan bila kunjungan offline ditolak server saat dikirim; dibaca sekali oleh UI.
  static String? visitSyncError;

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
      unawaited(AttendanceReminder.schedule(data));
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
      unawaited(AttendanceReminder.schedule(data));
      return data;
    }
  }

  /// Presensi masuk/pulang. Tanpa koneksi: disimpan di antrian dengan waktu rekam perangkat,
  /// dikirim otomatis saat online. Hasil berisi `queued: true` bila masuk antrian.
  Future<Map<String, dynamic>> punch(bool isCheckIn, Map<String, dynamic> body) async {
    final kind = isCheckIn ? 'check-in' : 'check-out';
    // Sudah absen: pengingat hari ini tidak perlu lagi (pengingat pulang dijadwalkan saat `today` dimuat ulang).
    unawaited(
      AttendanceReminder.cancel([isCheckIn ? AttendanceReminder.checkInBaseId : AttendanceReminder.checkOutId]),
    );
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

  // Antrean kunjungan klien offline + salinan sesi/klien/kunjungan terakhir, terenkripsi.
  // Kunci yang sama dihapus TokenStore.clear saat logout.
  Future<List<Map<String, dynamic>>> _visitQueue() async {
    final raw = await _storage.read(key: _kVisitQueue);
    return raw == null ? [] : (jsonDecode(raw) as List).map(_asMap).toList();
  }

  Future<void> _saveVisitQueue(List<Map<String, dynamic>> q) =>
      q.isEmpty ? _storage.delete(key: _kVisitQueue) : _storage.write(key: _kVisitQueue, value: jsonEncode(q));

  Future<int> pendingVisitCount() async => (await _visitQueue()).length;

  Future<Map<String, dynamic>> _visitCache() async {
    final raw = await _storage.read(key: _kVisitCache);
    return raw == null ? <String, dynamic>{} : _asMap(jsonDecode(raw));
  }

  Future<void> _saveVisitCache({
    Map<String, dynamic>? session,
    bool sessionSet = false,
    List<Map<String, dynamic>>? clients,
    List<Map<String, dynamic>>? visits,
  }) async {
    final c = await _visitCache();
    if (sessionSet) c['session'] = session;
    if (clients != null) c['clients'] = clients;
    if (visits != null) c['visits'] = visits;
    await _storage.write(key: _kVisitCache, value: jsonEncode(c));
  }

  /// UUID v4 untuk id kunjungan yang dimulai saat offline (idempoten di server).
  String _uuidV4() {
    final rnd = Random.secure();
    final b = List<int>.generate(16, (_) => rnd.nextInt(256));
    b[6] = (b[6] & 0x0f) | 0x40;
    b[8] = (b[8] & 0x3f) | 0x80;
    final hex = b.map((e) => e.toRadixString(16).padLeft(2, '0')).join();
    return '${hex.substring(0, 8)}-${hex.substring(8, 12)}-${hex.substring(12, 16)}-${hex.substring(16, 20)}-${hex.substring(20)}';
  }

  /// Kirim antrean kunjungan offline berurutan (mulai lalu akhir). Berhenti bila masih offline;
  /// item yang ditolak server dibuang dan pesannya disimpan di [visitSyncError].
  Future<void> syncVisits() => _syncingVisits ??= _syncVisits().whenComplete(() => _syncingVisits = null);

  Future<void> _syncVisits() async {
    final q = await _visitQueue();
    while (q.isNotEmpty) {
      final it = q.first;
      try {
        if (it['op'] == 'start') {
          await _api.post('/api/mobile/v1/tracking/visits', body: _asMap(it['body']));
        } else {
          await _api.post('/api/mobile/v1/tracking/visits/${it['id']}/end', body: {'left_at': it['at']});
        }
      } on ApiException catch (e) {
        if (e.status == 0) break;
        visitSyncError = 'Kunjungan offline ${it['op'] == 'start' ? 'mulai' : 'selesai'} ditolak: ${e.message}';
      }
      q.removeAt(0);
      await _saveVisitQueue(q);
    }
  }

  /// Gabungkan daftar kunjungan dasar dengan antrean offline (mulai/akhir).
  List<Map<String, dynamic>> _mergeVisits(List<Map<String, dynamic>> base, List<Map<String, dynamic>> q) {
    final byId = <String, Map<String, dynamic>>{
      for (final v in base) '${v['id']}': {...v},
    };
    for (final it in q) {
      final id = '${it['id']}';
      if (it['op'] == 'start') {
        if (!byId.containsKey(id)) {
          byId[id] = {
            'id': it['id'],
            'client_id': it['client_id'],
            'client_name': it['client_name'] ?? '',
            'session_id': it['session_id'],
            'latitude': it['latitude'],
            'longitude': it['longitude'],
            'arrived_at': it['at'],
            'notes': it['notes'] ?? '',
            'pending': true,
          };
        }
      } else if (it['op'] == 'end' && byId.containsKey(id)) {
        final v = byId[id]!;
        final start = DateTime.tryParse('${v['arrived_at']}');
        final end = DateTime.tryParse('${it['at']}');
        final mins = start == null || end == null ? 0 : end.difference(start).inMinutes;
        byId[id] = {...v, 'left_at': it['at'], 'duration_min': mins < 0 ? 0 : mins, 'pending': true};
      }
    }
    return byId.values.toList()..sort((a, b) => '${b['arrived_at']}'.compareTo('${a['arrived_at']}'));
  }

  Future<List<Map<String, dynamic>>> _offlineVisits(String? sessionId) async {
    final c = await _visitCache();
    final base = ((c['visits'] as List?) ?? const []).map(_asMap).toList();
    final merged = _mergeVisits(base, await _visitQueue());
    if (sessionId == null || sessionId.isEmpty) return merged;
    return merged.where((v) => v['session_id'] == null || '${v['session_id']}' == sessionId).toList();
  }

  /// Live tracking: kirim satu posisi (server menolak di luar jam kerja atau bila lokasi palsu). Gagal diabaikan.
  Future<void> postLocation(Position pos) async {
    try {
      await _api.post(
        '/api/mobile/v1/attendance/location',
        body: {
          'latitude': pos.latitude,
          'longitude': pos.longitude,
          'accuracy_m': pos.accuracy,
          'is_mocked': pos.isMocked,
        },
      );
    } catch (_) {}
  }

  /// Sesi live tracking aktif milik sendiri (null bila belum mulai). Offline: salinan sesi terakhir.
  Future<Map<String, dynamic>?> activeTrackingSession() async {
    try {
      final data = _asMap(await _api.get('/api/mobile/v1/me/tracking/active'));
      final s = data['session'];
      final sess = s is Map ? _asMap(s) : null;
      await _saveVisitCache(session: sess, sessionSet: true);
      return sess;
    } on ApiException catch (e) {
      if (!isOffline(e)) return null;
      final c = await _visitCache();
      final s = c['session'];
      return s is Map ? {..._asMap(s), 'offline': true} : null;
    } catch (_) {
      return null;
    }
  }

  /// Klien aktif perusahaan untuk kunjungan lapangan. Offline: salinan daftar klien terakhir.
  Future<List<Map<String, dynamic>>> clients() async {
    try {
      final list = itemsOf(await _api.get('/api/v1/clients'));
      await _saveVisitCache(clients: list);
      return list;
    } on ApiException catch (e) {
      if (!isOffline(e)) rethrow;
      final c = await _visitCache();
      final list = c['clients'];
      return list is List ? list.map(_asMap).toList() : const [];
    }
  }

  /// Kunjungan milik sendiri, opsional pada satu sesi tracking.
  /// Mengirim antrean offline dulu; saat offline menggabungkan salinan terakhir + antrean.
  Future<List<Map<String, dynamic>>> myVisits({String? sessionId}) async {
    await syncVisits();
    try {
      final query = sessionId == null || sessionId.isEmpty ? '' : '?session_id=$sessionId';
      final data = _asMap(await _api.get('/api/mobile/v1/me/tracking/visits$query'));
      final items = ((data['items'] as List?) ?? const []).map(_asMap).toList();
      await _saveVisitCache(visits: items);
      return items;
    } on ApiException catch (e) {
      if (!isOffline(e)) rethrow;
      return _offlineVisits(sessionId);
    }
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
      await _api.post(
        '/api/mobile/v1/tracking/sessions/$sessionId/points',
        body: {
          'points': [
            {
              'latitude': pos.latitude,
              'longitude': pos.longitude,
              'accuracy_m': pos.accuracy,
              'speed_mps': pos.speed,
              'heading': pos.heading,
              'is_mocked': pos.isMocked,
              'recorded_at': DateTime.now().toUtc().toIso8601String(),
            },
          ],
        },
      );
    } catch (_) {}
  }

  /// Mulai kunjungan klien pada sesi aktif; satu kunjungan terbuka per karyawan.
  /// Tanpa koneksi: disimpan di antrean dengan id + waktu rekam perangkat, hasil berisi `queued: true`.
  Future<Map<String, dynamic>> startVisit(
    String clientId, {
    String? clientName,
    double? latitude,
    double? longitude,
    String? notes,
  }) async {
    final trimmedNotes = notes?.trim() ?? '';
    try {
      final data = await _api.post(
        '/api/mobile/v1/tracking/visits',
        body: {
          'client_id': clientId,
          'latitude': ?latitude,
          'longitude': ?longitude,
          if (trimmedNotes.isNotEmpty) 'notes': trimmedNotes,
        },
      );
      return _asMap(data);
    } on ApiException catch (e) {
      if (!isOffline(e)) rethrow;
      final q = await _visitQueue();
      final c = await _visitCache();
      final cachedVisits = ((c['visits'] as List?) ?? const []).map(_asMap);
      final hasOpen = cachedVisits.any(
        (v) => v['left_at'] == null && !q.any((x) => x['op'] == 'end' && '${x['id']}' == '${v['id']}'),
      );
      final hasQueuedOpen = q.any(
        (x) => x['op'] == 'start' && !q.any((y) => y['op'] == 'end' && '${y['id']}' == '${x['id']}'),
      );
      if (hasOpen || hasQueuedOpen) {
        throw ApiException(409, 'HR-ATT-016', 'Masih ada kunjungan klien yang belum diakhiri.');
      }
      final now = DateTime.now().toUtc().toIso8601String();
      final id = _uuidV4();
      final sess = c['session'];
      final sessionId = sess is Map ? '${_asMap(sess)['id']}' : null;
      q.add({
        'op': 'start',
        'id': id,
        'at': now,
        'client_id': clientId,
        'client_name': clientName ?? '',
        'session_id': sessionId,
        'latitude': latitude,
        'longitude': longitude,
        'notes': trimmedNotes,
        'body': {
          'id': id,
          'client_id': clientId,
          'arrived_at': now,
          'latitude': ?latitude,
          'longitude': ?longitude,
          if (trimmedNotes.isNotEmpty) 'notes': trimmedNotes,
        },
      });
      await _saveVisitQueue(q);
      unawaited(syncVisits());
      return {
        'id': id,
        'client_id': clientId,
        'client_name': clientName ?? '',
        'session_id': sessionId,
        'latitude': latitude,
        'longitude': longitude,
        'arrived_at': now,
        'notes': trimmedNotes,
        'queued': true,
        'pending': true,
      };
    }
  }

  /// Akhiri kunjungan klien (server menghitung durasi menit).
  /// Tanpa koneksi: disimpan di antrean dengan left_at perangkat, hasil berisi `queued: true`.
  Future<Map<String, dynamic>> endVisit(String visitId) async {
    try {
      return _asMap(await _api.post('/api/mobile/v1/tracking/visits/$visitId/end'));
    } on ApiException catch (e) {
      if (!isOffline(e)) rethrow;
      final q = await _visitQueue();
      final now = DateTime.now().toUtc().toIso8601String();
      if (!q.any((x) => x['op'] == 'end' && '${x['id']}' == visitId)) {
        q.add({'op': 'end', 'id': visitId, 'at': now});
        await _saveVisitQueue(q);
      }
      unawaited(syncVisits());
      return {'id': visitId, 'left_at': now, 'queued': true, 'pending': true};
    }
  }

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
