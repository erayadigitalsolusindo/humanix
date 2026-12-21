import 'package:eraya_hr_mobile/core/attendance_reminder.dart';
import 'package:flutter_test/flutter_test.dart';

void main() {
  // 2026-12-21 = Senin.
  Map<String, dynamic> today({
    Map<String, dynamic>? record,
    String start = '08:00',
    String end = '17:00',
    List? days,
  }) => {
    'date': '2026-12-21',
    'shift': {'start_time': start, 'end_time': end, 'work_days': ?days},
    'record': record,
  };

  test('belum masuk: pengingat masuk hari ini + hari kerja berikutnya, tanpa akhir pekan', () {
    final p = AttendanceReminder.plan(today(), DateTime(2026, 12, 21, 7));
    expect(p.first.id, AttendanceReminder.checkInBaseId);
    expect(p.first.at, DateTime(2026, 12, 21, 7, 50));
    // Jendela 7 hari (Senin..Minggu): hanya Senin–Jumat yang hari kerja.
    expect(p.map((r) => r.at.weekday).toSet(), {1, 2, 3, 4, 5});
    expect(p.length, 5);
    expect(p.any((r) => r.id == AttendanceReminder.checkOutId), isFalse);
  });

  test('sudah masuk: tidak ada pengingat masuk hari ini, ada pengingat pulang', () {
    final p = AttendanceReminder.plan(
      today(record: {'check_in_at': '2026-12-21T01:00:00Z'}),
      DateTime(2026, 12, 21, 9),
    );
    expect(p.any((r) => r.id == AttendanceReminder.checkInBaseId), isFalse);
    final out = p.firstWhere((r) => r.id == AttendanceReminder.checkOutId);
    expect(out.at, DateTime(2026, 12, 21, 17));
  });

  test('sudah pulang: tidak ada pengingat pulang', () {
    final p = AttendanceReminder.plan(
      today(record: {'check_in_at': 'x', 'check_out_at': 'y'}),
      DateTime(2026, 12, 21, 18),
    );
    expect(p.any((r) => r.id == AttendanceReminder.checkOutId), isFalse);
  });

  test('shift malam: jam pulang esok hari; hari kerja mengikuti work_days', () {
    final p = AttendanceReminder.plan(
      today(start: '22:00', end: '06:00', days: [1, 6], record: {'check_in_at': 'x'}),
      DateTime(2026, 12, 21, 23),
    );
    expect(p.firstWhere((r) => r.id == AttendanceReminder.checkOutId).at, DateTime(2026, 12, 22, 6));
    expect(p.where((r) => r.id != AttendanceReminder.checkOutId).map((r) => r.at.weekday).toList(), [6]);
  });

  test('tanpa shift: tidak ada jadwal', () {
    expect(AttendanceReminder.plan({'date': '2026-12-21'}, DateTime(2026, 12, 21)), isEmpty);
  });
}
