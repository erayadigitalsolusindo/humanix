import 'dart:convert';

import 'package:flutter/material.dart';
import 'package:image_picker/image_picker.dart';

import '../face/face_enroll_page.dart';
import '../../core/attendance_reminder.dart';
import '../../core/network/api_client.dart';

import '../../core/session.dart';
import '../../core/storage/token_store.dart';
import '../../core/ui/format.dart';
import '../../core/ui/theme.dart';
import '../../core/ui/widgets.dart';
import '../approvals/approvals_page.dart';
import '../attendance/attendance_repository.dart';
import '../attendance/history_page.dart';
import '../auth/auth_repository.dart';
import '../auth/login_page.dart';
import '../devices/devices_page.dart';
import '../notifications/notifications_page.dart';
import '../payslip/payslip_page.dart';
import '../requests/requests_page.dart';
import 'account_settings_page.dart';
import 'documents_page.dart';
import 'permissions_page.dart';
import 'photo_crop_page.dart';
import 'profile_page.dart';
import '../reimbursement/reimbursement_page.dart';
import '../team/live_tracking_page.dart';
import '../team/team_attendance_page.dart';
import '../tracking/visits_page.dart';
import '../kpi/kpi_page.dart';
import '../tasks/tasks_page.dart';
import '../timesheet/timesheet_page.dart';

class AccountPage extends StatefulWidget {
  const AccountPage({super.key, this.asTab = false});

  /// Tab mode atasan di kerangka utama.
  final bool asTab;

  @override
  State<AccountPage> createState() => _AccountPageState();
}

class _AccountPageState extends State<AccountPage> {
  final _auth = AuthRepository();
  int? _sessions;
  String? _photo; // data URL foto profil
  bool _photoBusy = false;
  bool? _reminder;

  @override
  void initState() {
    super.initState();
    AttendanceReminder.enabled().then((v) {
      if (mounted) setState(() => _reminder = v);
    });
    Session.resolveEmployeeId().then((_) {
      final p = Session.profile?['photo'];
      if (mounted && p is String && p.isNotEmpty) setState(() => _photo = p);
    });
    _auth
        .listSessions()
        .then((s) {
          if (mounted) setState(() => _sessions = s.length);
        })
        .catchError((_) {});
  }

  Future<void> _toggleReminder() async {
    final on = !(_reminder ?? true);
    await AttendanceReminder.setEnabled(on);
    if (on) await AttendanceRepository().today().catchError((_) => <String, dynamic>{});
    if (!mounted) return;
    setState(() => _reminder = on);
    ScaffoldMessenger.of(context).showSnackBar(
      SnackBar(
        content: Text(
          on
              ? 'Pengingat aktif: ${AttendanceReminder.leadMinutes} menit sebelum shift mulai dan saat shift selesai.'
              : 'Pengingat presensi dimatikan.',
        ),
      ),
    );
  }

  void _push(Widget page) => Navigator.of(context).push(MaterialPageRoute(builder: (_) => page));

  Future<void> _logout() async {
    // Coba kirim antrian offline dulu; bila masih ada, minta konfirmasi karena logout menghapusnya.
    final repo = AttendanceRepository();
    await repo.sync();
    await repo.syncVisits();
    final pending = await repo.pendingCount() + await repo.pendingVisitCount();
    if (pending > 0 && mounted) {
      final ok = await showDialog<bool>(
        context: context,
        builder: (ctx) => AlertDialog(
          icon: const Icon(Icons.cloud_off_rounded),
          title: const Text('Data offline belum terkirim'),
          content: Text(
            'Ada $pending data offline (presensi/kunjungan) yang belum terkirim ke server. Jika keluar sekarang, data itu akan '
            'hilang. Sambungkan internet dulu agar terkirim otomatis.',
          ),
          actions: [
            TextButton(onPressed: () => Navigator.pop(ctx, false), child: const Text('Batal')),
            FilledButton(onPressed: () => Navigator.pop(ctx, true), child: const Text('Tetap keluar')),
          ],
        ),
      );
      if (ok != true) return;
    }
    await _auth.logout();
    if (!mounted) return;
    await Navigator.of(context).pushAndRemoveUntil(MaterialPageRoute(builder: (_) => const LoginPage()), (_) => false);
  }

