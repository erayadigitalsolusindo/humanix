import 'dart:async';
import 'dart:math' as math;

import 'package:camera/camera.dart';
import 'package:flutter/foundation.dart';
import 'package:flutter/widgets.dart' show Size;
import 'package:google_mlkit_face_detection/google_mlkit_face_detection.dart';

import 'face_engine.dart';

enum Challenge { blink, smile, turn, nod }

const challengeLabels = {
  Challenge.blink: 'Kedipkan mata',
  Challenge.smile: 'Tersenyum lebar',
  Challenge.turn: 'Toleh ke samping, lalu kembali',
  Challenge.nod: 'Anggukkan kepala, lalu kembali',
};

/// Status satu bingkai wajah dari kamera, dipakai mesin tantangan liveness.
class FaceFrame {
  const FaceFrame({required this.faces, this.leftEye, this.rightEye, this.smile, this.yaw, this.pitch});
  final int faces;
  final double? leftEye, rightEye, smile, yaw, pitch;

  factory FaceFrame.of(List<Face> fs) {
    if (fs.length != 1) return FaceFrame(faces: fs.length);
    final f = fs.first;
    return FaceFrame(
      faces: 1,
      leftEye: f.leftEyeOpenProbability,
      rightEye: f.rightEyeOpenProbability,
      smile: f.smilingProbability,
      yaw: f.headEulerAngleY,
      pitch: f.headEulerAngleX,
    );
  }
}

/// Mesin tantangan tanpa kamera (bisa diuji): beri bingkai satu per satu, selesai saat semua tantangan lolos.
/// Tiap tantangan butuh keadaan netral (mata terbuka, menghadap depan) lalu gerakan, agar foto/video diam tidak lolos.
/// Wajah hilang beberapa bingkai berturut-turut atau lebih dari satu wajah = langkah itu diulang dari netral.
/// Hilang 1–2 bingkai dimaafkan: detektor mode cepat kadang meleset sesaat saat kedip/toleh.
class ChallengeTracker {
  ChallengeTracker(this.challenges);

  final List<Challenge> challenges;
  int index = 0;
  bool _neutralSeen = false, _moved = false;
  int _missing = 0;
  static const maxMissing = 3;
  double _pitch0 = 0; // pitch saat netral; angguk diukur relatif karena sudut pegang HP beda-beda

  bool get done => index >= challenges.length;
  /// 0–1 untuk cincin di tepi wajah: tiap langkah terisi bertahap (netral → gerakan → kembali) dan mundur bila diulang.
  double get progress => done ? 1 : (index + (_moved ? 2 / 3 : _neutralSeen ? 1 / 3 : 0)) / challenges.length;
  Challenge? get current => done ? null : challenges[index];

  static List<Challenge> random(int count, [math.Random? rnd]) =>
      (List.of(Challenge.values)..shuffle(rnd ?? math.Random.secure())).take(count).toList();

  /// Kembalikan pesan petunjuk untuk layar, berawalan nomor langkah.
  String feed(FaceFrame f) {
    if (done) return 'Verifikasi gerakan selesai';
    final msg = _feed(f);
    return done ? msg : 'Langkah ${index + 1} dari ${challenges.length}: $msg';
  }

  String _feed(FaceFrame f) {
    if (f.faces > 1) {
      _neutralSeen = _moved = false;
      return 'Hanya satu wajah di depan kamera';
    }
    if (f.faces == 0) {
      if (++_missing >= maxMissing) _neutralSeen = _moved = false;
      return 'Wajah tidak terlihat';
    }
    _missing = 0;
    final eyesOpen = (f.leftEye ?? 0) > .6 && (f.rightEye ?? 0) > .6;
    final facing = (f.yaw ?? 99).abs() < 12;
    final neutral = facing && eyesOpen && (f.smile ?? 1) < .5;
    final c = challenges[index];
    if (!_neutralSeen) {
      if (c == Challenge.smile ? facing && (f.smile ?? 1) < .3 : neutral) {
        _neutralSeen = true;
        _pitch0 = f.pitch ?? 0;
      }
      return c == Challenge.smile ? 'Wajah datar, menghadap kamera' : 'Hadap lurus ke kamera';
    }
    switch (c) {
      case Challenge.blink:
        if ((f.leftEye ?? 1) < .2 && (f.rightEye ?? 1) < .2) _moved = true;
        if (_moved && eyesOpen) _next();
      case Challenge.smile:
        if ((f.smile ?? 0) > .8) _next();
      case Challenge.turn:
        if ((f.yaw ?? 0).abs() > 25) _moved = true;
        if (_moved && facing) _next();
      case Challenge.nod:
        final d = ((f.pitch ?? _pitch0) - _pitch0).abs();
        if (d > 15) _moved = true;
        if (_moved && d < 6 && facing) _next();
    }
    return done ? 'Verifikasi gerakan selesai' : challengeLabels[challenges[index]]!;
  }

