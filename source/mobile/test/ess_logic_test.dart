import 'package:eraya_hr_mobile/core/ui/format.dart';
import 'package:eraya_hr_mobile/features/attendance/history_page.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';

void main() {
  group('dayMark', () {
    const today = '2026-12-21';
    test('presensi menang atas kalender', () {
      expect(
        dayMark(date: '2026-12-05', today: today, record: {'check_in_at': 'x'}, cal: {'kind': 'weekend'}),
        DayMark.present,
      );
      expect(dayMark(date: '2026-12-07', today: today, record: {'check_in_at': 'x', 'late_minutes': 5}), DayMark.late);
    });
    test('hari kerja lampau tanpa presensi = alpa, hari ini/depan belum', () {
      expect(dayMark(date: '2026-12-18', today: today, cal: {'kind': 'workday'}), DayMark.absent);
      expect(dayMark(date: today, today: today, cal: {'kind': 'workday'}), DayMark.none);
      expect(dayMark(date: '2026-12-22', today: today, cal: {'kind': 'workday'}), DayMark.none);
    });
    test('cuti dan libur', () {
      expect(
        dayMark(date: '2026-12-02', today: today, cal: {'kind': 'workday', 'leave_type': 'Cuti Tahunan'}),
        DayMark.leave,
      );
      expect(
        dayMark(date: '2026-12-25', today: '2026-12-31', cal: {'kind': 'holiday', 'holiday_name': 'Natal'}),
        DayMark.off,
      );
      expect(dayMark(date: '2026-12-06', today: today, cal: {'kind': 'weekend'}), DayMark.off);
    });
  });

  test('pct gaya Indonesia', () {
    expect(pct(25), '25%');
    expect(pct(8.3), '8,3%');
  });

  test('ThousandsFormatter memberi pemisah ribuan', () {
    const f = ThousandsFormatter();
    final v = f.formatEditUpdate(
      TextEditingValue.empty,
      const TextEditingValue(text: '1250000', selection: TextSelection.collapsed(offset: 7)),
    );
    expect(v.text, '1.250.000');
    expect(v.selection.end, 9);
    expect(digitsOf('1.250.000'), 1250000);
    expect(f.formatEditUpdate(TextEditingValue.empty, const TextEditingValue(text: '007')).text, '7');
  });
}
