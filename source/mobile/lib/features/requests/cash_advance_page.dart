import 'package:flutter/material.dart';

import '../../core/network/api_client.dart';
import '../../core/ui/format.dart';
import '../../core/ui/theme.dart';
import '../../core/ui/widgets.dart';
import 'requests_repository.dart';

/// Kasbon: daftar kasbon milik sendiri + ajukan baru (`/api/mobile/v1/me/cash-advances`).
class CashAdvancePage extends StatefulWidget {
  const CashAdvancePage({super.key});

  @override
  State<CashAdvancePage> createState() => _CashAdvancePageState();
}

class _CashAdvancePageState extends State<CashAdvancePage> {
  final _repo = RequestsRepository();
  final _amount = TextEditingController();
  final _monthly = TextEditingController();
  final _note = TextEditingController();
  List<Map<String, dynamic>> _items = const [];
  bool _loading = true;
  bool _busy = false;
  String? _error;
  String? _listNote;
  Map<String, dynamic>? _est;
  int _estSeq = 0;

  @override
  void initState() {
    super.initState();
    _amount.addListener(() => setState(() {}));
    _monthly.addListener(() {
      setState(() {});
      _estimate();
    });
    _load();
  }

  /// Potongan gabungan dihitung server (kasbon aktif + cicilan baru vs gaji pokok sendiri).
  Future<void> _estimate() async {
    final seq = ++_estSeq;
    if (_mon <= 0) {
      setState(() => _est = null);
      return;
    }
    try {
      final e = await _repo.advanceEstimate(_mon);
      if (mounted && seq == _estSeq) setState(() => _est = e);
    } on ApiException {
      if (mounted && seq == _estSeq) setState(() => _est = null);
    }
  }

  @override
  void dispose() {
    _amount.dispose();
    _monthly.dispose();
    _note.dispose();
    super.dispose();
  }

