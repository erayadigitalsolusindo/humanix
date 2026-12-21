import 'dart:convert';

import 'package:flutter/material.dart';
import 'package:image_picker/image_picker.dart';

import '../../core/network/api_client.dart';
import '../../core/session.dart';
import '../../core/ui/format.dart';
import '../../core/ui/theme.dart';
import '../../core/ui/widgets.dart';
import '../requests/request_detail_page.dart';
import '../requests/requests_repository.dart';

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
  DateTime _date = DateTime.now();
  final _notes = <String>[]; // data URL foto nota
  List<Map<String, dynamic>> _items = const [];
  bool _loading = true;
  bool _saving = false;
  String? _error;

  static const _presets = [
    'Transport',
    'Bensin dinas',
    'Tol',
    'Parkir',
    'Konsumsi',
    'Medis & obat',
    'Hotel',
    'Tiket perjalanan',
    'Pulsa & internet',
    'ATK',
    'Kurir & ongkir',
    'Jamuan klien',
    'Pelatihan',
    'Lainnya',
  ];
  static const _maxNotes = 5;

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
    setState(() => _error = null);
    try {
      final items = itemsOf(await _api.get('/api/mobile/v1/me/reimbursements'));
      if (mounted) setState(() => _items = items);
    } on ApiException catch (e) {
      if (mounted) setState(() => _error = e.message);
    } catch (_) {
      if (mounted) setState(() => _error = 'Gagal memuat reimbursement.');
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  Future<void> _addNotes(ImageSource src) async {
    final picker = ImagePicker();
    final room = _maxNotes - _notes.length;
    final files = src == ImageSource.camera
        ? [?await picker.pickImage(source: src, imageQuality: 60, maxWidth: 1280)]
        : await picker.pickMultiImage(imageQuality: 60, maxWidth: 1280, limit: room > 1 ? room : null);
    var tooBig = 0;
    for (final f in files.take(room)) {
      final bytes = await f.readAsBytes();
      // Server menolak > 700 KB per foto (data URL); beri tahu lebih awal.
      if (bytes.length > 500 * 1024) {
        tooBig++;
        continue;
      }
      _notes.add('data:image/jpeg;base64,${base64Encode(bytes)}');
    }
    if (!mounted) return;
    setState(
      () => _error = tooBig > 0
          ? '$tooBig foto nota terlalu besar dan dilewati.'
          : files.length > room
          ? 'Maksimal $_maxNotes foto nota.'
          : null,
    );
  }

  Future<void> _submit() async {
    final category = _category.text.trim();
    final amount = digitsOf(_amount.text);
    if (category.isEmpty || amount <= 0) {
      setState(() => _error = 'Kategori dan nominal (lebih dari 0) wajib diisi.');
      return;
    }
    setState(() {
      _saving = true;
      _error = null;
    });
    try {
      await _api.post(
        '/api/mobile/v1/me/reimbursements',
        body: {
          'category': category,
          'expense_date': ymd(_date),
          'amount': amount,
          'note': _note.text.trim(),
          'receipt_url': '',
          'employee_id': null,
          'attachments': _notes,
        },
      );
      _category.clear();
      _notes.clear();
      _amount.clear();
      _note.clear();
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(const SnackBar(content: Text('Reimbursement terkirim.')));
      }
      await _load();
    } on ApiException catch (e) {
      if (mounted) setState(() => _error = e.message);
    } catch (_) {
      if (mounted) setState(() => _error = 'Gagal mengirim pengajuan.');
    } finally {
      if (mounted) setState(() => _saving = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final t = context.tk;
    final pending = _items
        .where((i) => i['status'] == 'pending')
        .fold<num>(0, (s, i) => s + (i['amount'] as num? ?? 0));
    return SubPage(
      title: 'Reimbursement',
      onRefresh: _load,
      footer: PrimaryButton('Kirim pengajuan', icon: Icons.arrow_forward_rounded, busy: _saving, onPressed: _submit),
      children: [
        if (_error != null) Banner2(_error!),
        SingleChildScrollView(
          scrollDirection: Axis.horizontal,
          clipBehavior: Clip.none,
          child: Row(
            children: [
              for (final (i, p) in _presets.indexed) ...[
                if (i > 0) const SizedBox(width: 6),
                Pressable(
                  onTap: () => setState(() => _category.text = p),
                  child: AnimatedContainer(
                    duration: const Duration(milliseconds: 180),
                    padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 8),
                    decoration: BoxDecoration(
                      color: _category.text == p ? t.cream : t.card,
                      border: Border.all(color: _category.text == p ? t.cream : t.line),
                      borderRadius: BorderRadius.circular(12),
                    ),
                    child: Text(
                      p,
                      style: TextStyle(
                        fontSize: 12,
                        fontWeight: FontWeight.w700,
                        color: _category.text == p ? t.ink : t.muted,
                      ),
                    ),
                  ),
                ),
              ],
            ],
          ),
        ),
        const SizedBox(height: 10),
        Row(
          children: [
            Expanded(
              child: TextField(
                controller: _category,
                onChanged: (_) => setState(() {}),
                decoration: const InputDecoration(labelText: 'Kategori', hintText: 'Transport, konsumsi, dll'),
              ),
            ),
            const SizedBox(width: 8),
            Expanded(
              child: FieldBox(
                label: 'Tanggal biaya',
                value: dateShort(_date),
                onTap: () async {
                  final d = await showDatePicker(
                    context: context,
                    initialDate: _date,
                    firstDate: DateTime.now().subtract(const Duration(days: 90)),
                    lastDate: DateTime.now(),
                  );
                  if (d != null) setState(() => _date = d);
                },
              ),
            ),
          ],
        ),
        const SizedBox(height: 8),
        TextField(
          controller: _amount,
          keyboardType: TextInputType.number,
          inputFormatters: const [ThousandsFormatter()],
          style: const TextStyle(fontWeight: FontWeight.w700, fontFeatures: tabular),
          decoration: const InputDecoration(labelText: 'Nominal', prefixText: 'Rp '),
        ),
        const SizedBox(height: 8),
        _notesCard(context),
        const SizedBox(height: 8),
        TextField(
          controller: _note,
          decoration: const InputDecoration(labelText: 'Catatan'),
        ),
        Padding(
          padding: const EdgeInsets.fromLTRB(4, 8, 4, 0),
          child: Text('Disetujui → dibayar di payroll bulan berikutnya sesuai tanggal biaya.', style: mutedXs(context)),
        ),
        SectionLabel('Riwayat', trailing: pending > 0 ? NeutralPill('Menunggu ${rp(pending)}') : null),
        if (_loading) const Loading(),
        if (!_loading && _items.isEmpty) const EmptyNote('Belum ada pengajuan reimbursement.'),
        for (final (i, it) in _items.indexed) ...[
          if (i > 0) const SizedBox(height: 8),
          FadeIn(
            index: i,
            child: RowCard(
              leading: const IconTile(Icons.receipt_long_outlined),
              title: '${it['category'] ?? '-'}',
              subtitle:
                  '${rp(it['amount'] as num?)} · ${ymdShort(it['expense_date'])}'
                  '${(it['attachment_count'] as num? ?? 0) > 0 ? ' · ${it['attachment_count']} nota' : ''}'
                  '${'${it['note'] ?? ''}'.isNotEmpty ? ' · ${it['note']}' : ''}',
              trailing: StatusPill.api(it['status']),
              onTap: () => Navigator.of(context).push(
                MaterialPageRoute(
                  builder: (_) => RequestDetailPage(type: ReqType.reimbursement, item: it),
                ),
              ),
            ),
          ),
        ],
      ],
    );
  }

  Widget _notesCard(BuildContext context) {
    final t = context.tk;
    return AppCard(
      padding: const EdgeInsets.all(12),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text('Foto nota (${_notes.length}/$_maxNotes)', style: titleSm),
                    Text('Struk, kuitansi, atau invoice. Opsional.', style: mutedXs(context)),
                  ],
                ),
              ),
              if (_notes.length < _maxNotes) ...[
                IconButton(
                  tooltip: 'Ambil foto nota',
                  onPressed: () => _addNotes(ImageSource.camera),
                  icon: Icon(Icons.photo_camera_outlined, color: t.cream),
                ),
                IconButton(
                  tooltip: 'Pilih dari galeri',
                  onPressed: () => _addNotes(ImageSource.gallery),
                  icon: Icon(Icons.photo_library_outlined, color: t.cream),
                ),
              ],
            ],
          ),
          if (_notes.isNotEmpty) ...[
            const SizedBox(height: 8),
            SizedBox(
              height: 72,
              child: ListView.separated(
                scrollDirection: Axis.horizontal,
                itemCount: _notes.length,
                separatorBuilder: (_, _) => const SizedBox(width: 8),
                itemBuilder: (_, i) => Stack(
                  children: [
                    ClipRRect(
                      borderRadius: BorderRadius.circular(10),
                      child: Image.memory(
                        base64Decode(_notes[i].split(',').last),
                        width: 72,
                        height: 72,
                        fit: BoxFit.cover,
                      ),
                    ),
                    Positioned(
                      top: 2,
                      right: 2,
                      child: Semantics(
                        button: true,
                        label: 'Hapus foto nota ${i + 1}',
                        child: GestureDetector(
                          onTap: () => setState(() => _notes.removeAt(i)),
                          child: Container(
                            padding: const EdgeInsets.all(3),
                            decoration: const BoxDecoration(color: Colors.black54, shape: BoxShape.circle),
                            child: const Icon(Icons.close_rounded, size: 14, color: Colors.white),
                          ),
                        ),
                      ),
                    ),
                  ],
                ),
              ),
            ),
          ],
        ],
      ),
    );
  }
}
