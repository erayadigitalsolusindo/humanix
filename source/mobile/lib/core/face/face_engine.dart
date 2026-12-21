import 'dart:io';
import 'dart:math' as math;
import 'dart:typed_data';

import 'package:flutter/services.dart' show rootBundle;
import 'package:google_mlkit_face_detection/google_mlkit_face_detection.dart';
import 'package:image/image.dart' as img;
import 'package:onnxruntime/onnxruntime.dart';

/// Galat alur wajah; pesan siap ditampilkan ke pengguna.
class FaceError implements Exception {
  const FaceError(this.message);
  final String message;
  @override
  String toString() => message;
}

/// Titik acuan wajah 112×112 SFace/ArcFace (OpenCV FaceRecognizerSF::alignCrop):
/// mata kanan, mata kiri, ujung hidung, sudut mulut kanan, sudut mulut kiri (sudut pandang orangnya).
const faceRef = <(double, double)>[
  (38.2946, 51.6963),
  (73.5318, 51.5014),
  (56.0252, 71.7366),
  (41.5493, 92.3655),
  (70.7299, 92.2041),
];

/// Transformasi kemiripan (skala+rotasi+geser) kuadrat terkecil dari [src] ke [dst]:
/// u = a·x − b·y + tx, v = b·x + a·y + ty. Mengembalikan (a, b, tx, ty).
(double, double, double, double) similarity(List<(double, double)> src, List<(double, double)> dst) {
  final n = src.length;
  double xm = 0, ym = 0, um = 0, vm = 0;
  for (var i = 0; i < n; i++) {
    xm += src[i].$1 / n;
    ym += src[i].$2 / n;
    um += dst[i].$1 / n;
    vm += dst[i].$2 / n;
  }
  double num1 = 0, num2 = 0, den = 0;
  for (var i = 0; i < n; i++) {
    final x = src[i].$1 - xm, y = src[i].$2 - ym, u = dst[i].$1 - um, v = dst[i].$2 - vm;
    num1 += x * u + y * v;
    num2 += x * v - y * u;
    den += x * x + y * y;
  }
  if (den == 0) throw const FaceError('Titik wajah tidak valid.');
  final a = num1 / den, b = num2 / den;
  return (a, b, um - a * xm + b * ym, vm - b * xm - a * ym);
}

/// Potong + luruskan wajah ke 112×112 dan susun tensor RGB planar (NCHW, nilai 0–255; normalisasi ada di model).
Float32List alignedTensor(img.Image src, List<(double, double)> landmarks) {
  final (a, b, tx, ty) = similarity(landmarks, faceRef);
  final k = a * a + b * b;
  const size = 112, plane = size * size;
  final out = Float32List(3 * plane);
  for (var v = 0; v < size; v++) {
    for (var u = 0; u < size; u++) {
      // Balik transformasi: piksel keluaran (u,v) → titik di foto asal, ambil bilinear.
      final du = u - tx, dv = v - ty;
      final x = (a * du + b * dv) / k, y = (-b * du + a * dv) / k;
      final x0 = x.floor(), y0 = y.floor();
      final fx = x - x0, fy = y - y0;
      double r = 0, g = 0, bl = 0;
      for (final (ox, oy, w) in [
        (0, 0, (1 - fx) * (1 - fy)),
        (1, 0, fx * (1 - fy)),
        (0, 1, (1 - fx) * fy),
        (1, 1, fx * fy),
      ]) {
        final px = (x0 + ox).clamp(0, src.width - 1), py = (y0 + oy).clamp(0, src.height - 1);
        final p = src.getPixel(px, py);
        r += p.r * w;
        g += p.g * w;
        bl += p.b * w;
      }
      final i = v * size + u;
      out[i] = r;
      out[plane + i] = g;
      out[2 * plane + i] = bl;
    }
  }
  return out;
}

double cosine(List<double> a, List<double> b) {
  double dot = 0, na = 0, nb = 0;
  for (var i = 0; i < a.length; i++) {
    dot += a[i] * b[i];
    na += a[i] * a[i];
    nb += b[i] * b[i];
  }
  return na == 0 || nb == 0 ? 0 : dot / math.sqrt(na * nb);
}

List<double> normalize(List<double> v) {
  final n = math.sqrt(v.fold<double>(0, (s, x) => s + x * x));
  return n == 0 ? v : [for (final x in v) x / n];
}

/// Embedding wajah SFace (128 angka) dari foto, sepenuhnya di HP.
class FaceEngine {
  static OrtSession? _session;
  static final _detector = FaceDetector(
    options: FaceDetectorOptions(enableLandmarks: true, performanceMode: FaceDetectorMode.accurate, minFaceSize: .2),
  );

  static Future<OrtSession> _load() async {
    if (_session != null) return _session!;
    OrtEnv.instance.init();
    final raw = await rootBundle.load('assets/models/face_recognition_sface_2021dec.onnx');
    return _session = OrtSession.fromBuffer(raw.buffer.asUint8List(), OrtSessionOptions());
  }

  /// Muat model lebih awal (layar presensi/daftar wajah) agar verifikasi tidak menunggu.
  static Future<void> warmUp() async => _load();

  /// Embedding dari berkas JPEG; galat bila wajah tidak tepat satu atau titik wajah tidak lengkap.
  static Future<List<double>> embedFile(String path) async {
    final faces = await _detector.processImage(InputImage.fromFilePath(path));
    if (faces.isEmpty) throw const FaceError('Wajah tidak terdeteksi. Pastikan wajah terlihat jelas dan cahaya cukup.');
    if (faces.length > 1) throw const FaceError('Terdeteksi lebih dari satu wajah. Pastikan hanya Anda di depan kamera.');
    final f = faces.first;
    final pts = <(double, double)>[];
    for (final t in const [
      FaceLandmarkType.rightEye,
      FaceLandmarkType.leftEye,
      FaceLandmarkType.noseBase,
      FaceLandmarkType.rightMouth,
      FaceLandmarkType.leftMouth,
    ]) {
      final p = f.landmarks[t]?.position;
      if (p == null) throw const FaceError('Wajah kurang lurus ke kamera. Coba lagi.');
      pts.add((p.x.toDouble(), p.y.toDouble()));
    }
    final decoded = img.decodeImage(await File(path).readAsBytes());
    if (decoded == null) throw const FaceError('Foto wajah tidak bisa dibaca.');
    // ML Kit membaca orientasi EXIF; samakan agar koordinat titik wajah cocok.
    final photo = img.bakeOrientation(decoded);
    final session = await _load();
    final input = OrtValueTensor.createTensorWithDataList(alignedTensor(photo, pts), [1, 3, 112, 112]);
    final opts = OrtRunOptions();
    try {
      final outs = session.run(opts, {session.inputNames.first: input});
      final v = (outs.first!.value as List).first as List;
      for (final o in outs) {
        o?.release();
      }
      return [for (final x in v) (x as num).toDouble()];
    } finally {
      input.release();
      opts.release();
    }
  }
}
