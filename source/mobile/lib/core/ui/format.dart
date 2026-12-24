/// Format tampilan berbahasa Indonesia (tanpa paket intl).
library;

import 'package:flutter/services.dart';

const monthsLong = [
  'Januari',
  'Februari',
  'Maret',
  'April',
  'Mei',
  'Juni',
  'Juli',
  'Agustus',
  'September',
  'Oktober',
  'November',
  'Desember',
];
const monthsShort = ['Jan', 'Feb', 'Mar', 'Apr', 'Mei', 'Jun', 'Jul', 'Agu', 'Sep', 'Okt', 'Nov', 'Des'];
const daysLong = ['Senin', 'Selasa', 'Rabu', 'Kamis', 'Jumat', 'Sabtu', 'Minggu'];

String _two(int n) => n.toString().padLeft(2, '0');

/// 1234567 → "1.234.567".
String thousands(num? n) {
  final v = (n ?? 0).round();
  final s = v.abs().toString();
  final buf = StringBuffer(v < 0 ? '−' : '');
  for (var i = 0; i < s.length; i++) {
    if (i > 0 && (s.length - i) % 3 == 0) buf.write('.');
    buf.write(s[i]);
  }
  return buf.toString();
}

String rp(num? n) => 'Rp ${thousands(n)}';

/// Persen gaya Indonesia: 25% atau 8,3%.
String pct(num v) => '${v % 1 == 0 ? v.toInt() : v.toStringAsFixed(1).replaceAll('.', ',')}%';

/// 1020000 → "Rp 1,02 jt".
String rpShort(num? n) {
  final v = (n ?? 0).toDouble();
  if (v.abs() < 1000000) return rp(v);
  return 'Rp ${(v / 1000000).toStringAsFixed(2).replaceAll('.', ',')} jt';
}

DateTime? parseLocal(Object? iso) => iso == null ? null : DateTime.tryParse(iso.toString())?.toLocal();

String hm(DateTime d) => '${_two(d.hour)}:${_two(d.minute)}';

String timeOf(Object? iso) {
  final d = parseLocal(iso);
  return d == null ? '—' : hm(d);
}

String ymd(DateTime d) => '${d.year}-${_two(d.month)}-${_two(d.day)}';

/// "Senin, 21 Desember 2026".
String dateLong(DateTime d) => '${daysLong[d.weekday - 1]}, ${d.day} ${monthsLong[d.month - 1]} ${d.year}';

/// "21 Des".
String dateShort(DateTime d) => '${d.day} ${monthsShort[d.month - 1]}';

/// 1 Des 2026.
String dateShortYear(DateTime d) => '${dateShort(d)} ${d.year}';

/// "2026-12-21" → "21 Des"; tetap teks asli bila tak terbaca.
String ymdShort(Object? s) {
  final d = DateTime.tryParse('${s ?? ''}');
  return d == null ? '${s ?? '-'}' : dateShort(d);
}

/// "2026-11" → "Nov 2026"; periode KPI "2026-Q4" → "Triwulan 4 2026", "2026-S2" → "Semester 2 2026".
String periodLabel(Object? p) {
  final kpi = RegExp(r'^(\d{4})-([QS])(\d)$').firstMatch('${p ?? ''}');
  if (kpi != null) return '${kpi[2] == 'Q' ? 'Triwulan' : 'Semester'} ${kpi[3]} ${kpi[1]}';
  final parts = '${p ?? ''}'.split('-');
  final m = parts.length > 1 ? int.tryParse(parts[1]) : null;
  if (m == null || m < 1 || m > 12) return '${p ?? '-'}';
  return '${monthsShort[m - 1]} ${parts[0]}';
}

String durationHm(int minutes) => '${minutes ~/ 60}j ${minutes % 60}m';

String initials(String? name) {
  final parts = (name ?? '').trim().split(RegExp(r'\s+')).where((p) => p.isNotEmpty).toList();
  if (parts.isEmpty) return '?';
  final a = parts.first[0];
  final b = parts.length > 1 ? parts[1][0] : (parts.first.length > 1 ? parts.first[1] : '');
  return (a + b).toUpperCase();
}

String greeting(DateTime now) {
  final h = now.hour;
  if (h < 11) return 'Selamat pagi';
  if (h < 15) return 'Selamat siang';
  if (h < 18) return 'Selamat sore';
  return 'Selamat malam';
}

const roleLabels = {
  'owner': 'Pemilik',
  'admin_hr': 'Admin HR',
  'payroll_staff': 'Staf Payroll',
  'manager': 'Manajer',
  'employee': 'Karyawan',
  'auditor': 'Auditor',
};

/// Angka dari teks berpemisah ribuan ("1.250.000" -> 1250000); 0 bila kosong.
int digitsOf(String s) => int.tryParse(s.replaceAll(RegExp(r'[^0-9]'), '')) ?? 0;

/// Input nominal: hanya angka, tampil berpemisah ribuan saat diketik (1.250.000).
class ThousandsFormatter extends TextInputFormatter {
  const ThousandsFormatter();

  @override
  TextEditingValue formatEditUpdate(TextEditingValue oldValue, TextEditingValue newValue) {
    final raw = newValue.text.replaceAll(RegExp(r'[^0-9]'), '').replaceFirst(RegExp(r'^0+(?=\d)'), '');
    if (raw.isEmpty) return const TextEditingValue();
    final text = thousands(int.parse(raw));
    // Pertahankan posisi kursor relatif terhadap jumlah digit di kanannya.
    final digitsRight = newValue.text
        .substring(newValue.selection.end.clamp(0, newValue.text.length))
        .replaceAll(RegExp(r'[^0-9]'), '')
        .length;
    var pos = text.length, seen = 0;
    while (pos > 0 && seen < digitsRight) {
      pos--;
      if (text[pos] != '.') seen++;
    }
    return TextEditingValue(
      text: text,
      selection: TextSelection.collapsed(offset: pos),
    );
  }
}
