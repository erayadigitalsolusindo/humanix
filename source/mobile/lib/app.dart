import 'package:flutter/material.dart';

import 'core/security.dart';
import 'core/storage/token_store.dart';
import 'core/ui/theme.dart';
import 'features/auth/login_page.dart';
import 'features/shell/shell_page.dart';

class ErayaHrApp extends StatelessWidget {
  const ErayaHrApp({super.key, this.home});

  /// Untuk tes: ganti layar awal.
  final Widget? home;

  @override
  Widget build(BuildContext context) {
    return ValueListenableBuilder<ThemeMode>(
      valueListenable: ThemeController.mode,
      builder: (context, mode, _) => MaterialApp(
        title: 'Eraya HR',
        debugShowCheckedModeBanner: false,
        theme: buildTheme(ErayaTokens.light),
        darkTheme: buildTheme(ErayaTokens.dark),
        themeMode: mode,
        themeAnimationDuration: const Duration(milliseconds: 350),
        // Font HP "Besar/Sangat besar" merusak tata letak; ukuran kecil tetap dihormati.
        builder: (context, child) =>
            SecurityGate(child: MediaQuery.withClampedTextScaling(maxScaleFactor: 1.0, child: child!)),
        home: home ?? (TokenStore.hasSession ? const ShellPage() : const LoginPage()),
      ),
    );
  }
}
