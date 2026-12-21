import 'dart:convert';

import 'package:flutter/material.dart';

import '../../core/network/api_client.dart';
import '../../core/ui/format.dart';
import '../../core/ui/theme.dart';
import '../../core/ui/widgets.dart';
import 'requests_page.dart';
import 'requests_repository.dart';

/// Detail pengajuan + linimasa tahap approval (`/api/v1/approvals/{type}/{id}`).
/// Bila [item] berasal dari kotak persetujuan (punya `request_id`), tampil tombol Tolak/Setujui;
/// pengajuan milik sendiri yang masih pending bisa dibatalkan.
class RequestDetailPage extends StatefulWidget {
  const RequestDetailPage({super.key, required this.type, required this.item});

  final String type;
  final Map<String, dynamic> item;

  @override
  State<RequestDetailPage> createState() => _RequestDetailPageState();
}

class _RequestDetailPageState extends State<RequestDetailPage> {
  final _repo = RequestsRepository();
  List<Map<String, dynamic>> _steps = const [];
  bool _loading = true;
  bool _busy = false;
  String? _error;
  List<String> _attachments = const []; // data URL bukti koreksi milik sendiri / foto nota reimbursement

  bool get _fromInbox => widget.item['request_id'] != null;
  String get _id => '${widget.item['request_id'] ?? widget.item['id']}';

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    try {
      final s = await _repo.steps(widget.type, _id);
      if (mounted) setState(() => _steps = s);
      if (!_fromInbox && widget.type == ReqType.correction && widget.item['has_attachment'] == true) {
        final c = await _repo.myCorrection(_id);
        final a = c['attachment'] as String?;
        if (mounted && a != null) setState(() => _attachments = [a]);
      }
      if (widget.type == ReqType.reimbursement && (_fromInbox || (widget.item['attachment_count'] as num? ?? 0) > 0)) {
        final notes = await _repo.reimbursementNotes(_id);
        if (mounted) setState(() => _attachments = notes);
      }
    } on ApiException catch (e) {
      if (mounted) setState(() => _error = e.message);
    } catch (_) {
      if (mounted) setState(() => _error = 'Gagal memuat tahap persetujuan.');
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  Future<void> _decide(bool approve) async {
    final note = await askNote(context, approve);
    if (note == null) return;
    setState(() => _busy = true);
    try {
      await _repo.decide(widget.type, _id, approve, note: note);
      if (mounted) Navigator.of(context).pop(true);
    } on ApiException catch (e) {
      if (mounted) setState(() => _error = e.message);
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Future<void> _cancel() async {
    final ok = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: const Text('Batalkan pengajuan?'),
        content: const Text(
          'Pengajuan ditarik dan tahap persetujuan yang belum diputus ikut dibatalkan. Tindakan ini tidak bisa diurungkan.',
        ),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx, false), child: const Text('Kembali')),
          TextButton(
            onPressed: () => Navigator.pop(ctx, true),
            child: Text(
              'Batalkan pengajuan',
              style: TextStyle(color: ctx.tk.fail, fontWeight: FontWeight.w700),
            ),
          ),
        ],
      ),
    );
    if (ok != true) return;
    setState(() => _busy = true);
    try {
      await _repo.cancel(widget.type, _id);
      if (!mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(const SnackBar(content: Text('Pengajuan dibatalkan.')));
      Navigator.of(context).pop(true);
    } on ApiException catch (e) {
      if (mounted) setState(() => _error = e.message);
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final it = widget.item;
    final current = _steps.indexWhere((s) => s['status'] == 'pending');
    final (icon, title, sub) = _fromInbox
        ? (Icons.person_outline_rounded, '${it['employee_name']}', '${it['summary']}')
        : describe({...it, '_type': widget.type});
    final reason = '${it['reason'] ?? it['note'] ?? ''}';

    return SubPage(
      title: 'Detail Pengajuan',
      onRefresh: _load,
      footer: _fromInbox
          ? Row(
              children: [
                Expanded(
                  child: PrimaryButton(
                    'Tolak',
                    ghost: true,
                    color: context.tk.fail,
                    icon: Icons.close_rounded,
                    busy: _busy,
                    onPressed: () => _decide(false),
                  ),
                ),
                const SizedBox(width: 10),
                Expanded(
                  child: PrimaryButton(
                    'Setujui',
                    icon: Icons.check_rounded,
                    busy: _busy,
                    onPressed: () => _decide(true),
                  ),
                ),
              ],
            )
          : it['status'] == 'pending'
          ? PrimaryButton(
              'Batalkan pengajuan',
              ghost: true,
              color: context.tk.fail,
              icon: Icons.block_rounded,
              busy: _busy,
              onPressed: _cancel,
            )
          : null,
      children: [
        if (_error != null) Banner2(_error!),
        AppCard(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Row(
                children: [
                  IconTile(icon),
                  const SizedBox(width: 12),
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(title, style: const TextStyle(fontWeight: FontWeight.w800, fontSize: 15)),
                        const SizedBox(height: 2),
                        Text(sub, style: mutedXs(context)),
                      ],
                    ),
                  ),
                  const SizedBox(width: 8),
                  _fromInbox ? NeutralPill(ReqType.label(widget.type)) : StatusPill.api(it['status']),
                ],
              ),
              KvRow([
                if (it['created_at'] != null) ('Diajukan', _stamp(it['created_at'])),
                if (it['amount'] is num && (it['amount'] as num) > 0) ('Nominal', rp(it['amount'] as num)),
                if (_steps.isNotEmpty) ('Tahap', '${current < 0 ? _steps.length : current + 1}/${_steps.length}'),
              ]),
              if (reason.isNotEmpty) ...[const SizedBox(height: 12), _Quote(reason)],
              if (_attachments.isNotEmpty) ...[
                const SizedBox(height: 12),
                Text(
                  widget.type == ReqType.reimbursement ? 'FOTO NOTA (${_attachments.length})' : 'BUKTI LAMPIRAN',
                  style: mutedXs(context).copyWith(fontWeight: FontWeight.w700),
                ),
                const SizedBox(height: 6),
                SizedBox(
                  height: 180,
                  child: ListView.separated(
                    scrollDirection: Axis.horizontal,
                    itemCount: _attachments.length,
                    separatorBuilder: (_, _) => const SizedBox(width: 8),
                    itemBuilder: (context, i) {
                      final bytes = base64Decode(_attachments[i].split(',').last);
                      return GestureDetector(
                        onTap: () => showDialog<void>(
                          context: context,
                          builder: (ctx) => Dialog.fullscreen(
                            backgroundColor: Colors.black,
                            child: Stack(
                              children: [
                                Positioned.fill(
                                  child: InteractiveViewer(maxScale: 5, child: Center(child: Image.memory(bytes))),
                                ),
                                SafeArea(
                                  child: IconButton(
                                    tooltip: 'Tutup',
                                    onPressed: () => Navigator.pop(ctx),
                                    icon: const Icon(Icons.close_rounded, color: Colors.white),
                                  ),
                                ),
                              ],
                            ),
                          ),
                        ),
                        child: ClipRRect(
                          borderRadius: BorderRadius.circular(12),
                          child: Image.memory(
                            bytes,
                            height: 180,
                            width: _attachments.length == 1 ? MediaQuery.sizeOf(context).width - 72 : 140,
                            fit: BoxFit.cover,
                          ),
                        ),
                      );
                    },
                  ),
                ),
              ],
            ],
          ),
        ),
        SectionLabel(
          'Tahap persetujuan',
          trailing: _steps.isEmpty
              ? null
              : NeutralPill('Tahap ${current < 0 ? _steps.length : current + 1}/${_steps.length}'),
        ),
        if (_loading)
          const Loading()
        else if (_steps.isEmpty)
          const EmptyNote('Belum ada tahap tercatat untuk pengajuan ini.', icon: Icons.account_tree_outlined)
        else
          AppCard(
            padding: const EdgeInsets.all(14),
            child: Column(
              children: [
                _TimelineStep(
                  icon: Icons.check_circle_outline_rounded,
                  tone: StatusKind.ok,
                  title: 'Diajukan',
                  trailing: Text(_stamp(it['created_at']), style: mutedXs(context).copyWith(fontFeatures: tabular)),
                  lines: [if (it['employee_name'] != null) '${it['employee_name']}'],
                  last: false,
                ),
                for (final (i, s) in _steps.indexed)
                  FadeIn(index: i, child: _step(context, s, i == current, i == _steps.length - 1)),
              ],
            ),
          ),
      ],
    );
  }

  Widget _step(BuildContext context, Map<String, dynamic> s, bool isCurrent, bool last) {
    final status = '${s['status']}';
    final who = '${s['approver_name'] ?? ''}'.isNotEmpty
        ? '${s['approver_name']}'
        : s['approver_kind'] == 'supervisor'
        ? 'Atasan langsung'
        : s['approver_kind'] == 'permission'
        ? 'HR / pemegang izin approve'
        : roleLabels['${s['approver_role']}'] ?? '${s['approver_role'] ?? ''}';
    final label = 'Tahap ${s['step_no']}';
    switch (status) {
      case 'approved':
      case 'rejected':
        final ok = status == 'approved';
        return _TimelineStep(
          icon: StatusPill.iconFor(ok ? StatusKind.ok : StatusKind.fail),
          tone: ok ? StatusKind.ok : StatusKind.fail,
          title: '$label · $who',
          trailing: StatusPill(ok ? StatusKind.ok : StatusKind.fail, ok ? 'Disetujui' : 'Ditolak'),
          lines: ['${s['decided_by_name'] ?? ''}${s['decided_at'] != null ? ' · ${_stamp(s['decided_at'])}' : ''}'],
          quote: '${s['note'] ?? ''}',
          last: last,
        );
      case 'cancelled':
        return _TimelineStep(
          icon: Icons.remove_circle_outline_rounded,
          title: '$label · $who',
          trailing: const NeutralPill('Dibatalkan'),
          lines: const [],
          last: last,
          dim: true,
        );
      default:
        return _TimelineStep(
          icon: isCurrent ? Icons.schedule_rounded : Icons.person_outline_rounded,
          tone: isCurrent ? StatusKind.waiting : null,
          title: '$label · $who',
          trailing: isCurrent
              ? const StatusPill(StatusKind.waiting, 'Menunggu')
              : Text('Belum giliran', style: mutedXs(context)),
          lines: const [],
          last: last,
          dim: !isCurrent,
        );
    }
  }

  String _stamp(Object? iso) {
    final d = parseLocal(iso);
    return d == null ? '-' : '${dateShort(d)} ${hm(d)}';
  }
}

