import 'package:flutter/material.dart';

import '../../core/storage/token_store.dart';
import '../attendance/attendance_page.dart';
import '../attendance/history_page.dart';
import '../auth/auth_repository.dart';
import '../auth/login_page.dart';
import '../devices/devices_page.dart';
import '../leave/leave_page.dart';
import '../payslip/payslip_page.dart';
import '../reimbursement/reimbursement_page.dart';

class HomePage extends StatefulWidget {
  const HomePage({super.key});

  @override
  State<HomePage> createState() => _HomePageState();
}

class _HomePageState extends State<HomePage> {
  final _repo = AuthRepository();
  Map<String, dynamic>? _me;
  String? _error;

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    try {
      final me = await _repo.loadMe();
      if (mounted) setState(() => _me = me);
    } catch (_) {
      if (mounted) {
        setState(() => _error = TokenStore.hasSession
            ? 'Gagal memuat profil.'
            : 'Sesi berakhir. Silakan masuk lagi.');
      }
    }
  }

  Future<void> _logout() async {
    await _repo.logout();
    if (!mounted) return;
    await Navigator.of(context).pushAndRemoveUntil(
      MaterialPageRoute(builder: (_) => const LoginPage()),
      (_) => false,
    );
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final role = (_me?['role'] ?? TokenStore.role ?? '-').toString();
    final name = TokenStore.accountName ?? 'Pengguna';
    final email = TokenStore.accountEmail ?? '';

    return Scaffold(
      appBar: AppBar(
        title: const Text('Eraya HR'),
        actions: [
          IconButton(tooltip: 'Keluar', icon: const Icon(Icons.logout), onPressed: _logout),
        ],
      ),
      body: ListView(
        padding: const EdgeInsets.all(16),
        children: [
          Card(
            child: Padding(
              padding: const EdgeInsets.all(20),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    'Halo, $name',
                    style: theme.textTheme.titleMedium?.copyWith(fontWeight: FontWeight.w800),
                  ),
                  const SizedBox(height: 4),
                  Text(email, style: theme.textTheme.bodySmall),
                  const SizedBox(height: 12),
                  Chip(label: Text(role)),
                ],
              ),
            ),
          ),
          if (_error != null) ...[
            const SizedBox(height: 12),
            Text(_error!, style: const TextStyle(color: Color(0xFFEB5757))),
          ],
          const SizedBox(height: 12),
          Card(
            child: ListTile(
              leading: const Icon(Icons.fingerprint),
              title: const Text('Presensi'),
              subtitle: const Text('Presensi masuk/pulang dengan GPS dan selfie'),
              trailing: const Icon(Icons.chevron_right),
              onTap: () {
                Navigator.of(context).push(MaterialPageRoute(builder: (_) => const AttendancePage()));
              },
            ),
          ),
          const SizedBox(height: 12),
          Card(
            child: ListTile(
              leading: const Icon(Icons.history),
              title: const Text('Riwayat Kehadiran'),
              subtitle: const Text('Catatan presensi 30 hari terakhir'),
              trailing: const Icon(Icons.chevron_right),
              onTap: () {
                Navigator.of(context).push(MaterialPageRoute(builder: (_) => const HistoryPage()));
              },
            ),
          ),
          const SizedBox(height: 12),
          Card(
            child: ListTile(
              leading: const Icon(Icons.calendar_month_outlined),
              title: const Text('Cuti & Izin'),
              subtitle: const Text('Saldo cuti, ajukan cuti/izin, lihat riwayat'),
              trailing: const Icon(Icons.chevron_right),
              onTap: () {
                Navigator.of(context).push(MaterialPageRoute(builder: (_) => const LeavePage()));
              },
            ),
          ),
          const SizedBox(height: 12),
          Card(
            child: ListTile(
              leading: const Icon(Icons.receipt_long),
              title: const Text('Slip Gaji'),
              subtitle: const Text('Slip gaji periode payroll yang sudah final'),
              trailing: const Icon(Icons.chevron_right),
              onTap: () {
                Navigator.of(context).push(MaterialPageRoute(builder: (_) => const PayslipPage()));
              },
            ),
          ),
          const SizedBox(height: 12),
          Card(
            child: ListTile(
              leading: const Icon(Icons.request_quote_outlined),
              title: const Text('Reimbursement'),
              subtitle: const Text('Ajukan penggantian biaya dan lihat statusnya'),
              trailing: const Icon(Icons.chevron_right),
              onTap: () {
                Navigator.of(context).push(
                  MaterialPageRoute(builder: (_) => const ReimbursementPage()),
                );
              },
            ),
          ),
          const SizedBox(height: 12),
          Card(
            child: ListTile(
              leading: const Icon(Icons.devices_outlined),
              title: const Text('Daftar Perangkat'),
              subtitle: const Text('Sesi aktif akun dan pencabutan akses perangkat'),
              trailing: const Icon(Icons.chevron_right),
              onTap: () {
                Navigator.of(context).push(
                  MaterialPageRoute(builder: (_) => const DevicesPage()),
                );
              },
            ),
          ),
        ],
      ),
    );
  }
}
