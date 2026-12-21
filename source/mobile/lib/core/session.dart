import 'package:flutter/foundation.dart';

import 'network/api_client.dart';

Map<String, dynamic> asMap(dynamic v) => (v as Map).cast<String, dynamic>();
List<Map<String, dynamic>> itemsOf(dynamic data) =>
    (((data as Map?)?['items'] as List?) ?? const []).map(asMap).toList();

/// Status presensi hari ini: menentukan aksi tombol absen di nav.
enum Punch { checkIn, checkOut, onBreak, done }

/// Data sesi di memori: izin dan id karyawan milik akun yang login.
class Session {
  /// Diperbarui beranda/layar presensi setiap memuat data hari ini.
  static final punch = ValueNotifier<Punch>(Punch.checkIn);

  /// Status dari respons `attendance/today` (atau versi offline-nya).
  static Punch punchOf(Map<String, dynamic>? today) {
    final rec = today?['record'];
    if (rec is! Map || rec['check_in_at'] == null) return Punch.checkIn;
    if (rec['check_out_at'] != null) return Punch.done;
    return openBreak(today) != null ? Punch.onBreak : Punch.checkOut;
  }

  /// Istirahat yang sedang berjalan (tanpa `ended_at`) dari respons `attendance/today`.
  static Map<String, dynamic>? openBreak(Map<String, dynamic>? today) {
    for (final b in (today?['breaks'] as List?) ?? const []) {
      if (b is Map && b['ended_at'] == null) return asMap(b);
    }
    return null;
  }

  static List<String> _permissions = const [];
  static List<String> get permissions => _permissions;
  static set permissions(List<String> v) {
    _permissions = v;
    approver.value = isApprover;
  }

  /// Berubah saat izin dimuat; kerangka utama memakai ini untuk memilih nav mode atasan.
  static final approver = ValueNotifier<bool>(false);
  /// Wajah sudah terdaftar (null = belum diketahui, mis. offline sejak login).
  static bool? faceEnrolled;
  static String? employeeId;
  static String? employeeName;

  /// Profil karyawan terakhir (`me/profile`): employee_no, position_name, department_name, dst.
  static Map<String, dynamic>? profile;

  static bool can(String perm) => permissions.contains(perm);

  /// Pemegang izin approve modul mana pun dianggap penyetuju (mode atasan).
  static bool get isApprover => _permissions.any((p) => p.endsWith(':approve'));

  static void reset() {
    permissions = const [];
    punch.value = Punch.checkIn;
    employeeId = null;
    employeeName = null;
    faceEnrolled = null;
    profile = null;
  }

  /// Id karyawan milik akun dari `GET /api/mobile/v1/me/profile` (null bila akun belum tertaut).
  static Future<String?> resolveEmployeeId([ApiClient? api]) async {
    if (employeeId != null) return employeeId;
    try {
      final p = asMap(await (api ?? ApiClient()).get('/api/mobile/v1/me/profile'));
      profile = p;
      employeeId = p['id'] as String?;
      employeeName ??= p['name'] as String?;
    } catch (_) {
      // Dibiarkan null; layar menampilkan pesan bila id dibutuhkan.
    }
    return employeeId;
  }
}
