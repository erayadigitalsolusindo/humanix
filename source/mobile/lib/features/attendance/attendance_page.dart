import 'dart:convert';
import 'dart:io';

import 'package:camera/camera.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:geolocator/geolocator.dart';
import 'package:image_picker/image_picker.dart';

import '../../core/face/face_engine.dart';
import '../../core/face/liveness.dart';
import '../../core/network/api_client.dart';
import '../../core/session.dart';
import '../../core/ui/format.dart';
import '../../core/ui/theme.dart';
import '../../core/ui/widgets.dart';
import '../face/face_enroll_page.dart';
import 'attendance_repository.dart';
import 'punch_cards.dart';

/// Absen selfie + GPS. Layar kamera selalu gelap (`.dark-ui`) di kedua mode.
class AttendancePage extends StatelessWidget {
  const AttendancePage({super.key});

  @override
  Widget build(BuildContext context) {
    return Theme(
      data: buildTheme(ErayaTokens.camera(context.tk)),
      child: AnnotatedRegion<SystemUiOverlayStyle>(
        value: SystemUiOverlayStyle.light,
        child: _AttendanceView(appTokens: context.tk),
      ),
    );
  }
}

class _AttendanceView extends StatefulWidget {
  const _AttendanceView({required this.appTokens});

  /// Token tema aplikasi (terang/gelap) untuk kartu popup; layar kamera sendiri selalu gelap.
  final ErayaTokens appTokens;

  @override
  State<_AttendanceView> createState() => _AttendanceViewState();
}

class _AttendanceViewState extends State<_AttendanceView> with SingleTickerProviderStateMixin, WidgetsBindingObserver {
  final _repo = AttendanceRepository();
  final _picker = ImagePicker();
  // Pratinjau kamera depan langsung; null = tidak tersedia → pakai aplikasi kamera (image_picker).
  CameraController? _cam;
  late final _scan = AnimationController(vsync: this, duration: const Duration(milliseconds: 2200))
    ..repeat(reverse: true);

