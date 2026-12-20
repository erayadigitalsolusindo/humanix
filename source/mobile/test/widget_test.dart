import 'package:eraya_hr_mobile/app.dart';
import 'package:flutter_test/flutter_test.dart';

void main() {
  testWidgets('Halaman login menampilkan formulir dan tombol SSO', (tester) async {
    await tester.pumpWidget(const ErayaHrApp());

    expect(find.text('Masuk ke akun Anda'), findsOneWidget);
    expect(find.text('Masuk'), findsOneWidget);
    expect(find.text('Masuk dengan Eraya SSO'), findsOneWidget);
  });
}
