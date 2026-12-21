import 'package:flutter/material.dart';

import '../../core/network/api_client.dart';
import '../../core/ui/format.dart';
import '../../core/ui/theme.dart';
import '../../core/ui/widgets.dart';
import '../requests/correction_page.dart';
import 'attendance_repository.dart';
import 'history_page.dart';

/// Warna aksen + label status satu hari (status selalu ikon + label lewat [StatusPill]/[NeutralPill]).
(Color, Widget) markStyle(BuildContext context, DayMark m, Map<String, dynamic>? cal) {
  final t = context.tk;
  return switch (m) {
    DayMark.present => (t.ok, const StatusPill(StatusKind.ok, 'Hadir', compact: true)),
    DayMark.late => (t.warn, const StatusPill(StatusKind.warn, 'Telat', compact: true)),
    DayMark.absent => (t.fail, const StatusPill(StatusKind.fail, 'Alpa', compact: true)),
    DayMark.leave => (t.line, const NeutralPill('Cuti', icon: Icons.beach_access_outlined)),
    DayMark.off => (
      t.line,
      NeutralPill(cal?['kind'] == 'holiday' ? 'Libur' : 'Akhir pekan', icon: Icons.beach_access_outlined),
    ),
    DayMark.none => (t.line, const NeutralPill('Belum', icon: Icons.schedule_rounded)),
  };
}

/// Kartu satu hari: tanggal + status, lalu Masuk | Pulang | Jam kerja; aksen kiri sesuai status.
class AttendanceDayCard extends StatelessWidget {
  const AttendanceDayCard({super.key, required this.date, this.record, this.cal, required this.mark, this.onTap});

  final String date;
  final Map<String, dynamic>? record;
  final Map<String, dynamic>? cal;
  final DayMark mark;
  final VoidCallback? onTap;

