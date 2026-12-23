import '../../core/attendance_reminder.dart';
import '../../core/network/api_client.dart';
import '../../core/session.dart';
import '../../core/storage/token_store.dart';

class AuthRepository {
  AuthRepository([ApiClient? api]) : _api = api ?? ApiClient();

  final ApiClient _api;

  Map<String, dynamic> _asMap(dynamic v) => (v as Map).cast<String, dynamic>();

  /// [totp] kode autentikator 6 digit; wajib bila MFA akun aktif (server menjawab HR-AUTH-015).
  Future<Map<String, dynamic>> login(String email, String password, {String totp = ''}) async {
    final data = _asMap(
      await _api.post('/api/v1/auth/login', body: {'email': email, 'password': password, 'totp': totp}, auth: false),
    );
    await TokenStore.saveTokens(data['access_token'] as String?, data['refresh_token'] as String?);
    return loadMe();
  }

  Future<Map<String, dynamic>> loadMe() async {
    final me = _asMap(await _api.get('/api/v1/auth/me'));
    final account = me['account'] is Map ? _asMap(me['account']) : <String, dynamic>{};
    await TokenStore.saveProfile(
      name: account['name'] as String?,
      email: account['email'] as String?,
      roleName: (me['role_label'] ?? me['role']) as String?,
    );
    Session.permissions = ((me['permissions'] as List?) ?? const []).map((e) => '$e').toList();
    return me;
  }

  /// Daftar sesi aktif milik akun = daftar perangkat yang pernah masuk.
  Future<List<Map<String, dynamic>>> listSessions() async {
    final data = _asMap(await _api.get('/api/v1/auth/sessions'));
    final items = (data['items'] as List?) ?? const [];
    return items.map(_asMap).toList();
  }

  Future<void> revokeSession(String sessionId) async {
    await _api.delete('/api/v1/auth/sessions/$sessionId');
  }

  Future<void> logout() async {
    final rt = TokenStore.refreshToken;
    if (rt != null && rt.isNotEmpty) {
      try {
        await _api.post('/api/v1/auth/logout', body: {'refresh_token': rt}, auth: false);
      } catch (_) {
        // Sesi lokal tetap dibersihkan walau server tidak terjangkau.
      }
    }
    await TokenStore.clear();
    await AttendanceReminder.cancel();
    Session.reset();
  }
}
