import 'package:flutter/material.dart';

import '../../core/network/api_client.dart';
import '../../core/session.dart';
import '../../core/ui/format.dart';
import '../../core/ui/theme.dart';
import '../../core/ui/widgets.dart';
import '../requests/request_detail_page.dart';
import '../requests/requests_repository.dart';
import 'leave_repository.dart';

class LeavePage extends StatefulWidget {
  const LeavePage({super.key, this.preferSick = false});

  /// Dibuka dari tile "Izin / Sakit": pilih jenis izin/sakit bila ada.
  final bool preferSick;

  @override
  State<LeavePage> createState() => _LeavePageState();
}

class _LeavePageState extends State<LeavePage> {
  final _repo = LeaveRepository();
  final _reason = TextEditingController();

  List<Map<String, dynamic>> _types = const [];
  List<Map<String, dynamic>> _balances = const [];
  List<Map<String, dynamic>> _requests = const [];
  String? _typeId;
  DateTime _start = DateTime.now();
  DateTime _end = DateTime.now();
  bool _loading = true;
  bool _busy = false;
  String? _error;

  @override
  void initState() {
    super.initState();
    _load();
  }

  @override
  void dispose() {
    _reason.dispose();
    super.dispose();
  }

  Future<void> _load() async {
    setState(() => _error = null);
    try {
      final results = await Future.wait([_repo.types(), _repo.balances(), _repo.requests()]);
      final emp = await Session.resolveEmployeeId();
      if (!mounted) return;
      setState(() {
        _types = results[0];
        _balances = results[1];
        _requests = results[2].where((r) => emp == null || r['employee_id'] == emp).toList();
        if (_typeId == null && _types.isNotEmpty) {
          final sick = _types.where((t) => RegExp('sakit|izin', caseSensitive: false).hasMatch('${t['name']}'));
          _typeId = (widget.preferSick && sick.isNotEmpty ? sick.first : _types.first)['id'] as String?;
        }
      });
    } on ApiException catch (e) {
      if (mounted) setState(() => _error = e.message);
    } catch (_) {
      if (mounted) setState(() => _error = 'Gagal memuat data cuti.');
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  Future<void> _pickDate(bool isStart) async {
    final picked = await showDatePicker(
      context: context,
      initialDate: isStart ? _start : _end,
      firstDate: DateTime.now().subtract(const Duration(days: 30)),
      lastDate: DateTime.now().add(const Duration(days: 365)),
    );
    if (picked != null) {
      setState(() {
        if (isStart) {
          _start = picked;
          if (_end.isBefore(_start)) _end = _start;
        } else {
          _end = picked.isBefore(_start) ? _start : picked;
        }
      });
    }
  }

  Future<void> _pickType() async {
    final id = await showModalBottomSheet<String>(
      context: context,
      builder: (ctx) => SafeArea(
        child: ListView(
          shrinkWrap: true,
          padding: const EdgeInsets.all(18),
          children: [
            const Text('Jenis cuti / izin', style: TextStyle(fontWeight: FontWeight.w800, fontSize: 17)),
            const SizedBox(height: 12),
            for (final t in _types) ...[
              RowCard(
                title: '${t['name']}',
                subtitle: (t['annual_quota_days'] as num? ?? 0) > 0
                    ? 'Kuota ${t['annual_quota_days']} hari/tahun'
                    : 'Tanpa kuota',
                trailing: t['id'] == _typeId ? Icon(Icons.check_rounded, color: ctx.tk.cream) : null,
                onTap: () => Navigator.pop(ctx, t['id'] as String),
              ),
              const SizedBox(height: 8),
            ],
          ],
        ),
      ),
    );
    if (id != null) setState(() => _typeId = id);
  }

  Future<void> _submit() async {
    if (_typeId == null) {
      setState(() => _error = 'Pilih jenis cuti.');
      return;
    }
    if (_reason.text.trim().isEmpty) {
      setState(() => _error = 'Alasan wajib diisi.');
      return;
    }
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      await _repo.create(
        leaveTypeId: _typeId!,
        startDate: ymd(_start),
        endDate: ymd(_end),
        reason: _reason.text.trim(),
      );
      _reason.clear();
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(const SnackBar(content: Text('Pengajuan cuti terkirim.')));
      }
      await _load();
    } on ApiException catch (e) {
      if (mounted) setState(() => _error = e.message);
    } catch (_) {
      if (mounted) setState(() => _error = 'Gagal mengirim pengajuan cuti.');
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final type = _types.where((t) => t['id'] == _typeId);
    final days = _end.difference(_start).inDays + 1;
    return SubPage(
      title: 'Cuti & Izin',
      onRefresh: _load,
      footer: PrimaryButton(
        'Kirim pengajuan',
        icon: Icons.arrow_forward_rounded,
        busy: _busy,
        onPressed: _loading ? null : _submit,
      ),
      children: [
        if (_loading) const Loading(),
        if (_balances.isNotEmpty)
          SizedBox(
            height: 92,
            child: ListView.separated(
              scrollDirection: Axis.horizontal,
              itemCount: _balances.length,
              separatorBuilder: (_, _) => const SizedBox(width: 8),
              itemBuilder: (context, i) {
                final b = _balances[i];
                final quota = (b['entitlement_days'] as num? ?? 0) > 0;
                return FadeIn(
                  index: i,
                  child: SizedBox(
                    width: 150,
                    child: AppCard(
                      padding: const EdgeInsets.all(14),
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text('${b['name']}', maxLines: 1, overflow: TextOverflow.ellipsis, style: mutedXs(context)),
                          const Spacer(),
                          Text.rich(
                            TextSpan(
                              children: [
                                TextSpan(
                                  text: quota ? '${b['remaining_days']}' : '∞',
                                  style: const TextStyle(fontSize: 22, fontWeight: FontWeight.w700),
                                ),
                                TextSpan(
                                  text: quota ? ' / ${b['entitlement_days']} hari' : ' tanpa kuota',
                                  style: mutedXs(context),
                                ),
                              ],
                            ),
                            style: const TextStyle(fontFeatures: tabular),
                          ),
                        ],
                      ),
                    ),
                  ),
                );
              },
            ),
          ),
        const SectionLabel('Ajukan cuti / izin'),
        if (_error != null) Banner2(_error!),
        FieldBox(
          label: 'Jenis',
          value: type.isEmpty ? 'Pilih jenis' : '${type.first['name']}',
          onTap: _types.isEmpty ? null : _pickType,
          trailing: Icon(Icons.expand_more_rounded, color: context.tk.muted),
        ),
        const SizedBox(height: 8),
        Row(
          children: [
            Expanded(
              child: FieldBox(label: 'Mulai', value: dateShort(_start), onTap: () => _pickDate(true)),
            ),
            const SizedBox(width: 8),
            Expanded(
              child: FieldBox(label: 'Selesai', value: dateShort(_end), onTap: () => _pickDate(false)),
            ),
            const SizedBox(width: 8),
            SizedBox(
              width: 74,
              child: FieldBox(label: 'Durasi', value: '$days hari', mono: true),
            ),
          ],
        ),
        const SizedBox(height: 8),
        TextField(
          controller: _reason,
          maxLines: 2,
          decoration: const InputDecoration(labelText: 'Alasan'),
        ),
        const SectionLabel('Riwayat pengajuan'),
        if (!_loading && _requests.isEmpty) const EmptyNote('Belum ada pengajuan.'),
        for (final (i, r) in _requests.indexed) ...[
          if (i > 0) const SizedBox(height: 8),
          FadeIn(
            index: i,
            child: RowCard(
              leading: const IconTile(Icons.flight_takeoff_rounded),
              title: '${r['leave_type_name']} · ${r['days']} hari',
              subtitle: '${ymdShort(r['start_date'])} – ${ymdShort(r['end_date'])} · ${r['reason']}',
              trailing: StatusPill.api(r['status']),
              onTap: () => Navigator.of(context).push(
                MaterialPageRoute(
                  builder: (_) => RequestDetailPage(type: ReqType.leave, item: r),
                ),
              ),
            ),
          ),
        ],
      ],
    );
  }
}
