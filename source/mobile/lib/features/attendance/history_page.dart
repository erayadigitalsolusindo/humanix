import 'package:flutter/material.dart';

import '../../core/network/api_client.dart';
import '../../core/ui/format.dart';
import '../../core/ui/theme.dart';
import '../../core/ui/widgets.dart';
import '../requests/correction_page.dart';
import '../requests/remote_work_page.dart';
import '../timesheet/timesheet_page.dart';
import 'attendance_history_page.dart';
import 'attendance_repository.dart';

/// Tanda satu hari di kalender kehadiran.
enum DayMark { present, late, absent, leave, off, none }

/// Status hari: presensi menang; lalu cuti approved; libur/akhir pekan; hari kerja lampau tanpa presensi = alpa.
/// [today] dan [date] berformat YYYY-MM-DD (bisa dibandingkan sebagai string).
DayMark dayMark({
  required String date,
  required String today,
  Map<String, dynamic>? record,
  Map<String, dynamic>? cal,
}) {
  if (record != null && record['check_in_at'] != null) {
    final late = (record['late_minutes'] as num? ?? 0) > 0 || record['check_in_status'] == 'late';
    return late ? DayMark.late : DayMark.present;
  }
  if ('${cal?['leave_type'] ?? ''}'.isNotEmpty) return DayMark.leave;
  final kind = cal?['kind'];
  if (kind == 'weekend' || kind == 'holiday') return DayMark.off;
  if (kind == 'workday' && date.compareTo(today) < 0) return DayMark.absent;
  return DayMark.none;
}

/// Kehadiran: kalender bulanan dari riwayat presensi + kalender kerja server + detail per hari.
class HistoryPage extends StatefulWidget {
  const HistoryPage({super.key, this.pushed = false});

  /// Dibuka sebagai halaman (mode atasan), bukan tab: tampilkan tombol kembali.
  final bool pushed;

  @override
  State<HistoryPage> createState() => _HistoryPageState();
}

class _HistoryPageState extends State<HistoryPage> {
  final _repo = AttendanceRepository();
  DateTime _month = DateTime(DateTime.now().year, DateTime.now().month);
  Map<String, Map<String, dynamic>> _byDate = const {};
  Map<String, Map<String, dynamic>> _cal = const {};
  String? _selected;
  bool _loading = true;
  String? _error;

  @override
  void initState() {
    super.initState();
    _load();
  }

  String get _monthKey => '${_month.year}-${_month.month.toString().padLeft(2, '0')}';

