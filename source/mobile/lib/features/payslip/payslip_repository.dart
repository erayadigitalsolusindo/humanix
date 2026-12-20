import '../../core/network/api_client.dart';

class PayslipRepository {
  PayslipRepository([ApiClient? api]) : _api = api ?? ApiClient();

  final ApiClient _api;

  Map<String, dynamic> _asMap(dynamic v) => (v as Map).cast<String, dynamic>();

  Future<List<Map<String, dynamic>>> list() async {
    final data = _asMap(await _api.get('/api/mobile/v1/me/payslips'));
    return ((data['items'] as List?) ?? const []).map(_asMap).toList();
  }

  Future<Map<String, dynamic>> detail(String id) async {
    return _asMap(await _api.get('/api/mobile/v1/me/payslips/$id'));
  }
}
