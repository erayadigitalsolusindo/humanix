import 'package:flutter/material.dart';

import '../../core/location_tracker.dart';
import '../../core/session.dart';
import '../../core/ui/theme.dart';
import '../../core/ui/widgets.dart';
import '../account/account_page.dart';
import '../approvals/approvals_page.dart';
import '../../core/network/api_client.dart';
import '../attendance/attendance_page.dart';
import '../attendance/attendance_repository.dart';
import '../attendance/history_page.dart';
import '../home/home_page.dart';
import '../payslip/payslip_page.dart';
import '../requests/requests_page.dart';
import '../team/team_attendance_page.dart';

/// Kerangka utama: 4 tab + tombol absen di tengah nav melayang.
/// Karyawan: Beranda | Hadir | (absen) | Ajukan | Gaji. Atasan: Beranda | Tim | (absen) | Setujui | Akun;
/// Hadir/Ajukan/Gaji atasan dibuka sebagai halaman dari Beranda/Akun.
class ShellPage extends StatefulWidget {
  const ShellPage({super.key, this.initialTab = 0});

  final int initialTab;

  @override
  State<ShellPage> createState() => ShellPageState();
}

class ShellPageState extends State<ShellPage> {
  late int _tab = widget.initialTab;
  // Kunci per tab agar data dimuat ulang setelah absen.
  final _keys = List.generate(4, (_) => UniqueKey());

  static ShellPageState? of(BuildContext c) => c.findAncestorStateOfType<ShellPageState>();

  // Live tracking selama jam kerja (lihat LocationTracker).
  void _track() => LocationTracker.sync();

  @override
  void initState() {
    super.initState();
    Session.punch.addListener(_track);
    WidgetsBinding.instance.addPostFrameCallback((_) => _track());
  }

  @override
  void dispose() {
    Session.punch.removeListener(_track);
    LocationTracker.stop();
    super.dispose();
  }

  void go(int tab) => setState(() => _tab = tab);

  /// Tombol absen tengah: saat istirahat = selesai istirahat; selain itu buka layar presensi.
  Future<void> openAttendance() async {
    if (Session.punch.value == Punch.onBreak) return endBreak();
    await Navigator.of(context).push(MaterialPageRoute(builder: (_) => const AttendancePage()));
    if (mounted) setState(() => _keys[0] = UniqueKey());
  }

  Future<void> _breakCall(Future<void> Function() f, String done) async {
    final m = ScaffoldMessenger.of(context);
    try {
      await f();
      m.showSnackBar(SnackBar(content: Text(done)));
    } on ApiException catch (e) {
      m.showSnackBar(SnackBar(content: Text(e.status == 0 ? 'Istirahat butuh koneksi internet.' : e.message)));
    }
    if (mounted) setState(() => _keys[0] = UniqueKey());
  }

  Future<void> endBreak() =>
      _breakCall(() => AttendanceRepository().endBreak(), 'Istirahat selesai. Selamat bekerja kembali.');

