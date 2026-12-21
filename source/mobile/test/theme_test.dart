import 'package:eraya_hr_mobile/app.dart';
import 'package:eraya_hr_mobile/core/ui/theme.dart';
import 'package:eraya_hr_mobile/core/ui/widgets.dart';
import 'package:flutter/material.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:flutter_test/flutter_test.dart';

Widget _host(Widget child, ThemeMode mode) => MaterialApp(
  theme: buildTheme(ErayaTokens.light),
  darkTheme: buildTheme(ErayaTokens.dark),
  themeMode: mode,
  home: Scaffold(body: Center(child: child)),
);

void main() {
  setUpAll(() => FlutterSecureStorage.setMockInitialValues({}));

  test('token persis sama dengan variabel CSS Final.html', () {
    const l = ErayaTokens.light, d = ErayaTokens.dark;
    expect(
      [l.coal, l.card, l.ember, l.cream, l.warn],
      const [Color(0xFFEFF3F1), Color(0xFFFFFFFF), Color(0xFF0E5E57), Color(0xFF13201C), Color(0xFFA86200)],
    );
    expect(
      [d.coal, d.card, d.ember, d.cream, d.warn],
      const [Color(0xFF141417), Color(0xFF1C1C21), Color(0xFFFF6A1F), Color(0xFFF6EFE6), Color(0xFFF2D544)],
    );
    expect(buildTheme(l).brightness, Brightness.light);
    expect(buildTheme(d).scaffoldBackgroundColor, d.coal);
    expect(buildTheme(d).extension<ErayaTokens>(), same(d));
  });

  test('mode terang: tile netral, pengumuman krem-aprikot; gelap: tile ember-soft', () {
    expect(ErayaTokens.light.tileBg, const Color(0xFFEEF2F0));
    expect(ErayaTokens.light.announceBg, const Color(0xFFFFF7EE));
    expect(ErayaTokens.dark.tileFg, ErayaTokens.dark.ember);
  });

  test('kamera selalu gelap tapi aksen ikut mode', () {
    final c = ErayaTokens.camera(ErayaTokens.light);
    expect(c.cream, ErayaTokens.dark.cream);
    expect(c.ember, ErayaTokens.light.ember);
  });

  testWidgets('aplikasi default mengikuti tema sistem dan bisa diganti', (tester) async {
    await tester.pumpWidget(const ErayaHrApp());
    expect(tester.widget<MaterialApp>(find.byType(MaterialApp)).themeMode, ThemeMode.system);
    await tester.runAsync(() => ThemeController.set(ThemeMode.dark));
    await tester.pumpAndSettle();
    expect(tester.widget<MaterialApp>(find.byType(MaterialApp)).themeMode, ThemeMode.dark);
    await tester.runAsync(() => ThemeController.set(ThemeMode.system));
  });

  group('StatusPill', () {
    final cases = {
      StatusKind.ok: Icons.check_circle_outline_rounded,
      StatusKind.waiting: Icons.schedule_rounded,
      StatusKind.warn: Icons.warning_amber_rounded,
      StatusKind.fail: Icons.cancel_outlined,
      StatusKind.sos: Icons.report_outlined,
    };
    for (final mode in [ThemeMode.light, ThemeMode.dark]) {
      for (final e in cases.entries) {
        testWidgets('${e.key.name} (${mode.name}) = ikon + label', (tester) async {
          await tester.pumpWidget(_host(StatusPill(e.key, 'Label ${e.key.name}'), mode));
          expect(find.text('Label ${e.key.name}'), findsOneWidget);
          expect(find.byIcon(e.value), findsOneWidget);
        });
      }
    }

    testWidgets('warna mengikuti token mode aktif', (tester) async {
      await tester.pumpWidget(_host(const StatusPill(StatusKind.warn, 'Terlambat'), ThemeMode.dark));
      expect(tester.widget<Icon>(find.byIcon(Icons.warning_amber_rounded)).color, ErayaTokens.dark.warn);
      await tester.pumpWidget(_host(const StatusPill(StatusKind.warn, 'Terlambat'), ThemeMode.light));
      await tester.pumpAndSettle();
      expect(tester.widget<Icon>(find.byIcon(Icons.warning_amber_rounded)).color, ErayaTokens.light.warn);
    });

    testWidgets('Darurat = merah solid', (tester) async {
      await tester.pumpWidget(_host(const StatusPill(StatusKind.sos, 'Darurat'), ThemeMode.light));
      final box = tester.widget<Container>(
        find.ancestor(of: find.text('Darurat'), matching: find.byType(Container)).first,
      );
      expect((box.decoration as BoxDecoration).color, ErayaTokens.light.bad);
    });

    test('status API dipetakan ke label Indonesia', () {
      expect((StatusPill.api('approved').kind, StatusPill.api('approved').label), (StatusKind.ok, 'Disetujui'));
      expect(StatusPill.api('pending').kind, StatusKind.waiting);
      expect(StatusPill.api('rejected').label, 'Ditolak');
    });
  });
}
