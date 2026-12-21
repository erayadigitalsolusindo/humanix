import 'package:share_plus/share_plus.dart';

import 'network/api_client.dart';

/// Unduh PDF ber-auth lalu buka lembar bagikan Android/iOS (simpan ke Files, buka di penampil PDF, kirim).
Future<void> downloadAndSharePdf(String path, String fallbackName, {ApiClient? api}) async {
  final (bytes, name) = await (api ?? ApiClient()).getBytes(path);
  final file = name ?? fallbackName;
  await SharePlus.instance.share(
    ShareParams(
      files: [XFile.fromData(bytes, mimeType: 'application/pdf', name: file)],
      fileNameOverrides: [file],
      title: file,
    ),
  );
}