  /// Pilih alasan istirahat lalu mulai.
  Future<void> startBreak() async {
    final reason = await showModalBottomSheet<String>(
      context: context,
      showDragHandle: true,
      builder: (ctx) => SafeArea(
        child: Padding(
          padding: const EdgeInsets.fromLTRB(20, 0, 20, 16),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              const Text('Mulai istirahat', style: TextStyle(fontWeight: FontWeight.w800, fontSize: 17)),
              const SizedBox(height: 4),
              Text('Atasan dapat melihat Anda sedang apa.', style: mutedSm(ctx)),
              const SizedBox(height: 14),
              GridView.count(
                crossAxisCount: 4,
                shrinkWrap: true,
                mainAxisSpacing: 10,
                crossAxisSpacing: 10,
                physics: const NeverScrollableScrollPhysics(),
                children: [
                  for (final MapEntry(key: k, value: v) in breakReasons.entries)
                    Pressable(
                      onTap: () => Navigator.pop(ctx, k),
                      child: Container(
                        decoration: BoxDecoration(
                          color: ctx.tk.infoSoft,
                          borderRadius: BorderRadius.circular(16),
                          border: Border.all(color: ctx.tk.soft(ctx.tk.info, .3)),
                        ),
                        child: Column(
                          mainAxisAlignment: MainAxisAlignment.center,
                          children: [
                            Icon(v.$2, color: ctx.tk.info),
                            const SizedBox(height: 6),
                            Text(v.$1, style: const TextStyle(fontSize: 12, fontWeight: FontWeight.w700)),
                          ],
                        ),
                      ),
                    ),
                ],
              ),
            ],
          ),
        ),
      ),
    );
    if (reason == null || !mounted) return;
    await _breakCall(
      () => AttendanceRepository().startBreak(reason),
      'Istirahat ${breakReasons[reason]!.$1.toLowerCase()} dimulai. Ketuk "Kembali" bila selesai.',
    );
  }

  /// Menu pribadi (1 Hadir, 2 Ajukan, 3 Gaji). Hadir/Ajukan = tab karyawan; Gaji (dan semuanya di mode
  /// atasan) dibuka sebagai halaman.
  void openPersonal(int tab) {
    if (!Session.approver.value && tab != 3) return go(tab);
    final page = switch (tab) {
      1 => const HistoryPage(pushed: true),
      2 => const RequestsPage(pushed: true),
      _ => const PayslipPage(pushed: true),
    };
    Navigator.of(context).push(MaterialPageRoute(builder: (_) => Scaffold(body: page)));
  }

  @override
  Widget build(BuildContext context) {
    return ValueListenableBuilder<bool>(
      valueListenable: Session.approver,
      builder: (context, approver, _) {
        final pages = approver
            ? [
                HomePage(key: _keys[0]),
                TeamAttendancePage(key: _keys[1], asTab: true),
                ApprovalsPage(key: _keys[2], asTab: true),
                AccountPage(key: _keys[3], asTab: true),
              ]
            : [
                HomePage(key: _keys[0]),
                HistoryPage(key: _keys[1]),
                RequestsPage(key: _keys[2]),
                AccountPage(key: _keys[3], asTab: true),
              ];
        return Scaffold(
          extendBody: true,
          body: Stack(
            fit: StackFit.expand,
            children: [
              for (var i = 0; i < pages.length; i++)
                IgnorePointer(
                  ignoring: i != _tab,
                  child: AnimatedOpacity(
                    duration: const Duration(milliseconds: 220),
                    opacity: i == _tab ? 1 : 0,
                    child: TickerMode(enabled: i == _tab, child: pages[i]),
                  ),
                ),
            ],
          ),
          bottomNavigationBar: ValueListenableBuilder<Punch>(
            valueListenable: Session.punch,
            builder: (context, punch, _) => FloatingNav(
              items: approver
                  ? const [
                      NavItem(Icons.home_outlined, 'Beranda'),
                      NavItem(Icons.groups_outlined, 'Tim'),
                      null,
                      NavItem(Icons.fact_check_outlined, 'Setujui'),
                      NavItem(Icons.person_outline_rounded, 'Akun'),
                    ]
                  : const [
                      NavItem(Icons.home_outlined, 'Beranda'),
                      NavItem(Icons.calendar_today_outlined, 'Hadir'),
                      null,
                      NavItem(Icons.description_outlined, 'Ajukan'),
                      NavItem(Icons.person_outline_rounded, 'Akun'),
                    ],
              current: _tab,
              onTap: go,
              onFab: openAttendance,
              // Masuk = hijau, pulang = oranye (sama dengan ubin beranda), selesai = merek.
              fabIcon: switch (punch) {
                Punch.checkIn => Icons.login_rounded,
                Punch.checkOut => Icons.logout_rounded,
                Punch.onBreak => Icons.play_arrow_rounded,
                Punch.done => Icons.task_alt_rounded,
              },
              fabLabel: switch (punch) {
                Punch.checkIn => 'Masuk',
                Punch.checkOut => 'Pulang',
                Punch.onBreak => 'Kembali',
                Punch.done => 'Selesai',
              },
              fabColor: switch (punch) {
                Punch.checkIn => context.tk.ok,
                Punch.checkOut => context.tk.warn,
                Punch.onBreak => context.tk.info,
                Punch.done => null,
              },
            ),
          ),
        );
      },
    );
  }
}
