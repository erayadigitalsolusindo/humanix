import 'package:flutter/material.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';

/// Token warna diambil persis dari variabel CSS `Eraya HR Mobile - Final.html`
/// (terang "Hijau Pinus", gelap "Ember"). Jangan menambah warna di luar daftar ini.
@immutable
class ErayaTokens extends ThemeExtension<ErayaTokens> {
  const ErayaTokens({
    required this.isLight,
    required this.ink,
    required this.coal,
    required this.card,
    required this.line,
    required this.ember,
    required this.ember2,
    required this.emberDeep,
    required this.onEmber,
    required this.cream,
    required this.muted,
    required this.ok,
    required this.warn,
    required this.bad,
    required this.fail,
    required this.info,
  });

  final bool isLight;
  final Color ink, coal, card, line, ember, ember2, emberDeep, onEmber, cream, muted;
  final Color ok, warn, bad, fail, info;

  static const light = ErayaTokens(
    isLight: true,
    ink: Color(0xFFFFFFFF),
    coal: Color(0xFFEFF3F1),
    card: Color(0xFFFFFFFF),
    line: Color(0xFFD9E1DD),
    ember: Color(0xFF0E5E57),
    ember2: Color(0xFF3C9A8B),
    emberDeep: Color(0xFF073B36),
    onEmber: Color(0xFFFFFFFF),
    cream: Color(0xFF13201C),
    muted: Color(0xFF5F6E69),
    ok: Color(0xFF2E8F3E),
    warn: Color(0xFFA86200),
    bad: Color(0xFFD4231C),
    fail: Color(0xFF9E1B45),
    info: Color(0xFF5C6770),
  );

  static const dark = ErayaTokens(
    isLight: false,
    ink: Color(0xFF0C0C0E),
    coal: Color(0xFF141417),
    card: Color(0xFF1C1C21),
    line: Color(0xFF2A2A31),
    ember: Color(0xFFFF6A1F),
    ember2: Color(0xFFFFB35C),
    emberDeep: Color(0xFFB83A08),
    onEmber: Color(0xFF160800),
    cream: Color(0xFFF6EFE6),
    muted: Color(0xFF8E8A94),
    ok: Color(0xFF6BD488),
    warn: Color(0xFFF2D544),
    bad: Color(0xFFFF4D4D),
    fail: Color(0xFFEE6A93),
    info: Color(0xFFA39FA8),
  );

  /// Nilai `.dark-ui`: layar kamera selalu gelap di kedua mode.
  /// Aksen (ember) tetap ikut mode aktif; teks, kartu, garis, dan status memakai nilai `.dark-ui`.
  static ErayaTokens camera(ErayaTokens t) => ErayaTokens(
    isLight: false,
    ink: dark.ink,
    coal: const Color(0xFF0B0C0D),
    card: dark.card,
    line: dark.line,
    ember: t.ember,
    ember2: t.ember2,
    emberDeep: t.emberDeep,
    onEmber: t.onEmber,
    cream: dark.cream,
    muted: const Color(0xFFA9A4AE),
    ok: dark.ok,
    warn: dark.warn,
    bad: dark.bad,
    fail: dark.fail,
    info: dark.info,
  );

  // color-mix(in srgb, X n%, transparent) = X dengan alfa n%.
  Color soft(Color c, [double pct = .14]) => c.withValues(alpha: pct);
  Color get okSoft => soft(ok);
  Color get warnSoft => soft(warn, .15);
  Color get badSoft => soft(bad);
  Color get failSoft => soft(fail);
  Color get infoSoft => soft(info, .16);
  Color get emberSoft => soft(ember);

  /// Permukaan netral (`.tile.n`, `.p-n`, `.who`): krem 8%.
  Color get neutralBg => soft(cream, .08);

