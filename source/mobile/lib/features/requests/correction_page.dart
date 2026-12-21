import 'dart:convert';

import 'package:flutter/material.dart';
import 'package:image_picker/image_picker.dart';

import '../../core/network/api_client.dart';
import '../../core/ui/format.dart';
import '../../core/ui/theme.dart';
import '../../core/ui/widgets.dart';
import '../attendance/attendance_repository.dart';
import 'requests_repository.dart';

enum _Kind { checkIn, checkOut, both }

/// Koreksi absen → `POST /api/mobile/v1/me/attendance-corrections` (+ foto bukti opsional, base64 seperti selfie).
class CorrectionPage extends StatefulWidget {
  const CorrectionPage({super.key, this.initialDate});

  /// Tanggal awal "YYYY-MM-DD" (mis. hari yang dipilih di kalender).
  final String? initialDate;

  @override
  State<CorrectionPage> createState() => _CorrectionPageState();
}

class _CorrectionPageState extends State<CorrectionPage> {
  final _repo = RequestsRepository();
  final _reason = TextEditingController();
  late DateTime _date = DateTime.tryParse(widget.initialDate ?? '') ?? DateTime.now().subtract(const Duration(days: 1));
  _Kind _kind = _Kind.checkIn;
  TimeOfDay _in = const TimeOfDay(hour: 8, minute: 0);
  TimeOfDay _out = const TimeOfDay(hour: 17, minute: 0);
  Map<String, dynamic>? _record;
  bool _loadingRec = true;
  bool _busy = false;
  String? _error;
  String? _attachment; // data URL foto bukti

  @override
  void initState() {
    super.initState();
    _loadRecord();
  }

  @override
  void dispose() {
    _reason.dispose();
    super.dispose();
  }

  Future<void> _loadRecord() async {
    setState(() => _loadingRec = true);
    try {
      final month = ymd(_date).substring(0, 7);
      final items = await AttendanceRepository().history(month: month);
      final r = items.where((e) => e['date'] == ymd(_date));
      if (mounted) setState(() => _record = r.isEmpty ? null : r.first);
    } catch (_) {
      if (mounted) setState(() => _record = null);
    } finally {
      if (mounted) setState(() => _loadingRec = false);
    }
  }

  Future<void> _pickAttachment(ImageSource src) async {
    final f = await ImagePicker().pickImage(source: src, imageQuality: 60, maxWidth: 1280);
    if (f == null) return;
    final bytes = await f.readAsBytes();
    // Server menolak > 700 KB (data URL); beri tahu lebih awal.
    if (bytes.length > 500 * 1024) {
      setState(() => _error = 'Foto bukti terlalu besar. Pilih foto lain atau ambil ulang.');
      return;
    }
    setState(() {
      _attachment = 'data:image/jpeg;base64,${base64Encode(bytes)}';
      _error = null;
    });
  }

  String _t(TimeOfDay t) => '${t.hour.toString().padLeft(2, '0')}:${t.minute.toString().padLeft(2, '0')}';
  DateTime _at(TimeOfDay t) => DateTime(_date.year, _date.month, _date.day, t.hour, t.minute);

