import 'dart:convert';

import 'package:eraya_hr_mobile/core/network/api_client.dart';
import 'package:eraya_hr_mobile/core/ui/format.dart';
import 'package:eraya_hr_mobile/core/ui/theme.dart';
import 'package:eraya_hr_mobile/features/requests/remote_work_page.dart';
import 'package:eraya_hr_mobile/features/requests/requests_repository.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';

void main() {
  test('path keputusan WFH / WFA', () {
    expect(ReqType.decidePath(ReqType.remoteWork, 'x', true), '/api/v1/remote-work-requests/x/approve');
  });

  testWidgets('alasan wajib, lalu kirim dan tampilkan galat server', (tester) async {
    final sent = <http.Request>[];
    final api = ApiClient(
      MockClient((r) async {
        sent.add(r);
        return http.Response('{"error":{"code":"HR-ATT-017","message":"Tanggal bentrok."}}', 409);
      }),
    );
    await tester.pumpWidget(
      MaterialApp(
        theme: buildTheme(ErayaTokens.light),
        home: RemoteWorkPage(api: api),
      ),
    );
    await tester.pumpAndSettle();
    await tester.tap(find.text('Kirim pengajuan'));
    await tester.pumpAndSettle();
    expect(find.text('Alasan wajib diisi.'), findsOneWidget);
    expect(sent, isEmpty);

    await tester.tap(find.text('Di mana saja (WFA)'));
    await tester.enterText(find.byType(TextField), 'Dinas luar');
    await tester.tap(find.text('Kirim pengajuan'));
    await tester.pumpAndSettle();
    final today = ymd(DateTime.now());
    expect(sent.single.url.path, '/api/mobile/v1/me/remote-work-requests');
    expect(jsonDecode(sent.single.body), {
      'kind': 'wfa',
      'start_date': today,
      'end_date': today,
      'reason': 'Dinas luar',
    });
    expect(find.text('Tanggal bentrok.'), findsOneWidget);
  });
}
