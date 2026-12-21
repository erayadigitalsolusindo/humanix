import 'package:flutter/material.dart';

import '../../core/network/api_client.dart';
import '../../core/session.dart';
import '../../core/ui/format.dart';
import '../../core/ui/theme.dart';
import '../../core/ui/widgets.dart';

/// Pusat notifikasi in-app: persetujuan menunggu & keputusan pengajuan sendiri.
class NotificationsPage extends StatefulWidget {
  const NotificationsPage({super.key});

  @override
  State<NotificationsPage> createState() => _NotificationsPageState();
}

class _NotificationsPageState extends State<NotificationsPage> {
  final _api = ApiClient();
  List<Map<String, dynamic>> _items = const [];
  int _unread = 0;
  bool _loading = true;
  bool _busy = false;
  String? _error;

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    try {
      final res = asMap(await _api.get('/api/mobile/v1/me/notifications'));
      final items = itemsOf(res);
      if (!mounted) return;
      setState(() {
        _items = items;
        _unread = (res['unread'] as num? ?? 0).toInt();
        _error = null;
      });
    } on ApiException catch (e) {
      if (mounted) setState(() => _error = e.message);
    } catch (_) {
      if (mounted) setState(() => _error = 'Gagal memuat notifikasi.');
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  Future<void> _open(Map<String, dynamic> n) async {
    if (_busy) return;
    if (n['read_at'] != null) return;
    setState(() => _busy = true);
    try {
      await _api.post('/api/mobile/v1/me/notifications/${n['id']}/read');
      if (!mounted) return;
      setState(() {
        n['read_at'] = DateTime.now().toIso8601String();
        _unread = (_unread - 1).clamp(0, 1 << 30);
      });
    } on ApiException catch (e) {
      if (mounted) setState(() => _error = e.message);
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Future<void> _readAll() async {
    if (_busy || _unread == 0) return;
    setState(() => _busy = true);
    try {
      await _api.post('/api/mobile/v1/me/notifications/read-all');
      await _load();
    } on ApiException catch (e) {
      if (mounted) setState(() => _error = e.message);
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final t = context.tk;
    return SubPage(
      title: 'Notifikasi',
      titleSuffix: _unread > 0
          ? Text(
              '$_unread',
              style: TextStyle(
                fontSize: 22,
                fontWeight: FontWeight.w800,
                color: t.isLight ? t.cream : t.ember,
                fontFeatures: tabular,
              ),
            )
          : null,
      trailing: TextButton(
        onPressed: _unread == 0 || _busy ? null : _readAll,
        child: const Text('Tandai semua'),
      ),
      onRefresh: _load,
      children: [
        if (_error != null) Banner2(_error!, kind: StatusKind.fail),
        if (_loading)
          const Loading()
        else if (_items.isEmpty)
          const EmptyNote('Belum ada notifikasi.', icon: Icons.notifications_none_rounded)
        else
          for (final (i, n) in _items.indexed) ...[
            if (i > 0) const SizedBox(height: 8),
            FadeIn(
              index: i,
              child: RowCard(
                title: '${n['title']}',
                subtitle: [
                  if ('${n['body'] ?? ''}'.trim().isNotEmpty) '${n['body']}',
                  _when(n['created_at']),
                ].join('\n'),
                trailing: Icon(
                  n['read_at'] == null ? Icons.circle : Icons.circle_outlined,
                  size: 12,
                  color: n['read_at'] == null ? t.ember : t.muted,
                ),
                padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 11),
                onTap: () => _open(n),
              ),
            ),
          ],
      ],
    );
  }

  String _when(dynamic raw) {
    final d = parseLocal(raw);
    if (d == null) return '';
    return '${dateShort(d)} ${hm(d)}';
  }
}
