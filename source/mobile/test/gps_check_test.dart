import 'package:eraya_hr_mobile/features/attendance/punch_cards.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:geolocator/geolocator.dart';

// Lokasi yang lolos langsung lanjut ke verifikasi wajah tanpa kartu konfirmasi.
void main() {
  final office = [
    {'name': 'Kantor', 'latitude': -7.0, 'longitude': 110.0, 'radius_m': 100},
  ];
  GpsCheck check(double lat, {bool mocked = false, bool anywhere = false}) => GpsCheck(
    Position(
      latitude: lat,
      longitude: 110,
      timestamp: DateTime(2027),
      accuracy: 5,
      altitude: 0,
      altitudeAccuracy: 0,
      heading: 0,
      headingAccuracy: 0,
      speed: 0,
      speedAccuracy: 0,
      isMocked: mocked,
    ),
    office,
    workAnywhere: anywhere,
  );

  test('hanya lokasi asli dalam radius atau bebas lokasi yang langsung lanjut', () {
    expect(check(-7.0005).allowed, isTrue); // ±55 m
    expect(check(-7.01).allowed, isFalse); // ±1,1 km
    expect(check(-7.01, anywhere: true).allowed, isTrue);
    expect(check(-7.0, mocked: true, anywhere: true).allowed, isFalse);
  });
}
