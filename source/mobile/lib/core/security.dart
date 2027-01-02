import 'package:flutter/foundation.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import 'config/app_config.dart';

/// Pemeriksaan keamanan perangkat (kanal native di MainActivity.kt).
class DeviceSecurity {
  static const _ch = MethodChannel('id.eraya.hr/security');

  /// Opsi pengembang Android aktif (pintu masuk lokasi palsu/USB debugging). Platform lain = false.
  static Future<bool> developerOptions() async {
    try {
      return await _ch.invokeMethod<bool>('developerOptions') ?? false;
    } on MissingPluginException {
      return false;
    } on PlatformException {
      return false;
    }
  }
}

/// Menutup aplikasi bila Opsi pengembang aktif. Dicek saat mulai dan setiap kembali ke aplikasi.
/// Build debug (`flutter run`) dan APK uji (`ALLOW_DEV_OPTIONS`) dikecualikan.
class SecurityGate extends StatefulWidget {
  const SecurityGate({super.key, required this.child, this.enforce = !kDebugMode && !AppConfig.allowDevOptions});

  final Widget child;
  final bool enforce;

  @override
  State<SecurityGate> createState() => _SecurityGateState();
}

class _SecurityGateState extends State<SecurityGate> with WidgetsBindingObserver {
  bool _blocked = false;

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addObserver(this);
    _check();
  }

  @override
  void dispose() {
    WidgetsBinding.instance.removeObserver(this);
    super.dispose();
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    if (state == AppLifecycleState.resumed) _check();
  }

  Future<void> _check() async {
    if (!widget.enforce) return;
    final on = await DeviceSecurity.developerOptions();
    if (mounted && on != _blocked) setState(() => _blocked = on);
  }

  @override
  Widget build(BuildContext context) {
    if (!_blocked) return widget.child;
    return Stack(
      children: [
        widget.child,
        const Positioned.fill(child: ModalBarrier(dismissible: false, color: Colors.black54)),
        Center(
          child: AlertDialog(
            icon: const Icon(Icons.gpp_bad_outlined, size: 40),
            title: const Text('Opsi pengembang aktif'),
            content: const Text(
              'Demi keamanan presensi, Eraya HR tidak bisa dipakai saat Opsi pengembang (Developer options) aktif. '
              'Matikan di Pengaturan → Sistem → Opsi pengembang, lalu buka aplikasi lagi.',
            ),
            actions: [
              FilledButton(onPressed: () => SystemNavigator.pop(), child: const Text('Tutup aplikasi')),
            ],
          ),
        ),
      ],
    );
  }
}
