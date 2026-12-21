import 'dart:math';

import 'package:flutter_secure_storage/flutter_secure_storage.dart';

/// Penyimpan token dan profil singkat di penyimpanan terenkripsi perangkat
/// (Keychain di iOS, EncryptedSharedPreferences/Keystore di Android).
class TokenStore {
  static const _storage = FlutterSecureStorage();

  static const _kAccess = 'eraya_hr.access_token';
  static const _kRefresh = 'eraya_hr.refresh_token';
  static const _kName = 'eraya_hr.account_name';
  static const _kEmail = 'eraya_hr.account_email';
  static const _kRole = 'eraya_hr.role';
  // Identitas perangkat tetap (tidak dihapus saat logout) untuk ikatan satu perangkat per karyawan.
  static const _kDevice = 'eraya_hr.device_id';

  static String? accessToken;
  static String? refreshToken;
  static String? accountName;
  static String? accountEmail;
  static String? role;
  static String? deviceId;

  /// Muat sesi tersimpan saat aplikasi dibuka.
  static Future<void> load() async {
    accessToken = await _storage.read(key: _kAccess);
    refreshToken = await _storage.read(key: _kRefresh);
    accountName = await _storage.read(key: _kName);
    accountEmail = await _storage.read(key: _kEmail);
    role = await _storage.read(key: _kRole);
    deviceId = await _storage.read(key: _kDevice);
    if (deviceId == null || deviceId!.isEmpty) {
      deviceId = _newDeviceId();
      await _storage.write(key: _kDevice, value: deviceId);
    }
  }

  /// UUID v4 acak untuk pengenal perangkat (header X-Device-ID).
  static String _newDeviceId() {
    final rnd = Random.secure();
    final b = List<int>.generate(16, (_) => rnd.nextInt(256));
    b[6] = (b[6] & 0x0f) | 0x40;
    b[8] = (b[8] & 0x3f) | 0x80;
    final hex = b.map((e) => e.toRadixString(16).padLeft(2, '0')).join();
    return '${hex.substring(0, 8)}-${hex.substring(8, 12)}-${hex.substring(12, 16)}-${hex.substring(16, 20)}-${hex.substring(20)}';
  }

  /// Simpan token akses + refresh (mis. setelah login).
  static Future<void> saveTokens(String? access, String? refresh) async {
    accessToken = access;
    refreshToken = refresh;
    if (access != null && access.isNotEmpty) {
      await _storage.write(key: _kAccess, value: access);
    } else {
      await _storage.delete(key: _kAccess);
    }
    if (refresh != null && refresh.isNotEmpty) {
      await _storage.write(key: _kRefresh, value: refresh);
    } else {
      await _storage.delete(key: _kRefresh);
    }
  }

  /// Simpan profil singkat akun untuk tampilan beranda.
  static Future<void> saveProfile({String? name, String? email, String? roleName}) async {
    accountName = name;
    accountEmail = email;
    role = roleName;
    await _writeOrDelete(_kName, name);
    await _writeOrDelete(_kEmail, email);
    await _writeOrDelete(_kRole, roleName);
  }

  static Future<void> _writeOrDelete(String key, String? value) async {
    if (value != null && value.isNotEmpty) {
      await _storage.write(key: key, value: value);
    } else {
      await _storage.delete(key: key);
    }
  }

  /// Bersihkan semua data sesi (logout atau token tidak valid).
  static Future<void> clear() async {
    accessToken = null;
    refreshToken = null;
    accountName = null;
    accountEmail = null;
    role = null;
    // Hapus kunci sesi saja; pilihan tema tetap tersimpan.
    // Antrian presensi offline (berisi selfie) ikut dihapus agar tidak terkirim atas nama akun lain.
    for (final k in [
      _kAccess,
      _kRefresh,
      _kName,
      _kEmail,
      _kRole,
      'eraya_hr.att_queue',
      'eraya_hr.att_today',
      'eraya_hr.visit_queue',
      'eraya_hr.visit_cache',
    ]) {
      await _storage.delete(key: k);
    }
  }

  static bool get hasSession => accessToken != null && accessToken!.isNotEmpty;
}
