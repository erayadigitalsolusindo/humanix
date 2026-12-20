import 'dart:convert';

import 'package:http/http.dart' as http;

import '../config/app_config.dart';
import '../storage/token_store.dart';

/// Galat API dengan amplop seragam `{ "error": { "code", "message" } }`.
class ApiException implements Exception {
  ApiException(this.status, this.code, this.message);

  final int status;
  final String code;
  final String message;

  @override
  String toString() => message;
}

class ApiClient {
  ApiClient([http.Client? client]) : _client = client ?? http.Client();

  final http.Client _client;

  Future<dynamic> request(
    String method,
    String path, {
    Map<String, dynamic>? body,
    bool auth = true,
  }) async {
    final uri = Uri.parse('${AppConfig.apiBaseUrl}$path');
    final headers = <String, String>{'Accept': 'application/json'};
    if (body != null) headers['Content-Type'] = 'application/json';
    if (auth && TokenStore.hasSession) {
      headers['Authorization'] = 'Bearer ${TokenStore.accessToken}';
    }

    http.Response res;
    try {
      final req = http.Request(method, uri)..headers.addAll(headers);
      if (body != null) req.body = jsonEncode(body);
      final streamed = await _client.send(req);
      res = await http.Response.fromStream(streamed);
    } catch (_) {
      throw ApiException(0, 'HR-NET-001', 'Tidak dapat terhubung ke server.');
    }

    dynamic data;
    if (res.body.isNotEmpty) {
      try {
        data = jsonDecode(res.body);
      } catch (_) {
        data = null;
      }
    }
    if (res.statusCode < 200 || res.statusCode >= 300) {
      final err = data is Map<String, dynamic> ? data['error'] : null;
      final code = (err is Map ? err['code'] : null)?.toString() ?? 'HR-INT-001';
      final message =
          (err is Map ? err['message'] : null)?.toString() ?? 'Terjadi kesalahan pada server.';
      throw ApiException(res.statusCode, code, message);
    }
    return data;
  }

  Future<dynamic> get(String path, {bool auth = true}) => request('GET', path, auth: auth);

  Future<dynamic> post(String path, {Map<String, dynamic>? body, bool auth = true}) =>
      request('POST', path, body: body, auth: auth);

  Future<dynamic> delete(String path, {bool auth = true}) => request('DELETE', path, auth: auth);
}
