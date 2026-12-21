import 'package:flutter/material.dart';

import 'app.dart';
import 'core/storage/token_store.dart';
import 'core/ui/theme.dart';

Future<void> main() async {
  WidgetsFlutterBinding.ensureInitialized();
  await TokenStore.load();
  await ThemeController.load();
  runApp(const ErayaHrApp());
}
