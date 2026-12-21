import 'package:flutter/material.dart';

import '../../core/network/api_client.dart';
import '../../core/ui/format.dart';
import '../../core/ui/widgets.dart';
import '../auth/auth_repository.dart';

class DevicesPage extends StatefulWidget {
  const DevicesPage({super.key});

  @override
  State<DevicesPage> createState() => _DevicesPageState();
}

class _DevicesPageState extends State<DevicesPage> {
  final _repo = AuthRepository();
  List<Map<String, dynamic>> _sessions = const [];
  bool _loading = true;
  String? _error;

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    setState(() => _error = null);
    try {
      final items = await _repo.listSessions();
      if (mounted) setState(() => _sessions = items);
    } on ApiException catch (e) {
      if (mounted) setState(() => _error = e.message);
    } catch (_) {
      if (mounted) setState(() => _error = 'Gagal memuat daftar perangkat.');
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  Future<void> _revoke(Map<String, dynamic> session) async {
    final ok = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: const Text('Cabut sesi ini?'),
        content: const Text('Perangkat tersebut harus masuk lagi untuk memakai Eraya HR.'),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx, false), child: const Text('Batal')),
          TextButton(onPressed: () => Navigator.pop(ctx, true), child: const Text('Cabut')),
        ],
      ),
    );
    if (ok != true) return;
    try {
      await _repo.revokeSession(session['id'] as String);
      await _load();
    } on ApiException catch (e) {
      if (mounted) ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(e.message)));
    }
  }

  String _fmt(Object? iso) {
    final d = parseLocal(iso);
    return d == null ? '-' : '${dateShort(d)} ${d.year} ${hm(d)}';
  }

  @override
  Widget build(BuildContext context) {
    return SubPage(
      title: 'Perangkat & Sesi',
      onRefresh: _load,
      children: [
        if (_error != null) Banner2(_error!),
        if (_loading) const Loading(),
        for (final (i, s) in _sessions.indexed) ...[
          if (i > 0) const SizedBox(height: 8),
          FadeIn(
            index: i,
            child: RowCard(
              padding: const EdgeInsets.all(14),
              leading: IconTile(
                s['current'] == true ? Icons.phone_iphone_rounded : Icons.devices_other_rounded,
                neutral: true,
              ),
              title: s['method'] == 'eraya' ? 'Eraya SSO' : 'Email & kata sandi',
              subtitle: 'Masuk ${_fmt(s['created_at'])}\nBerlaku sampai ${_fmt(s['expires_at'])}',
              trailing: s['current'] == true
                  ? const StatusPill(StatusKind.ok, 'Perangkat ini')
                  : TextButton(onPressed: () => _revoke(s), child: const Text('Cabut')),
            ),
          ),
        ],
      ],
    );
  }
}
