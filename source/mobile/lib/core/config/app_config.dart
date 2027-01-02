/// Konfigurasi aplikasi mobile Eraya HR.
///
/// Alamat API dapat diganti saat build:
/// `flutter run --dart-define=API_BASE_URL=http://192.168.1.10:8084`
class AppConfig {
  // 10.0.2.2 adalah localhost host dari emulator Android.
  static const String apiBaseUrl = String.fromEnvironment('API_BASE_URL', defaultValue: 'http://10.0.2.2:8084');

  /// Hanya untuk APK uji: `--dart-define=ALLOW_DEV_OPTIONS=true` mematikan cek Opsi pengembang.
  /// Jangan dipakai untuk APK yang dibagikan ke karyawan.
  static const bool allowDevOptions = bool.fromEnvironment('ALLOW_DEV_OPTIONS');
}
