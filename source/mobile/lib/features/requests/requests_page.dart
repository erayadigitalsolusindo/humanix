import 'package:flutter/material.dart';

import '../../core/session.dart';
import '../../core/ui/format.dart';
import '../../core/ui/theme.dart';
import '../../core/ui/widgets.dart';
import '../approvals/approvals_page.dart';
import '../leave/leave_page.dart';
import '../reimbursement/reimbursement_page.dart';
import 'cash_advance_page.dart';
import 'correction_page.dart';
import 'overtime_page.dart';
import 'remote_work_page.dart';
import 'request_detail_page.dart';
import 'requests_repository.dart';

enum _Bucket { running, done, rejected }

/// Tab "Ajukan": pintasan jenis pengajuan + daftar pengajuan milik sendiri.
class RequestsPage extends StatefulWidget {
  const RequestsPage({super.key, this.pushed = false});

  /// Dibuka sebagai halaman (mode atasan), bukan tab: tampilkan tombol kembali.
  final bool pushed;

  @override
  State<RequestsPage> createState() => _RequestsPageState();
}

class _RequestsPageState extends State<RequestsPage> {
  final _repo = RequestsRepository();
  List<Map<String, dynamic>> _items = const [];
  _Bucket _bucket = _Bucket.running;
  bool _loading = true;

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    setState(() => _loading = true);
    final emp = await Session.resolveEmployeeId();
    Future<List<Map<String, dynamic>>> safe(Future<List<Map<String, dynamic>>> Function() f, String type) async {
      try {
        return (await f()).map((e) => {...e, '_type': type}).toList();
      } catch (_) {
        return const [];
      }
    }

    final all = await Future.wait([
      safe(
        () async => (await _repo.leaveRequests()).where((r) => emp == null || r['employee_id'] == emp).toList(),
        ReqType.leave,
      ),
      safe(_repo.reimbursements, ReqType.reimbursement),
      safe(_repo.myOvertime, ReqType.overtime),
      safe(_repo.myCorrections, ReqType.correction),
      safe(_repo.myAdvances, ReqType.cashAdvance),
      safe(_repo.myRemoteWork, ReqType.remoteWork),
    ]);
    if (!mounted) return;
    setState(() {
      _items = all.expand((e) => e).toList()..sort((a, b) => '${b['created_at']}'.compareTo('${a['created_at']}'));
      _loading = false;
    });
  }

  _Bucket _of(Object? status) => switch ('$status') {
    'pending' => _Bucket.running,
    'rejected' || 'cancelled' => _Bucket.rejected,
    _ => _Bucket.done,
  };

  Future<void> _open(Widget page) async {
    await Navigator.of(context).push(MaterialPageRoute(builder: (_) => page));
    _load();
  }

  @override
  Widget build(BuildContext context) {
    final t = context.tk;
    final shown = _items.where((i) => _of(i['status']) == _bucket).toList();
    final kinds = <(IconData, String, Widget)>[
      (Icons.flight_takeoff_rounded, 'Cuti', const LeavePage()),
      (Icons.healing_outlined, 'Izin / Sakit', const LeavePage(preferSick: true)),
      (Icons.nightlight_outlined, 'Lembur', const OvertimePage()),
      (Icons.receipt_long_outlined, 'Reimburse', const ReimbursementPage()),
      (Icons.payments_outlined, 'Kasbon', const CashAdvancePage()),
      (Icons.edit_calendar_outlined, 'Koreksi', const CorrectionPage()),
      (Icons.home_work_outlined, 'WFH / WFA', const RemoteWorkPage()),
    ];
    return SafeArea(
      bottom: false,
      child: RefreshIndicator(
        onRefresh: _load,
        child: ListView(
          padding: EdgeInsets.fromLTRB(18, 6, 18, navClearance + MediaQuery.paddingOf(context).bottom),
          children: [
            ScreenHeader(
              'Pengajuan',
              back: widget.pushed,
              trailing: Session.isApprover
                  ? IconBtn(
                      Icons.fact_check_outlined,
                      tooltip: 'Persetujuan',
                      onTap: () => _open(const ApprovalsPage()),
                    )
                  : null,
            ),
            GridView.count(
              crossAxisCount: 3,
              shrinkWrap: true,
              padding: EdgeInsets.zero, // jangan warisi padding nav dari extendBody
              physics: const NeverScrollableScrollPhysics(),
              mainAxisSpacing: 10,
              crossAxisSpacing: 10,
              childAspectRatio: 1.05,
              children: [
                for (final (i, (icon, label, page)) in kinds.indexed)
                  FadeIn(
                    index: i,
                    child: AppCard(
                      padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 12),
                      // Gelap: kartu pertama bergradien merek; terang: semua netral.
                      gradient: i == 0 && !t.isLight
                          ? LinearGradient(
                              colors: [t.ember, t.emberDeep],
                              begin: Alignment.topLeft,
                              end: Alignment.bottomRight,
                            )
                          : null,
                      onTap: () => _open(page),
                      child: Column(
                        mainAxisAlignment: MainAxisAlignment.center,
                        children: [
                          i == 0 && !t.isLight
                              ? IconTile(icon, bg: Colors.black.withValues(alpha: .15), fg: t.onEmber)
                              : IconTile(icon),
                          const SizedBox(height: 9),
                          Text(
                            label,
                            textAlign: TextAlign.center,
                            style: TextStyle(
                              fontSize: 12,
                              fontWeight: FontWeight.w700,
                              color: i == 0 && !t.isLight ? t.onEmber : null,
                            ),
                          ),
                        ],
                      ),
                    ),
                  ),
              ],
            ),
            const SizedBox(height: 18),
            Segmented<_Bucket>(
              options: const [(_Bucket.running, 'Berjalan'), (_Bucket.done, 'Selesai'), (_Bucket.rejected, 'Ditolak')],
              value: _bucket,
              onChanged: (b) => setState(() => _bucket = b),
            ),
            const SizedBox(height: 12),
            if (_loading)
              const Loading()
            else if (shown.isEmpty)
              const EmptyNote('Tidak ada pengajuan di sini.')
            else
              for (final (i, it) in shown.indexed) ...[
                if (i > 0) const SizedBox(height: 8),
                FadeIn(index: i, child: _card(context, it)),
              ],
          ],
        ),
      ),
    );
  }

  Widget _card(BuildContext context, Map<String, dynamic> it) {
    final (icon, title, sub) = describe(it);
    return RowCard(
      leading: IconTile(icon),
      title: title,
      subtitle: sub,
      trailing: StatusPill.api(it['status']),
      padding: const EdgeInsets.all(16),
      onTap: () => _open(RequestDetailPage(type: it['_type'] as String, item: it)),
    );
  }
}

