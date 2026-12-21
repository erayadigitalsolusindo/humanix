import 'dart:convert';

import 'package:flutter/material.dart';
import 'package:share_plus/share_plus.dart';

import '../../core/network/api_client.dart';
import '../../core/pdf_share.dart';
import '../../core/session.dart';
import '../../core/ui/format.dart';
import '../../core/ui/widgets.dart';

/// Dokumen milik sendiri (baca saja): dokumen kepegawaian (`/me/documents`), data keluarga (`/me/family`),
/// dan bukti potong 1721-A1 (`/me/a1`) + unduh PDF. Perubahan lewat HR.
class DocumentsPage extends StatefulWidget {
  const DocumentsPage({super.key});

  @override
  State<DocumentsPage> createState() => _DocumentsPageState();
}

class _DocumentsPageState extends State<DocumentsPage> {
  List<Map<String, dynamic>> _items = const [];
  List<Map<String, dynamic>> _docs = const [];
  Map<String, dynamic>? _family;
  bool _loading = true;
  String? _busyYear;
  String? _busyDoc;
  String? _error;

  static const _docTypes = {
    'ktp': 'KTP',
    'npwp': 'NPWP',
    'kk': 'Kartu Keluarga',
    'ijazah': 'Ijazah',
    'kontrak': 'Kontrak',
    'sertifikat': 'Sertifikat',
    'bpjs': 'BPJS',
    'lainnya': 'Lainnya',
  };
  static const _relations = {
    'spouse': 'Pasangan',
    'child': 'Anak',
    'parent': 'Orang tua',
    'sibling': 'Saudara',
    'other': 'Lainnya',
  };

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    final api = ApiClient();
    String? err;
    // Tiap sumber dimuat terpisah: satu gagal tidak mengosongkan yang lain.
    Future<dynamic> safe(String path) async {
      try {
        return await api.get(path);
      } on ApiException catch (e) {
        err ??= e.message;
        return null;
      }
    }

