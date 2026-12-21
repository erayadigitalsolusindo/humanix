import 'package:flutter/material.dart';

import '../../core/ui/widgets.dart';

/// Notifikasi.
/// shortcut: DATA CONTOH — belum ada endpoint notifikasi/push (FCM/APNs belum diputuskan); ganti saat API tersedia.
class NotificationsPage extends StatelessWidget {
  const NotificationsPage({super.key});

  @override
  Widget build(BuildContext context) {
    Widget row(int i, String title, String sub, Widget trailing) => Padding(
      padding: EdgeInsets.only(top: i == 0 ? 0 : 8),
      child: FadeIn(
        index: i,
        child: RowCard(
          title: title,
          subtitle: sub,
          trailing: trailing,
          padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 11),
        ),
      ),
    );
    return SubPage(
      title: 'Notifikasi',
      trailing: const SampleBadge(),
      children: [
        const Banner2('Contoh tampilan. Notifikasi push belum tersambung ke server.', kind: StatusKind.waiting),
        row(
          0,
          'Kode Merah · Gedung B lt. 3',
          'Evakuasi lewat tangga darurat timur · 15:58',
          const StatusPill(StatusKind.sos, 'Darurat'),
        ),
        row(1, 'Cuti 29–30 Des', 'Disetujui dr. Hendra · 14:10', const StatusPill(StatusKind.ok, 'Disetujui')),
        row(2, 'Lembur 19 Des', 'Tahap HR · 09:02', const StatusPill(StatusKind.waiting, 'Menunggu')),
        const SectionLabel('Kemarin'),
        row(3, 'Belum absen pulang', 'Minggu, 20 Des · 17:30', const StatusPill(StatusKind.warn, 'Peringatan')),
        row(4, 'Reimburse parkir', 'Struk tidak terbaca · 11:20', const StatusPill(StatusKind.fail, 'Ditolak')),
      ],
    );
  }
}
