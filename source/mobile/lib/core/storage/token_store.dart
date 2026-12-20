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

  static String? accessToken;
  static String? refreshToken;
  static String? accountName;
  static String? accountEmail;
  static String? role;

  /// Muat sesi tersimpan saat aplikasi dibuka.
  static Future<void> load() async {
    accessToken = await _storage.read(key: _kAccess);
    refreshToken = await _storage.read(key: _kRefresh);
    accountName = await _storage.read(key: _kName);
    accountEmail = await _storage.read(key: _kEmail);
    role = await _storage.read(key: _kRole);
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
    await _storage.deleteAll();
  }

  static bool get hasSession => accessToken != null && accessToken!.isNotEmpty;
}