  Future<void> _load() async {
    setState(() {
      _loading = true;
      _error = null;
    });
    try {
      final items = await _repo.history(month: _monthKey);
      final cal = await _repo.calendar(_monthKey);
      if (!mounted) return;
      setState(() {
        _byDate = {for (final r in items) '${r['date']}': r};
        _cal = {for (final d in cal) '${d['date']}': d};
        final today = ymd(DateTime.now());
        _selected = _byDate.containsKey(today) ? today : (items.isEmpty ? null : '${items.first['date']}');
      });
    } on ApiException catch (e) {
      if (mounted) setState(() => _error = e.message);
    } catch (_) {
      if (mounted) setState(() => _error = 'Gagal memuat riwayat kehadiran.');
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  void _shift(int delta) {
    final next = DateTime(_month.year, _month.month + delta);
    if (next.isAfter(DateTime.now())) return;
    setState(() => _month = next);
    _load();
  }

  DayMark _mark(String key) => dayMark(date: key, today: ymd(DateTime.now()), record: _byDate[key], cal: _cal[key]);

  @override
  Widget build(BuildContext context) {
    final t = context.tk;
    final marks = [for (final k in _cal.keys) _mark(k)];
    int count(DayMark m) => marks.where((x) => x == m).length;
    final present = count(DayMark.present) + count(DayMark.late);
    final late = count(DayMark.late);
    final sel = _selected == null ? null : _byDate[_selected];
    final selCal = _selected == null ? null : _cal[_selected];
    final selMark = _selected == null ? DayMark.none : _mark(_selected!);

    return SafeArea(
      bottom: false,
      child: RefreshIndicator(
        onRefresh: _load,
        child: ListView(
          padding: EdgeInsets.fromLTRB(18, 6, 18, navClearance + MediaQuery.paddingOf(context).bottom),
          children: [
            ScreenHeader(
              'Kehadiran',
              back: widget.pushed,
              trailing: Row(
                children: [
                  IconBtn(
                    Icons.format_list_bulleted_rounded,
                    tooltip: 'Riwayat absensi',
                    onTap: () =>
                        Navigator.of(context).push(MaterialPageRoute(builder: (_) => const AttendanceHistoryPage())),
                  ),
                  const SizedBox(width: 8),
                  IconBtn(
                    Icons.timer_outlined,
                    tooltip: 'Timesheet',
                    onTap: () => Navigator.of(context).push(MaterialPageRoute(builder: (_) => const TimesheetPage())),
                  ),
                  const SizedBox(width: 8),
                  IconBtn(
                    Icons.edit_calendar_outlined,
                    tooltip: 'Koreksi absen',
                    onTap: () =>
                        Navigator.of(context)
                            .push(MaterialPageRoute(builder: (_) => CorrectionPage(initialDate: _selected))),
                  ),
                ],
              ),
            ),
            if (_error != null) Banner2(_error!),
            AppCard(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Row(
                    children: [
                      Text(
                        '${monthsLong[_month.month - 1]} ${_month.year}',
                        style: const TextStyle(fontWeight: FontWeight.w700, fontSize: 15),
                      ),
                      const Spacer(),
                      IconButton(
                        tooltip: 'Bulan sebelumnya',
                        onPressed: () => _shift(-1),
                        icon: Icon(Icons.chevron_left_rounded, color: t.muted),
                      ),
                      IconButton(
                        tooltip: 'Bulan berikutnya',
                        onPressed: () => _shift(1),
                        icon: const Icon(Icons.chevron_right_rounded),
                      ),
                    ],
                  ),
                  AnimatedSwitcher(
                    duration: const Duration(milliseconds: 300),
                    child: _loading
                        ? const SizedBox(height: 260, child: Loading())
                        : KeyedSubtree(key: ValueKey(_monthKey), child: _grid(context)),
                  ),
                  const SizedBox(height: 12),
                  Wrap(
                    spacing: 6,
                    runSpacing: 6,
                    children: [
                      StatusPill(StatusKind.ok, 'Hadir $present'),
                      StatusPill(StatusKind.warn, 'Telat $late'),
                      StatusPill(StatusKind.fail, 'Alpa ${count(DayMark.absent)}'),
                      NeutralPill(
                        'Cuti/Libur ${count(DayMark.leave) + count(DayMark.off)}',
                        icon: Icons.beach_access_outlined,
                      ),
                    ],
                  ),
                ],
              ),
            ),
            const SizedBox(height: 10),
            RowCard(
              leading: const IconTile(Icons.home_work_outlined),
              title: 'Ajukan WFH / WFA',
              subtitle: 'Presensi di luar kantor pada tanggal tertentu',
              trailing: Icon(Icons.chevron_right_rounded, color: t.muted),
              onTap: () => Navigator.of(context).push(MaterialPageRoute(builder: (_) => const RemoteWorkPage())),
            ),
            if (_selected != null) SectionLabel(dateLong(DateTime.parse(_selected!))),
            if (_selected != null && sel == null)
              EmptyNote(
                switch (selMark) {
                  DayMark.leave => 'Cuti: ${selCal?['leave_type']}.',
                  DayMark.off =>
                    selCal?['kind'] == 'holiday'
                        ? 'Hari libur: ${selCal?['holiday_name']}.'
                        : 'Akhir pekan, bukan hari kerja.',
                  DayMark.absent => 'Alpa: tidak ada presensi pada hari kerja ini. Ajukan koreksi bila keliru.',
                  _ => 'Tidak ada catatan presensi pada hari ini.',
                },
                icon: switch (selMark) {
                  DayMark.leave || DayMark.off => Icons.beach_access_outlined,
                  DayMark.absent => Icons.cancel_outlined,
                  _ => Icons.inbox_outlined,
                },
              ),
            if (sel != null) ..._timeline(context, sel),
            if (_selected == null && !_loading) const EmptyNote('Belum ada catatan presensi bulan ini.'),
          ],
        ),
      ),
    );
  }

  Widget _grid(BuildContext context) {
    final t = context.tk;
    final first = DateTime(_month.year, _month.month);
    final days = DateTime(_month.year, _month.month + 1, 0).day;
    final lead = first.weekday - 1;
    final today = ymd(DateTime.now());
    final cells = lead + days;
    final rows = (cells / 7).ceil();
    return Column(
      children: [
        const SizedBox(height: 4),
        Row(
          children: [
            for (final d in const ['S', 'S', 'R', 'K', 'J', 'S', 'M'])
              Expanded(
                child: Center(
                  child: Text(
                    d,
                    style: TextStyle(fontSize: 10, color: t.muted, fontWeight: FontWeight.w700),
                  ),
                ),
              ),
          ],
        ),
        const SizedBox(height: 6),
        for (var row = 0; row < rows; row++)
          Padding(
            padding: const EdgeInsets.only(bottom: 6),
            child: Row(
              children: [
                for (var col = 0; col < 7; col++) ...[
                  if (col > 0) const SizedBox(width: 6),
                  Expanded(child: _cell(context, row * 7 + col - lead + 1, days, today, col >= 5)),
                ],
              ],
            ),
          ),
      ],
    );
  }