  Map<String, dynamic>? _today;
  bool _loading = true;
  bool _busy = false;
  String? _error;
  String? _message;
  String? _action;
  // Hasil cek lokasi awal: jarak ke lokasi presensi terdekat.
  String? _locName;
  double? _distance;
  int? _radius;
  String? _locError;
  bool _selfieOk = false;
  Position? _pos; // posisi terakhir, ditampilkan sebagai lat,long

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addObserver(this);
    _initCamera();
    _load();
    FaceEngine.warmUp().ignore();
    _repo.faceEnrolled().ignore();
  }

  @override
  void dispose() {
    WidgetsBinding.instance.removeObserver(this);
    _cam?.dispose();
    _scan.dispose();
    super.dispose();
  }

  // Kamera harus dilepas saat aplikasi ke latar belakang (Android), lalu dibuka lagi.
  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    if (state == AppLifecycleState.inactive) {
      final c = _cam;
      if (mounted) setState(() => _cam = null);
      c?.dispose();
    } else if (state == AppLifecycleState.resumed && _cam == null) {
      _initCamera();
    }
  }

  Future<void> _initCamera() async {
    try {
      final cams = await availableCameras();
      if (cams.isEmpty) return;
      final front = cams.firstWhere((c) => c.lensDirection == CameraLensDirection.front, orElse: () => cams.first);
      // medium (~480p) cukup untuk selfie dan di bawah batas ukuran foto server.
      final c = CameraController(
        front,
        ResolutionPreset.medium,
        enableAudio: false,
        // Aliran gambar untuk liveness (ML Kit): nv21 di Android, bgra8888 di iOS. Foto tetap JPEG.
        imageFormatGroup: Platform.isAndroid ? ImageFormatGroup.nv21 : ImageFormatGroup.bgra8888,
      );
      await c.initialize();
      if (!mounted) {
        await c.dispose();
        return;
      }
      setState(() => _cam = c);
    } catch (_) {
      // Izin ditolak / tanpa kamera: tetap bisa absen lewat aplikasi kamera.
    }
  }

  bool get _camReady => _cam?.value.isInitialized == true;

  Future<void> _load() async {
    setState(() {
      _loading = true;
      _error = null;
    });
    try {
      final data = await _repo.today();
      if (mounted) setState(() => _today = data);
      _precheck();
    } on ApiException catch (e) {
      if (mounted) setState(() => _error = e.message);
    } catch (_) {
      if (mounted) setState(() => _error = 'Gagal memuat data presensi.');
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  List<Map<String, dynamic>> get _locs => ((_today?['locations'] as List?) ?? const []).map(asMap).toList();

  Future<void> _precheck() async {
    try {
      final pos = await _position();
      _measure(pos);
    } on _FlowError catch (e) {
      if (mounted) setState(() => _locError = e.message);
    } catch (_) {
      if (mounted) setState(() => _locError = 'Lokasi belum terbaca.');
    }
  }

  void _measure(Position pos) {
    if (!mounted) return;
    _pos = pos;
    if (_locs.isEmpty) {
      setState(() {
        _locName = 'Lokasi bebas';
        _distance = null;
        _locError = null;
      });
      return;
    }
    Map<String, dynamic>? best;
    var bestD = double.infinity;
    for (final l in _locs) {
      final d = Geolocator.distanceBetween(
        pos.latitude,
        pos.longitude,
        (l['latitude'] as num).toDouble(),
        (l['longitude'] as num).toDouble(),
      );
      if (d < bestD) {
        bestD = d;
        best = l;
      }
    }
    setState(() {
      _locName = '${best?['name']}';
      _distance = bestD;
      _radius = (best?['radius_m'] as num?)?.toInt();
      _locError = null;
    });
  }

  Future<Position> _position() async {
    if (!await Geolocator.isLocationServiceEnabled()) {
      throw const _FlowError('Layanan lokasi (GPS) tidak aktif. Aktifkan lalu coba lagi.');
    }
    var perm = await Geolocator.checkPermission();
    if (perm == LocationPermission.denied) {
      perm = await Geolocator.requestPermission();
    }
    if (perm == LocationPermission.denied || perm == LocationPermission.deniedForever) {
      throw const _FlowError('Izin lokasi ditolak. Buka pengaturan aplikasi untuk mengizinkan lokasi.');
    }
    return Geolocator.getCurrentPosition(locationSettings: const LocationSettings(accuracy: LocationAccuracy.high));
  }

  Future<String> _selfie() async {
    final cam = _cam;
    if (cam != null && cam.value.isInitialized) {
      final shot = await cam.takePicture();
      await cam.pausePreview(); // bekukan gambar seperti kamera sungguhan
      final bytes = await shot.readAsBytes();
      if (bytes.isEmpty) throw const _FlowError('Foto selfie gagal diambil.');
      return 'data:image/jpeg;base64,${base64Encode(bytes)}';
    }
    final file = await _picker.pickImage(
      source: ImageSource.camera,
      preferredCameraDevice: CameraDevice.front,
      imageQuality: 60,
      maxWidth: 720,
    );
    if (file == null) {
      throw const _FlowError('Selfie dibatalkan.');
    }
    final Uint8List bytes = await file.readAsBytes();
    if (bytes.isEmpty) {
      throw const _FlowError('Foto selfie gagal diambil.');
    }
    return 'data:image/jpeg;base64,${base64Encode(bytes)}';
  }

  Future<GpsCheck> _gps() async {
    final pos = await _position();
    _measure(pos);
    return GpsCheck(pos, _locs, workAnywhere: _today?['work_anywhere'] == true);
  }

  Future<void> _askEnroll() async {
    final go = await showDialog<bool>(
      context: context,
      builder: (ctx) => Theme(
        data: buildTheme(widget.appTokens),
        child: AlertDialog(
          icon: const Icon(Icons.face_retouching_natural_rounded, size: 36),
          title: const Text('Wajah belum terdaftar'),
          content: const Text('Presensi memakai verifikasi wajah. Daftarkan wajah Anda sekali, lalu absen seperti biasa.'),
          actions: [
            TextButton(onPressed: () => Navigator.pop(ctx, false), child: const Text('Nanti')),
            FilledButton(onPressed: () => Navigator.pop(ctx, true), child: const Text('Daftar wajah')),
          ],
        ),
      ),
    );
    if (go != true || !mounted) return;
    // Lepas kamera dulu: halaman daftar wajah membuka kamera sendiri.
    final c = _cam;
    setState(() => _cam = null);
    await c?.dispose();
    if (!mounted) return;
    await Navigator.of(context).push(MaterialPageRoute(builder: (_) => const FaceEnrollPage()));
    if (mounted) _initCamera();
  }

  /// Alur absen: cek GPS (kartu) → liveness + verifikasi wajah → kirim → popup hasil.
  Future<void> _punch(bool isCheckIn) async {
    setState(() {
      _busy = true;
      _error = null;
      _message = null;
      _selfieOk = false;
      _action = 'Mengambil lokasi…';
    });
    try {
      final first = await _gps();
      if (!mounted) return;
      final gps = await showGpsCheck(context, tokens: widget.appTokens, initial: first, refresh: _gps);
      if (gps == null || !mounted) return;
      if (Session.faceEnrolled == false) return await _askEnroll();
      String selfie;
      List<double>? embedding;
      if (_camReady) {
        final hint = ValueNotifier<String>('Hadap lurus ke kamera');
        hint.addListener(() {
          if (mounted) setState(() => _action = hint.value);
        });
        setState(() => _action = hint.value);
        final (shot, e) = await livenessCapture(_cam!, hint);
        await _cam?.pausePreview(); // bekukan gambar seperti kamera sungguhan
        selfie = 'data:image/jpeg;base64,${base64Encode(await shot.readAsBytes())}';
        embedding = e;
      } else {
        if (Session.faceEnrolled == true) {
          throw const _FlowError('Kamera tidak bisa dibuka. Verifikasi wajah butuh kamera depan.');
        }
        setState(() => _action = 'Ambil selfie…');
        selfie = await _selfie();
      }
      setState(() {
        _selfieOk = true;
        _action = 'Mengirim presensi…';
      });
      final body = {
        'latitude': gps.pos.latitude,
        'longitude': gps.pos.longitude,
        'accuracy_m': gps.pos.accuracy,
        'selfie': selfie,
        'face_embedding': ?embedding,
        'is_mocked': gps.mocked,
      };
      final rec = await _repo.punch(isCheckIn, body);
      HapticFeedback.heavyImpact();
      if (mounted) {
        await showPunchResult(
          context,
          tokens: widget.appTokens,
          isCheckIn: isCheckIn,
          record: rec,
          gps: gps,
          faceVerified: embedding != null,
        );
      }
      await _load();
    } on _FlowError catch (e) {
      if (mounted) setState(() => _error = e.message);
    } on FaceError catch (e) {
      if (mounted) setState(() => _error = e.message);
    } on ApiException catch (e) {
      if (mounted) setState(() => _error = e.message);
    } catch (_) {
      if (mounted) setState(() => _error = 'Presensi gagal. Coba lagi.');
    } finally {
      if (_cam?.value.isPreviewPaused == true) await _cam?.resumePreview();
      if (mounted) {
        setState(() {
          _busy = false;
          _action = null;
        });
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final t = context.tk;
    final rec = _today?['record'] is Map ? asMap(_today!['record']) : null;
    final checkedIn = rec?['check_in_at'] != null;
    final checkedOut = rec?['check_out_at'] != null;
    final done = checkedIn && checkedOut;
    final offline = _today?['offline'] == true;
    final pending = rec?['pending'] == true;
    final shift = _today?['shift'] is Map ? asMap(_today!['shift']) : null;

    // Lokasi: WFH bila diizinkan bebas lokasi dan berada di luar radius kantor (atau belum ada kantor).
    final wfh = _today?['work_anywhere'] == true;
    final inside = _distance == null || _radius == null || _distance! <= _radius!;
    final atHome = wfh && (_locs.isEmpty || !inside);
    final coords = _pos == null ? null : '${_pos!.latitude.toStringAsFixed(6)}, ${_pos!.longitude.toStringAsFixed(6)}';
    final dist = _distance == null
        ? null
        : _distance! < 1000
        ? '${_distance!.round()} m'
        : '${(_distance! / 1000).toStringAsFixed(1)} km';
    final (String locTitle, String? locSub, StatusPill locPill) = _locError != null
        ? ('Lokasi belum terbaca', _locError, const StatusPill(StatusKind.warn, 'GPS'))
        : _pos == null
        ? ('Membaca lokasi…', null, const StatusPill(StatusKind.waiting, 'Memeriksa'))
        : atHome
        ? ('Work From Home', coords, const StatusPill(StatusKind.ok, 'WFH'))
        : _locs.isEmpty
        ? ('Bebas lokasi', coords, const StatusPill(StatusKind.ok, 'Bebas'))
        : (
            _locName ?? 'Kantor',
            [coords, if (dist != null) '$dist dari kantor'].join(' · '),
            inside ? const StatusPill(StatusKind.ok, 'Dalam radius') : const StatusPill(StatusKind.fail, 'Luar radius'),
          );

    final title = done ? 'Presensi selesai' : (checkedIn ? 'Absen pulang' : 'Absen masuk');
    final frameColor = _error != null ? t.fail : (_message != null ? t.ok : Colors.white);

    return Scaffold(
      backgroundColor: t.coal,
      body: SafeArea(
        child: Padding(
          padding: const EdgeInsets.fromLTRB(16, 8, 16, 16),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              // Kepala: kembali + judul + tanggal/shift.
              Row(
                children: [
                  IconBtn(
                    Icons.arrow_back_rounded,
                    scrim: true,
                    tooltip: 'Kembali',
                    onTap: () => Navigator.of(context).maybePop(),
                  ),
                  const SizedBox(width: 12),
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(title, style: const TextStyle(fontWeight: FontWeight.w800, fontSize: 18)),
                        Text(
                          [
                            if (_today?['date'] != null) ymdShort(_today!['date']),
                            shift == null ? 'Shift belum diatur' : 'Shift ${shift['start_time']}–${shift['end_time']}',
                          ].join(' · '),
                          style: mutedXs(context).copyWith(fontFeatures: tabular),
                        ),
                      ],
                    ),
                  ),
                  if (offline) const StatusPill(StatusKind.warn, 'Offline'),
                ],
              ),
              const SizedBox(height: 14),
              // Jendela kamera 3:4 dengan pemandu wajah.
              Expanded(
                child: Center(
                  child: AspectRatio(
                    aspectRatio: 3 / 4,
                    child: ClipRRect(
                      borderRadius: BorderRadius.circular(24),
                      child: Stack(
                        fit: StackFit.expand,
                        children: [
                          if (_camReady)
                            _CameraFill(_cam!)
                          else
                            DecoratedBox(
                              decoration: const BoxDecoration(
                                gradient: RadialGradient(
                                  center: Alignment(0, -.2),
                                  radius: .9,
                                  colors: [Color(0xFF2C2E31), Color(0xFF111214)],
                                ),
                              ),
                              child: Center(
                                child: Column(
                                  mainAxisSize: MainAxisSize.min,
                                  children: [
                                    Icon(Icons.photo_camera_front_outlined, size: 40, color: t.muted),
                                    const SizedBox(height: 8),
                                    Text('Kamera dibuka saat absen', style: mutedXs(context)),
                                  ],
                                ),
                              ),
                            ),
                          AnimatedBuilder(
                            animation: _scan,
                            builder: (_, _) => CustomPaint(
                              painter: _GuidePainter(
                                color: frameColor,
                                accent: t.ember2,
                                scan: _busy || _loading ? _scan.value : null,
                              ),
                            ),
                          ),
                          if (_busy || _selfieOk)
                            Positioned(
                              top: 12,
                              left: 0,
                              right: 0,
                              child: Center(
                                child: _scrimChip(
                                  context,
                                  dot: _busy ? t.bad : t.ok,
                                  text: _busy ? (_action ?? 'Memproses…') : 'Selfie diambil',
                                ),
                              ),
                            ),
                          if (!_busy && !done)
                            Positioned(
                              bottom: 12,
                              left: 0,
                              right: 0,
                              child: Center(
                                child: _scrimChip(
                                  context,
                                  text: _camReady ? 'Posisikan wajah di dalam oval' : 'Gunakan kamera depan',
                                ),
                              ),
                            ),
                        ],
                      ),
                    ),
                  ),
                ),
              ),
              const SizedBox(height: 12),
              AnimatedSize(
                duration: const Duration(milliseconds: 200),
                child: _error != null
                    ? Padding(padding: const EdgeInsets.only(bottom: 10), child: Banner2(_error!))
                    : _message != null
                    ? Padding(
                        padding: const EdgeInsets.only(bottom: 10),
                        child: Banner2(_message!, kind: StatusKind.ok),
                      )
                    : const SizedBox(width: double.infinity),
              ),
              // Ringkasan: lokasi + jam masuk/pulang.
              Container(
                decoration: BoxDecoration(
                  color: t.card,
                  borderRadius: BorderRadius.circular(18),
                  border: Border.all(color: t.line),
                ),
                child: Column(
                  children: [
                    _infoRow(
                      context,
                      atHome ? Icons.home_work_outlined : Icons.place_outlined,
                      locTitle,
                      locSub,
                      locPill,
                    ),
                    Divider(height: 1, color: t.line),
                    _infoRow(
                      context,
                      Icons.schedule_rounded,
                      'Masuk ${timeOf(rec?['check_in_at'])}  ·  Pulang ${timeOf(rec?['check_out_at'])}',
                      null,
                      pending
                          ? const StatusPill(StatusKind.waiting, 'Menunggu kirim')
                          : rec?['check_in_status'] == 'late'
                          ? StatusPill(StatusKind.warn, 'Telat ${rec?['late_minutes']}m')
                          : done
                          ? const StatusPill(StatusKind.ok, 'Lengkap')
                          : checkedIn
                          ? const StatusPill(StatusKind.ok, 'Hadir')
                          : const StatusPill(StatusKind.waiting, 'Belum absen'),
                    ),
                  ],
                ),
              ),
              const SizedBox(height: 12),
              PrimaryButton(
                done ? 'Presensi hari ini lengkap' : title,
                icon: done ? Icons.check_rounded : (checkedIn ? Icons.logout_rounded : Icons.login_rounded),
                busy: _busy,
                onPressed: done || _loading ? null : () => _punch(!checkedIn),
              ),
            ],
          ),
        ),
      ),
    );
  }

  Widget _scrimChip(BuildContext context, {Color? dot, required String text}) {
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 11, vertical: 6),
      decoration: BoxDecoration(color: Colors.black.withValues(alpha: .5), borderRadius: BorderRadius.circular(999)),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          if (dot != null) ...[
            Container(
              width: 7,
              height: 7,
              decoration: BoxDecoration(color: dot, shape: BoxShape.circle),
            ),
            const SizedBox(width: 6),
          ],
          Flexible(
            child: Text(
              text,
              style: const TextStyle(fontSize: 12, fontWeight: FontWeight.w600, color: Colors.white),
            ),
          ),
        ],
      ),
    );
  }

  Widget _infoRow(BuildContext context, IconData icon, String title, String? sub, Widget pill) {
    final t = context.tk;
    return Padding(
      padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 11),
      child: Row(
        children: [
          Icon(icon, size: 20, color: t.muted),
          const SizedBox(width: 12),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  title,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: const TextStyle(fontSize: 13, fontWeight: FontWeight.w700, fontFeatures: tabular),
                ),
                if (sub != null && sub.isNotEmpty)
                  Text(
                    sub,
                    maxLines: 2,
                    overflow: TextOverflow.ellipsis,
                    style: mutedXs(context).copyWith(fontFeatures: tabular),
                  ),
              ],
            ),
          ),
          const SizedBox(width: 8),
          pill,
        ],
      ),
    );
  }
}