class _TimelineStep extends StatelessWidget {
  const _TimelineStep({
    required this.icon,
    required this.title,
    required this.trailing,
    required this.lines,
    required this.last,
    this.tone,
    this.quote = '',
    this.dim = false,
  });

  final IconData icon;
  final StatusKind? tone;
  final String title;
  final Widget trailing;
  final List<String> lines;
  final String quote;
  final bool last;
  final bool dim;

  @override
  Widget build(BuildContext context) {
    final t = context.tk;
    final (bg, fg) = switch (tone) {
      StatusKind.ok => (t.okSoft, t.ok),
      StatusKind.waiting => (t.infoSoft, t.info),
      StatusKind.fail => (t.failSoft, t.fail),
      _ => (t.neutralBg, t.cream),
    };
    return IntrinsicHeight(
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Column(
            children: [
              Container(
                width: 32,
                height: 32,
                decoration: BoxDecoration(color: bg, shape: BoxShape.circle),
                child: Icon(icon, size: 16, color: fg),
              ),
              if (!last)
                Expanded(
                  child: Container(width: 2, margin: const EdgeInsets.symmetric(vertical: 2), color: t.line),
                ),
            ],
          ),
          const SizedBox(width: 12),
          Expanded(
            child: Padding(
              padding: EdgeInsets.only(bottom: last ? 0 : 16, top: 6),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Row(
                    children: [
                      Expanded(
                        child: Text(
                          title,
                          style: TextStyle(fontWeight: FontWeight.w700, fontSize: 12, color: dim ? t.muted : null),
                        ),
                      ),
                      trailing,
                    ],
                  ),
                  for (final l in lines.where((l) => l.trim().isNotEmpty)) Text(l, style: mutedXs(context)),
                  if (quote.isNotEmpty) ...[const SizedBox(height: 6), _Quote('“$quote”')],
                ],
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _Quote extends StatelessWidget {
  const _Quote(this.text);

  final String text;

  @override
  Widget build(BuildContext context) {
    final t = context.tk;
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 8),
      decoration: BoxDecoration(color: t.soft(t.cream, .05), borderRadius: BorderRadius.circular(10)),
      child: Text(text, style: const TextStyle(fontSize: 12)),
    );
  }
}

/// Tanya catatan sebelum memutus; null = batal. Penolakan wajib beralasan.
Future<String?> askNote(BuildContext context, bool approve) {
  final ctl = TextEditingController();
  return showModalBottomSheet<String>(
    context: context,
    isScrollControlled: true,
    builder: (ctx) => Padding(
      padding: EdgeInsets.fromLTRB(18, 10, 18, MediaQuery.viewInsetsOf(ctx).bottom + 18),
      child: StatefulBuilder(
        builder: (ctx, setS) {
          return Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Center(
                child: Container(
                  width: 40,
                  height: 4,
                  margin: const EdgeInsets.only(bottom: 14),
                  decoration: BoxDecoration(color: ctx.tk.line, borderRadius: BorderRadius.circular(4)),
                ),
              ),
              Text(
                approve ? 'Setujui pengajuan' : 'Tolak pengajuan',
                style: const TextStyle(fontWeight: FontWeight.w800, fontSize: 17),
              ),
              const SizedBox(height: 12),
              TextField(
                controller: ctl,
                autofocus: true,
                maxLines: 2,
                onChanged: (_) => setS(() {}),
                decoration: InputDecoration(labelText: approve ? 'Catatan (opsional)' : 'Alasan penolakan'),
              ),
              const SizedBox(height: 14),
              approve
                  ? PrimaryButton(
                      'Setujui',
                      icon: Icons.check_rounded,
                      onPressed: () => Navigator.pop(ctx, ctl.text.trim()),
                    )
                  : PrimaryButton(
                      'Tolak',
                      ghost: true,
                      color: ctx.tk.fail,
                      icon: Icons.close_rounded,
                      onPressed: ctl.text.trim().isEmpty ? null : () => Navigator.pop(ctx, ctl.text.trim()),
                    ),
            ],
          );
        },
      ),
    ),
  );
}
