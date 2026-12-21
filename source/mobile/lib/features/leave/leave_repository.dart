import '../../core/network/api_client.dart';

class LeaveRepository {
  LeaveRepository([ApiClient? api]) : _api = api ?? ApiClient();

  final ApiClient _api;

  Map<String, dynamic> _asMap(dynamic v) => (v as Map).cast<String, dynamic>();

  Future<List<Map<String, dynamic>>> types() async {
    final d = _asMap(await _api.get('/api/v1/leave-types'));
    return ((d['items'] as List?) ?? const []).map(_asMap).toList();
  }

  Future<List<Map<String, dynamic>>> balances() async {
    final d = _asMap(await _api.get('/api/mobile/v1/me/leave-balances'));
    return ((d['items'] as List?) ?? const []).map(_asMap).toList();
  }

  Future<List<Map<String, dynamic>>> requests() async {
    final d = _asMap(await _api.get('/api/v1/leave-requests'));
    return ((d['items'] as List?) ?? const []).map(_asMap).toList();
  }

  Future<Map<String, dynamic>> create({
    required String leaveTypeId,
    required String startDate,
    required String endDate,
    required String reason,
    String duration = 'full',
    String? permitTime,
  }) async {
    return _asMap(
      await _api.post(
        '/api/v1/leave-requests',
        body: {
          'leave_type_id': leaveTypeId,
          'start_date': startDate,
          'end_date': endDate,
          'reason': reason,
          'duration': duration,
          'permit_time': ?permitTime,
        },
      ),
    );
  }
}
