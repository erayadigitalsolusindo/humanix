import 'package:flutter/material.dart';

import '../../core/network/api_client.dart';
import 'attendance_repository.dart';

class HistoryPage extends StatefulWidget {
  const HistoryPage({super.key});

  @override
  State<HistoryPage> createState() => _HistoryPageState();
}

class _HistoryPageState extends State<HistoryPage> {
  final _repo = AttendanceRepository();
  List<Map<String, dynamic>> _items = const [];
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
      final items = await _repo.history();
      if (mounted) setState(() => _items = items);
    } on ApiException catch (e) {
      if (mounted) setState(() => _error = e.message);
    } catch (_) {
      if (mounted) setState(() => _error = 'Gagal memuat riwayat kehadiran.');
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  String _time(Object? iso) {
    if (iso == null) return '—';
    final dt = DateTime.tryParse(iso.toString())?.toLocal();
    if (dt == null) return '—';
    return '${dt.hour.toString().padLeft(2, '0')}:${dt.minute.toString().padLeft(2, '0')}';
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      appBar: AppBar(title: const Text('Riwayat Kehadiran')),
      body: RefreshIndicator(
        onRefresh: _load,
        child: _loading
            ? const Center(child: CircularProgressIndicator())
            : _error != null
                ? ListView(children: [Padding(padding: const EdgeInsets.all(24), child: Text(_error!))])
                : _items.isEmpty
                    ? ListView(
                        children: const [
                          Padding(
                            padding: EdgeInsets.all(24),
                            child: Text('Belum ada catatan kehadiran pada 30 hari terakhir.'),
                          ),
                        ],
                      )
                    : ListView.builder(
                        padding: const EdgeInsets.all(16),
                        itemCount: _items.length,
                        itemBuilder: (context, i) {
                          final r = _items[i];
                          final late = r['late_minutes'] as int? ?? 0;
                          final work = r['work_minutes'] as int? ?? 0;
                          return Card(
                            child: ListTile(
                              title: Text('${r['date']}'),
                              subtitle: Text(
                                'Masuk ${_time(r['check_in_at'])} · Pulang ${_time(r['check_out_at'])}\n'
                                '${late > 0 ? 'Terlambat $late menit · ' : ''}Durasi kerja ${work ~/ 60}j ${work % 60}m',
                              ),
                              isThreeLine: true,
                              leading: Icon(
                                r['check_in_at'] == null
                                    ? Icons.event_busy
                                    : (r['check_out_at'] == null ? Icons.login : Icons.check_circle_outline),
                              ),
                            ),
                          );
                        },
                      ),
      ),
    );
  }
}
