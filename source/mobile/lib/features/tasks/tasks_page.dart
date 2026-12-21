import 'package:flutter/material.dart';

import '../../core/network/api_client.dart';
import '../../core/session.dart';
import '../../core/ui/format.dart';
import '../../core/ui/widgets.dart';

/// Tugas saya (HR-TT-03): tugas yang ditugaskan HR/atasan, filter status, ubah status sendiri.
class TasksPage extends StatefulWidget {
  const TasksPage({super.key});

  @override
  State<TasksPage> createState() => _TasksPageState();
}

class _TasksPageState extends State<TasksPage> {
  final _api = ApiClient();
  List<Map<String, dynamic>> _items = const [];
  String _status = '';
  bool _loading = true;
  String? _busy;
  String? _error;

  static const statuses = {'todo': 'Belum mulai', 'in_progress': 'Dikerjakan', 'done': 'Selesai'};

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    try {
      final q = _status.isEmpty ? '' : '?status=$_status';
      final items = itemsOf(await _api.get('/api/mobile/v1/me/tasks$q'));
      if (!mounted) return;
      setState(() {
        _items = items;
        _error = null;
      });
    } on ApiException catch (e) {
      if (mounted) setState(() => _error = e.message);
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  Future<void> _changeStatus(Map<String, dynamic> task) async {
    final next = await showModalBottomSheet<String>(
      context: context,
      builder: (ctx) => SafeArea(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            ListTile(
              title: Text('${task['title']}', style: const TextStyle(fontWeight: FontWeight.w700)),
            ),
            for (final MapEntry(key: k, value: label) in statuses.entries)
              ListTile(
                leading: Icon(k == task['status'] ? Icons.radio_button_checked : Icons.radio_button_unchecked),
                title: Text(label),
                onTap: () => Navigator.pop(ctx, k),
              ),
          ],
        ),
      ),
    );
    if (next == null || next == task['status']) return;
    setState(() => _busy = '${task['id']}');
    try {
      await _api.request('PUT', '/api/mobile/v1/me/tasks/${task['id']}/status', body: {'status': next});
      await _load();
    } on ApiException catch (e) {
      if (mounted) ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(e.message)));
    } finally {
      if (mounted) setState(() => _busy = null);
    }
  }

  static StatusKind _kind(Object? s) => switch (s) {
    'done' => StatusKind.ok,
    'in_progress' => StatusKind.waiting,
    _ => StatusKind.warn,
  };

  String _sub(Map<String, dynamic> t) {
    final due = DateTime.tryParse('${t['due_date'] ?? ''}');
    final late = due != null && t['status'] != 'done' && due.isBefore(DateTime.now().subtract(const Duration(days: 1)));
    return [
      if ('${t['client_name'] ?? ''}'.isNotEmpty) t['client_name'],
      if (due != null) '${late ? 'Lewat tenggat' : 'Tenggat'} ${dateShortYear(due)}',
      if ('${t['description'] ?? ''}'.isNotEmpty) t['description'],
    ].join(' · ');
  }

  @override
  Widget build(BuildContext context) {
    return SubPage(
      title: 'Tugas saya',
      onRefresh: _load,
      children: [
        Segmented<String>(
          options: const [('', 'Semua'), ('todo', 'Baru'), ('in_progress', 'Proses'), ('done', 'Selesai')],
          value: _status,
          onChanged: (v) {
            setState(() {
              _status = v;
              _loading = true;
            });
            _load();
          },
        ),
        const SizedBox(height: 12),
        if (_error != null) Banner2(_error!),
        if (_loading)
          const Loading()
        else if (_items.isEmpty && _error == null)
          const EmptyNote('Tidak ada tugas.', icon: Icons.task_alt_rounded)
        else
          for (final t in _items) ...[
            RowCard(
              title: '${t['title']}',
              subtitle: _sub(t),
              trailing: _busy == '${t['id']}'
                  ? const SizedBox(width: 20, height: 20, child: CircularProgressIndicator(strokeWidth: 2))
                  : StatusPill(_kind(t['status']), statuses[t['status']] ?? '${t['status']}', compact: true),
              onTap: _busy != null ? null : () => _changeStatus(t),
            ),
            const SizedBox(height: 8),
          ],
        const SizedBox(height: 4),
        Text('Ketuk tugas untuk mengubah statusnya.', style: mutedXs(context)),
      ],
    );
  }
}
