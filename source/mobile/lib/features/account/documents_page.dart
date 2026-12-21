import 'package:flutter/material.dart';

import '../../core/network/api_client.dart';
import '../../core/pdf_share.dart';
import '../../core/session.dart';
import '../../core/ui/widgets.dart';

/// Dokumen milik sendiri: bukti potong 1721-A1 (`/api/mobile/v1/me/a1`) + unduh PDF.
class DocumentsPage extends StatefulWidget {
  const DocumentsPage({super.key});

  @override
  State<DocumentsPage> createState() => _DocumentsPageState();
}

class _DocumentsPageState extends State<DocumentsPage> {
  List<Map<String, dynamic>> _items = const [];
  bool _loading = true;
  String? _busyYear;
  String? _error;

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    try {
      final items = itemsOf(await ApiClient().get('/api/mobile/v1/me/a1'));
      if (mounted) setState(() => _items = items);
    } on ApiException catch (e) {
      if (mounted) setState(() => _error = e.message);
    } finally {
      if (mounted) setState(() => _loading = false);
    }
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
      title: 'Dokumen & 1721-A1',
      onRefresh: _load,
      children: [
        if (_error != null) Banner2(_error!),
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
        Text('Slip gaji bulanan bisa diunduh dari layar Slip Gaji.', style: mutedXs(context)),
      ],
    );
  }
}
