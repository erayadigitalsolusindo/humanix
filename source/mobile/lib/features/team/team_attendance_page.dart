import 'package:flutter/material.dart';

import '../../core/network/api_client.dart';
import '../../core/ui/format.dart';
import '../../core/ui/theme.dart';
import '../../core/ui/widgets.dart';
import '../requests/requests_repository.dart';

/// Kehadiran tim hari ini: ringkasan dashboard + rekap presensi (`/api/v1/attendance`).
class TeamAttendancePage extends StatefulWidget {
  const TeamAttendancePage({super.key, this.asTab = false});

  /// Tab mode atasan di kerangka utama.
  final bool asTab;

  @override
  State<TeamAttendancePage> createState() => _TeamAttendancePageState();
}

class _TeamAttendancePageState extends State<TeamAttendancePage> {
  final _repo = RequestsRepository();
  Map<String, dynamic> _sum = const {};
  List<Map<String, dynamic>> _items = const [];
  String _filter = 'all';
  bool _loading = true;
  String? _error;

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    try {
      final r = await Future.wait([_repo.dashboardSummary(), _repo.teamAttendance(ymd(DateTime.now()))]);
      if (!mounted) return;
      setState(() {
        _sum = r[0] as Map<String, dynamic>;
        _items = r[1] as List<Map<String, dynamic>>;
        _error = null;
      });
    } on ApiException catch (e) {
      if (mounted) setState(() => _error = e.message);
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  bool _late(Map<String, dynamic> r) => (r['late_minutes'] as num? ?? 0) > 0;

  @override
  Widget build(BuildContext context) {
    final active = (_sum['active_employees'] as num? ?? 0).toInt();
    final present = (_sum['present'] as num? ?? 0).toInt();
    final late = (_sum['late'] as num? ?? 0).toInt();
    final notYet = (_sum['not_present'] as num? ?? 0).toInt();
    final shown = switch (_filter) {
      'late' => _items.where(_late).toList(),
      'ontime' => _items.where((r) => !_late(r)).toList(),
      _ => _items,
    };
    return SubPage(
      tab: widget.asTab,
      title: 'Kehadiran Tim',
      kicker: 'MODE ATASAN',
      onRefresh: _load,
      children: [
        if (_error != null) Banner2(_error!),
        AppCard(
          padding: const EdgeInsets.all(14),
          child: Row(
            children: [
              RingProgress(value: active == 0 ? 0 : present / active, label: '$present'),
              const SizedBox(width: 12),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(dateLong(DateTime.now()), style: mutedXs(context)),
                    const SizedBox(height: 2),
                    Text(
                      '$present dari $active hadir',
                      style: const TextStyle(fontWeight: FontWeight.w800, fontSize: 16, fontFeatures: tabular),
                    ),
                    const SizedBox(height: 3),
                    Text('${(_sum['checked_out'] as num? ?? 0)} sudah pulang', style: mutedXs(context)),
                  ],
                ),
              ),
            ],
          ),
        ),
        const SizedBox(height: 10),
        Row(
          children: [
            for (final (i, (pill, n)) in [
              (const StatusPill(StatusKind.ok, 'Hadir', compact: true), present - late),
              (const StatusPill(StatusKind.warn, 'Telat', compact: true), late),
              (const StatusPill(StatusKind.waiting, 'Belum', compact: true), notYet),
            ].indexed) ...[
              if (i > 0) const SizedBox(width: 6),
              Expanded(
                child: AppCard(
                  padding: const EdgeInsets.symmetric(vertical: 10, horizontal: 4),
                  child: Column(
                    children: [
                      pill,
                      const SizedBox(height: 6),
                      Text(
                        '$n',
                        style: const TextStyle(fontSize: 20, fontWeight: FontWeight.w700, fontFeatures: tabular),
                      ),
                    ],
                  ),
                ),
              ),
            ],
          ],
        ),
        const SizedBox(height: 12),
        Segmented<String>(
          options: const [('all', 'Semua'), ('late', 'Telat'), ('ontime', 'Tepat')],
          value: _filter,
          onChanged: (v) => setState(() => _filter = v),
        ),
        const SizedBox(height: 10),
        if (_loading) const Loading(),
        if (!_loading && shown.isEmpty) const EmptyNote('Belum ada presensi tercatat.'),
        for (final (i, r) in shown.indexed) ...[
          if (i > 0) const SizedBox(height: 8),
          FadeIn(
            index: i,
            child: RowCard(
              padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 10),
              leading: WhoAvatar(initials('${r['employee_name']}')),
              title: '${r['employee_name']}',
              subtitle:
                  'Masuk ${timeOf(r['check_in_at'])}${r['wfh'] == true ? ' · WFH' : r['location_name'] != null ? ' · ${r['location_name']}' : ''}',
              trailing: _late(r)
                  ? StatusPill(StatusKind.warn, 'Telat ${r['late_minutes']}m')
                  : const StatusPill(StatusKind.ok, 'Hadir'),
            ),
          ),
        ],
        Padding(
          padding: const EdgeInsets.only(top: 10),
          child: Text(
            'Karyawan yang belum absen tidak tercantum di daftar.',
            style: mutedXs(context),
            textAlign: TextAlign.center,
          ),
        ),
      ],
    );
  }
}