  @override
  Widget build(BuildContext context) {
    final t = context.tk;
    final d = DateTime.parse(date);
    final r = record;
    final (accent, pill) = markStyle(context, mark, cal);
    final work = (r?['work_minutes'] as num? ?? 0).toInt();
    Widget col(IconData icon, String value, String label, {Color? color}) => Expanded(
      child: Column(
        children: [
          Row(
            mainAxisSize: MainAxisSize.min,
            children: [
              Icon(icon, size: 15, color: color ?? (value == '-' ? t.muted : t.cream)),
              const SizedBox(width: 5),
              Text(
                value,
                style: TextStyle(fontWeight: FontWeight.w700, fontSize: 14, color: color, fontFeatures: tabular),
              ),
            ],
          ),
          const SizedBox(height: 2),
          Text(label, style: mutedXs(context)),
        ],
      ),
    );
    Widget divider() => Container(width: 1, height: 28, color: t.line);
    final late = (r?['late_minutes'] as num? ?? 0) > 0;
    final early = (r?['early_leave_minutes'] as num? ?? 0) > 0;
    final subtitle = switch (mark) {
      DayMark.leave => '${cal?['leave_type']}',
      DayMark.off when cal?['kind'] == 'holiday' => '${cal?['holiday_name']}',
      _ => null,
    };
    return Pressable(
      onTap: onTap,
      child: Container(
        decoration: BoxDecoration(
          color: t.card,
          borderRadius: BorderRadius.circular(18),
          border: Border.all(color: t.line),
        ),
        clipBehavior: Clip.antiAlias,
        child: IntrinsicHeight(
          child: Row(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Container(width: 5, color: accent),
              Expanded(
                child: Padding(
                  padding: const EdgeInsets.fromLTRB(14, 12, 14, 12),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Row(
                        children: [
                          Expanded(
                            child: Column(
                              crossAxisAlignment: CrossAxisAlignment.start,
                              children: [
                                Text(
                                  '${daysLong[d.weekday - 1]}, ${d.day} ${monthsLong[d.month - 1]} ${d.year}',
                                  style: const TextStyle(fontWeight: FontWeight.w700, fontSize: 14),
                                ),
                                if (subtitle != null) Text(subtitle, style: mutedXs(context)),
                              ],
                            ),
                          ),
                          pill,
                          if (onTap != null) ...[
                            const SizedBox(width: 6),
                            Text('Detail', style: mutedXs(context).copyWith(fontWeight: FontWeight.w700)),
                          ],
                        ],
                      ),
                      const SizedBox(height: 12),
                      Row(
                        children: [
                          col(Icons.login_rounded, timeOf(r?['check_in_at']), 'Masuk', color: late ? t.warn : null),
                          divider(),
                          col(Icons.logout_rounded, timeOf(r?['check_out_at']), 'Pulang', color: early ? t.warn : null),
                          divider(),
                          col(Icons.schedule_rounded, work > 0 ? durationHm(work) : '-', 'Jam kerja'),
                        ],
                      ),
                    ],
                  ),
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

/// Riwayat absensi lengkap: rentang tanggal (maks 92 hari), saring status, kartu per hari + detail.
class AttendanceHistoryPage extends StatefulWidget {
  const AttendanceHistoryPage({super.key});

  @override
  State<AttendanceHistoryPage> createState() => _AttendanceHistoryPageState();
}

enum _Filter { all, present, late, absent }

class _AttendanceHistoryPageState extends State<AttendanceHistoryPage> {
  final _repo = AttendanceRepository();
  late DateTime _from = DateTime(DateTime.now().year, DateTime.now().month);
  DateTime _to = DateTime.now();
  Map<String, Map<String, dynamic>> _records = const {};
  Map<String, Map<String, dynamic>> _cal = const {};
  _Filter _filter = _Filter.all;
  bool _loading = true;
  String? _error;

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    setState(() {
      _loading = true;
      _error = null;
    });
    try {
      final months = <String>{
        for (var m = DateTime(_from.year, _from.month); !m.isAfter(_to); m = DateTime(m.year, m.month + 1))
          '${m.year}-${m.month.toString().padLeft(2, '0')}',
      };
      final items = await _repo.history(from: ymd(_from), to: ymd(_to));
      final cals = await Future.wait(months.map(_repo.calendar));
      if (!mounted) return;
      setState(() {
        _records = {for (final r in items) '${r['date']}': r};
        _cal = {for (final c in cals.expand((e) => e)) '${c['date']}': c};
      });
    } on ApiException catch (e) {
      if (mounted) setState(() => _error = e.message);
    } catch (_) {
      if (mounted) setState(() => _error = 'Gagal memuat riwayat absensi.');
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  Future<void> _pick(bool from) async {
    final now = DateTime.now();
    final d = await showDatePicker(
      context: context,
      initialDate: from ? _from : _to,
      firstDate: DateTime(now.year - 2),
      lastDate: now,
    );
    if (d == null) return;
    setState(() {
      if (from) {
        _from = d;
        if (_to.isBefore(d)) _to = d;
      } else {
        _to = d;
        if (_from.isAfter(d)) _from = d;
      }
      // Server membatasi 92 hari; geser ujung lain agar tetap sah.
      if (_to.difference(_from).inDays > 92) {
        from ? _to = _from.add(const Duration(days: 92)) : _from = _to.subtract(const Duration(days: 92));
      }
    });
    _load();
  }

  /// Hari dari terbaru ke terlama di rentang terpilih.
  List<(String, DayMark)> get _days {
    final today = ymd(DateTime.now());
    final out = <(String, DayMark)>[];
    for (
      var d = _to;
      !d.isBefore(DateTime(_from.year, _from.month, _from.day));
      d = d.subtract(const Duration(days: 1))
    ) {
      final k = ymd(d);
      out.add((k, dayMark(date: k, today: today, record: _records[k], cal: _cal[k])));
    }
    return out;
  }

  void _detail(String date, DayMark m) {
    final r = _records[date];
    final t = context.tk;
    final d = DateTime.parse(date);
    final late = (r?['late_minutes'] as num? ?? 0).toInt();
    final early = (r?['early_leave_minutes'] as num? ?? 0).toInt();
    final src = switch ('${r?['source']}') {
      'mobile' => 'Selfie + GPS',
      'mobile_offline' => 'Selfie + GPS (offline)',
      'correction' => 'Hasil koreksi',
      'null' => '-',
      final s => s,
    };
    showModalBottomSheet<void>(
      context: context,
      builder: (ctx) => SafeArea(
        child: Padding(
          padding: const EdgeInsets.fromLTRB(18, 10, 18, 18),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Center(
                child: Container(
                  width: 40,
                  height: 4,
                  margin: const EdgeInsets.only(bottom: 14),
                  decoration: BoxDecoration(color: t.line, borderRadius: BorderRadius.circular(4)),
                ),
              ),
              Row(
                children: [
                  Expanded(
                    child: Text(
                      '${daysLong[d.weekday - 1]}, ${d.day} ${monthsLong[d.month - 1]} ${d.year}',
                      style: const TextStyle(fontWeight: FontWeight.w800, fontSize: 17),
                    ),
                  ),
                  markStyle(ctx, m, _cal[date]).$2,
                ],
              ),
              const SizedBox(height: 12),
              LineRow('Shift', '${r?['shift_name'] ?? '-'}'),
              LineRow('Masuk', timeOf(r?['check_in_at']), valueColor: late > 0 ? t.warn : null),
              if (late > 0) LineRow('Terlambat', '$late menit', valueColor: t.warn),
              LineRow('Pulang', timeOf(r?['check_out_at']), valueColor: early > 0 ? t.warn : null),
              if (early > 0) LineRow('Pulang cepat', '$early menit', valueColor: t.warn),
              LineRow('Jam kerja', durationHm((r?['work_minutes'] as num? ?? 0).toInt())),
              LineRow('Lokasi', r?['wfh'] == true ? 'WFH (di luar kantor)' : '${r?['location_name'] ?? '-'}'),
              LineRow('Sumber', src, last: true),
              const SizedBox(height: 14),
              PrimaryButton(
                'Ajukan koreksi',
                ghost: true,
                icon: Icons.edit_calendar_outlined,
                onPressed: () {
                  Navigator.pop(ctx);
                  Navigator.of(context)
                      .push(MaterialPageRoute(builder: (_) => CorrectionPage(initialDate: date)))
                      .then((_) => _load());
                },
              ),
            ],
          ),
        ),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final days = _days;
    int n(_Filter f) => switch (f) {
      _Filter.all => days.length,
      _Filter.present => days.where((e) => e.$2 == DayMark.present || e.$2 == DayMark.late).length,
      _Filter.late => days.where((e) => e.$2 == DayMark.late).length,
      _Filter.absent => days.where((e) => e.$2 == DayMark.absent).length,
    };
    final shown = days.where(
      (e) => switch (_filter) {
        _Filter.all => true,
        _Filter.present => e.$2 == DayMark.present || e.$2 == DayMark.late,
        _Filter.late => e.$2 == DayMark.late,
        _Filter.absent => e.$2 == DayMark.absent,
      },
    );
    return SubPage(
      title: 'Riwayat Absensi',
      onRefresh: _load,
      children: [
        Row(
          children: [
            Expanded(
              child: FieldBox(label: 'Dari', value: dateShortYear(_from), onTap: () => _pick(true)),
            ),
            const SizedBox(width: 8),
            Expanded(
              child: FieldBox(label: 'Sampai', value: dateShortYear(_to), onTap: () => _pick(false)),
            ),
          ],
        ),
        const SizedBox(height: 10),
        Segmented<_Filter>(
          options: [
            (_Filter.all, 'Semua ${n(_Filter.all)}'),
            (_Filter.present, 'Hadir ${n(_Filter.present)}'),
            (_Filter.late, 'Telat ${n(_Filter.late)}'),
            (_Filter.absent, 'Alpa ${n(_Filter.absent)}'),
          ],
          value: _filter,
          onChanged: (f) => setState(() => _filter = f),
        ),
        const SizedBox(height: 12),
        if (_error != null) Banner2(_error!),
        if (_loading)
          const Loading()
        else if (shown.isEmpty)
          const EmptyNote('Tidak ada hari dengan status ini di rentang terpilih.', icon: Icons.event_busy_outlined)
        else
          for (final (i, (date, m)) in shown.indexed) ...[
            FadeIn(
              index: i.clamp(0, 8),
              child: AttendanceDayCard(
                date: date,
                record: _records[date],
                cal: _cal[date],
                mark: m,
                onTap: () => _detail(date, m),
              ),
            ),
            const SizedBox(height: 8),
          ],
      ],
    );
  }
}
