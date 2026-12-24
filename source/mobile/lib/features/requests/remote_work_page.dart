import 'package:flutter/material.dart';

import '../../core/network/api_client.dart';
import '../../core/ui/format.dart';
import '../../core/ui/widgets.dart';
import 'requests_repository.dart';

/// Pengajuan WFH / WFA berbatas tanggal → `POST /api/mobile/v1/me/remote-work-requests`.
class RemoteWorkPage extends StatefulWidget {
  const RemoteWorkPage({super.key, this.api});

  final ApiClient? api;

  @override
  State<RemoteWorkPage> createState() => _RemoteWorkPageState();
}

class _RemoteWorkPageState extends State<RemoteWorkPage> {
  late final _repo = RequestsRepository(widget.api);
  final _reason = TextEditingController();
  String _kind = 'wfh';
  DateTime _start = DateTime.now();
  DateTime _end = DateTime.now();
  bool _busy = false;
  String? _error;

  @override
  void dispose() {
    _reason.dispose();
    super.dispose();
  }

  Future<void> _pick(bool start) async {
    final d = await showDatePicker(
      context: context,
      initialDate: start ? _start : _end,
      firstDate: start ? DateTime.now() : _start,
      lastDate: DateTime.now().add(const Duration(days: 365)),
    );
    if (d == null) return;
    setState(() {
      if (start) {
        _start = d;
        if (_end.isBefore(d)) _end = d;
      } else {
        _end = d;
      }
    });
  }

  Future<void> _submit() async {
    if (_reason.text.trim().isEmpty) {
      setState(() => _error = 'Alasan wajib diisi.');
      return;
    }
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      await _repo.createRemoteWork(kind: _kind, start: ymd(_start), end: ymd(_end), reason: _reason.text.trim());
      if (!mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(const SnackBar(content: Text('Pengajuan WFH / WFA terkirim.')));
      Navigator.of(context).pop(true);
    } on ApiException catch (e) {
      if (mounted) setState(() => _error = e.message);
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    return SubPage(
      title: 'Ajukan WFH / WFA',
      footer: PrimaryButton('Kirim pengajuan', icon: Icons.arrow_forward_rounded, busy: _busy, onPressed: _submit),
      children: [
        if (_error != null) Banner2(_error!),
        Segmented<String>(
          options: const [('wfh', 'Dari rumah (WFH)'), ('wfa', 'Di mana saja (WFA)')],
          value: _kind,
          onChanged: (k) => setState(() => _kind = k),
        ),
        const SizedBox(height: 8),
        Row(
          children: [
            Expanded(
              child: FieldBox(label: 'Mulai', value: dateShortYear(_start), onTap: () => _pick(true)),
            ),
            const SizedBox(width: 8),
            Expanded(
              child: FieldBox(label: 'Sampai', value: dateShortYear(_end), onTap: () => _pick(false)),
            ),
          ],
        ),
        const SizedBox(height: 8),
        TextField(
          controller: _reason,
          maxLines: 3,
          maxLength: 500,
          decoration: const InputDecoration(labelText: 'Alasan'),
        ),
        Text(
          'Setelah disetujui, Anda bisa presensi di luar radius kantor hanya pada tanggal di atas.',
          style: mutedXs(context),
        ),
      ],
    );
  }
}