  Future<void> _submit() async {
    if (_reason.text.trim().isEmpty) {
      setState(() => _error = 'Alasan koreksi wajib diisi.');
      return;
    }
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      await _repo.createCorrection(
        attachment: _attachment,
        date: ymd(_date),
        checkIn: _kind == _Kind.checkOut ? null : _at(_in),
        checkOut: _kind == _Kind.checkIn ? null : _at(_out),
        reason: _reason.text.trim(),
      );
      if (!mounted) return;
      ScaffoldMessenger.of(context).showSnackBar(const SnackBar(content: Text('Koreksi absen terkirim.')));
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
    final r = _record;
    final late = (r?['late_minutes'] as num? ?? 0) > 0;
    return SubPage(
      title: 'Koreksi Absen',
      footer: PrimaryButton('Kirim koreksi', icon: Icons.arrow_forward_rounded, busy: _busy, onPressed: _submit),
      children: [
        AppCard(
          onTap: () async {
            final d = await showDatePicker(
              context: context,
              initialDate: _date,
              firstDate: DateTime.now().subtract(const Duration(days: 90)),
              lastDate: DateTime.now(),
            );
            if (d != null) {
              setState(() => _date = d);
              _loadRecord();
            }
          },
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Row(
                children: [
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(
                          'DATA TERCATAT · ketuk untuk ganti tanggal',
                          style: mutedXs(context).copyWith(fontWeight: FontWeight.w700),
                        ),
                        Text(dateLong(_date), style: const TextStyle(fontWeight: FontWeight.w800, fontSize: 15)),
                      ],
                    ),
                  ),
                  if (_loadingRec)
                    const SizedBox(width: 16, height: 16, child: CircularProgressIndicator(strokeWidth: 2))
                  else if (r == null)
                    const StatusPill(StatusKind.fail, 'Tidak ada data')
                  else if (late)
                    const StatusPill(StatusKind.warn, 'Terlambat')
                  else
                    const StatusPill(StatusKind.ok, 'Hadir'),
                ],
              ),
              const SizedBox(height: 6),
              LineRow('Masuk', timeOf(r?['check_in_at'])),
              LineRow('Pulang', timeOf(r?['check_out_at']), last: true),
            ],
          ),
        ),
        const SectionLabel('Usulan koreksi'),
        if (_error != null) Banner2(_error!),
        Segmented<_Kind>(
          options: const [(_Kind.checkIn, 'Jam masuk'), (_Kind.checkOut, 'Jam pulang'), (_Kind.both, 'Keduanya')],
          value: _kind,
          onChanged: (k) => setState(() => _kind = k),
        ),
        const SizedBox(height: 8),
        Row(
          children: [
            if (_kind != _Kind.checkOut)
              Expanded(
                child: FieldBox(
                  label: 'Masuk benar',
                  value: _t(_in),
                  mono: true,
                  onTap: () async {
                    final v = await showTimePicker(context: context, initialTime: _in);
                    if (v != null) setState(() => _in = v);
                  },
                ),
              ),
            if (_kind == _Kind.both) const SizedBox(width: 8),
            if (_kind != _Kind.checkIn)
              Expanded(
                child: FieldBox(
                  label: 'Pulang benar',
                  value: _t(_out),
                  mono: true,
                  onTap: () async {
                    final v = await showTimePicker(context: context, initialTime: _out);
                    if (v != null) setState(() => _out = v);
                  },
                ),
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
        _attachmentCard(context),
        const SizedBox(height: 10),
        Padding(
          padding: const EdgeInsets.symmetric(horizontal: 4),
          child: Row(
            children: [
              Icon(Icons.group_outlined, size: 14, color: mutedXs(context).color),
              const SizedBox(width: 6),
              Expanded(
                child: Text('Diputus sesuai alur approval koreksi presensi perusahaan.', style: mutedXs(context)),
              ),
            ],
          ),
        ),
      ],
    );
  }

  Widget _attachmentCard(BuildContext context) {
    final t = context.tk;
    final a = _attachment;
    return AppCard(
      padding: const EdgeInsets.all(12),
      child: Row(
        children: [
          if (a != null)
            ClipRRect(
              borderRadius: BorderRadius.circular(10),
              child: Image.memory(base64Decode(a.split(',').last), width: 52, height: 52, fit: BoxFit.cover),
            )
          else
            const IconTile(Icons.attach_file_rounded, neutral: true),
          const SizedBox(width: 12),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(a == null ? 'Bukti lampiran (opsional)' : 'Foto bukti terlampir', style: titleSm),
                Text(
                  a == null ? 'Mis. surat tugas, foto lokasi, atau tangkapan layar.' : 'Ketuk ✕ untuk menghapus.',
                  style: mutedXs(context),
                ),
              ],
            ),
          ),
          if (a != null)
            IconButton(
              tooltip: 'Hapus lampiran',
              onPressed: () => setState(() => _attachment = null),
              icon: Icon(Icons.close_rounded, color: t.muted),
            )
          else ...[
            IconButton(
              tooltip: 'Ambil foto',
              onPressed: () => _pickAttachment(ImageSource.camera),
              icon: Icon(Icons.photo_camera_outlined, color: t.cream),
            ),
            IconButton(
              tooltip: 'Pilih dari galeri',
              onPressed: () => _pickAttachment(ImageSource.gallery),
              icon: Icon(Icons.photo_library_outlined, color: t.cream),
            ),
          ],
        ],
      ),
    );
  }
}
