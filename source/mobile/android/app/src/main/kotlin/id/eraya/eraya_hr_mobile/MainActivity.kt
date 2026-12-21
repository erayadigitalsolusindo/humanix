package id.eraya.eraya_hr_mobile

import android.provider.Settings
import io.flutter.embedding.android.FlutterActivity
import io.flutter.embedding.engine.FlutterEngine
import io.flutter.plugin.common.MethodChannel

class MainActivity : FlutterActivity() {
    override fun configureFlutterEngine(flutterEngine: FlutterEngine) {
        super.configureFlutterEngine(flutterEngine)
        // Cek keamanan perangkat untuk presensi (lib/core/security.dart).
        MethodChannel(flutterEngine.dartExecutor.binaryMessenger, "id.eraya.hr/security").setMethodCallHandler { call, result ->
            when (call.method) {
                "developerOptions" -> result.success(
                    Settings.Global.getInt(contentResolver, Settings.Global.DEVELOPMENT_SETTINGS_ENABLED, 0) != 0
                )
                else -> result.notImplemented()
            }
        }
    }
}