  Widget _cell(BuildContext context, int day, int days, String today, bool weekend) {
    final t = context.tk;
    if (day < 1 || day > days) return const AspectRatio(aspectRatio: 1, child: SizedBox());
    final key = ymd(DateTime(_month.year, _month.month, day));
    final m = _mark(key);
    final isToday = key == today;
    final selected = key == _selected;
    Color bg = t.soft(t.cream, .07);
    Color fg = t.cream;
    BoxBorder? border;
    // Selain warna, status ditandai: telat garis bawah, alpa ikon silang, cuti/libur ikon payung.
    Color? bar;
    IconData? icon;
    switch (m) {
      case DayMark.late:
        bg = t.warnSoft;
        fg = t.warn;
        bar = t.warn;
      case DayMark.present:
        bg = t.okSoft;
        fg = t.ok;
      case DayMark.absent:
        bg = t.failSoft;
        fg = t.fail;
        icon = Icons.close_rounded;
      case DayMark.leave || DayMark.off:
        bg = t.neutralBg;
        fg = t.soft(t.cream, .55);
        icon = Icons.beach_access_outlined;
      case DayMark.none:
        break;
    }
    if (isToday) {
      bg = t.cream;
      fg = t.ink;
    }
    if (selected && !isToday) border = Border.all(color: t.cream, width: 1.5);
    return Semantics(
      button: true,
      selected: selected,
      label:
          '$day ${monthsLong[_month.month - 1]}${switch (m) {
            DayMark.late => ', terlambat',
            DayMark.present => ', hadir',
            DayMark.absent => ', alpa',
            DayMark.leave => ', cuti',
            DayMark.off => ', libur',
            DayMark.none => '',
          }}',
      excludeSemantics: true,
      child: Pressable(
        onTap: () => setState(() => _selected = key),
        child: AspectRatio(
          aspectRatio: 1,
          child: AnimatedContainer(
            duration: const Duration(milliseconds: 200),
            decoration: BoxDecoration(color: bg, borderRadius: BorderRadius.circular(10), border: border),
            child: Stack(
              alignment: Alignment.center,
              children: [
                Text(
                  '$day',
                  style: TextStyle(
                    fontSize: 12,
                    fontWeight: FontWeight.w600,
                    color: weekend && m == DayMark.none && !isToday ? t.soft(t.cream, .35) : fg,
                    fontFeatures: tabular,
                  ),
                ),
                if (icon != null && !isToday) Positioned(top: 3, right: 3, child: Icon(icon, size: 9, color: fg)),
                if (bar != null)
                  Positioned(
                    bottom: 0,
                    left: 0,
                    right: 0,
                    child: Container(
                      height: 3,
                      decoration: BoxDecoration(
                        color: bar,
                        borderRadius: const BorderRadius.vertical(bottom: Radius.circular(10)),
                      ),
                    ),
                  ),
              ],
            ),
          ),
        ),
      ),
    );
  }

  List<Widget> _timeline(BuildContext context, Map<String, dynamic> r) {
    final t = context.tk;
    final late = (r['late_minutes'] as num? ?? 0).toInt();
    final early = (r['early_leave_minutes'] as num? ?? 0).toInt();
    final src = switch ('${r['source']}') {
      'mobile' => ' · selfie + GPS',
      'mobile_offline' => ' · selfie + GPS offline',
      'correction' => ' · hasil koreksi',
      _ => '',
    };
    final where = '${r['wfh'] == true ? 'WFH' : r['location_name'] ?? 'Lokasi bebas'}$src';
    Widget item(int i, String title, String time, Widget pill) => FadeIn(
      index: i,
      child: Padding(
        padding: const EdgeInsets.only(bottom: 8),
        child: Row(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            SizedBox(
              width: 18,
              child: Column(
                children: [
                  const SizedBox(height: 20),
                  Container(
                    width: 12,
                    height: 12,
                    decoration: BoxDecoration(
                      color: t.coal,
                      shape: BoxShape.circle,
                      border: Border.all(color: t.isLight ? t.muted : t.ember, width: 2),
                    ),
                  ),
                ],
              ),
            ),
            Expanded(
              child: RowCard(title: '$title  $time', subtitle: where, trailing: pill),
            ),
          ],
        ),
      ),
    );
    return [
      item(
        0,
        'Absen masuk',
        timeOf(r['check_in_at']),
        r['check_in_at'] == null
            ? const StatusPill(StatusKind.waiting, 'Belum')
            : late > 0
            ? StatusPill(StatusKind.warn, 'Telat ${late}m')
            : const StatusPill(StatusKind.ok, 'Tepat waktu'),
      ),
      item(
        1,
        'Absen pulang',
        timeOf(r['check_out_at']),
        r['check_out_at'] == null
            ? const StatusPill(StatusKind.waiting, 'Belum')
            : early > 0
            ? StatusPill(StatusKind.warn, 'Cepat ${early}m')
            : const StatusPill(StatusKind.ok, 'Hadir'),
      ),
      Padding(
        padding: const EdgeInsets.only(left: 18, top: 2),
        child: Text('Durasi kerja ${durationHm((r['work_minutes'] as num? ?? 0).toInt())}', style: mutedXs(context)),
      ),
    ];
  }
}