/// Pratinjau kamera memenuhi jendela (crop, bukan letterbox) dalam orientasi potret.
class _CameraFill extends StatelessWidget {
  const _CameraFill(this.cam);
  final CameraController cam;

  @override
  Widget build(BuildContext context) {
    final ps = cam.value.previewSize; // lanskap: width > height
    if (ps == null) return CameraPreview(cam);
    return FittedBox(
      fit: BoxFit.cover,
      clipBehavior: Clip.hardEdge,
      child: SizedBox(width: ps.height, height: ps.width, child: CameraPreview(cam)),
    );
  }
}

/// Pemandu wajah: oval tipis + sudut bingkai; garis pindai saat memproses.
class _GuidePainter extends CustomPainter {
  _GuidePainter({required this.color, required this.accent, this.scan});

  final Color color, accent;
  final double? scan;

  @override
  void paint(Canvas canvas, Size size) {
    final face = Rect.fromCenter(
      center: Offset(size.width / 2, size.height * .45),
      width: size.width * .58,
      height: size.height * .56,
    );
    // Gelapkan di luar oval agar fokus ke wajah.
    canvas.drawPath(
      Path.combine(PathOperation.difference, Path()..addRect(Offset.zero & size), Path()..addOval(face)),
      Paint()..color = Colors.black.withValues(alpha: .35),
    );
    canvas.drawOval(
      face,
      Paint()
        ..color = color.withValues(alpha: .9)
        ..style = PaintingStyle.stroke
        ..strokeWidth = 2,
    );
    // Sudut bingkai.
    const m = 16.0, l = 26.0;
    final corner = Paint()
      ..color = Colors.white.withValues(alpha: .85)
      ..style = PaintingStyle.stroke
      ..strokeWidth = 3
      ..strokeCap = StrokeCap.round;
    final w = size.width, h = size.height;
    for (final (x, y, dx, dy) in [
      (m, m, 1.0, 1.0),
      (w - m, m, -1.0, 1.0),
      (m, h - m, 1.0, -1.0),
      (w - m, h - m, -1.0, -1.0),
    ]) {
      canvas.drawLine(Offset(x, y), Offset(x + l * dx, y), corner);
      canvas.drawLine(Offset(x, y), Offset(x, y + l * dy), corner);
    }
    if (scan != null) {
      final y = face.top + face.height * (.15 + .7 * Curves.easeInOut.transform(scan!));
      final x0 = face.left, x1 = face.right;
      canvas.drawLine(
        Offset(x0, y),
        Offset(x1, y),
        Paint()
          ..strokeWidth = 2
          ..shader = LinearGradient(colors: [accent.withValues(alpha: 0), accent, accent.withValues(alpha: 0)])
              .createShader(Rect.fromLTRB(x0, y - 1, x1, y + 1)),
      );
    }
  }

  @override
  bool shouldRepaint(_GuidePainter o) => o.scan != scan || o.color != color;
}

class _FlowError implements Exception {
  const _FlowError(this.message);
  final String message;
}
