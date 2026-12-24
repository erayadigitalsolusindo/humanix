import 'dart:convert';

import 'package:eraya_hr_mobile/core/network/api_client.dart';
import 'package:eraya_hr_mobile/core/ui/format.dart';
import 'package:eraya_hr_mobile/core/ui/theme.dart';
import 'package:eraya_hr_mobile/features/kpi/kpi_page.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';

Map<String, dynamic> _eval(String id, String period, num score, String grade, String note) => {
  'id': id,
  'period': period,
  'total_score': score,
  'grade': grade,
  'note': note,
  'items': [
    {
      'indicator_name': 'Kehadiran',
      'unit': '%',
      'weight': 30,
      'target': 100,
      'actual': 90.48,
      'direction': 'higher',
      'score': 90,
      'note': '',
    },
    {
      'indicator_name': 'Waktu tunggu',
      'unit': 'menit',
      'weight': 20,
      'target': 15,
      'actual': 20,
      'direction': 'lower',
      'score': 75,
      'note': '',
    },
    {
      'indicator_name': 'Kerja sama',
      'unit': '',
      'weight': 10,
      'target': null,
      'actual': null,
      'direction': 'higher',
      'score': 85,
      'note': 'Baik',
    },
  ],
};

Future<void> _pump(WidgetTester tester, http.Response res) async {
  tester.view.physicalSize = const Size(400, 1600);
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.reset);
  final api = ApiClient(MockClient((_) async => res));
  await tester.pumpWidget(
    MaterialApp(
      theme: buildTheme(ErayaTokens.light),
      home: KpiPage(api: api),
    ),
  );
  await tester.pumpAndSettle();
}

void main() {
  test('label periode KPI', () {
    expect(periodLabel('2026-11'), 'Nov 2026');
    expect(periodLabel('2026-Q4'), 'Triwulan 4 2026');
    expect(periodLabel('2026-S2'), 'Semester 2 2026');
    expect(periodLabel('2026'), '2026');
  });

  testWidgets('rincian periode terbaru, lalu ganti periode dari riwayat', (tester) async {
    final items = [_eval('b', '2026-11', 88.13, 'B', 'Pertahankan'), _eval('a', '2026-10', 65, 'D', 'Perlu pembinaan')];
    await _pump(tester, http.Response(jsonEncode({'items': items}), 200));
    expect(find.text('88,13'), findsOneWidget);
    expect(find.text('Realisasi 90,48% · Target min 100% · Bobot 30'), findsOneWidget);
    expect(find.text('Realisasi 20 menit · Target maks 15 menit · Bobot 20'), findsOneWidget);
    expect(find.text('Bobot 10'), findsOneWidget);
    expect(find.text('Pertahankan'), findsOneWidget);

    await tester.tap(find.text('Okt 2026'));
    await tester.pumpAndSettle();
    expect(find.text('Perlu pembinaan'), findsOneWidget);
    expect(find.text('Pertahankan'), findsNothing);
  });

  testWidgets('kosong dan galat', (tester) async {
    await _pump(tester, http.Response('{"items":[]}', 200));
    expect(find.text('Belum ada penilaian KPI untuk Anda.'), findsOneWidget);
    await tester.pumpWidget(const SizedBox());
    await _pump(tester, http.Response('{"error":{"code":"HR-EMP-004","message":"Akun belum tertaut."}}', 403));
    expect(find.text('Akun belum tertaut.'), findsOneWidget);
    expect(find.text('Belum ada penilaian KPI untuk Anda.'), findsNothing);
  });
}
