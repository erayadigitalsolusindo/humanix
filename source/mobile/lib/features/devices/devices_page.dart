import 'package:flutter/material.dart';

import '../../core/network/api_client.dart';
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
    setState(() {
      _loading = true;
      _error = null;
    });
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
    try {
      await _repo.revokeSession(session['id'] as String);
      await _load();
    } on ApiException catch (e) {
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(e.message)));
      }
    }
  }

  String _fmt(Object? iso) {
    if (iso == null) return '-';
    final dt = DateTime.tryParse(iso.toString())?.toLocal();
    if (dt == null) return iso.toString();
    String two(int n) => n.toString().padLeft(2, '0');
    return '${two(dt.day)}-${two(dt.month)}-${dt.year} ${two(dt.hour)}:${two(dt.minute)}';
  }

  String _methodLabel(Object? method) {
    return method == 'eraya' ? 'Eraya SSO' : 'Email & kata sandi';
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      appBar: AppBar(title: const Text('Daftar Perangkat')),
      body: RefreshIndicator(
        onRefresh: _load,
        child: _loading
            ? const Center(child: CircularProgressIndicator())
            : _error != null
                ? ListView(
                    children: [
                      Padding(
                        padding: const EdgeInsets.all(24),
                        child: Text(_error!, style: const TextStyle(color: Color(0xFFEB5757))),
                      ),
                    ],
                  )
                : ListView.builder(
                    padding: const EdgeInsets.all(16),
                    itemCount: _sessions.length,
                    itemBuilder: (context, i) {
                      final s = _sessions[i];
                      final current = s['current'] == true;
                      return Card(
                        child: ListTile(
                          leading: Icon(current ? Icons.smartphone : Icons.devices_other),
                          title: Text(_methodLabel(s['method'])),
                          subtitle: Text(
                            'Masuk ${_fmt(s['created_at'])}\nBerlaku sampai ${_fmt(s['expires_at'])}',
                          ),
                          isThreeLine: true,
                          trailing: current
                              ? const Chip(label: Text('Perangkat ini'))
                              : TextButton(
                                  onPressed: () => _revoke(s),
                                  child: const Text('Cabut'),
                                ),
                        ),
                      );
                    },
                  ),
      ),
    );
  }
}
