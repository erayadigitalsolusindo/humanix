import 'package:flutter/material.dart';

import '../../core/network/api_client.dart';

String _rp(num? n) {
  final s = (n ?? 0).round().toString();
  final buf = StringBuffer();
  for (var i = 0; i < s.length; i++) {
    if (i > 0 && (s.length - i) % 3 == 0) buf.write('.');
    buf.write(s[i]);
  }
  return 'Rp $buf';
}

class ReimbursementPage extends StatefulWidget {
  const ReimbursementPage({super.key});

  @override
  State<ReimbursementPage> createState() => _ReimbursementPageState();
}

class _ReimbursementPageState extends State<ReimbursementPage> {
  final _api = ApiClient();
  final _category = TextEditingController();
  final _amount = TextEditingController();
  final _note = TextEditingController();
  List<Map<String, dynamic>> _items = const [];
  bool _loading = true;
  bool _saving = false;
  String? _error;

  @override
  void initState() {
    super.initState();
    _load();
  }

  @override
  void dispose() {
    _category.dispose();
    _amount.dispose();
    _note.dispose();
    super.dispose();
  }

  Future<void> _load() async {
    setState(() {
      _loading = true;
      _error = null;
    });
    try {
      final data = await _api.get('/api/mobile/v1/me/reimbursements');
      final items = ((data as Map)['items'] as List?) ?? const [];
      if (mounted) setState(() => _items = items.map((e) => (e as Map).cast<String, dynamic>()).toList());
    } on ApiException catch (e) {
      if (mounted) setState(() => _error = e.message);
    } catch (_) {
      if (mounted) setState(() => _error = 'Gagal memuat reimbursement.');
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  Future<void> _submit() async {
    final category = _category.text.trim();
    final amount = int.tryParse(_amount.text.trim()) ?? 0;
    if (category.isEmpty || amount <= 0) {
      setState(() => _error = 'Kategori dan nominal (lebih dari 0) wajib diisi.');
      return;
    }
    setState(() {
      _saving = true;
      _error = null;
    });
    try {
      final today = DateTime.now().toIso8601String().substring(0, 10);
      await _api.post('/api/mobile/v1/me/reimbursements', body: {
        'category': category,
        'expense_date': today,
        'amount': amount,
        'note': _note.text.trim(),
        'receipt_url': '',
        'employee_id': null,
      });
      _category.clear();
      _amount.clear();
      _note.clear();
      if (mounted) Navigator.of(context).pop();
      await _load();
    } on ApiException catch (e) {
      if (mounted) setState(() => _error = e.message);
    } catch (_) {
      if (mounted) setState(() => _error = 'Gagal mengirim pengajuan.');
    } finally {
      if (mounted) setState(() => _saving = false);
    }
  }

  Color _statusColor(String status) {
    switch (status) {
      case 'approved':
        return const Color(0xFF2ECC71);
      case 'rejected':
        return const Color(0xFFEB5757);
      default:
        return const Color(0xFFF2C94C);
    }
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      appBar: AppBar(title: const Text('Reimbursement')),
      floatingActionButton: FloatingActionButton.extended(
        onPressed: _saving ? null : () => _showForm(context),
        icon: const Icon(Icons.add),
        label: const Text('Ajukan'),
      ),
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
                  if (_items.isEmpty)
                    const Padding(
                      padding: EdgeInsets.symmetric(vertical: 24),
                      child: Center(child: Text('Belum ada pengajuan reimbursement.')),
                    ),
                  for (final it in _items)
                    Card(
                      child: ListTile(
                        title: Text((it['category'] ?? '-').toString()),
                        subtitle: Text(
                          '${it['expense_date'] ?? ''} · ${_rp(it['amount'] as num?)}'
                          '${(it['note'] ?? '').toString().isNotEmpty ? ' · ${it['note']}' : ''}',
                        ),
                        trailing: Text(
                          (it['status'] ?? '').toString(),
                          style: TextStyle(color: _statusColor((it['status'] ?? '').toString()), fontWeight: FontWeight.w700),
                        ),
                      ),
                    ),
                ],
              ),
      ),
    );
  }

  void _showForm(BuildContext context) {
    showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      builder: (ctx) => Padding(
        padding: EdgeInsets.only(left: 16, right: 16, top: 16, bottom: MediaQuery.of(ctx).viewInsets.bottom + 16),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Text('Ajukan reimbursement', style: Theme.of(ctx).textTheme.titleMedium?.copyWith(fontWeight: FontWeight.w800)),
            const SizedBox(height: 12),
            TextField(controller: _category, decoration: const InputDecoration(labelText: 'Kategori', hintText: 'Transport, konsumsi, dll')),
            const SizedBox(height: 10),
            TextField(controller: _amount, keyboardType: TextInputType.number, decoration: const InputDecoration(labelText: 'Nominal (Rp)')),
            const SizedBox(height: 10),
            TextField(controller: _note, decoration: const InputDecoration(labelText: 'Catatan')),
            const SizedBox(height: 14),
            FilledButton(onPressed: _saving ? null : _submit, child: Text(_saving ? 'Mengirim…' : 'Kirim pengajuan')),
          ],
        ),
      ),
    );
  }
}
