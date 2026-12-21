import 'dart:convert';

import 'package:eraya_hr_mobile/core/network/api_client.dart';
import 'package:eraya_hr_mobile/core/session.dart';
import 'package:eraya_hr_mobile/features/attendance/attendance_repository.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';

void main() {
  setUp(() => FlutterSecureStorage.setMockInitialValues({}));

  test('presensi offline masuk antrian lalu terkirim dengan captured_at saat online', () async {
    var online = false;
    final posted = <String, Map<String, dynamic>>{};
    final client = MockClient((req) async {
      if (!online) throw http.ClientException('offline');
      if (req.method == 'POST') {
        posted[req.url.path.split('/').last] = jsonDecode(req.body) as Map<String, dynamic>;
        return http.Response('{}', 201);
      }
      return http.Response(jsonEncode({'date': '2026-12-21', 'record': null}), 200);
    });
    final repo = AttendanceRepository(ApiClient(client));
    final body = {'latitude': -7.0, 'longitude': 110.0, 'selfie': 'data:image/jpeg;base64,AA=='};

    final res = await repo.punch(true, body);
    expect(res['queued'], true);
    expect(await repo.pendingCount(), 1);

    final today = await repo.today();
    expect(today['offline'], true);
    expect((today['record'] as Map)['check_in_at'], res['captured_at']);
    expect(Session.punch.value, Punch.checkOut);

    online = true;
    await repo.today();
    expect(await repo.pendingCount(), 0);
    expect(posted['check-in']?['captured_at'], res['captured_at']);
    expect(Session.punch.value, Punch.checkIn); // server belum punya catatan di tiruan ini
  });

  test('status tombol absen mengikuti presensi & istirahat', () {
    expect(Session.punchOf(null), Punch.checkIn);
    final rec = {'check_in_at': '2026-12-21T01:00:00Z'};
    expect(Session.punchOf({'record': rec}), Punch.checkOut);
    expect(
      Session.punchOf({
        'record': rec,
        'breaks': [
          {'started_at': '2026-12-21T05:00:00Z', 'ended_at': '2026-12-21T05:15:00Z'},
          {'started_at': '2026-12-21T06:00:00Z'},
        ],
      }),
      Punch.onBreak,
    );
    expect(Session.punchOf({'record': {...rec, 'check_out_at': '2026-12-21T09:00:00Z'}}), Punch.done);
  });
}
