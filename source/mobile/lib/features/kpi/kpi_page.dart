import 'package:flutter/material.dart';

import '../../core/network/api_client.dart';
import '../../core/session.dart';
import '../../core/ui/format.dart';
import '../../core/ui/theme.dart';
import '../../core/ui/widgets.dart';

/// KPI saya (baca saja): skor, rincian indikator terhadap target, catatan penilai, dan riwayat periode.
class KpiPage extends StatefulWidget {
  const KpiPage({super.key, this.api});

  final ApiClient? api;

  @override
  State<KpiPage> createState() => _KpiPageState();
}

class _KpiPageState extends State<KpiPage> {
  late final _api = widget.api ?? ApiClient();
  List<Map<String, dynamic>> _items = const [];
  String? _selected; // null = periode terbaru
  bool _loading = true;
  String? _error;

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    try {
      final items = itemsOf(await _api.get('/api/mobile/v1/me/kpi'));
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

  static StatusKind _kind(Object? grade) => switch (grade) {
    'A' || 'B' => StatusKind.ok,
    'C' => StatusKind.warn,
    _ => StatusKind.fail,
  };

  /// 90.48 → "90,48"; 90.0 → "90".
  static String _num(Object? v) {
    final n = (v as num?) ?? 0;
    if (n % 1 == 0) return thousands(n);
    final dec = n.toStringAsFixed(2).split('.');
    return '${thousands(n.truncate())},${dec[1].replaceFirst(RegExp(r'0$'), '')}';
  }

  static String _value(Object? v, Map<String, dynamic> it) {
    final unit = '${it['unit'] ?? ''}';
    return '${_num(v)}${unit == '%' ? '%' : (unit.isEmpty ? '' : ' $unit')}';
  }

  Widget _indicator(BuildContext context, Map<String, dynamic> it) {
    final note = '${it['note'] ?? ''}';
    return Padding(
      padding: const EdgeInsets.only(top: 14),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Expanded(child: Text('${it['indicator_name']}', style: titleSm)),
              const SizedBox(width: 8),
              Text(_num(it['score']), style: titleMd),
            ],
          ),
          const SizedBox(height: 6),
          ClipRRect(
            borderRadius: BorderRadius.circular(4),
            child: LinearProgressIndicator(
              value: (((it['score'] as num?) ?? 0) / 100).clamp(0, 1).toDouble(),
              minHeight: 6,
              semanticsLabel: '${it['indicator_name']}',
            ),
          ),
          const SizedBox(height: 4),
          Text(
            [
              if (it['target'] != null) ...[
                'Realisasi ${_value(it['actual'], it)}',
                'Target ${it['direction'] == 'lower' ? 'maks' : 'min'} ${_value(it['target'], it)}',
              ],
              'Bobot ${it['weight']}',
            ].join(' · '),
            style: mutedXs(context),
          ),
          if (note.isNotEmpty) ...[const SizedBox(height: 2), Text(note, style: mutedSm(context))],
        ],
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final cur = _items.isEmpty ? null : _items.firstWhere((e) => e['id'] == _selected, orElse: () => _items.first);
    final note = '${cur?['note'] ?? ''}';
    return SubPage(
      title: 'KPI saya',
      onRefresh: _load,
      children: [
        if (_error != null) Banner2(_error!),
        if (_loading)
          const Loading()
        else if (cur == null) ...[
          if (_error == null) const EmptyNote('Belum ada penilaian KPI untuk Anda.', icon: Icons.insights_rounded),
        ] else ...[
          AppCard(
            child: Row(
              children: [
                RingProgress(
                  key: ValueKey(cur['id']),
                  value: (cur['total_score'] as num) / 100,
                  label: _num(cur['total_score']),
                  size: 84,
                ),
                const SizedBox(width: 16),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(periodLabel(cur['period']), style: titleMd),
                      const SizedBox(height: 6),
                      StatusPill(_kind(cur['grade']), 'Grade ${cur['grade']}'),
                    ],
                  ),
                ),
              ],
            ),
          ),
          const SectionLabel('Rincian indikator'),
          AppCard(
            padding: const EdgeInsets.fromLTRB(16, 2, 16, 16),
            child: Column(
              children: [for (final it in (cur['items'] as List? ?? const []).map(asMap)) _indicator(context, it)],
            ),
          ),
          if (note.isNotEmpty) ...[
            const SectionLabel('Catatan dan rencana perbaikan'),
            AppCard(
              child: SizedBox(
                width: double.infinity,
                child: Text(note, style: const TextStyle(fontSize: 13)),
              ),
            ),
          ],
          if (_items.length > 1) ...[
            const SectionLabel('Riwayat penilaian'),
            for (final e in _items) ...[
              RowCard(
                title: periodLabel(e['period']),
                subtitle: 'Skor ${_num(e['total_score'])}',
                trailing: StatusPill(_kind(e['grade']), 'Grade ${e['grade']}', compact: true),
                borderColor: e['id'] == cur['id'] ? context.tk.ember : null,
                onTap: () => setState(() => _selected = '${e['id']}'),
              ),
              const SizedBox(height: 8),
            ],
          ],
        ],
      ],
    );
  }
}
