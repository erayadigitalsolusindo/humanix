import 'package:flutter/material.dart';

import '../../core/network/api_client.dart';
import '../../core/ui/format.dart';
import '../../core/ui/theme.dart';
import '../../core/ui/widgets.dart';
import '../requests/request_detail_page.dart';
import '../requests/requests_repository.dart';

/// Kotak persetujuan (mode atasan): tahap yang menunggu keputusan akun ini.
class ApprovalsPage extends StatefulWidget {
  const ApprovalsPage({super.key, this.asTab = false});

  /// Tab mode atasan di kerangka utama.
  final bool asTab;

  @override
  State<ApprovalsPage> createState() => _ApprovalsPageState();
}

class _ApprovalsPageState extends State<ApprovalsPage> {
  final _repo = RequestsRepository();
  List<Map<String, dynamic>> _items = const [];
  String _filter = '';
  bool _loading = true;
  String? _error;
  final _busy = <String>{};

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    try {
      final items = await _repo.inbox();
      if (mounted) setState(() => _items = items);
    } on ApiException catch (e) {
      if (mounted) setState(() => _error = e.message);
    } catch (_) {
      if (mounted) setState(() => _error = 'Gagal memuat kotak persetujuan.');
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  Future<void> _decide(Map<String, dynamic> it, bool approve) async {
    final note = await askNote(context, approve);
    if (note == null) return;
    final id = '${it['request_id']}';
    setState(() {
      _busy.add(id);
      _error = null;
    });
    try {
      await _repo.decide('${it['request_type']}', id, approve, note: note);
      if (!mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text(
            approve ? 'Pengajuan ${it['employee_name']} disetujui.' : 'Pengajuan ${it['employee_name']} ditolak.',
          ),
        ),
      );
      setState(() => _items = _items.where((e) => e['request_id'] != it['request_id']).toList());
    } on ApiException catch (e) {
      if (mounted) setState(() => _error = e.message);
    } finally {
      if (mounted) setState(() => _busy.remove(id));
    }
  }

  @override
  Widget build(BuildContext context) {
    final t = context.tk;
    final shown = _filter.isEmpty ? _items : _items.where((i) => i['request_type'] == _filter).toList();
    return SubPage(
      tab: widget.asTab,
      title: 'Persetujuan',
      kicker: 'MODE ATASAN',
      titleSuffix: Text(
        '${_items.length}',
        style: TextStyle(
          fontSize: 22,
          fontWeight: FontWeight.w800,
          color: t.isLight ? t.cream : t.ember,
          fontFeatures: tabular,
        ),
      ),
      onRefresh: _load,
      children: [
        // Tujuh pilihan tidak muat di layar ponsel: bisa digeser.
        SingleChildScrollView(
          scrollDirection: Axis.horizontal,
          child: SizedBox(
            width: 460,
            child: Segmented<String>(
              options: const [
                ('', 'Semua'),
                (ReqType.leave, 'Cuti'),
                (ReqType.overtime, 'Lembur'),
                (ReqType.reimbursement, 'Biaya'),
                (ReqType.correction, 'Koreksi'),
                (ReqType.cashAdvance, 'Kasbon'),
                (ReqType.remoteWork, 'WFH'),
              ],
              value: _filter,
              onChanged: (v) => setState(() => _filter = v),
            ),
          ),
        ),
        const SizedBox(height: 12),
        if (_error != null) Banner2(_error!),
        if (_loading)
          const Loading()
        else if (shown.isEmpty)
          const EmptyNote('Tidak ada pengajuan yang menunggu Anda.', icon: Icons.task_alt_rounded)
        else
          for (final (i, it) in shown.indexed) ...[
            if (i > 0) const SizedBox(height: 8),
            FadeIn(index: i, child: _card(context, it)),
          ],
      ],
    );
  }

  Widget _card(BuildContext context, Map<String, dynamic> it) {
    final t = context.tk;
    final type = '${it['request_type']}';
    final busy = _busy.contains('${it['request_id']}');
    final created = parseLocal(it['created_at']);
    return AppCard(
      padding: EdgeInsets.zero,
      onTap: () async {
        final changed = await Navigator.of(context).push<bool>(
          MaterialPageRoute(
            builder: (_) => RequestDetailPage(type: type, item: it),
          ),
        );
        if (changed == true) _load();
      },
      child: Column(
        children: [
          Padding(
            padding: const EdgeInsets.all(16),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Row(
                  children: [
                    WhoAvatar(initials('${it['employee_name']}')),
                    const SizedBox(width: 12),
                    Expanded(
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text('${it['employee_name']}', style: titleMd),
                          Text(created == null ? '' : '${dateShort(created)} ${hm(created)}', style: mutedXs(context)),
                        ],
                      ),
                    ),
                    NeutralPill(ReqType.label(type)),
                  ],
                ),
                const SizedBox(height: 10),
                Text(
                  '${it['summary']}',
                  style: const TextStyle(fontSize: 13),
                  maxLines: 3,
                  overflow: TextOverflow.ellipsis,
                ),
                const SizedBox(height: 10),
                Row(
                  children: [
                    Expanded(
                      child: StepsBar(
                        total: (it['total_steps'] as num? ?? 1).toInt(),
                        done: (it['step_no'] as num? ?? 1).toInt() - 1,
                      ),
                    ),
                    const SizedBox(width: 10),
                    Text(
                      'Tahap ${it['step_no']}/${it['total_steps']}',
                      style: mutedXs(context).copyWith(fontFeatures: tabular),
                    ),
                  ],
                ),
              ],
            ),
          ),
          Container(
            decoration: BoxDecoration(
              border: Border(top: BorderSide(color: t.line)),
            ),
            child: busy
                ? const Padding(
                    padding: EdgeInsets.all(13),
                    child: Center(
                      child: SizedBox(width: 18, height: 18, child: CircularProgressIndicator(strokeWidth: 2)),
                    ),
                  )
                : Row(
                    children: [
                      Expanded(child: _act(context, 'Tolak', Icons.close_rounded, t.fail, () => _decide(it, false))),
                      Container(width: 1, height: 46, color: t.line),
                      Expanded(child: _act(context, 'Setujui', Icons.check_rounded, t.ok, () => _decide(it, true))),
                    ],
                  ),
          ),
        ],
      ),
    );
  }

  Widget _act(BuildContext context, String label, IconData icon, Color color, VoidCallback onTap) {
    return Semantics(
      button: true,
      label: label,
      excludeSemantics: true,
      child: Pressable(
        onTap: onTap,
        child: SizedBox(
          height: 46,
          child: Row(
            mainAxisAlignment: MainAxisAlignment.center,
            children: [
              Icon(icon, size: 20, color: color),
              const SizedBox(width: 6),
              Text(
                label,
                style: TextStyle(color: color, fontWeight: FontWeight.w700, fontSize: 14),
              ),
            ],
          ),
        ),
      ),
    );
  }
}