  void _next() {
    index++;
    _neutralSeen = false;
    _moved = false;
  }
}

/// Menjalankan tantangan liveness pada aliran gambar kamera depan. Kamera harus memakai format nv21 (Android).
class Liveness {
  Liveness(this.cam, {this.onProgress, int count = 3}) : tracker = ChallengeTracker(ChallengeTracker.random(count));

  final CameraController cam;
  final ChallengeTracker tracker;
  final void Function(double)? onProgress;
  final hint = ValueNotifier<String>('Hadap lurus ke kamera');
  final _detector = FaceDetector(
    options: FaceDetectorOptions(enableClassification: true, performanceMode: FaceDetectorMode.fast, minFaceSize: .25),
  );

  /// Selesai saat semua tantangan lolos; galat [FaceError] bila waktu habis.
  Future<void> run({Duration timeout = const Duration(seconds: 45)}) async {
    final done = Completer<void>();
    var busy = false, failed = 0;
    await cam.startImageStream((frame) async {
      if (busy || done.isCompleted) return;
      busy = true;
      try {
        final input = _input(frame);
        if (input == null) return;
        final faces = await _detector.processImage(input);
        failed = 0;
        hint.value = tracker.feed(FaceFrame.of(faces));
        onProgress?.call(tracker.progress);
        if (tracker.done && !done.isCompleted) done.complete();
      } catch (_) {
        // Bingkai rusak dilewati; gagal terus berarti detektornya yang rusak, jangan menunggu waktu habis.
        if (++failed >= 30 && !done.isCompleted) {
          done.completeError(const FaceError('Pembaca wajah di HP ini gagal berjalan. Hubungi admin HR.'));
        }
      } finally {
        busy = false;
      }
    });
    try {
      await done.future.timeout(timeout);
    } on TimeoutException {
      throw const FaceError('Waktu verifikasi gerakan habis. Coba lagi dengan cahaya cukup.');
    } finally {
      if (cam.value.isStreamingImages) await cam.stopImageStream();
      await _detector.close();
    }
  }

  InputImage? _input(CameraImage f) {
    final rot = InputImageRotationValue.fromRawValue(cam.description.sensorOrientation);
    final fmt = InputImageFormatValue.fromRawValue(f.format.raw as int);
    if (rot == null || fmt == null || f.planes.length != 1) return null;
    return InputImage.fromBytes(
      bytes: f.planes.first.bytes,
      metadata: InputImageMetadata(
        size: Size(f.width.toDouble(), f.height.toDouble()),
        rotation: rot,
        format: fmt,
        bytesPerRow: f.planes.first.bytesPerRow,
      ),
    );
  }
}

/// Liveness → foto → embedding. Mengembalikan (foto JPEG, embedding SFace).
Future<(XFile, List<double>)> livenessCapture(
  CameraController cam,
  ValueNotifier<String> hint, {
  void Function(double)? onProgress,
}) async {
  final l = Liveness(cam, onProgress: onProgress);
  void relay() => hint.value = l.hint.value;
  l.hint.addListener(relay);
  try {
    await l.run();
  } finally {
    l.hint.removeListener(relay);
  }
  hint.value = 'Memverifikasi wajah…';
  final shot = await cam.takePicture();
  return (shot, await FaceEngine.embedFile(shot.path));
}
