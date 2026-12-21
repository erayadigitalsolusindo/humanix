import 'dart:async';
import 'dart:convert';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import '../../core/network/api_client.dart';
import '../../core/session.dart';
import '../../core/storage/token_store.dart';
import '../../core/ui/format.dart';
import '../../core/ui/theme.dart';
import '../../core/ui/widgets.dart';
import '../account/account_page.dart';
import '../approvals/approvals_page.dart';
import '../attendance/attendance_history_page.dart';
import '../attendance/attendance_repository.dart';
import '../attendance/history_page.dart';
import '../auth/auth_repository.dart';
import '../auth/login_page.dart';
import '../leave/leave_repository.dart';
import '../notifications/notifications_page.dart';
import '../requests/request_detail_page.dart';
import '../requests/requests_repository.dart';
import '../shell/shell_page.dart';
import '../tracking/visits_page.dart';

class HomePage extends StatefulWidget {
  const HomePage({super.key});

  @override
  State<HomePage> createState() => _HomePageState();
}

class _HomePageState extends State<HomePage> {
  final _api = ApiClient();
  final _auth = AuthRepository();
  final _req = RequestsRepository();
  late Timer _tick;
  DateTime _now = DateTime.now();

  Map<String, dynamic>? _today;
  List<Map<String, dynamic>> _history = const [];
  List<Map<String, dynamic>> _balances = const [];
  List<Map<String, dynamic>> _activity = const [];
  int _inbox = 0;
  int _unread = 0;
  List<Map<String, dynamic>> _announcements = const [];
  String? _error;
  // Status koneksi ke server + database (`/readyz`): online | degraded | offline.
  String _conn = 'checking';
  int _pending = 0;

  @override
  void initState() {
    super.initState();
    _tick = Timer.periodic(const Duration(seconds: 1), (_) {
      final n = DateTime.now();
      if (n.minute != _now.minute && mounted) setState(() => _now = n);
    });
    _load();
  }

  @override
  void dispose() {
    _tick.cancel();
    super.dispose();
  }

  Future<void> _load() async {
    try {
      await _auth.loadMe();
    } on ApiException catch (e) {
      if (e.status == 401) {
        await _auth.logout();
        if (!mounted) return;
        Navigator.of(context).pushAndRemoveUntil(MaterialPageRoute(builder: (_) => const LoginPage()), (_) => false);
        return;
      }
    } catch (_) {}
    // Tiap sumber dimuat terpisah: satu gagal (mis. izin) tidak menggagalkan beranda.
    Future<T?> safe<T>(Future<T> f) async {
      try {
        return await f;
      } catch (_) {
        return null;
      }
    }

    // Kirim antrean kunjungan offline (bila ada) tanpa menahan muat beranda.
    unawaited(AttendanceRepository(_api).syncVisits().catchError((_) {}));
    final results = await Future.wait([
      safe(AttendanceRepository(_api).today()),
      safe(_api.get('/api/mobile/v1/me/attendance')),
      safe(LeaveRepository().balances()),
      safe(Session.resolveEmployeeId()),
      safe(_req.leaveRequests()),
      safe(_req.reimbursements()),
      Session.isApprover ? safe(_req.inbox()) : Future.value(null),
      safe(_req.announcements()),
      _ready(),
      AttendanceRepository(_api).pendingCount(),
      safe(_api.get('/api/mobile/v1/me/notifications?unread=true')),
    ]);
    if (!mounted) return;
    final empId = results[3] as String?;
    final leaves = ((results[4] as List<Map<String, dynamic>>?) ?? const [])
        .where((r) => empId == null || r['employee_id'] == empId)
        .map((r) => {...r, '_type': ReqType.leave});
    final reimb = ((results[5] as List<Map<String, dynamic>>?) ?? const []).map(
      (r) => {...r, '_type': ReqType.reimbursement},
    );
    final act = [...leaves, ...reimb]..sort((a, b) => '${b['created_at']}'.compareTo('${a['created_at']}'));
    setState(() {
      _today = results[0] == null ? null : asMap(results[0]);
      _history = results[1] == null ? const [] : itemsOf(results[1]);
      _balances = (results[2] as List<Map<String, dynamic>>?) ?? const [];
      _activity = act.take(3).toList();
      _inbox = (results[6] as List?)?.length ?? 0;
      _announcements = (results[7] as List<Map<String, dynamic>>?) ?? const [];
      _conn = results[8] as String;
      _pending = results[9] as int;
      _unread = results[10] == null ? 0 : (asMap(results[10])['unread'] as num? ?? 0).toInt();
      _error =
          AttendanceRepository.syncError ??
          AttendanceRepository.visitSyncError ??
          (results[0] == null && results[1] == null ? 'Sebagian data gagal dimuat. Tarik untuk memuat ulang.' : null);
      AttendanceRepository.syncError = null;
      AttendanceRepository.visitSyncError = null;
    });
  }

