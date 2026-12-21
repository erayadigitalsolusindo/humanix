import 'dart:convert';

import 'package:eraya_hr_mobile/core/network/api_client.dart';
import 'package:eraya_hr_mobile/features/attendance/attendance_repository.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';

void main() {
  setUp(() => FlutterSecureStorage.setMockInitialValues({}));

  test('kunjungan offline masuk antrean lalu terkirim dengan id dan waktu rekam', () async {
    var online = true;
    final posted = <Map<String, dynamic>>[];
    final client = MockClient((req) async {
      if (!online) throw http.ClientException('offline');
      if (req.method == 'GET' && req.url.path.endsWith('/me/tracking/active')) {
        return http.Response(jsonEncode({'session': {'id': 'sess-1', 'status': 'active'}}), 200);
      }
      if (req.method == 'GET' && req.url.path.endsWith('/api/v1/clients')) {
        return http.Response(
          jsonEncode({
            'items': [
              {'id': 'cli-1', 'name': 'Klinik Uji', 'is_active': true},
            ],
          }),
          200,
        );
      }
      if (req.method == 'GET' && req.url.path.endsWith('/me/tracking/visits')) {
        return http.Response(jsonEncode({'items': []}), 200);
      }
      if (req.method == 'POST') {
        final body = req.body.isEmpty ? <String, dynamic>{} : jsonDecode(req.body) as Map<String, dynamic>;
        posted.add({'path': req.url.path, ...body});
        return http.Response('{}', req.url.path.endsWith('/end') ? 200 : 201);
      }
      return http.Response('{}', 200);
    });
    final repo = AttendanceRepository(ApiClient(client));

    // Salinan sesi + klien tersimpan saat online.
    expect((await repo.activeTrackingSession())?['id'], 'sess-1');
    expect((await repo.clients()).first['name'], 'Klinik Uji');

    online = false;
    expect((await repo.activeTrackingSession())?['offline'], true);
    expect((await repo.clients()).first['id'], 'cli-1');
    expect(await repo.myVisits(sessionId: 'sess-1'), isEmpty);

    final started = await repo.startVisit('cli-1', clientName: 'Klinik Uji', notes: ' survei ');
    expect(started['queued'], true);
    expect(await repo.pendingVisitCount(), 1);
    var visits = await repo.myVisits(sessionId: 'sess-1');
    expect(visits.length, 1);
    expect(visits.first['client_name'], 'Klinik Uji');
    expect(visits.first['notes'], 'survei');
    expect(visits.first['left_at'], isNull);
    expect(visits.first['pending'], true);

    // Kunjungan kedua saat masih ada yang terbuka ditolak.
    await expectLater(repo.startVisit('cli-1'), throwsA(isA<ApiException>()));

    final ended = await repo.endVisit('${started['id']}');
    expect(ended['queued'], true);
    expect(await repo.pendingVisitCount(), 2);
    visits = await repo.myVisits(sessionId: 'sess-1');
    expect(visits.first['left_at'], ended['left_at']);

    online = true;
    await repo.syncVisits();
    expect(await repo.pendingVisitCount(), 0);
    expect(posted.length, 2);
    expect(posted[0]['path'], '/api/mobile/v1/tracking/visits');
    expect(posted[0]['id'], started['id']);
    expect(posted[0]['arrived_at'], started['arrived_at']);
    expect(posted[0]['notes'], 'survei');
    expect(posted[1]['path'], '/api/mobile/v1/tracking/visits/${started['id']}/end');
    expect(posted[1]['left_at'], ended['left_at']);
  });
}