  // Mode terang: ikon/kartu non-aksi netral; pengumuman krem-aprikot (nilai literal dari CSS t-terang).
  Color get tileBg => isLight ? const Color(0xFFEEF2F0) : emberSoft;
  Color get tileFg => isLight ? const Color(0xFF3D4A46) : ember;
  Color get announceBg => isLight ? const Color(0xFFFFF7EE) : soft(ember, .18);
  Color get announceBorder => isLight ? const Color(0xFFF2DEC4) : soft(ember, .30);
  Color get announceTileBg => isLight ? const Color(0xFFFCE7CF) : emberSoft;
  Color get announceFg => isLight ? const Color(0xFFA4560E) : ember;

  LinearGradient get emberGradient =>
      LinearGradient(begin: Alignment.topLeft, end: Alignment.bottomRight, colors: [ember, ember2]);

  @override
  ErayaTokens copyWith({bool? isLight}) => ErayaTokens(
    isLight: isLight ?? this.isLight,
    ink: ink,
    coal: coal,
    card: card,
    line: line,
    ember: ember,
    ember2: ember2,
    emberDeep: emberDeep,
    onEmber: onEmber,
    cream: cream,
    muted: muted,
    ok: ok,
    warn: warn,
    bad: bad,
    fail: fail,
    info: info,
  );

  @override
  ErayaTokens lerp(ThemeExtension<ErayaTokens>? other, double t) {
    if (other is! ErayaTokens) return this;
    Color l(Color a, Color b) => Color.lerp(a, b, t)!;
    return ErayaTokens(
      isLight: t < .5 ? isLight : other.isLight,
      ink: l(ink, other.ink),
      coal: l(coal, other.coal),
      card: l(card, other.card),
      line: l(line, other.line),
      ember: l(ember, other.ember),
      ember2: l(ember2, other.ember2),
      emberDeep: l(emberDeep, other.emberDeep),
      onEmber: l(onEmber, other.onEmber),
      cream: l(cream, other.cream),
      muted: l(muted, other.muted),
      ok: l(ok, other.ok),
      warn: l(warn, other.warn),
      bad: l(bad, other.bad),
      fail: l(fail, other.fail),
      info: l(info, other.info),
    );
  }
}

extension ErayaContext on BuildContext {
  ErayaTokens get tk => Theme.of(this).extension<ErayaTokens>()!;
}

/// Angka memakai tabular figures (`.mono` di CSS).
const tabular = [FontFeature.tabularFigures()];

