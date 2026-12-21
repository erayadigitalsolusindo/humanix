import 'package:flutter/material.dart';

import '../../core/network/api_client.dart';
import '../../core/ui/format.dart';
import '../../core/ui/widgets.dart';
import 'requests_repository.dart';

/// Form lembur → `POST /api/mobile/v1/me/overtime-requests`; perkiraan upah dihitung server dari gaji pokok sendiri.
class OvertimePage extends StatefulWidget {
  const OvertimePage({super.key});

  @override
  State<OvertimePage> createState() => _OvertimePageState();
}

class _OvertimePageState extends State<OvertimePage> {
  final _repo = RequestsRepository();
  final _reason = TextEditingController();
  DateTime _date = DateTime.now();
  TimeOfDay _start = const TimeOfDay(hour: 17, minute: 0);
  TimeOfDay _end = const TimeOfDay(hour: 20, minute: 0);
  bool _busy = false;
  String? _error;
  Map<String, dynamic>? _est;
  int _estSeq = 0;

  @override
  void initState() {
    super.initState();
    _estimate();
  }

  /// Minta perkiraan Rupiah ke server; respons lama diabaikan bila jam sudah berubah.
  Future<void> _estimate() async {
    final seq = ++_estSeq;
    try {
      final e = await _repo.overtimeEstimate(_hours);
      if (mounted && seq == _estSeq) setState(() => _est = e);
    } on ApiException {
      if (mounted && seq == _estSeq) setState(() => _est = null);
    }
  }

  @override
  void dispose() {
    _reason.dispose();
    super.dispose();
  }

  /// Jam lembur; selesai lebih awal dari mulai = lewat tengah malam.
  double get _hours {
    var m = (_end.hour * 60 + _end.minute) - (_start.hour * 60 + _start.minute);
    if (m <= 0) m += 24 * 60;
    return m / 60;
  }

  String _t(TimeOfDay t) => '${t.hour.toString().padLeft(2, '0')}:${t.minute.toString().padLeft(2, '0')}';

  Future<void> _submit() async {
    if (_reason.text.trim().isEmpty) {
      setState(() => _error = 'Alasan lembur wajib diisi.');
      return;
    }
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      await _repo.createOvertime(
        date: ymd(_date),
        hours: double.parse(_hours.toStringAsFixed(2)),
        reason: _reason.text.trim(),
      );
      if (!mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(const SnackBar(content: Text('Pengajuan lembur terkirim.')));
      Navigator.of(context).pop(true);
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
    final h = _hours;
    final first = h >= 1 ? 1.0 : h;
    final rest = h - first;
    final wageSet = _est?['wage_set'] == true;
    final hourly = (_est?['hourly_rate'] as num?) ?? 0;
    String fmtH(double v) => v % 1 == 0 ? v.toInt().toString() : v.toStringAsFixed(1).replaceAll('.', ',');
    return SubPage(
      title: 'Ajukan Lembur',
      footer: PrimaryButton('Kirim pengajuan', icon: Icons.arrow_forward_rounded, busy: _busy, onPressed: _submit),
      children: [
        if (_error != null) Banner2(_error!),
        FieldBox(
          label: 'Tanggal',
          value: dateLong(_date),
          onTap: () async {
            final d = await showDatePicker(
              context: context,
              initialDate: _date,
              firstDate: DateTime.now().subtract(const Duration(days: 60)),
              lastDate: DateTime.now().add(const Duration(days: 30)),
            );
            if (d != null) setState(() => _date = d);
          },
        ),
        const SizedBox(height: 8),
        Row(
          children: [
            Expanded(
              child: FieldBox(
                label: 'Mulai',
                value: _t(_start),
                mono: true,
                onTap: () async {
                  final v = await showTimePicker(context: context, initialTime: _start);
                  if (v != null) {
                    setState(() => _start = v);
                    _estimate();
                  }
                },
              ),
            ),
            const SizedBox(width: 8),
            Expanded(
              child: FieldBox(
                label: 'Selesai',
                value: _t(_end),
                mono: true,
                onTap: () async {
                  final v = await showTimePicker(context: context, initialTime: _end);
                  if (v != null) {
                    setState(() => _end = v);
                    _estimate();
                  }
                },
              ),
            ),
          ],
        ),
        const SizedBox(height: 8),
        TextField(
          controller: _reason,
          maxLines: 2,
          maxLength: 300,
          decoration: const InputDecoration(labelText: 'Alasan'),
        ),
        AppCard(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Row(
                children: [
                  const Expanded(child: Text('Perhitungan upah lembur', style: titleSm)),
                  const NeutralPill('Hari kerja'),
                ],
              ),
              const SizedBox(height: 4),
              Text(
                wageSet ? 'Upah sejam = gaji pokok ÷ 173 = ${rp(hourly)}. Nominal final dihitung saat disetujui.' : 'Upah sejam = gaji pokok ÷ 173. Gaji pokok Anda belum diatur HR, jadi nominal belum bisa diperkirakan.',
                style: mutedXs(context),
              ),
              const SizedBox(height: 6),
              LineRow(
                'Jam ke-1 · 1,5×',
                wageSet ? '${fmtH(first)} jam · ${rp((hourly * 1.5 * first).round())}' : '${fmtH(first)} jam',
              ),
              if (rest > 0)
                LineRow(
                  'Jam berikutnya · 2×',
                  wageSet ? '${fmtH(rest)} jam · ${rp((hourly * 2 * rest).round())}' : '${fmtH(rest)} jam',
                ),
              LineRow(
                'Perkiraan upah (${fmtH(h)} jam)',
                wageSet ? rp(_est!['amount'] as num) : '—',
                strong: true,
                last: true,
              ),
            ],
          ),
        ),
      ],
    );
  }
}
