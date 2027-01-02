import 'dart:io';

import 'package:camera/camera.dart';
import 'package:flutter/material.dart';

import '../../core/face/face_engine.dart';
import '../../core/face/liveness.dart';
import '../../core/network/api_client.dart';
import '../../core/session.dart';
import '../../core/ui/theme.dart';
import '../../core/ui/widgets.dart';
import '../attendance/attendance_repository.dart';
import 'face_guide.dart';

/// Daftar wajah untuk presensi: persetujuan biometrik → liveness → 5 foto → embedding rata-rata ke server.
/// Foto tidak dikirim; server hanya menyimpan 128 angka terenkripsi.
class FaceEnrollPage extends StatefulWidget {
  const FaceEnrollPage({super.key});

  @override
  State<FaceEnrollPage> createState() => _FaceEnrollPageState();
}

class _FaceEnrollPageState extends State<FaceEnrollPage> {
  final _repo = AttendanceRepository();
  final _hint = ValueNotifier<String>('');
  final _progress = ValueNotifier<double>(0); // gerakan 60%, lima foto 40%
  CameraController? _cam;
  bool? _enrolled;
  bool _consent = false;
  bool _busy = false;
  String? _error;
  String? _done;

  @override
  void initState() {
    super.initState();
    _load();
    FaceEngine.warmUp().ignore();
  }

  @override
  void dispose() {
    _cam?.dispose();
    _hint.dispose();
    _progress.dispose();
    super.dispose();
  }

  Future<void> _load() async {
    try {
      final v = await _repo.faceEnrolled();
      if (mounted) setState(() => _enrolled = v);
    } on ApiException catch (e) {
      if (mounted) setState(() => _error = e.message);
    }
  }

  Future<CameraController> _openCamera() async {
    if (_cam != null) return _cam!;
    final cams = await availableCameras();
    if (cams.isEmpty) throw const FaceError('Kamera tidak ditemukan.');
    final front = cams.firstWhere((c) => c.lensDirection == CameraLensDirection.front, orElse: () => cams.first);
    final c = CameraController(
      front,
      ResolutionPreset.medium,
      enableAudio: false,
      imageFormatGroup: Platform.isAndroid ? ImageFormatGroup.nv21 : ImageFormatGroup.bgra8888,
    );
    await c.initialize();
    if (mounted) setState(() => _cam = c);
    return c;
  }

