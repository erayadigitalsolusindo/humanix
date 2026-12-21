import 'package:flutter/material.dart';

import '../../core/network/api_client.dart';
import '../../core/pdf_share.dart';
import '../../core/ui/format.dart';
import '../../core/ui/theme.dart';
import '../../core/ui/widgets.dart';
import 'payslip_repository.dart';

/// Tab Gaji: slip periode terpilih (kartu gaji merek) + komposisi + BPJS perusahaan (netral).
class PayslipPage extends StatefulWidget {
  const PayslipPage({super.key, this.pushed = false});

  /// Dibuka sebagai halaman (mode atasan), bukan tab: tampilkan tombol kembali.
  final bool pushed;

  @override
  State<PayslipPage> createState() => _PayslipPageState();
}

class _PayslipPageState extends State<PayslipPage> {
  final _repo = PayslipRepository();
  List<Map<String, dynamic>> _items = const [];
  int _sel = 0;
  bool _hidden = false;
  bool _loading = true;
  bool _downloading = false;
  String? _error;

  static const _earningKinds = {'earning', 'overtime', 'reimbursement'};

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    try {
      final items = await _repo.list();
      if (mounted) {
        setState(() {
          _items = items;
          _sel = 0;
          _error = null;
        });
      }
    } on ApiException catch (e) {
      if (mounted) setState(() => _error = e.message);
    } catch (_) {
      if (mounted) setState(() => _error = 'Gagal memuat slip gaji.');
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  Future<void> _downloadPdf(Map<String, dynamic> p) async {
    setState(() => _downloading = true);
    try {
      await downloadAndSharePdf('/api/mobile/v1/me/payslips/${p['id']}/pdf', 'slip-gaji-${p['period']}.pdf');
    } on ApiException catch (e) {
      if (mounted) ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(e.message)));
    } catch (_) {
      if (mounted) ScaffoldMessenger.of(context).showSnackBar(const SnackBar(content: Text('PDF slip gagal dibuka.')));
    } finally {
      if (mounted) setState(() => _downloading = false);
    }
  }

  String _money(num? n) => _hidden ? 'Rp ••••••' : rp(n);
  String _num(num? n) => _hidden ? '••••' : thousands(n);

  @override
  Widget build(BuildContext context) {
    final p = _items.isEmpty ? null : _items[_sel.clamp(0, _items.length - 1)];
    return SafeArea(
      bottom: false,
      child: RefreshIndicator(
        onRefresh: _load,
        child: ListView(
          padding: EdgeInsets.fromLTRB(18, 6, 18, navClearance + MediaQuery.paddingOf(context).bottom),
          children: [
            ScreenHeader(
              'Slip Gaji',
              back: widget.pushed,
              trailing: Row(
                children: [
                  if (p != null) ...[
                    _downloading
                        ? const SizedBox(
                            width: 44,
                            height: 44,
                            child: Padding(
                              padding: EdgeInsets.all(13),
                              child: CircularProgressIndicator(strokeWidth: 2),
                            ),
                          )
                        : IconBtn(Icons.download_rounded, tooltip: 'Unduh PDF slip', onTap: () => _downloadPdf(p)),
                    const SizedBox(width: 8),
                  ],
                  IconBtn(
                    _hidden ? Icons.visibility_off_outlined : Icons.visibility_outlined,
                    tooltip: _hidden ? 'Tampilkan nominal' : 'Sembunyikan nominal',
                    onTap: () => setState(() => _hidden = !_hidden),
                  ),
                ],
              ),
            ),
            if (_error != null) Banner2(_error!),
            if (_loading)
              const Loading()
            else if (p == null)
              const EmptyNote(
                'Belum ada slip gaji. Slip terbit setelah payroll difinalisasi HR.',
                icon: Icons.receipt_long_outlined,
              )
            else ...[
              _hero(context, p),
              const SizedBox(height: 16),
              SizedBox(
                height: 38,
                child: ListView.separated(
                  scrollDirection: Axis.horizontal,
                  itemCount: _items.length,
                  separatorBuilder: (_, _) => const SizedBox(width: 8),
                  itemBuilder: (context, i) => _monthChip(context, i),
                ),
              ),
              const SizedBox(height: 12),
              AnimatedSwitcher(
                duration: const Duration(milliseconds: 300),
                child: KeyedSubtree(key: ValueKey(p['id'] ?? _sel), child: _detail(context, p)),
              ),
            ],
          ],
        ),
      ),
    );
  }

  Widget _monthChip(BuildContext context, int i) {
    final t = context.tk;
    final it = _items[i];
    final on = i == _sel;
    final label = '${periodLabel(it['period'])}${it['run_type'] == 'thr' ? ' · THR' : it['run_type'] == 'extra' ? ' · Tambahan' : ''}';
    return Pressable(
      onTap: () => setState(() => _sel = i),
      child: AnimatedContainer(
        duration: const Duration(milliseconds: 200),
        padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 9),
        decoration: BoxDecoration(
          color: on ? t.cream : t.card,
          borderRadius: BorderRadius.circular(12),
          border: Border.all(color: on ? t.cream : t.line),
        ),
        child: Text(
          label,
          style: TextStyle(fontSize: 12, fontWeight: FontWeight.w700, color: on ? t.ink : t.muted),
        ),
      ),
    );
  }

  Widget _hero(BuildContext context, Map<String, dynamic> p) {
    final t = context.tk;
    final on = t.onEmber;
    return ClipRRect(
      borderRadius: BorderRadius.circular(28),
      child: Container(
        padding: const EdgeInsets.all(22),
        decoration: BoxDecoration(
          gradient: LinearGradient(
            begin: Alignment.topLeft,
            end: Alignment.bottomRight,
            colors: [t.ember2, t.ember, t.emberDeep],
            stops: const [0, .45, 1],
          ),
        ),
        child: Stack(
          clipBehavior: Clip.none,
          children: [
            Positioned(
              right: -82,
              top: -82,
              child: Container(
                width: 220,
                height: 220,
                decoration: BoxDecoration(
                  shape: BoxShape.circle,
                  border: Border.all(color: Colors.white.withValues(alpha: .12), width: 30),
                ),
              ),
            ),
            Positioned(
              right: 8,
              bottom: -112,
              child: Container(
                width: 160,
                height: 160,
                decoration: BoxDecoration(shape: BoxShape.circle, color: Colors.black.withValues(alpha: .08)),
              ),
            ),
            Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  'GAJI BERSIH · ${periodLabel(p['period']).toUpperCase()}${p['run_type'] == 'thr' ? ' · THR' : p['run_type'] == 'extra' ? ' · TAMBAHAN' : ''}',
                  style: TextStyle(fontSize: 12, fontWeight: FontWeight.w700, color: on.withValues(alpha: .75)),
                ),
                const SizedBox(height: 6),
                TweenAnimationBuilder<double>(
                  key: ValueKey('${p['id']}$_hidden'),
                  tween: Tween(begin: 0, end: (p['net_pay'] as num? ?? 0).toDouble()),
                  duration: const Duration(milliseconds: 700),
                  curve: Curves.easeOutCubic,
                  builder: (_, v, _) => Text(
                    _money(v),
                    style: TextStyle(
                      fontSize: 34,
                      fontWeight: FontWeight.w700,
                      letterSpacing: -1,
                      color: on,
                      fontFeatures: tabular,
                    ),
                  ),
                ),
                const SizedBox(height: 2),
                Text(
                  '${p['slip_no'] ?? ''}${p['ptkp_status'] != null ? ' · PTKP ${p['ptkp_status']}' : ''}',
                  style: TextStyle(fontSize: 12, fontWeight: FontWeight.w600, color: on.withValues(alpha: .75)),
                ),
              ],
            ),
          ],
        ),
      ),
    );
  }

  Widget _detail(BuildContext context, Map<String, dynamic> p) {
    final t = context.tk;
    final breakdown = ((p['breakdown'] as List?) ?? const []).map((e) => (e as Map).cast<String, dynamic>()).toList();
    final earnings = breakdown.where((b) => _earningKinds.contains(b['kind'])).toList();
    final deductions = breakdown
        .where((b) => !_earningKinds.contains(b['kind']) && b['kind'] != 'bpjs_company' && b['kind'] != 'tax_dtp')
        .toList();
    // Iuran BPJS porsi perusahaan: informasi saja, tidak memotong gaji.
    final bpjsCompany = breakdown
        .where((b) => b['kind'] == 'bpjs_company')
        .fold<num>(0, (s, b) => s + (b['amount'] as num? ?? 0));
    final gross = (p['earnings_total'] as num? ?? earnings.fold<num>(0, (s, b) => s + (b['amount'] as num? ?? 0)));
    // PPh 21 DTP (ditanggung pemerintah) tidak memotong gaji; PPh 26 untuk WNA non-residen.
    final dtp = (p['pph_dtp'] as num? ?? 0);
    final pph = (p['pph21'] as num? ?? 0) - dtp;
    final pphLabel = p['tax_type'] == 'pph26'
        ? 'PPh 26'
        : dtp > 0
            ? 'PPh 21 (DTP ${_num(dtp)})'
            : 'PPh 21${p['ter_category'] != null ? ' (TER ${p['ter_category']})' : ''}';
    final ded = (p['deductions_total'] as num? ?? 0);
    String label(Map b) => '${b['note'] ?? ''}'.isEmpty ? '${b['name'] ?? ''}' : '${b['name']} (${b['note']})';

    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        AppCard(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Row(
                children: [
                  const Text('Komposisi', style: titleSm),
                  const Spacer(),
                  Text(
                    'Bruto ${_hidden ? '••••' : rpShort(gross)}',
                    style: mutedSm(context).copyWith(fontFeatures: tabular),
                  ),
                ],
              ),
              const SizedBox(height: 14),
              if (gross > 0)
                ClipRRect(
                  borderRadius: BorderRadius.circular(6),
                  child: SizedBox(
                    height: 10,
                    child: Row(
                      children: [
                        _seg(t.ember, (gross - pph - ded).clamp(0, gross)),
                        _seg(t.bad, pph),
                        _seg(t.muted, ded),
                      ],
                    ),
                  ),
                ),
              const SizedBox(height: 10),
              for (final b in earnings) LineRow(label(b), _num(b['amount'] as num?)),
              for (final b in deductions) LineRow(label(b), '−${_num(b['amount'] as num?)}', valueColor: t.bad),
              LineRow(
                pphLabel,
                '−${_num(pph)}',
                valueColor: t.bad,
              ),
              LineRow('Gaji bersih', _money(p['net_pay'] as num?), strong: true, last: true),
            ],
          ),
        ),
        if (bpjsCompany > 0) ...[
          const SizedBox(height: 10),
          // Netral di kedua mode (bukan aksi utama).
          AppCard(
            padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 12),
            child: Row(
              children: [
                const IconTile(Icons.shield_outlined, neutral: true),
                const SizedBox(width: 12),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      const Text('BPJS dibayar perusahaan', style: titleSm),
                      Text('Tidak memotong gaji', style: mutedXs(context)),
                    ],
                  ),
                ),
                Text(
                  _hidden ? '••••' : rpShort(bpjsCompany),
                  style: const TextStyle(fontWeight: FontWeight.w700, fontSize: 13, fontFeatures: tabular),
                ),
              ],
            ),
          ),
        ],
      ],
    );
  }

  Widget _seg(Color c, num v) => v <= 0
      ? const SizedBox.shrink()
      : Expanded(
          flex: (v ~/ 1000).clamp(1, 1 << 30), // ribuan rupiah agar flex tetap kecil
          child: Container(margin: const EdgeInsets.only(right: 3), color: c),
        );
}