  Future<void> _changePhoto() async {
    final choice = await showModalBottomSheet<String>(
      context: context,
      builder: (ctx) => SafeArea(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            ListTile(
              leading: const Icon(Icons.photo_camera_outlined),
              title: const Text('Ambil foto'),
              onTap: () => Navigator.pop(ctx, 'camera'),
            ),
            ListTile(
              leading: const Icon(Icons.photo_library_outlined),
              title: const Text('Pilih dari galeri'),
              onTap: () => Navigator.pop(ctx, 'gallery'),
            ),
            if (_photo != null)
              ListTile(
                leading: const Icon(Icons.delete_outline_rounded),
                title: const Text('Hapus foto'),
                onTap: () => Navigator.pop(ctx, 'delete'),
              ),
          ],
        ),
      ),
    );
    if (!mounted || choice == null) return;
    String photo = ''; // kosong = hapus
    if (choice != 'delete') {
      final src = choice == 'camera' ? ImageSource.camera : ImageSource.gallery;
      final f = await ImagePicker().pickImage(source: src, maxWidth: 1600, preferredCameraDevice: CameraDevice.front);
      if (f == null || !mounted) return;
      final bytes = await f.readAsBytes();
      if (!mounted) return;
      final cropped = await Navigator.of(context)
          .push<String>(MaterialPageRoute(builder: (_) => PhotoCropPage(bytes: bytes)));
      if (cropped == null) return;
      photo = cropped;
    }
    setState(() => _photoBusy = true);
    try {
      await ApiClient().request('PUT', '/api/mobile/v1/me/photo', body: {'photo': photo});
      Session.profile?['photo'] = photo;
      if (mounted) setState(() => _photo = photo.isEmpty ? null : photo);
    } on ApiException catch (e) {
      if (mounted) ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(e.message)));
    } finally {
      if (mounted) setState(() => _photoBusy = false);
    }
  }

  Future<void> _pickTheme() async {
    await showModalBottomSheet<void>(
      context: context,
      builder: (ctx) => SafeArea(
        child: Padding(
          padding: const EdgeInsets.fromLTRB(18, 18, 18, 18),
          child: ValueListenableBuilder<ThemeMode>(
            valueListenable: ThemeController.mode,
            builder: (ctx, mode, _) => Column(
              mainAxisSize: MainAxisSize.min,
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                const Text('Tema', style: TextStyle(fontWeight: FontWeight.w800, fontSize: 17)),
                const SizedBox(height: 4),
                Text('Terang "Hijau Pinus" atau gelap "Ember".', style: mutedXs(ctx)),
                const SizedBox(height: 14),
                Segmented<ThemeMode>(
                  options: [for (final m in ThemeMode.values) (m, ThemeController.label(m))],
                  value: mode,
                  onChanged: ThemeController.set,
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final t = context.tk;
    final name = TokenStore.accountName ?? 'Pengguna';
    final role = roleLabels[TokenStore.role] ?? TokenStore.role ?? '-';
    return SubPage(
      tab: widget.asTab,
      title: 'Akun',
      children: [
        Container(
          padding: const EdgeInsets.fromLTRB(16, 22, 16, 18),
          decoration: BoxDecoration(
            color: t.card,
            borderRadius: BorderRadius.circular(22),
            border: Border.all(color: t.line),
            gradient: RadialGradient(
              center: Alignment.topCenter,
              radius: 1.1,
              colors: [
                t.ember.withValues(alpha: t.isLight ? .10 : .28),
                t.card,
              ],
              stops: const [0, .7],
            ),
          ),
          child: Column(
            children: [
              Semantics(
                button: true,
                label: 'Ubah foto profil',
                child: Pressable(
                  onTap: _photoBusy ? null : _changePhoto,
                  child: Stack(
                    clipBehavior: Clip.none,
                    children: [
                      Container(
                        width: 76,
                        height: 76,
                        alignment: Alignment.center,
                        clipBehavior: Clip.antiAlias,
                        decoration: BoxDecoration(
                          gradient: LinearGradient(
                            colors: [t.line, t.card],
                            begin: Alignment.topLeft,
                            end: Alignment.bottomRight,
                          ),
                          borderRadius: BorderRadius.circular(26),
                          boxShadow: [
                            BoxShadow(color: t.coal, spreadRadius: 3),
                            BoxShadow(color: t.ember, spreadRadius: 5),
                          ],
                        ),
                        child: _photoBusy
                            ? const CircularProgressIndicator(strokeWidth: 2)
                            : _photo != null
                            ? Image.memory(
                                base64Decode(_photo!.split(',').last),
                                width: 76,
                                height: 76,
                                fit: BoxFit.cover,
                              )
                            : Text(
                                initials(name),
                                style: TextStyle(fontSize: 26, fontWeight: FontWeight.w800, color: t.ember2),
                              ),
                      ),
                      Positioned(
                        right: -6,
                        bottom: -6,
                        child: Container(
                          padding: const EdgeInsets.all(5),
                          decoration: BoxDecoration(color: t.ember, shape: BoxShape.circle),
                          child: const Icon(Icons.photo_camera_rounded, size: 14, color: Colors.white),
                        ),
                      ),
                    ],
                  ),
                ),
              ),
              const SizedBox(height: 14),
              Text(
                name,
                textAlign: TextAlign.center,
                style: const TextStyle(fontWeight: FontWeight.w800, fontSize: 19),
              ),
              const SizedBox(height: 3),
              Text(TokenStore.accountEmail ?? '', style: mutedSm(context).copyWith(fontSize: 13)),
              const SizedBox(height: 12),
              NeutralPill(role),
            ],
          ),
        ),
        const SizedBox(height: 12),
        _menu(context, [
          (
            Icons.manage_accounts_outlined,
            'Profil akun',
            'Nama, email, sandi',
            // Muat ulang kartu atas agar nama/email baru langsung tampil.
            () =>
                Navigator.of(context)
                    .push(MaterialPageRoute(builder: (_) => const AccountSettingsPage()))
                    .then((_) => mounted ? setState(() {}) : null),
          ),
          (Icons.notifications_none_rounded, 'Notifikasi', null, () => _push(const NotificationsPage())),
          (Icons.badge_outlined, 'Data pribadi', null, () => _push(const ProfilePage())),
          (Icons.storefront_outlined, 'Kunjungan klien', null, () => _push(const VisitsPage())),
          (Icons.folder_open_outlined, 'Dokumen & keluarga', null, () => _push(const DocumentsPage())),
          // Karyawan biasa: Slip gaji di sini (tab nav ke-4 = Akun). Mode atasan: ada di bagian Pribadi.
          if (!Session.isApprover)
            (
              Icons.account_balance_wallet_outlined,
              'Slip gaji',
              null,
              () => _push(const Scaffold(body: PayslipPage(pushed: true))),
            ),
          (
            Icons.face_retouching_natural_outlined,
            'Daftar wajah',
            Session.faceEnrolled == true ? 'Terdaftar' : null,
            () => _push(const FaceEnrollPage()),
          ),
          (
            Icons.alarm_outlined,
            'Pengingat presensi',
            _reminder == null ? null : (_reminder! ? 'Aktif' : 'Nonaktif'),
            _toggleReminder,
          ),
          (Icons.verified_user_outlined, 'Perizinan akses', null, () => _push(const PermissionsPage())),
        ]),
        const SizedBox(height: 12),
        _menu(context, [
          (
            Icons.phone_iphone_rounded,
            'Perangkat & sesi',
            _sessions == null ? null : '$_sessions aktif',
            () => _push(const DevicesPage()),
          ),
          (Icons.receipt_long_outlined, 'Reimbursement', null, () => _push(const ReimbursementPage())),
          (Icons.timer_outlined, 'Timesheet', null, () => _push(const TimesheetPage())),
          (Icons.task_alt_rounded, 'Tugas saya', null, () => _push(const TasksPage())),
          (Icons.insights_rounded, 'KPI saya', null, () => _push(const KpiPage())),
          (Icons.dark_mode_outlined, 'Tema', null, _pickTheme),
        ], themeRow: true),
        if (Session.isApprover) ...[
          // Di mode atasan tab Hadir/Ajukan/Gaji diganti Tim/Setujui/Akun; menu pribadi tetap di sini.
          const SectionLabel('Pribadi'),
          _menu(context, [
            (
              Icons.calendar_today_outlined,
              'Kehadiran saya',
              null,
              () => _push(const Scaffold(body: HistoryPage(pushed: true))),
            ),
            (
              Icons.description_outlined,
              'Pengajuan saya',
              null,
              () => _push(const Scaffold(body: RequestsPage(pushed: true))),
            ),
            (
              Icons.account_balance_wallet_outlined,
              'Slip gaji',
              null,
              () => _push(const Scaffold(body: PayslipPage(pushed: true))),
            ),
          ]),
          const SectionLabel('Mode atasan'),
          _menu(context, [
            if (!widget.asTab) (Icons.fact_check_outlined, 'Persetujuan', null, () => _push(const ApprovalsPage())),
            if (!widget.asTab) (Icons.groups_outlined, 'Kehadiran tim', null, () => _push(const TeamAttendancePage())),
            if (Session.can('attendance:approve'))
              (Icons.map_outlined, 'Live tracking', null, () => _push(const LiveTrackingPage())),
          ]),
        ],
        const SizedBox(height: 10),
        AppCard(
          padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 4),
          onTap: _logout,
          child: Padding(
            padding: const EdgeInsets.symmetric(vertical: 14),
            child: Row(
              children: [
                Icon(Icons.logout_rounded, color: t.bad, size: 20),
                const SizedBox(width: 12),
                Text(
                  'Keluar',
                  style: TextStyle(color: t.bad, fontWeight: FontWeight.w600, fontSize: 14),
                ),
              ],
            ),
          ),
        ),
        const SizedBox(height: 16),
        Center(
          child: Text('Eraya HR · v1.0.0', style: mutedXs(context).copyWith(fontFeatures: tabular)),
        ),
      ],
    );
  }

  Widget _menu(BuildContext context, List<(IconData, String, String?, VoidCallback?)> rows, {bool themeRow = false}) {
    final t = context.tk;
    return AppCard(
      padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 4),
      child: Column(
        children: [
          for (final (i, (icon, label, value, onTap)) in rows.indexed)
            Pressable(
              onTap: onTap,
              child: Container(
                padding: const EdgeInsets.symmetric(vertical: 14, horizontal: 2),
                decoration: BoxDecoration(
                  border: i == rows.length - 1 ? null : Border(bottom: BorderSide(color: t.line)),
                ),
                child: Row(
                  children: [
                    Icon(icon, size: 20, color: t.isLight ? t.muted : t.ember),
                    const SizedBox(width: 12),
                    Expanded(
                      child: Text(label, style: const TextStyle(fontWeight: FontWeight.w600, fontSize: 14)),
                    ),
                    if (label == 'Tema' && themeRow)
                      ValueListenableBuilder<ThemeMode>(
                        valueListenable: ThemeController.mode,
                        builder: (_, m, _) => Text(ThemeController.label(m), style: mutedXs(context)),
                      )
                    else if (value != null)
                      Text(value, style: mutedXs(context).copyWith(fontFeatures: tabular)),
                    if (onTap != null) ...[
                      const SizedBox(width: 6),
                      Icon(Icons.chevron_right_rounded, size: 18, color: t.muted),
                    ],
                  ],
                ),
              ),
            ),
        ],
      ),
    );
  }
}