ThemeData buildTheme(ErayaTokens t) {
  final brightness = t.isLight ? Brightness.light : Brightness.dark;
  final scheme = ColorScheme(
    brightness: brightness,
    primary: t.ember,
    onPrimary: t.onEmber,
    secondary: t.ember2,
    onSecondary: t.onEmber,
    error: t.bad,
    onError: Colors.white,
    surface: t.card,
    onSurface: t.cream,
    onSurfaceVariant: t.muted,
    outline: t.line,
    outlineVariant: t.line,
  );
  final radius16 = BorderRadius.circular(16);
  final base = ThemeData(useMaterial3: true, brightness: brightness, fontFamily: 'PlusJakartaSans');
  return base.copyWith(
    colorScheme: scheme,
    scaffoldBackgroundColor: t.coal,
    canvasColor: t.coal,
    dividerColor: t.line,
    extensions: [t],
    textTheme: base.textTheme.apply(bodyColor: t.cream, displayColor: t.cream, fontFamily: 'PlusJakartaSans'),
    appBarTheme: AppBarTheme(
      backgroundColor: t.coal,
      foregroundColor: t.cream,
      surfaceTintColor: Colors.transparent,
      elevation: 0,
      centerTitle: false,
    ),
    cardTheme: CardThemeData(
      color: t.card,
      elevation: 0,
      margin: EdgeInsets.zero,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(22),
        side: BorderSide(color: t.line),
      ),
    ),
    inputDecorationTheme: InputDecorationTheme(
      filled: true,
      fillColor: t.card,
      labelStyle: TextStyle(color: t.muted, fontWeight: FontWeight.w600),
      floatingLabelStyle: TextStyle(color: t.muted, fontWeight: FontWeight.w600),
      hintStyle: TextStyle(color: t.muted),
      contentPadding: const EdgeInsets.symmetric(horizontal: 14, vertical: 12),
      border: OutlineInputBorder(
        borderRadius: radius16,
        borderSide: BorderSide(color: t.line),
      ),
      enabledBorder: OutlineInputBorder(
        borderRadius: radius16,
        borderSide: BorderSide(color: t.line),
      ),
      focusedBorder: OutlineInputBorder(
        borderRadius: radius16,
        borderSide: BorderSide(color: t.cream, width: 1.4),
      ),
    ),
    filledButtonTheme: FilledButtonThemeData(
      style: FilledButton.styleFrom(
        backgroundColor: t.ember,
        foregroundColor: t.onEmber,
        minimumSize: const Size.fromHeight(52),
        shape: RoundedRectangleBorder(borderRadius: radius16),
        textStyle: const TextStyle(fontWeight: FontWeight.w700, fontSize: 15, fontFamily: 'PlusJakartaSans'),
      ),
    ),
    outlinedButtonTheme: OutlinedButtonThemeData(
      style: OutlinedButton.styleFrom(
        foregroundColor: t.cream,
        minimumSize: const Size.fromHeight(52),
        side: BorderSide(color: t.line),
        shape: RoundedRectangleBorder(borderRadius: radius16),
        textStyle: const TextStyle(fontWeight: FontWeight.w700, fontSize: 15, fontFamily: 'PlusJakartaSans'),
      ),
    ),
    textButtonTheme: TextButtonThemeData(style: TextButton.styleFrom(foregroundColor: t.cream)),
    progressIndicatorTheme: ProgressIndicatorThemeData(color: t.ember, linearTrackColor: t.line),
    bottomSheetTheme: BottomSheetThemeData(
      backgroundColor: t.coal,
      surfaceTintColor: Colors.transparent,
      shape: const RoundedRectangleBorder(borderRadius: BorderRadius.vertical(top: Radius.circular(26))),
    ),
    dialogTheme: DialogThemeData(backgroundColor: t.card, surfaceTintColor: Colors.transparent),
    snackBarTheme: SnackBarThemeData(
      behavior: SnackBarBehavior.floating,
      backgroundColor: t.cream,
      contentTextStyle: TextStyle(color: t.coal, fontFamily: 'PlusJakartaSans', fontWeight: FontWeight.w600),
      shape: RoundedRectangleBorder(borderRadius: radius16),
    ),
    datePickerTheme: DatePickerThemeData(backgroundColor: t.card, surfaceTintColor: Colors.transparent),
    timePickerTheme: TimePickerThemeData(backgroundColor: t.card),
    pageTransitionsTheme: const PageTransitionsTheme(
      builders: {
        TargetPlatform.android: FadeForwardsPageTransitionsBuilder(),
        TargetPlatform.windows: FadeForwardsPageTransitionsBuilder(),
      },
    ),
  );
}

/// Pilihan tema pengguna (default ikut sistem), disimpan di penyimpanan aman perangkat.
class ThemeController {
  static final mode = ValueNotifier<ThemeMode>(ThemeMode.system);
  static const _key = 'eraya_hr.theme_mode';
  static const _storage = FlutterSecureStorage();

  static Future<void> load() async {
    try {
      final v = await _storage.read(key: _key);
      mode.value = ThemeMode.values.firstWhere((m) => m.name == v, orElse: () => ThemeMode.system);
    } catch (_) {
      // Penyimpanan tidak tersedia (mis. tes): tetap ikut sistem.
    }
  }

  static Future<void> set(ThemeMode m) async {
    mode.value = m;
    try {
      await _storage.write(key: _key, value: m.name);
    } catch (_) {}
  }

  static String label(ThemeMode m) => switch (m) {
    ThemeMode.system => 'Ikuti sistem',
    ThemeMode.light => 'Terang',
    ThemeMode.dark => 'Gelap',
  };
}
