import '../../core/network/api_client.dart';

class AttendanceRepository {
  AttendanceRepository([ApiClient? api]) : _api = api ?? ApiClient();

  final ApiClient _api;

  Map<String, dynamic> _asMap(dynamic v) => (v as Map).cast<String, dynamic>();

  Future<Map<String, dynamic>> today() async {
    return _asMap(await _api.get('/api/mobile/v1/attendance/today'));
  }

  Future<Map<String, dynamic>> checkIn(Map<String, dynamic> body) async {
    return _asMap(await _api.post('/api/mobile/v1/attendance/check-in', body: body));
  }

  Future<Map<String, dynamic>> checkOut(Map<String, dynamic> body) async {
    return _asMap(await _api.post('/api/mobile/v1/attendance/check-out', body: body));
  }

  Future<List<Map<String, dynamic>>> history({String? month}) async {
    final query = month == null || month.isEmpty ? '' : '?month=$month';
    final data = _asMap(await _api.get('/api/mobile/v1/me/attendance$query'));
    return ((data['items'] as List?) ?? const []).map(_asMap).toList();
  }
}