/// Ikon, judul, subjudul untuk satu pengajuan (dipakai daftar & detail).
(IconData, String, String) describe(Map<String, dynamic> it) {
  switch (it['_type']) {
    case ReqType.leave:
      return (
        Icons.flight_takeoff_rounded,
        '${it['leave_type_name'] ?? 'Cuti'} ${it['days'] ?? ''} hari',
        '${ymdShort(it['start_date'])} – ${ymdShort(it['end_date'])}',
      );
    case ReqType.overtime:
      final h = (it['hours'] as num? ?? 0);
      return (
        Icons.nightlight_outlined,
        'Lembur ${h % 1 == 0 ? h.toInt() : h} jam',
        '${ymdShort(it['date'])}${(it['amount'] as num? ?? 0) > 0 ? ' · ${rp(it['amount'] as num?)}' : ''}',
      );
    case ReqType.correction:
      return (
        Icons.edit_calendar_outlined,
        'Koreksi absen ${ymdShort(it['date'])}',
        [
          if (it['check_in_at'] != null) 'Masuk ${timeOf(it['check_in_at'])}',
          if (it['check_out_at'] != null) 'Pulang ${timeOf(it['check_out_at'])}',
        ].join(' · '),
      );
    case ReqType.cashAdvance:
      return (
        Icons.payments_outlined,
        'Kasbon ${rp(it['amount'] as num?)}',
        'Cicilan ${rp(it['monthly_deduction'] as num?)}/bulan',
      );
    case ReqType.remoteWork:
      return (
        Icons.home_work_outlined,
        it['kind'] == 'wfa' ? 'Work From Anywhere' : 'Work From Home',
        '${ymdShort(it['start_date'])} – ${ymdShort(it['end_date'])}',
      );
    default:
      return (
        Icons.receipt_long_outlined,
        '${it['category'] ?? 'Reimbursement'}',
        '${rp(it['amount'] as num?)} · ${ymdShort(it['expense_date'])}',
      );
  }
}
