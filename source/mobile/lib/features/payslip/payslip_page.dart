import 'package:flutter/material.dart';

import '../../core/network/api_client.dart';
import 'payslip_repository.dart';

String _rp(num? n) {
  final s = (n ?? 0).round().toString();
  final buf = StringBuffer();
  for (var i = 0; i < s.length; i++) {
    if (i > 0 && (s.length - i) % 3 == 0) buf.write('.');
    buf.write(s[i]);
  }
  return 'Rp $buf';
}

class PayslipPage extends StatefulWidget {
  const PayslipPage({super.key});

  @override
  State<PayslipPage> createState() => _PayslipPageState();
}

class _PayslipPageState extends State<PayslipPage> {
  final _repo = PayslipRepository();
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
      final items = await _repo.list();
      if (mounted) setState(() => _items = items);
    } on ApiException catch (e) {
      if (mounted) setState(() => _error = e.message);
    } catch (_) {
      if (mounted) setState(() => _error = 'Gagal memuat slip gaji.');
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      appBar: AppBar(title: const Text('Slip Gaji')),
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
                            child: Text('Belum ada slip gaji. Slip terbit setelah payroll difinalisasi HR.'),
                          ),
                        ],
                      )
                    : ListView.builder(
                        padding: const EdgeInsets.all(16),
                        itemCount: _items.length,
                        itemBuilder: (context, i) {
                          final p = _items[i];
                          final type = p['run_type'] == 'thr' ? 'THR' : 'Bulanan';
                          return Card(
                            child: ListTile(
                              leading: const Icon(Icons.receipt_long),
                              title: Text('${p['period']} · $type'),
                              subtitle: Text('Bersih: ${_rp(p['net_pay'] as num?)}\n${p['slip_no'] ?? ''}'),
                              isThreeLine: true,
                              trailing: const Icon(Icons.chevron_right),
                              onTap: () => Navigator.of(context).push(
                                MaterialPageRoute(builder: (_) => PayslipDetailPage(item: p)),
                              ),
                            ),
                          );
                        },
                      ),
      ),
    );
  }
}

class PayslipDetailPage extends StatelessWidget {
  const PayslipDetailPage({super.key, required this.item});

  final Map<String, dynamic> item;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final breakdown = ((item['breakdown'] as List?) ?? const []).cast<Map>();
    const earningKinds = {'earning', 'overtime', 'reimbursement'};
    final earnings = breakdown.where((b) => earningKinds.contains(b['kind'])).toList();
    final deductions = breakdown.where((b) => !earningKinds.contains(b['kind']) && b['kind'] != 'bpjs_company').toList();
    // Iuran BPJS porsi perusahaan: informasi saja, tidak memotong gaji.
    final bpjsCompany = breakdown.where((b) => b['kind'] == 'bpjs_company').toList();
    final type = item['run_type'] == 'thr' ? 'THR' : 'Bulanan';

    return Scaffold(
      appBar: AppBar(title: Text('Slip ${item['period'] ?? ''}')),
      body: ListView(
        padding: const EdgeInsets.all(16),
        children: [
          Card(
            child: Padding(
              padding: const EdgeInsets.all(20),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text('${item['employee_name'] ?? ''}', style: theme.textTheme.titleMedium?.copyWith(fontWeight: FontWeight.w800)),
                  const SizedBox(height: 4),
                  Text('Periode ${item['period']} ($type) · ${item['slip_no'] ?? ''}', style: theme.textTheme.bodySmall),
                  const Divider(height: 24),
                  Text('Take Home Pay', style: theme.textTheme.labelMedium),
                  Text(_rp(item['net_pay'] as num?), style: theme.textTheme.headlineSmall?.copyWith(fontWeight: FontWeight.w800)),
                  const SizedBox(height: 8),
                  Text('PTKP ${item['ptkp_status']} · TER ${item['ter_category']} (${item['ter_rate']}%)', style: theme.textTheme.bodySmall),
                ],
              ),
            ),
          ),
          const SizedBox(height: 12),
          _section(theme, 'Pendapatan', earnings, total: item['earnings_total'] as num?),
          const SizedBox(height: 12),
          _section(theme, 'Potongan', [...deductions, {'name': 'PPh 21', 'amount': item['pph21']}], total: (item['deductions_total'] as num? ?? 0) + (item['pph21'] as num? ?? 0)),
          if (bpjsCompany.isNotEmpty) ...[
            const SizedBox(height: 12),
            _section(theme, 'BPJS ditanggung perusahaan', bpjsCompany,
                total: bpjsCompany.fold<num>(0, (sum, b) => sum + ((b['amount'] as num?) ?? 0))),
          ],
        ],
      ),
    );
  }

  Widget _section(ThemeData theme, String title, List<Map> rows, {num? total}) {
    return Card(
      child: Padding(
        padding: const EdgeInsets.all(16),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(title, style: theme.textTheme.titleSmall?.copyWith(fontWeight: FontWeight.w700)),
            const SizedBox(height: 8),
            ...rows.map((b) {
              final note = (b['note'] ?? '') as String;
              return Padding(
                padding: const EdgeInsets.symmetric(vertical: 3),
                child: Row(
                  children: [
                    Expanded(child: Text(note.isEmpty ? '${b['name'] ?? ''}' : '${b['name']} ($note)', style: theme.textTheme.bodyMedium)),
                    Text(_rp(b['amount'] as num?)),
                  ],
                ),
              );
            }),
            const Divider(height: 18),
            Row(
              children: [
                Expanded(child: Text('Total', style: theme.textTheme.bodyMedium?.copyWith(fontWeight: FontWeight.w700))),
                Text(_rp(total), style: theme.textTheme.bodyMedium?.copyWith(fontWeight: FontWeight.w700)),
              ],
            ),
          ],
        ),
      ),
    );
  }
}