  Future<void> _load() async {
    try {
      final items = await _repo.myAdvances();
      if (mounted) setState(() => _items = items);
    } on ApiException catch (e) {
      if (mounted) setState(() => _listNote = e.message);
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  int get _amt => digitsOf(_amount.text);
  int get _mon => digitsOf(_monthly.text);

  Future<void> _submit() async {
    if (_amt <= 0 || _mon <= 0 || _mon > _amt) {
      setState(() => _error = 'Isi nominal dan cicilan per bulan (cicilan tidak boleh melebihi nominal).');
      return;
    }
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      await _repo.createAdvance(amount: _amt, monthly: _mon, note: _note.text.trim());
      if (!mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(const SnackBar(content: Text('Pengajuan kasbon terkirim.')));
      _amount.clear();
      _monthly.clear();
      _note.clear();
      _load();
    } on ApiException catch (e) {
      if (mounted) {
        setState(() => _error = e.message);
      }
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final t = context.tk;
    // Kasbon pengajuan sendiri menunggu ACC dulu (pending); yang ditolak/dibatalkan tidak ditampilkan di sini.
    final active = _items
        .where((a) => a['status'] == 'pending' || (a['status'] == 'active' && (a['remaining'] as num? ?? 0) > 0))
        .toList();
    final tenor = _mon > 0 ? (_amt / _mon).ceil() : 0;
    return SubPage(
      title: 'Kasbon',
      onRefresh: _load,
      footer: PrimaryButton('Ajukan kasbon', icon: Icons.arrow_forward_rounded, busy: _busy, onPressed: _submit),
      children: [
        if (_loading) const Loading(),
        if (_listNote != null) Banner2(_listNote!, kind: StatusKind.waiting),
        for (final a in active) ...[_activeCard(context, a), const SizedBox(height: 8)],
        if (!_loading && _items.isEmpty && _listNote == null) const EmptyNote('Belum ada kasbon.'),
        const SectionLabel('Ajukan kasbon baru'),
        if (_error != null) Banner2(_error!),
        TextField(
          controller: _amount,
          keyboardType: TextInputType.number,
          inputFormatters: const [ThousandsFormatter()],
          style: const TextStyle(fontSize: 18, fontWeight: FontWeight.w700, fontFeatures: tabular),
          decoration: InputDecoration(labelText: 'Nominal', prefixText: 'Rp '),
        ),
        const SizedBox(height: 8),
        Row(
          children: [
            Expanded(
              child: TextField(
                controller: _monthly,
                keyboardType: TextInputType.number,
                inputFormatters: const [ThousandsFormatter()],
                style: const TextStyle(fontFeatures: tabular),
                decoration: const InputDecoration(labelText: 'Cicilan / bulan', prefixText: 'Rp '),
              ),
            ),
            const SizedBox(width: 8),
            Expanded(
              child: FieldBox(label: 'Tenor', value: tenor > 0 ? '$tenor bulan' : '—'),
            ),
          ],
        ),
        const SizedBox(height: 8),
        TextField(
          controller: _note,
          maxLength: 300,
          decoration: const InputDecoration(labelText: 'Keperluan (opsional)'),
        ),
        if (_est != null && _est!['wage_set'] == true)
          AppCard(
            padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 12),
            child: Row(
              children: [
                // > 30% gaji pokok ditandai peringatan; di bawahnya hanya informasi.
                (_est!['percent'] as num) > 30
                    ? const StatusPill(StatusKind.warn, 'Perhatian')
                    : const NeutralPill('Info', icon: Icons.info_outline_rounded),
                const SizedBox(width: 10),
                Expanded(
                  child: Text.rich(
                    TextSpan(
                      children: [
                        const TextSpan(text: 'Potongan gabungan '),
                        TextSpan(
                          text: '${pct(_est!['percent'] as num)} gaji pokok',
                          style: TextStyle(color: t.cream, fontWeight: FontWeight.w700),
                        ),
                        TextSpan(text: ' (${rp(_est!['total_monthly'] as num)}/bln)'),
                      ],
                    ),
                    style: mutedXs(context).copyWith(fontFeatures: tabular),
                  ),
                ),
              ],
            ),
          ),
      ],
    );
  }

  Widget _activeCard(BuildContext context, Map<String, dynamic> a) {
    final t = context.tk;
    final amount = (a['amount'] as num? ?? 0);
    final remaining = (a['remaining'] as num? ?? 0);
    final monthly = (a['monthly_deduction'] as num? ?? 0);
    final paid = amount <= 0 ? 0.0 : ((amount - remaining) / amount).toDouble();
    final created = parseLocal(a['created_at']);
    final left = monthly > 0 ? (remaining / monthly).ceil() : 0;
    return AppCard(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              const IconTile(Icons.payments_outlined, neutral: true),
              const SizedBox(width: 12),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      '${a['status'] == 'pending' ? 'MENUNGGU PERSETUJUAN' : 'KASBON AKTIF'}${created == null ? '' : ' · ${monthsShort[created.month - 1].toUpperCase()} ${created.year}'}',
                      style: mutedXs(context).copyWith(fontWeight: FontWeight.w700),
                    ),
                    Text(
                      rp(amount),
                      style: const TextStyle(fontWeight: FontWeight.w800, fontSize: 16, fontFeatures: tabular),
                    ),
                  ],
                ),
              ),
              StatusPill.api(a['status']),
            ],
          ),
          const SizedBox(height: 14),
          ClipRRect(
            borderRadius: BorderRadius.circular(6),
            child: TweenAnimationBuilder<double>(
              tween: Tween(begin: 0, end: paid),
              duration: const Duration(milliseconds: 800),
              curve: Curves.easeOutCubic,
              builder: (_, v, _) =>
                  LinearProgressIndicator(value: v, minHeight: 8, color: t.cream, backgroundColor: t.line),
            ),
          ),
          const SizedBox(height: 8),
          Row(
            children: [
              Text('${(paid * 100).round()}% terbayar', style: mutedXs(context)),
              const Spacer(),
              Text.rich(
                TextSpan(
                  children: [
                    const TextSpan(text: 'Sisa '),
                    TextSpan(
                      text: rp(remaining),
                      style: const TextStyle(fontWeight: FontWeight.w700),
                    ),
                  ],
                ),
                style: const TextStyle(fontSize: 11, fontFeatures: tabular),
              ),
            ],
          ),
          const SizedBox(height: 6),
          LineRow('Cicilan per bulan', thousands(monthly)),
          LineRow('Perkiraan lunas', left <= 0 ? '—' : '$left bulan lagi', last: true),
        ],
      ),
    );
  }
}
