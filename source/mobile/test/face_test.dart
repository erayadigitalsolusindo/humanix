import 'dart:math' as math;

import 'package:eraya_hr_mobile/core/face/face_engine.dart';
import 'package:eraya_hr_mobile/core/face/liveness.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:image/image.dart' as img;

void main() {
  test('transformasi kemiripan: titik acuan ke dirinya sendiri = identitas', () {
    final (a, b, tx, ty) = similarity(faceRef, faceRef);
    expect(a, closeTo(1, 1e-9));
    expect(b, closeTo(0, 1e-9));
    expect(tx, closeTo(0, 1e-6));
    expect(ty, closeTo(0, 1e-6));
  });

  test('transformasi kemiripan memulihkan skala 2x + rotasi 30° + geser', () {
    const s = 2.0, th = math.pi / 6;
    final src = [
      for (final (u, v) in faceRef)
        (s * (u * math.cos(th) - v * math.sin(th)) + 15, s * (u * math.sin(th) + v * math.cos(th)) - 7),
    ];
    final (a, b, tx, ty) = similarity(src, faceRef);
    for (var i = 0; i < src.length; i++) {
      final (x, y) = src[i];
      expect(a * x - b * y + tx, closeTo(faceRef[i].$1, 1e-6));
      expect(b * x + a * y + ty, closeTo(faceRef[i].$2, 1e-6));
    }
  });

  test('tensor wajah: 3×112×112, kanal RGB planar dari foto', () {
    final photo = img.Image(width: 200, height: 200)..clear(img.ColorRgb8(200, 100, 50));
    final t = alignedTensor(photo, faceRef);
    expect(t.length, 3 * 112 * 112);
    expect(t[0], 200);
    expect(t[112 * 112], 100);
    expect(t[2 * 112 * 112], 50);
  });

  test('cosine & normalize', () {
    expect(cosine([1, 0], [1, 0]), closeTo(1, 1e-9));
    expect(cosine([1, 0], [0, 1]), closeTo(0, 1e-9));
    final n = normalize([3, 4]);
    expect(n[0], closeTo(.6, 1e-9));
  });

  group('liveness', () {
    const neutral = FaceFrame(faces: 1, leftEye: .95, rightEye: .95, smile: .1, yaw: 0, pitch: 5);
    const closed = FaceFrame(faces: 1, leftEye: .05, rightEye: .05, smile: .1, yaw: 0, pitch: 5);
    const turned = FaceFrame(faces: 1, leftEye: .9, rightEye: .9, smile: .1, yaw: -35, pitch: 5);
    const nodded = FaceFrame(faces: 1, leftEye: .9, rightEye: .9, smile: .1, yaw: 0, pitch: -18);

    test('foto diam tidak pernah lolos', () {
      final t = ChallengeTracker([Challenge.blink, Challenge.turn, Challenge.nod]);
      for (var i = 0; i < 50; i++) {
        t.feed(neutral);
      }
      expect(t.index, 0);
      expect(t.done, isFalse);
    });

    test('3 langkah lolos berurutan, petunjuk bernomor', () {
      final t = ChallengeTracker([Challenge.blink, Challenge.turn, Challenge.nod]);
      expect(t.feed(neutral), 'Langkah 1 dari 3: Hadap lurus ke kamera');
      expect(t.feed(neutral), 'Langkah 1 dari 3: Kedipkan mata');
      t.feed(closed);
      expect(t.feed(neutral), startsWith('Langkah 2 dari 3: '));
      expect(t.current, Challenge.turn);
      t.feed(neutral);
      t.feed(turned);
      expect(t.feed(neutral), startsWith('Langkah 3 dari 3: '));
      t.feed(neutral);
      t.feed(nodded);
      expect(t.feed(neutral), 'Verifikasi gerakan selesai');
      expect(t.done, isTrue);
    });

    test('cincin progres terisi per tahap dan mundur saat langkah diulang', () {
      final t = ChallengeTracker([Challenge.blink, Challenge.turn, Challenge.nod]);
      expect(t.progress, 0);
      t.feed(neutral);
      expect(t.progress, closeTo(1 / 9, 1e-9));
      t.feed(closed);
      expect(t.progress, closeTo(2 / 9, 1e-9));
      t.feed(const FaceFrame(faces: 2));
      expect(t.progress, 0);
      for (final f in [neutral, closed, neutral, neutral, turned, neutral, neutral, nodded, neutral]) {
        t.feed(f);
      }
      expect(t.progress, 1);
    });

    test('wajah hilang di tengah langkah mengulang langkah dari netral', () {
      final t = ChallengeTracker([Challenge.blink, Challenge.turn, Challenge.nod]);
      t.feed(neutral);
      t.feed(closed);
      for (var i = 0; i < ChallengeTracker.maxMissing; i++) {
        expect(t.feed(const FaceFrame(faces: 0)), 'Langkah 1 dari 3: Wajah tidak terlihat');
      }
      t.feed(neutral); // netral lagi, belum dianggap kedip
      expect(t.index, 0);
      t.feed(closed);
      t.feed(neutral);
      expect(t.index, 1);
    });

    test('wajah hilang sesaat (1 bingkai) tidak mengulang langkah', () {
      final t = ChallengeTracker([Challenge.blink, Challenge.turn, Challenge.nod]);
      t.feed(neutral);
      t.feed(closed);
      t.feed(const FaceFrame(faces: 0));
      t.feed(neutral);
      expect(t.index, 1);
    });

    test('dua wajah ditolak dan mengulang langkah; senyum butuh wajah datar dulu', () {
      final t = ChallengeTracker([Challenge.smile, Challenge.blink, Challenge.nod]);
      const smiling = FaceFrame(faces: 1, leftEye: .9, rightEye: .9, smile: .95, yaw: 0, pitch: 5);
      t.feed(smiling);
      expect(t.index, 0); // foto senyum sejak awal tidak lolos
      t.feed(neutral);
      expect(t.feed(const FaceFrame(faces: 2)), contains('satu wajah'));
      t.feed(smiling);
      expect(t.index, 0); // netral sebelum wajah ganda tidak dihitung
      t.feed(neutral);
      t.feed(smiling);
      expect(t.index, 1);
    });

    test('tantangan acak berisi 3 gerakan berbeda', () {
      for (var seed = 0; seed < 20; seed++) {
        final c = ChallengeTracker.random(3, math.Random(seed));
        expect(c.length, 3);
        expect(c.toSet().length, 3);
      }
    });
  });
}