  Future<String> _ready() async {
    try {
      await _api.get('/readyz', auth: false);
      return 'online';
    } on ApiException catch (e) {
      return e.status == 0 ? 'offline' : 'degraded';
    }
  }

  /// Menit kerja per minggu (Senin–Minggu) dari riwayat 30 hari.
  int _weekMinutes(int weeksAgo) {
    final start = DateTime(_now.year, _now.month, _now.day).subtract(Duration(days: _now.weekday - 1 + weeksAgo * 7));
    final end = start.add(const Duration(days: 7));
    var sum = 0;
    for (final r in _history) {
      final d = DateTime.tryParse('${r['date']}');
      if (d != null && !d.isBefore(start) && d.isBefore(end)) sum += (r['work_minutes'] as num? ?? 0).toInt();
    }
    return sum;
  }

  num? get _leaveLeft {
    final withQuota = _balances.where((b) => (b['entitlement_days'] as num? ?? 0) > 0);
    return withQuota.isEmpty ? null : withQuota.first['remaining_days'] as num?;
  }

  @override
  Widget build(BuildContext context) {
    final t = context.tk;
    final name = TokenStore.accountName ?? 'Pengguna';
    final rec = _today?['record'] is Map ? asMap(_today!['record']) : null;
    final shift = _today?['shift'] is Map ? asMap(_today!['shift']) : null;
    final locs = (_today?['locations'] as List?) ?? const [];
    final checkedIn = rec?['check_in_at'] != null;
    final shell = ShellPageState.of(context);
    final week = _weekMinutes(0);

    // Ikon status bar kontras dengan latar header merek.
    return AnnotatedRegion<SystemUiOverlayStyle>(
      value: ThemeData.estimateBrightnessForColor(t.ember) == Brightness.dark
          ? SystemUiOverlayStyle.light
          : SystemUiOverlayStyle.dark,
      child: RefreshIndicator(
        onRefresh: _load,
        child: ListView(
          padding: EdgeInsets.only(bottom: navClearance + MediaQuery.paddingOf(context).bottom),
          children: [
            _header(context, name, rec, shift, locs, checkedIn),
            Padding(
              padding: const EdgeInsets.symmetric(horizontal: 18),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  if (_error != null) Banner2(_error!, kind: StatusKind.warn),
                  FadeIn(child: _summaryCard(context, rec, week)),
                  for (final a in _announcements) ...[
                    const SizedBox(height: 10),
                    FadeIn(index: 1, child: _announcementCard(context, a)),
                  ],
                  if (_inbox > 0) ...[
                    const SizedBox(height: 10),
                    FadeIn(
                      index: 1,
                      child: AppCard(
                        color: t.announceBg,
                        borderColor: t.announceBorder,
                        gradient: t.isLight
                            ? null
                            : LinearGradient(colors: [t.soft(t.ember, .18), t.card], stops: const [0, .7]),
                        padding: const EdgeInsets.all(16),
                        onTap: () =>
                            Navigator.of(context)
                                .push(MaterialPageRoute(builder: (_) => const ApprovalsPage()))
                                .then((_) => _load()),
                        child: Row(
                          children: [
                            IconTile(Icons.fact_check_outlined, bg: t.announceTileBg, fg: t.announceFg),
                            const SizedBox(width: 12),
                            Expanded(
                              child: Column(
                                crossAxisAlignment: CrossAxisAlignment.start,
                                children: [
                                  Text('$_inbox pengajuan menunggu Anda', style: titleMd),
                                  const SizedBox(height: 2),
                                  Text('Buka kotak persetujuan', style: mutedXs(context)),
                                ],
                              ),
                            ),
                            Icon(Icons.chevron_right_rounded, color: t.muted),
                          ],
                        ),
                      ),
                    ),
                  ],
                  SectionLabel('Riwayat absensi', action: 'Semua', onAction: _openHistory),
                  if (_history.isEmpty)
                    const EmptyNote('Belum ada catatan presensi.', icon: Icons.event_note_outlined)
                  else
                    for (final (i, r) in _history.take(3).indexed) ...[
                      if (i > 0) const SizedBox(height: 8),
                      FadeIn(
                        index: i + 2,
                        child: AttendanceDayCard(
                          date: '${r['date']}',
                          record: r,
                          mark: dayMark(date: '${r['date']}', today: ymd(_now), record: r),
                          onTap: _openHistory,
                        ),
                      ),
                    ],
                  SectionLabel('Aktivitas', action: 'Semua', onAction: () => shell?.openPersonal(2)),
                  if (_activity.isEmpty)
                    const EmptyNote('Belum ada pengajuan.')
                  else
                    for (final (i, a) in _activity.indexed) ...[
                      if (i > 0) const SizedBox(height: 8),
                      FadeIn(index: i + 2, child: _activityCard(context, a)),
                    ],
                ],
              ),
            ),
          ],
        ),
      ),
    );
  }

  /// Header ringkas: kartu merek berisi profil + status koneksi (tarik ke bawah untuk memuat ulang),
  /// lalu kartu jam yang menumpang di tepi bawahnya.
  Widget _header(
    BuildContext context,
    String name,
    Map<String, dynamic>? rec,
    Map<String, dynamic>? shift,
    List locs,
    bool checkedIn,
  ) {
    final t = context.tk;
    final fg = t.onEmber;
    final prof = Session.profile;
    final sub = [
      if ('${prof?['employee_no'] ?? ''}'.isNotEmpty) prof!['employee_no'],
      (prof?['position_name'] ?? prof?['department_name'] ?? TokenStore.role ?? ''),
    ].where((e) => '$e'.isNotEmpty).join(' · ');
    final (connLabel, connIcon, connColor) = switch (_conn) {
      'online' => ('Online', Icons.cloud_done_rounded, t.ok),
      'degraded' => ('Gangguan', Icons.cloud_sync_rounded, t.warn),
      'offline' => ('Offline', Icons.cloud_off_rounded, t.bad),
      _ => ('Cek…', Icons.cloud_queue_rounded, t.muted),
    };
    Widget action(String label, Widget icon, VoidCallback onTap, {String? badge, Color? dot}) => Semantics(
      button: true,
      label: label,
      excludeSemantics: true,
      child: Pressable(
        onTap: onTap,
        child: SizedBox(
          width: 52,
          child: Column(
            children: [
              Stack(
                clipBehavior: Clip.none,
                children: [
                  Container(
                    width: 40,
                    height: 40,
                    alignment: Alignment.center,
                    decoration: BoxDecoration(
                      color: fg.withValues(alpha: .16),
                      borderRadius: BorderRadius.circular(13),
                      border: Border.all(color: fg.withValues(alpha: .22)),
                    ),
                    child: icon,
                  ),
                  if (badge != null)
                    Positioned(
                      right: -5,
                      top: -5,
                      child: Container(
                        padding: const EdgeInsets.symmetric(horizontal: 5, vertical: 1),
                        decoration: BoxDecoration(color: t.bad, borderRadius: BorderRadius.circular(9)),
                        child: Text(
                          badge,
                          style: const TextStyle(color: Colors.white, fontSize: 10, fontWeight: FontWeight.w800),
                        ),
                      ),
                    ),
                  if (dot != null)
                    Positioned(
                      right: 3,
                      bottom: 3,
                      child: Container(
                        width: 9,
                        height: 9,
                        decoration: BoxDecoration(
                          color: dot,
                          shape: BoxShape.circle,
                          border: Border.all(color: fg, width: 1.5),
                        ),
                      ),
                    ),
                ],
              ),
              const SizedBox(height: 4),
              Text(
                label,
                maxLines: 1,
                style: TextStyle(fontSize: 10, fontWeight: FontWeight.w700, color: fg),
              ),
            ],
          ),
        ),
      ),
    );

    final top = MediaQuery.paddingOf(context).top;
    return Stack(
      children: [
        // Latar merek setinggi profil + separuh kartu jam.
        Positioned(
          left: 0,
          right: 0,
          top: 0,
          height: top + 128,
          child: DecoratedBox(
            decoration: BoxDecoration(
              gradient: LinearGradient(
                colors: [t.ember, t.emberDeep],
                begin: Alignment.topLeft,
                end: Alignment.bottomRight,
              ),
              borderRadius: const BorderRadius.vertical(bottom: Radius.circular(28)),
            ),
          ),
        ),
        Padding(
          padding: EdgeInsets.fromLTRB(18, top + 10, 18, 14),
          child: Column(
            children: [
              Row(
                children: [
                  Semantics(
                    button: true,
                    label: 'Akun',
                    child: Pressable(
                      // Kembali dari Akun: foto profil mungkin berubah.
                      onTap: () =>
                          Navigator.of(context)
                              .push(MaterialPageRoute(builder: (_) => const AccountPage()))
                              .then((_) => mounted ? setState(() {}) : null),
                      child: Container(
                        width: 44,
                        height: 44,
                        alignment: Alignment.center,
                        clipBehavior: Clip.antiAlias,
                        decoration: BoxDecoration(
                          color: fg.withValues(alpha: .92),
                          borderRadius: BorderRadius.circular(15),
                        ),
                        child: '${Session.profile?['photo'] ?? ''}'.startsWith('data:image/')
                            ? Image.memory(
                                base64Decode('${Session.profile!['photo']}'.split(',').last),
                                width: 44,
                                height: 44,
                                fit: BoxFit.cover,
                                gaplessPlayback: true,
                              )
                            : Text(
                                initials(name),
                                style: TextStyle(fontWeight: FontWeight.w800, color: t.ember),
                              ),
                      ),
                    ),
                  ),
                  const SizedBox(width: 10),
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(
                          name,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: TextStyle(fontWeight: FontWeight.w800, fontSize: 16, color: fg),
                        ),
                        Text(
                          sub.isEmpty ? greeting(_now) : sub,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: TextStyle(fontSize: 11.5, color: fg.withValues(alpha: .8)),
                        ),
                      ],
                    ),
                  ),
                  if (rec?['check_in_at'] != null && rec?['check_out_at'] == null)
                    action(
                      'Kunjungan',
                      Icon(Icons.storefront_outlined, color: fg, size: 21),
                      () => Navigator.of(context).push(MaterialPageRoute(builder: (_) => const VisitsPage())).then((_) {
                        if (mounted) _load();
                      }),
                    ),
                  action(
                    'Notifikasi',
                    Icon(Icons.notifications_none_rounded, color: fg, size: 21),
                    () =>
                        Navigator.of(context)
                            .push(MaterialPageRoute(builder: (_) => const NotificationsPage()))
                            .then((_) {
                              if (mounted) _load();
                            }),
                    badge: _unread > 0 ? (_unread > 99 ? '99+' : '$_unread') : null,
                  ),
                  action(
                    connLabel,
                    Icon(connIcon, color: fg, size: 21),
                    () => ScaffoldMessenger.of(context).showSnackBar(
                      SnackBar(
                        content: Text(
                          switch (_conn) {
                                'online' => 'Terhubung ke server & database.',
                                'degraded' => 'Server terjangkau, tetapi database bermasalah.',
                                _ => 'Tidak ada koneksi. Absen tetap bisa; dikirim saat online.',
                              } +
                              (_pending > 0 ? ' $_pending presensi menunggu dikirim.' : ''),
                        ),
                      ),
                    ),
                    dot: connColor,
                    badge: _pending > 0 ? '$_pending' : null,
                  ),
                ],
              ),
              const SizedBox(height: 16),
              AppCard(
                padding: const EdgeInsets.fromLTRB(16, 12, 10, 12),
                child: Row(
                  children: [
                    Expanded(
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text('${greeting(_now)} · ${dateLong(_now)}', style: mutedXs(context)),
                          const SizedBox(height: 2),
                          Text.rich(
                            TextSpan(
                              children: [
                                TextSpan(text: hm(_now)),
                                TextSpan(
                                  text: ' WIB',
                                  style: TextStyle(fontSize: 14, color: t.muted, letterSpacing: 0),
                                ),
                              ],
                            ),
                            style: const TextStyle(
                              fontSize: 40,
                              fontWeight: FontWeight.w800,
                              letterSpacing: -1.5,
                              height: 1.1,
                              fontFeatures: tabular,
                            ),
                          ),
                          const SizedBox(height: 8),
                          Wrap(
                            spacing: 6,
                            runSpacing: 6,
                            children: [
                              _chip(
                                context,
                                Icons.schedule_rounded,
                                shift == null ? 'Shift belum diatur' : '${shift['start_time']} – ${shift['end_time']}',
                              ),
                              // WFH: presensi tercatat WFH, atau karyawan bebas lokasi yang belum absen di kantor.
                              if (rec?['wfh'] == true ||
                                  (rec?['location_name'] == null && _today?['work_anywhere'] == true))
                                _chip(
                                  context,
                                  Icons.home_work_outlined,
                                  'Work From Home',
                                  iconColor: checkedIn ? t.ok : null,
                                )
                              else if (locs.isNotEmpty || rec?['location_name'] != null)
                                _chip(
                                  context,
                                  Icons.place_outlined,
                                  '${rec?['location_name'] ?? (locs.first as Map)['name']}',
                                  iconColor: checkedIn ? t.ok : null,
                                ),
                            ],
                          ),
                        ],
                      ),
                    ),
                    SizedBox(width: 84, child: FittedBox(child: _beacon(context, rec, shift))),
                  ],
                ),
              ),
            ],
          ),
        ),
      ],
    );
  }

  /// Baris istirahat di kartu hari ini: mulai / sedang berjalan / ringkasan.
  Widget? _breakRow(BuildContext context, Map<String, dynamic>? rec) {
    final t = context.tk;
    final shell = ShellPageState.of(context);
    if (rec?['check_in_at'] == null) return null;
    final breaks = ((_today?['breaks'] as List?) ?? const []).map(asMap).toList();
    final open = Session.openBreak(_today);
    var total = 0;
    for (final b in breaks) {
      final s = parseLocal(b['started_at']), e = parseLocal(b['ended_at']) ?? _now;
      if (s != null) total += e.difference(s).inMinutes;
    }
    final summary = breaks.isEmpty ? 'Belum ada' : '${breaks.length}× · ${total ~/ 60}j ${total % 60}m';
    if (open != null) {
      final r = breakReasons[open['reason']] ?? breakReasons['lainnya']!;
      final since = parseLocal(open['started_at']);
      final mins = since == null ? 0 : _now.difference(since).inMinutes;
      return Container(
        padding: const EdgeInsets.fromLTRB(12, 10, 8, 10),
        decoration: BoxDecoration(
          color: t.infoSoft,
          borderRadius: BorderRadius.circular(16),
          border: Border.all(color: t.soft(t.info, .35)),
        ),
        child: Row(
          children: [
            Icon(r.$2, color: t.info, size: 20),
            const SizedBox(width: 10),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    'Sedang istirahat · ${r.$1}',
                    style: TextStyle(fontWeight: FontWeight.w800, fontSize: 13, color: t.info),
                  ),
                  Text('Sejak ${timeOf(open['started_at'])} · $mins menit', style: mutedXs(context)),
                ],
              ),
            ),
            FilledButton.tonalIcon(
              onPressed: shell?.endBreak,
              icon: const Icon(Icons.play_arrow_rounded, size: 18),
              label: const Text('Selesai'),
            ),
          ],
        ),
      );
    }
    if (rec?['check_out_at'] != null) {
      return Row(
        children: [
          Icon(Icons.free_breakfast_outlined, size: 16, color: t.muted),
          const SizedBox(width: 6),
          Text('Istirahat hari ini: $summary', style: mutedXs(context)),
        ],
      );
    }
    return Pressable(
      onTap: shell?.startBreak,
      child: Container(
        padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 11),
        decoration: BoxDecoration(
          borderRadius: BorderRadius.circular(16),
          border: Border.all(color: t.soft(t.info, .35)),
        ),
        child: Row(
          children: [
            Icon(Icons.free_breakfast_outlined, color: t.info, size: 20),
            const SizedBox(width: 10),
            Expanded(
              child: Text(
                'Mulai istirahat',
                style: TextStyle(fontWeight: FontWeight.w700, fontSize: 13, color: t.info),
              ),
            ),
            Text(summary, style: mutedXs(context).copyWith(fontFeatures: tabular)),
            Icon(Icons.chevron_right_rounded, color: t.muted),
          ],
        ),
      ),
    );
  }

  /// Absen pulang ditekan sebelum absen masuk.
  Future<void> _needCheckIn() async {
    final go = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        icon: const Icon(Icons.login_rounded),
        title: const Text('Belum absen masuk'),
        content: const Text('Anda harus absen masuk terlebih dahulu sebelum absen pulang.'),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx, false), child: const Text('Tutup')),
          FilledButton(onPressed: () => Navigator.pop(ctx, true), child: const Text('Absen masuk')),
        ],
      ),
    );
    if (go == true && mounted) ShellPageState.of(context)?.openAttendance();
  }

  /// Animasi status presensi di samping jam: belum masuk / sedang bekerja (progres shift) / selesai.
  Widget _beacon(BuildContext context, Map<String, dynamic>? rec, Map<String, dynamic>? shift) {
    final t = context.tk;
    final offline = _today?['offline'] == true;
    final inAt = parseLocal(rec?['check_in_at']);
    final outAt = parseLocal(rec?['check_out_at']);
    String dur(Duration d) => '${d.inHours}j ${d.inMinutes % 60}m';
    if (inAt == null) {
      return PresenceBeacon(
        color: t.ok,
        icon: Icons.fingerprint_rounded,
        caption: offline ? 'Offline\nbelum masuk' : 'Belum\nabsen masuk',
        offline: offline,
      );
    }
    if (outAt != null) {
      return PresenceBeacon(
        color: t.ok,
        icon: Icons.task_alt_rounded,
        caption: 'Selesai\n${dur(outAt.difference(inAt))}',
        progress: 1,
        offline: offline,
      );
    }
    final open = Session.openBreak(_today);
    if (open != null) {
      final r = breakReasons[open['reason']] ?? breakReasons['lainnya']!;
      final since = parseLocal(open['started_at']) ?? _now;
      return PresenceBeacon(
        color: t.info,
        icon: r.$2,
        caption: '${r.$1}\n${dur(_now.difference(since))}',
        offline: offline,
      );
    }
    final worked = _now.difference(inAt);
    return PresenceBeacon(
      color: t.warn,
      icon: Icons.work_history_outlined,
      caption: 'Bekerja\n${dur(worked.isNegative ? Duration.zero : worked)}',
      progress: _shiftMinutes(shift) == null ? null : worked.inMinutes / _shiftMinutes(shift)!,
      offline: offline,
    );
  }

  /// Panjang shift (menit) dari "HH:MM"–"HH:MM"; lewat tengah malam ditambah 24 jam.
  int? _shiftMinutes(Map<String, dynamic>? shift) {
    int? m(Object? v) {
      final p = '$v'.split(':');
      return p.length < 2 ? null : (int.tryParse(p[0]) ?? 0) * 60 + (int.tryParse(p[1]) ?? 0);
    }

    final a = m(shift?['start_time']), b = m(shift?['end_time']);
    if (a == null || b == null) return null;
    final d = b > a ? b - a : b + 1440 - a;
    return d == 0 ? null : d;
  }

  void _openHistory() =>
      Navigator.of(context).push(MaterialPageRoute(builder: (_) => const AttendanceHistoryPage())).then((_) => _load());

  int get _presentThisMonth => _history.where((r) {
    final d = DateTime.tryParse('${r['date']}');
    return d != null && d.year == _now.year && d.month == _now.month && r['check_in_at'] != null;
  }).length;

  int get _lateMinutesThisMonth => _history.fold(0, (sum, r) {
    final d = DateTime.tryParse('${r['date']}');
    return d != null && d.year == _now.year && d.month == _now.month
        ? sum + (r['late_minutes'] as num? ?? 0).toInt()
        : sum;
  });

  /// Ringkasan bulan ini (hadir, sisa cuti, total telat) + panel hari ini dengan ubin absen masuk/pulang.
  Widget _summaryCard(BuildContext context, Map<String, dynamic>? rec, int week) {
    final t = context.tk;
    final shell = ShellPageState.of(context);
    final late = _lateMinutesThisMonth;
    final leave = _leaveLeft;
    Widget stat(String label, String big, String unit, {Color? color}) => Expanded(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(label, style: mutedXs(context)),
          const SizedBox(height: 4),
          Text.rich(
            TextSpan(
              children: [
                TextSpan(
                  text: big,
                  style: TextStyle(fontSize: 22, fontWeight: FontWeight.w800, color: color),
                ),
                TextSpan(
                  text: unit,
                  style: TextStyle(fontSize: 12, fontWeight: FontWeight.w600, color: t.muted),
                ),
              ],
            ),
            style: const TextStyle(fontFeatures: tabular),
          ),
        ],
      ),
    );
    Widget vline() =>
        Container(width: 1, height: 34, margin: const EdgeInsets.symmetric(horizontal: 12), color: t.line);
    // Ubin masuk/pulang: hijau "ok" dan oranye "warn" (token status yang sudah ada), soft di latar.
    Widget tile(String label, Object? at, Color fg, Color bg, {VoidCallback? onTap}) {
      final done = at != null;
      return Expanded(
        child: Pressable(
          onTap: done ? null : onTap ?? () => shell?.openAttendance(),
          child: Container(
            padding: const EdgeInsets.fromLTRB(14, 12, 12, 12),
            decoration: BoxDecoration(
              color: bg,
              borderRadius: BorderRadius.circular(16),
              border: Border.all(color: fg.withValues(alpha: .35)),
            ),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Row(
                  children: [
                    // Layar sempit: jam diperkecil, bukan meluap.
                    Expanded(
                      child: FittedBox(
                        fit: BoxFit.scaleDown,
                        alignment: Alignment.centerLeft,
                        child: Text.rich(
                          TextSpan(
                            children: [
                              TextSpan(text: done ? timeOf(at) : '--:--'),
                              TextSpan(
                                text: ' WIB',
                                style: TextStyle(
                                  fontSize: 11,
                                  fontWeight: FontWeight.w600,
                                  color: fg.withValues(alpha: .8),
                                ),
                              ),
                            ],
                          ),
                          style: TextStyle(fontSize: 20, fontWeight: FontWeight.w800, color: fg, fontFeatures: tabular),
                        ),
                      ),
                    ),
                    const SizedBox(width: 4),
                    Icon(done ? Icons.check_circle_rounded : Icons.hourglass_empty_rounded, size: 18, color: fg),
                  ],
                ),
                const SizedBox(height: 2),
                Text(
                  done ? label : '$label · belum',
                  style: TextStyle(fontSize: 12, fontWeight: FontWeight.w600, color: fg),
                ),
              ],
            ),
          ),
        ),
      );
    }

    return AppCard(
      padding: const EdgeInsets.all(14),
      child: Column(
        children: [
          Padding(
            padding: const EdgeInsets.fromLTRB(4, 2, 4, 14),
            child: Row(
              children: [
                stat('Hadir bulan ini', '$_presentThisMonth', ' hari'),
                vline(),
                stat('Sisa cuti', leave == null ? '—' : leave.toStringAsFixed(leave % 1 == 0 ? 0 : 1), ' hari'),
                vline(),
                stat('Terlambat', '${late ~/ 60}', 'j ${late % 60}m', color: late > 0 ? t.warn : null),
              ],
            ),
          ),
          Container(
            padding: const EdgeInsets.all(12),
            decoration: BoxDecoration(color: t.soft(t.cream, .05), borderRadius: BorderRadius.circular(18)),
            child: Column(
              children: [
                Row(
                  children: [
                    Text(dateLong(_now), style: const TextStyle(fontWeight: FontWeight.w700, fontSize: 13)),
                    const Spacer(),
                    Text('Minggu ini ${week ~/ 60}/40 j', style: mutedXs(context).copyWith(fontFeatures: tabular)),
                  ],
                ),
                const SizedBox(height: 10),
                Row(
                  children: [
                    tile('Absen masuk', rec?['check_in_at'], t.ok, t.okSoft),
                    const SizedBox(width: 10),
                    tile(
                      'Absen pulang',
                      rec?['check_out_at'],
                      t.warn,
                      t.warnSoft,
                      onTap: rec?['check_in_at'] == null ? _needCheckIn : null,
                    ),
                  ],
                ),
                if (_breakRow(context, rec) case final row?) ...[const SizedBox(height: 10), row],
              ],
            ),
          ),
        ],
      ),
    );
  }

  /// Pengumuman perusahaan: kartu krem-aprikot (token announce*), sama di terang/gelap.
  Widget _announcementCard(BuildContext context, Map<String, dynamic> a) {
    final t = context.tk;
    final body = '${a['body'] ?? ''}';
    return AppCard(
      color: t.announceBg,
      borderColor: t.announceBorder,
      padding: const EdgeInsets.all(16),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          IconTile(Icons.campaign_outlined, bg: t.announceTileBg, fg: t.announceFg),
          const SizedBox(width: 12),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  'PENGUMUMAN',
                  style: mutedXs(context).copyWith(fontWeight: FontWeight.w700, color: t.announceFg),
                ),
                const SizedBox(height: 2),
                Text('${a['title']}', style: titleMd),
                if (body.isNotEmpty) ...[const SizedBox(height: 3), Text(body, style: mutedXs(context))],
              ],
            ),
          ),
        ],
      ),
    );
  }

  Widget _activityCard(BuildContext context, Map<String, dynamic> a) {
    final isLeave = a['_type'] == ReqType.leave;
    final title = isLeave ? '${a['leave_type_name'] ?? 'Cuti'}' : '${a['category'] ?? 'Reimbursement'}';
    final sub = isLeave
        ? '${ymdShort(a['start_date'])} – ${ymdShort(a['end_date'])} · ${a['days']} hari'
        : '${rp(a['amount'] as num?)} · ${ymdShort(a['expense_date'])}';
    return RowCard(
      leading: IconTile(isLeave ? Icons.flight_takeoff_rounded : Icons.receipt_long_outlined),
      title: title,
      subtitle: sub,
      trailing: StatusPill.api(a['status']),
      onTap: () => Navigator.of(context).push(
        MaterialPageRoute(
          builder: (_) => RequestDetailPage(type: a['_type'] as String, item: a),
        ),
      ),
    );
  }

  Widget _chip(BuildContext context, IconData icon, String text, {Color? iconColor}) {
    final t = context.tk;
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 11, vertical: 7),
      decoration: BoxDecoration(
        color: t.soft(t.cream, .07),
        borderRadius: BorderRadius.circular(12),
        border: Border.all(color: t.soft(t.cream, .07)),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          Icon(icon, size: 14, color: iconColor ?? (t.isLight ? t.muted : t.cream)),
          const SizedBox(width: 6),
          Text(
            text,
            style: const TextStyle(fontSize: 12, fontWeight: FontWeight.w600, fontFeatures: tabular),
          ),
        ],
      ),
    );
  }
}