  Future<void> _enroll() async {
    setState(() {
      _busy = true;
      _error = null;
      _done = null;
      _hint.value = 'Membuka kamera…';
      _progress.value = 0;
    });
    try {
      final cam = await _openCamera();
      final (_, first) = await livenessCapture(cam, _hint, onProgress: (p) => _progress.value = p * .6);
      final shots = [first];
      // Empat foto tambahan dengan sedikit variasi pose, agar templat tidak bergantung pada satu bingkai.
      const poses = ['Tahan posisi', 'Miringkan kepala sedikit', 'Dagu sedikit naik', 'Kembali hadap lurus'];
      for (var i = 2; i <= 5; i++) {
        _hint.value = '${poses[i - 2]}… foto $i dari 5';
        await Future<void>.delayed(const Duration(milliseconds: 900));
        final shot = await cam.takePicture();
        shots.add(await FaceEngine.embedFile(shot.path));
        _progress.value = .6 + (i - 1) * .1;
      }
      for (var i = 0; i < shots.length; i++) {
        for (var j = i + 1; j < shots.length; j++) {
          if (cosine(shots[i], shots[j]) < .5) {
            throw const FaceError('Hasil foto tidak konsisten. Pastikan hanya wajah Anda di kamera, lalu ulangi.');
          }
        }
      }
      final mean = List<double>.filled(shots.first.length, 0);
      for (final v in shots.map(normalize)) {
        for (var k = 0; k < v.length; k++) {
          mean[k] += v[k] / shots.length;
        }
      }
      _hint.value = 'Menyimpan…';
      await _repo.enrollFace(normalize(mean));
      if (mounted) {
        setState(() {
          _enrolled = true;
          _done = 'Wajah berhasil didaftarkan. Presensi berikutnya memakai verifikasi wajah.';
        });
      }
    } on FaceError catch (e) {
      if (mounted) setState(() => _error = e.message);
    } on ApiException catch (e) {
      if (mounted) setState(() => _error = e.message);
    } on CameraException {
      if (mounted) setState(() => _error = 'Kamera tidak bisa dibuka. Izinkan akses kamera lalu coba lagi.');
    } catch (_) {
      if (mounted) setState(() => _error = 'Pendaftaran wajah gagal. Coba lagi.');
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Future<void> _delete() async {
    final ok = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: const Text('Hapus data wajah?'),
        content: const Text('Templat wajah Anda dihapus dari server. Anda perlu mendaftar ulang sebelum presensi berikutnya.'),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx, false), child: const Text('Batal')),
          FilledButton(onPressed: () => Navigator.pop(ctx, true), child: const Text('Hapus')),
        ],
      ),
    );
    if (ok != true) return;
    setState(() => _busy = true);
    try {
      await _repo.deleteFace();
      if (mounted) {
        setState(() {
          _enrolled = false;
          _done = 'Data wajah dihapus.';
        });
      }
    } on ApiException catch (e) {
      if (mounted) setState(() => _error = e.message);
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final t = context.tk;
    final cam = _cam;
    return SubPage(
      title: 'Daftar wajah',
      kicker: 'PRESENSI',
      children: [
        if (_error != null) Banner2(_error!),
        if (_done != null) Banner2(_done!, kind: StatusKind.ok),
        if (_enrolled == null && _error == null) const Loading(),
        if (_enrolled == true && !_busy)
          RowCard(
            leading: Icon(Icons.verified_user_rounded, color: t.ok),
            title: 'Wajah sudah terdaftar',
            subtitle: 'Daftar ulang bila wajah sering tidak cocok (mis. setelah ganti kacamata).',
            trailing: const StatusPill(StatusKind.ok, 'Aktif'),
          ),
        const SizedBox(height: 12),
        AspectRatio(
          aspectRatio: 1,
          child: ClipRRect(
            borderRadius: BorderRadius.circular(24),
            child: ColoredBox(
              color: const Color(0xFF111214),
              child: Stack(
                fit: StackFit.expand,
                children: [
                  if (cam != null && cam.value.isInitialized)
                    FittedBox(
                      fit: BoxFit.cover,
                      clipBehavior: Clip.hardEdge,
                      child: SizedBox(
                        width: cam.value.previewSize?.height ?? 480,
                        height: cam.value.previewSize?.width ?? 640,
                        child: CameraPreview(cam),
                      ),
                    )
                  else
                    const Center(child: Icon(Icons.face_retouching_natural_rounded, size: 64, color: Colors.white38)),
                  if (_busy)
                    ValueListenableBuilder<double>(
                      valueListenable: _progress,
                      builder: (_, p, _) => FaceGuide(color: Colors.white, accent: t.ok, progress: p),
                    ),
                  if (_busy)
                    Positioned(
                      left: 0,
                      right: 0,
                      bottom: 14,
                      child: Center(
                        child: ValueListenableBuilder<String>(
                          valueListenable: _hint,
                          builder: (_, h, _) => Container(
                            padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 8),
                            decoration: BoxDecoration(
                              color: Colors.black.withValues(alpha: .6),
                              borderRadius: BorderRadius.circular(999),
                            ),
                            child: Text(
                              h,
                              style: const TextStyle(color: Colors.white, fontWeight: FontWeight.w700, fontSize: 14),
                            ),
                          ),
                        ),
                      ),
                    ),
                ],
              ),
            ),
          ),
        ),
        const SizedBox(height: 14),
        AppCard(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              const Text('Persetujuan data biometrik', style: TextStyle(fontWeight: FontWeight.w800)),
              const SizedBox(height: 6),
              Text(
                '• Wajah hanya dipakai untuk presensi di Eraya HR.\n'
                '• Foto wajah tidak dikirim; yang disimpan hanya 128 angka (templat) terenkripsi.\n'
                '• Anda bisa menghapusnya kapan saja di halaman ini; templat dihapus saat Anda keluar dari perusahaan.\n'
                '• Saat daftar, ikuti 3 gerakan acak (kedip, senyum, toleh, atau angguk) agar sistem tahu Anda orang sungguhan.',
                style: mutedSm(context),
              ),
              CheckboxListTile(
                contentPadding: EdgeInsets.zero,
                value: _consent,
                onChanged: _busy ? null : (v) => setState(() => _consent = v ?? false),
                controlAffinity: ListTileControlAffinity.leading,
                title: const Text('Saya setuju data wajah saya diproses untuk presensi.', style: TextStyle(fontSize: 13)),
              ),
            ],
          ),
        ),
        const SizedBox(height: 12),
        PrimaryButton(
          _enrolled == true ? 'Daftar ulang wajah' : 'Mulai daftar wajah',
          icon: Icons.face_retouching_natural_rounded,
          busy: _busy,
          onPressed: _consent && !_busy && _enrolled != null ? _enroll : null,
        ),
        if (_enrolled == true) ...[
          const SizedBox(height: 8),
          PrimaryButton(
            'Hapus data wajah',
            icon: Icons.delete_outline_rounded,
            ghost: true,
            color: t.fail,
            onPressed: _busy ? null : _delete,
          ),
        ],
        if (Session.employeeName != null)
          Padding(
            padding: const EdgeInsets.only(top: 12),
            child: Text('Akun: ${Session.employeeName}', style: mutedXs(context).copyWith(fontFeatures: tabular)),
          ),
      ],
    );
  }
}