    final r = await Future.wait([
      safe('/api/mobile/v1/me/a1'),
      safe('/api/mobile/v1/me/documents'),
      safe('/api/mobile/v1/me/family'),
    ]);
    if (!mounted) return;
    setState(() {
      if (r[0] != null) _items = itemsOf(r[0]);
      if (r[1] != null) _docs = itemsOf(r[1]);
      if (r[2] != null) _family = asMap(r[2]);
      _error = err;
      _loading = false;
    });
  }

  /// Buka berkas dokumen (data URL gambar/PDF) lewat lembar bagikan.
  Future<void> _openDoc(Map<String, dynamic> d) async {
    setState(() => _busyDoc = '${d['id']}');
    try {
      final res = asMap(await ApiClient().get('/api/mobile/v1/me/documents/${d['id']}/content'));
      final url = '${res['content'] ?? ''}';
      final comma = url.indexOf(',');
      if (!url.startsWith('data:') || comma < 0) throw const FormatException();
      final semi = url.indexOf(';');
      final mime = url.substring(5, semi > 0 && semi < comma ? semi : comma);
      final name = '${res['file_name'] ?? ''}'.isEmpty ? 'dokumen' : '${res['file_name']}';
      await SharePlus.instance.share(
        ShareParams(
          files: [XFile.fromData(base64Decode(url.substring(comma + 1)), mimeType: mime, name: name)],
          fileNameOverrides: [name],
          title: name,
        ),
      );
    } on ApiException catch (e) {
      if (mounted) ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(e.message)));
    } catch (_) {
      if (mounted) ScaffoldMessenger.of(context).showSnackBar(const SnackBar(content: Text('Berkas gagal dibuka.')));
    } finally {
      if (mounted) setState(() => _busyDoc = null);
    }
  }

  String _docSub(Map<String, dynamic> d) {
    final exp = DateTime.tryParse('${d['expires_on'] ?? ''}');
    return [
      if ('${d['doc_number'] ?? ''}'.isNotEmpty) d['doc_number'],
      _docTypes[d['doc_type']] ?? d['doc_type'],
      if (exp != null) 's.d. ${dateShortYear(exp)}',
    ].join(' · ');
  }

  String _famSub(Map<String, dynamic> m) {
    final born = DateTime.tryParse('${m['birth_date'] ?? ''}');
    return [
      _relations[m['relation']] ?? m['relation'],
      if (born != null) 'lahir ${dateShortYear(born)}',
      if (m['is_dependent'] == true) 'tanggungan',
      if (m['bpjs_covered'] == true) 'BPJS Kes',
    ].join(' · ');
  }

  Future<void> _download(String year) async {
    setState(() => _busyYear = year);
    try {
      await downloadAndSharePdf('/api/mobile/v1/me/a1/$year/pdf', '1721-A1-$year.pdf');
    } on ApiException catch (e) {
      if (mounted) ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(e.message)));
    } catch (_) {
      if (mounted) ScaffoldMessenger.of(context).showSnackBar(const SnackBar(content: Text('PDF gagal dibuka.')));
    } finally {
      if (mounted) setState(() => _busyYear = null);
    }
  }

  @override
  Widget build(BuildContext context) {
    return SubPage(
      title: 'Dokumen & keluarga',
      onRefresh: _load,
      children: [
        if (_error != null) Banner2(_error!),
        const SectionLabel('Dokumen kepegawaian'),
        if (_loading)
          const Loading()
        else if (_docs.isEmpty)
          const EmptyNote(
            'Belum ada dokumen. HR mengunggah KTP, NPWP, ijazah, dan lainnya.',
            icon: Icons.folder_open_outlined,
          )
        else
          for (final d in _docs) ...[
            RowCard(
              leading: IconTile(
                '${d['file_name']}'.toLowerCase().endsWith('.pdf')
                    ? Icons.picture_as_pdf_outlined
                    : Icons.image_outlined,
                neutral: true,
              ),
              title: '${d['title']}',
              subtitle: _docSub(d),
              trailing: _busyDoc == '${d['id']}'
                  ? const SizedBox(width: 20, height: 20, child: CircularProgressIndicator(strokeWidth: 2))
                  : d['expired'] == true
                  ? const StatusPill(StatusKind.warn, 'Kedaluwarsa', compact: true)
                  : const NeutralPill('Buka', icon: Icons.open_in_new_rounded),
              onTap: _busyDoc != null ? null : () => _openDoc(d),
            ),
            const SizedBox(height: 8),
          ],
        const SectionLabel('Keluarga'),
        if (_loading)
          const Loading()
        else if (((_family?['items'] as List?) ?? const []).isEmpty)
          const EmptyNote('Belum ada data keluarga.', icon: Icons.family_restroom_outlined)
        else ...[
          for (final m in itemsOf(_family)) ...[
            RowCard(
              leading: const IconTile(Icons.person_outline_rounded, neutral: true),
              title: '${m['name']}',
              subtitle: _famSub(m),
            ),
            const SizedBox(height: 8),
          ],
          Text('Status PTKP tercatat: ${_family?['current_ptkp'] ?? '—'}', style: mutedXs(context)),
        ],
        const SectionLabel('Bukti potong PPh 21 (1721-A1)'),
        if (_loading)
          const Loading()
        else if (_items.isEmpty && _error == null)
          const EmptyNote(
            'Belum ada bukti potong 1721-A1. Terbit setelah HR menerbitkan nomor A1 tahunan.',
            icon: Icons.description_outlined,
          )
        else
          for (final a in _items) ...[
            RowCard(
              leading: const IconTile(Icons.picture_as_pdf_outlined, neutral: true),
              title: 'Tahun pajak ${a['tax_year']}',
              subtitle: '${a['number']}',
              trailing: _busyYear == '${a['tax_year']}'
                  ? const SizedBox(width: 20, height: 20, child: CircularProgressIndicator(strokeWidth: 2))
                  : const NeutralPill('Unduh PDF', icon: Icons.download_rounded),
              onTap: _busyYear != null ? null : () => _download('${a['tax_year']}'),
            ),
            const SizedBox(height: 8),
          ],
        const SizedBox(height: 8),
        Text(
          'Data ini hanya bisa dibaca. Hubungi HR bila ada yang perlu diperbaiki. Slip gaji bulanan ada di layar Slip Gaji.',
          style: mutedXs(context),
        ),
      ],
    );
  }
}
