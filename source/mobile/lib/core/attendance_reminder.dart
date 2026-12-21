import 'package:flutter/foundation.dart';
import 'package:flutter_local_notifications/flutter_local_notifications.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:timezone/data/latest.dart' as tzdata;
import 'package:timezone/timezone.dart' as tz;

/// Satu pengingat terjadwal: [at] = jam dinding WIB.
typedef Reminder = ({int id, DateTime at, String title, String body});

/// Pengingat presensi (HR-ATT-14) dengan notifikasi lokal, tanpa FCM.
/// Dijadwalkan ulang setiap `today` dimuat; dibatalkan saat logout atau setelah absen.
class AttendanceReminder {
  static final _plugin = FlutterLocalNotificationsPlugin();
  static const _storage = FlutterSecureStorage();
  static const _kEnabled = 'eraya_hr.reminder_enabled';
  static const leadMinutes = 10;
  static const _days = 7;
  static const checkInBaseId = 100; // 100..106 = pengingat masuk hari ke-0..6
  static const checkOutId = 200;
  static const _allIds = [100, 101, 102, 103, 104, 105, 106, checkOutId]; // checkInBaseId + 0.._days-1
  static bool _ready = false;

  /// Bawaan aktif; nilai '0' = dimatikan karyawan di Akun.
  static Future<bool> enabled() async {
    try {
      return await _storage.read(key: _kEnabled) != '0';
    } catch (_) {
      return false;
    }
  }

  /// Mengubah sakelar; true = minta izin notifikasi. Penjadwalan ulang dilakukan pemanggil lewat `today`.
  static Future<void> setEnabled(bool on) async {
    await _storage.write(key: _kEnabled, value: on ? '1' : '0');
    if (!on) return cancel();
    await _init();
    await _plugin
        .resolvePlatformSpecificImplementation<AndroidFlutterLocalNotificationsPlugin>()
        ?.requestNotificationsPermission();
    await _plugin.resolvePlatformSpecificImplementation<IOSFlutterLocalNotificationsPlugin>()?.requestPermissions(
      alert: true,
      sound: true,
    );
  }

  static Future<void> _init() async {
    if (_ready) return;
    tzdata.initializeTimeZones();
    await _plugin.initialize(
      settings: const InitializationSettings(
        android: AndroidInitializationSettings('@mipmap/ic_launcher'),
        iOS: DarwinInitializationSettings(
          requestAlertPermission: false,
          requestBadgePermission: false,
          requestSoundPermission: false,
        ),
      ),
    );
    _ready = true;
  }

  /// Jadwal dari respons `today` ({date, shift {start_time, end_time, work_days}, record}).
  /// [now] = jam dinding WIB saat ini.
  // shortcut: hari libur & cuti tidak dicek, jadi pengingat masuk tetap muncul di hari itu; tambah bila ada keluhan.
  static List<Reminder> plan(Map<String, dynamic> today, DateTime now) {
    final shift = today['shift'];
    final date = DateTime.tryParse('${today['date'] ?? ''}');
    if (shift is! Map || date == null) return const [];
    (int, int)? hm(Object? v) {
      final p = '${v ?? ''}'.split(':');
      if (p.length < 2) return null;
      final h = int.tryParse(p[0]), m = int.tryParse(p[1]);
      return h == null || m == null ? null : (h, m);
    }

    final start = hm(shift['start_time']), end = hm(shift['end_time']);
    if (start == null || end == null) return const [];
    final days = ((shift['work_days'] as List?) ?? const [1, 2, 3, 4, 5]).map((e) => (e as num).toInt()).toSet();
    final rec = today['record'] is Map ? today['record'] as Map : null;
    final checkedIn = rec?['check_in_at'] != null;
    final checkedOut = rec?['check_out_at'] != null;
    final out = <Reminder>[];
    for (var i = 0; i < _days; i++) {
      final day = DateTime(date.year, date.month, date.day + i);
      if (!days.contains(day.weekday) || (i == 0 && checkedIn)) continue;
      final at = DateTime(day.year, day.month, day.day, start.$1, start.$2 - leadMinutes);
      if (!at.isAfter(now)) continue;
      out.add((
        id: checkInBaseId + i,
        at: at,
        title: 'Waktunya absen masuk',
        body: 'Shift mulai ${shift['start_time']}. Jangan lupa absen masuk.',
      ));
    }
    if (checkedIn && !checkedOut) {
      var at = DateTime(date.year, date.month, date.day, end.$1, end.$2);
      // Shift lewat tengah malam: jam pulang jatuh di hari berikutnya.
      if (end.$1 * 60 + end.$2 <= start.$1 * 60 + start.$2) at = at.add(const Duration(days: 1));
      if (at.isAfter(now)) {
        out.add((
          id: checkOutId,
          at: at,
          title: 'Waktunya absen pulang',
          body: 'Shift selesai ${shift['end_time']}. Jangan lupa absen pulang.',
        ));
      }
    }
    return out;
  }

  /// Ganti seluruh jadwal sesuai `today`. Gagal (mis. plugin tidak ada di tes) diabaikan.
  static Future<void> schedule(Map<String, dynamic> today) async {
    try {
      if (!await enabled()) return;
      await _init();
      await cancel();
      final jkt = tz.getLocation('Asia/Jakarta');
      final now = tz.TZDateTime.now(jkt);
      const details = NotificationDetails(
        android: AndroidNotificationDetails(
          'attendance_reminder',
          'Pengingat presensi',
          channelDescription: 'Pengingat absen masuk dan pulang sesuai jam shift.',
          importance: Importance.high,
          priority: Priority.high,
        ),
        iOS: DarwinNotificationDetails(),
      );
      for (final r in plan(today, DateTime(now.year, now.month, now.day, now.hour, now.minute, now.second))) {
        await _plugin.zonedSchedule(
          id: r.id,
          scheduledDate: tz.TZDateTime(jkt, r.at.year, r.at.month, r.at.day, r.at.hour, r.at.minute),
          notificationDetails: details,
          // Tanpa izin alarm tepat: boleh meleset beberapa menit saat HP hemat daya.
          androidScheduleMode: AndroidScheduleMode.inexactAllowWhileIdle,
          title: r.title,
          body: r.body,
        );
      }
    } catch (e) {
      debugPrint('pengingat presensi: $e');
    }
  }

  /// Batalkan pengingat [ids] (bawaan: semua pengingat presensi).
  static Future<void> cancel([List<int> ids = _allIds]) async {
    try {
      await _init();
      for (final id in ids) {
        await _plugin.cancel(id: id);
      }
    } catch (_) {}
  }
}
