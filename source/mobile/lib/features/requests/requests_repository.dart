import '../../core/network/api_client.dart';
import '../../core/session.dart';

/// Jenis pengajuan yang memakai mesin approval bertingkat.
class ReqType {
  static const leave = 'leave';
  static const correction = 'attendance_correction';
  static const overtime = 'overtime';
  static const reimbursement = 'reimbursement';
  static const cashAdvance = 'cash_advance';
  static const remoteWork = 'remote_work';

  /// Path modul untuk approve/reject.
  static String decidePath(String type, String id, bool approve) {
    final base = switch (type) {
      leave => '/api/v1/leave-requests',
      correction => '/api/v1/attendance-corrections',
      overtime => '/api/v1/overtime-requests',
      cashAdvance => '/api/v1/cash-advances',
      remoteWork => '/api/v1/remote-work-requests',
      _ => '/api/v1/reimbursements',
    };
    return '$base/$id/${approve ? 'approve' : 'reject'}';
  }

  static String label(String type) => switch (type) {
    leave => 'Cuti',
    correction => 'Koreksi',
    overtime => 'Lembur',
    cashAdvance => 'Kasbon',
    remoteWork => 'WFH / WFA',
    _ => 'Biaya',
  };
}

class RequestsRepository {
  RequestsRepository([ApiClient? api]) : _api = api ?? ApiClient();

  final ApiClient _api;

  Future<List<Map<String, dynamic>>> inbox() async => itemsOf(await _api.get('/api/v1/approvals/inbox'));

  Future<List<Map<String, dynamic>>> steps(String type, String id) async =>
      itemsOf(await _api.get('/api/v1/approvals/$type/$id'));

  Future<void> decide(String type, String id, bool approve, {String note = ''}) async {
    await _api.post(ReqType.decidePath(type, id, approve), body: {'note': note});
  }

  Future<List<Map<String, dynamic>>> leaveRequests() async => itemsOf(await _api.get('/api/v1/leave-requests'));

  Future<List<Map<String, dynamic>>> reimbursements() async =>
      itemsOf(await _api.get('/api/mobile/v1/me/reimbursements'));

  // ---- ESS "/me": karyawan diambil dari token di server ----
  static const _me = '/api/mobile/v1/me';

  Future<List<Map<String, dynamic>>> myOvertime() async => itemsOf(await _api.get('$_me/overtime-requests'));

  Future<Map<String, dynamic>> createOvertime({
    required String date,
    required double hours,
    required String reason,
  }) async => asMap(await _api.post('$_me/overtime-requests', body: {'date': date, 'hours': hours, 'reason': reason}));

  /// Perkiraan upah lembur sendiri dari server: {hours, hourly_rate, amount, wage_set}.
  Future<Map<String, dynamic>> overtimeEstimate(double hours) async =>
      asMap(await _api.get('$_me/overtime-estimate?hours=${hours.toStringAsFixed(2)}'));

  Future<List<Map<String, dynamic>>> myAdvances() async => itemsOf(await _api.get('$_me/cash-advances'));

  Future<Map<String, dynamic>> createAdvance({required int amount, required int monthly, required String note}) async =>
      asMap(
        await _api.post('$_me/cash-advances', body: {'amount': amount, 'monthly_deduction': monthly, 'note': note}),
      );

  /// Potongan kasbon gabungan dari server: {active_monthly, total_monthly, percent, wage_set}.
  Future<Map<String, dynamic>> advanceEstimate(int monthly) async =>
      asMap(await _api.get('$_me/cash-advance-estimate?monthly_deduction=$monthly'));

  Future<List<Map<String, dynamic>>> myCorrections() async => itemsOf(await _api.get('$_me/attendance-corrections'));

  /// Detail koreksi milik sendiri, termasuk lampiran (data URL).
  Future<Map<String, dynamic>> myCorrection(String id) async =>
      asMap(await _api.get('$_me/attendance-corrections/$id'));

  /// Foto nota reimbursement (data URL) — untuk pengaju sendiri atau penyetujunya.
  Future<List<String>> reimbursementNotes(String id) async =>
      (((await _api.get('/api/v1/reimbursements/$id/attachments')) as Map)['items'] as List? ?? const [])
          .cast<String>();

  Future<Map<String, dynamic>> createCorrection({
    required String date,
    DateTime? checkIn,
    DateTime? checkOut,
    required String reason,
    String? attachment,
  }) async {
    return asMap(
      await _api.post(
        '$_me/attendance-corrections',
        body: {
          'date': date,
          'check_in_at': checkIn?.toUtc().toIso8601String(),
          'check_out_at': checkOut?.toUtc().toIso8601String(),
          'reason': reason,
          'attachment': ?attachment,
        },
      ),
    );
  }

  Future<List<Map<String, dynamic>>> myRemoteWork() async => itemsOf(await _api.get('$_me/remote-work-requests'));

  Future<void> createRemoteWork({
    required String kind,
    required String start,
    required String end,
    required String reason,
  }) async => _api.post(
    '$_me/remote-work-requests',
    body: {'kind': kind, 'start_date': start, 'end_date': end, 'reason': reason},
  );

  /// Batalkan pengajuan pending milik sendiri.
  Future<Map<String, dynamic>> cancel(String type, String id) async {
    final path = switch (type) {
      ReqType.leave => 'leave-requests',
      ReqType.correction => 'attendance-corrections',
      ReqType.overtime => 'overtime-requests',
      ReqType.cashAdvance => 'cash-advances',
      ReqType.remoteWork => 'remote-work-requests',
      _ => 'reimbursements',
    };
    return asMap(await _api.post('$_me/$path/$id/cancel'));
  }

  Future<List<Map<String, dynamic>>> announcements() async => itemsOf(await _api.get('$_me/announcements'));

  Future<List<Map<String, dynamic>>> myTimeEntries() async => itemsOf(await _api.get('/api/v1/time-entries?mine=1'));

  Future<Map<String, dynamic>> startTimer(String task, {String note = ''}) async =>
      asMap(await _api.post('/api/v1/time-entries', body: {'task': task, 'note': note}));

  Future<void> stopTimer(String id) async => _api.post('/api/v1/time-entries/$id/stop');

  /// Rekap presensi tim untuk satu tanggal (izin attendance:view).
  Future<List<Map<String, dynamic>>> teamAttendance(String date) async =>
      itemsOf(await _api.get('/api/v1/attendance?from=$date&to=$date&limit=500'));

  Future<Map<String, dynamic>> dashboardSummary() async => asMap(await _api.get('/api/v1/dashboard/summary'));
}
