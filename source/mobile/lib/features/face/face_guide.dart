import 'dart:math' as math;

import 'package:flutter/material.dart';

/// Pemandu wajah di atas pratinjau kamera: oval, cincin progres di tepi luarnya (seperti KYC bank),
/// dan garis pindai saat menunggu. Dipakai layar absen dan daftar wajah.
class FaceGuide extends StatelessWidget {
  const FaceGuide({super.key, required this.color, required this.accent, this.progress, this.scan});

  final Color color, accent;

  /// 0–1; null = tanpa cincin.
  final double? progress;
  final double? scan;

  @override
  Widget build(BuildContext context) => TweenAnimationBuilder<double>(
    tween: Tween(end: progress ?? 0),
    duration: const Duration(milliseconds: 350),
    builder: (_, p, _) => CustomPaint(
      painter: _GuidePainter(color: color, accent: accent, progress: progress == null ? null : p, scan: scan),
    ),
  );
}

class _GuidePainter extends CustomPainter {
  _GuidePainter({required this.color, required this.accent, this.progress, this.scan});

  final Color color, accent;
  final double? progress, scan;

  @override
  void paint(Canvas canvas, Size size) {
    final face = Rect.fromCenter(
      center: Offset(size.width / 2, size.height * .47),
      width: size.width * .64,
      height: size.height * .6,
    );
    // Gelapkan di luar oval agar fokus ke wajah.
    canvas.drawPath(
      Path.combine(PathOperation.difference, Path()..addRect(Offset.zero & size), Path()..addOval(face)),
      Paint()..color = Colors.black.withValues(alpha: progress == null ? .35 : .6),
    );
    Paint stroke(Color c, double w) => Paint()
      ..color = c
      ..style = PaintingStyle.stroke
      ..strokeWidth = w
      ..strokeCap = StrokeCap.round;
    canvas.drawOval(face, stroke(color.withValues(alpha: .9), 2));
    if (progress case final p?) {
      final ring = face.inflate(11);
      canvas.drawOval(ring, stroke(Colors.white.withValues(alpha: .22), 7));
      if (p > 0) canvas.drawArc(ring, -math.pi / 2, 2 * math.pi * p, false, stroke(accent, 7));
    }
    if (scan case final s?) {
      final y = face.top + face.height * (.15 + .7 * Curves.easeInOut.transform(s));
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
  bool shouldRepaint(_GuidePainter o) =>
      o.scan != scan || o.color != color || o.progress != progress || o.accent != accent;
}
