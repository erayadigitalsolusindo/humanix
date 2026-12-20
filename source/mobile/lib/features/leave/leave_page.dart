import 'package:flutter/material.dart';

import '../../core/network/api_client.dart';
import 'leave_repository.dart';

class LeavePage extends StatefulWidget {
  const LeavePage({super.key});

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
  String? _message;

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
    setState(() {
      _loading = true;
      _error = null;
    });
    try {
      final results = await Future.wait([_repo.types(), _repo.balances(), _repo.requests()]);
      if (!mounted) return;
      setState(() {
        _types = results[0];
        _balances = results[1];
        _requests = results[2];
        if (_typeId == null && _types.isNotEmpty) {
          _typeId = _types.first['id'] as String?;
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

  String _fmt(DateTime d) =>
      '${d.year.toString().padLeft(4, '0')}-${d.month.toString().padLeft(2, '0')}-${d.day.toString().padLeft(2, '0')}';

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
          _end = picked;
        }
      });
    }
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
      _message = null;
    });
    try {
      await _repo.create(
        leaveTypeId: _typeId!,
        startDate: _fmt(_start),
        endDate: _fmt(_end),
        reason: _reason.text.trim(),
      );
      _reason.clear();
      if (mounted) setState(() => _message = 'Pengajuan cuti terkirim.');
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
    final theme = Theme.of(context);
    return Scaffold(
      appBar: AppBar(title: const Text('Cuti & Izin')),
      body: RefreshIndicator(
        onRefresh: _load,
        child: _loading
            ? const Center(child: CircularProgressIndicator())
            : ListView(
                padding: const EdgeInsets.all(16),
                children: [
                  if (_error != null)
                    Padding(
                      padding: const EdgeInsets.only(bottom: 12),
                      child: Text(_error!, style: const TextStyle(color: Color(0xFFEB5757))),
                    ),
                  if (_message != null)
                    Padding(
                      padding: const EdgeInsets.only(bottom: 12),
                      child: Text(_message!, style: const TextStyle(color: Color(0xFF27AE60))),
                    ),
                  Text('Saldo cuti tahun ini', style: theme.textTheme.titleSmall?.copyWith(fontWeight: FontWeight.w700)),
                  const SizedBox(height: 8),
                  ..._balances.map(
                    (b) => Card(
                      child: ListTile(
                        title: Text('${b['name']}'),
                        subtitle: Text(
                          (b['entitlement_days'] as num? ?? 0) > 0
                              ? 'Sisa ${b['remaining_days']} dari ${b['entitlement_days']} hari'
                              : 'Tanpa kuota tahunan',
                        ),
                        trailing: (b['entitlement_days'] as num? ?? 0) > 0
                            ? Text('${b['remaining_days']}', style: theme.textTheme.titleLarge)
                            : null,
                      ),
                    ),
                  ),
                  const SizedBox(height: 16),
                  Text('Ajukan cuti / izin', style: theme.textTheme.titleSmall?.copyWith(fontWeight: FontWeight.w700)),
                  const SizedBox(height: 8),
                  Card(
                    child: Padding(
                      padding: const EdgeInsets.all(16),
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.stretch,
                        children: [
                          DropdownButtonFormField<String>(
                            initialValue: _typeId,
                            decoration: const InputDecoration(labelText: 'Jenis cuti'),
                            items: _types
                                .map((t) => DropdownMenuItem<String>(value: t['id'] as String, child: Text('${t['name']}')))
                                .toList(),
                            onChanged: (v) => setState(() => _typeId = v),
                          ),
                          const SizedBox(height: 12),
                          Row(
                            children: [
                              Expanded(
                                child: OutlinedButton(
                                  onPressed: () => _pickDate(true),
                                  child: Text('Mulai: ${_fmt(_start)}'),
                                ),
                              ),
                              const SizedBox(width: 8),
                              Expanded(
                                child: OutlinedButton(
                                  onPressed: () => _pickDate(false),
                                  child: Text('Selesai: ${_fmt(_end)}'),
                                ),
                              ),
                            ],
                          ),
                          const SizedBox(height: 12),
                          TextField(
                            controller: _reason,
                            maxLines: 2,
                            decoration: const InputDecoration(labelText: 'Alasan'),
                          ),
                          const SizedBox(height: 12),
                          FilledButton(
                            onPressed: _busy ? null : _submit,
                            child: Text(_busy ? 'Mengirim…' : 'Kirim pengajuan'),
                          ),
                        ],
                      ),
                    ),
                  ),
                  const SizedBox(height: 16),
                  Text('Riwayat pengajuan', style: theme.textTheme.titleSmall?.copyWith(fontWeight: FontWeight.w700)),
                  const SizedBox(height: 8),
                  if (_requests.isEmpty)
                    const Padding(padding: EdgeInsets.symmetric(vertical: 8), child: Text('Belum ada pengajuan.'))
                  else
                    ..._requests.map(
                      (r) => Card(
                        child: ListTile(
                          title: Text('${r['leave_type_name']} · ${r['days']} hari'),
                          subtitle: Text(
                            '${r['start_date']} s/d ${r['end_date']}\n${r['reason']}',
                          ),
                          isThreeLine: true,
                          trailing: Chip(label: Text('${r['status']}')),
                        ),
                      ),
                    ),
                ],
              ),
      ),
    );
  }
}
