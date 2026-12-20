import 'package:flutter/material.dart';

import 'app.dart';
import 'core/storage/token_store.dart';

Future<void> main() async {
  WidgetsFlutterBinding.ensureInitialized();
  await TokenStore.load();
  runApp(const ErayaHrApp());
}
