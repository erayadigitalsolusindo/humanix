import 'package:flutter/material.dart';

import '../../core/network/api_client.dart';
import '../../core/session.dart';
import '../../core/ui/format.dart';
import '../../core/ui/widgets.dart';

/// Data pribadi (baca saja) dari `GET /api/mobile/v1/me/profile`. Perubahan lewat HR.
class ProfilePage extends StatefulWidget {
  const ProfilePage({super.key});

  @override
  State<ProfilePage> createState() => _ProfilePageState();
}

class _ProfilePageState extends State<ProfilePage> {
  Map<String, dynamic>? _p;
  String? _error;

  static const _employment = {'permanent': 'Tetap', 'contract': 'Kontrak', 'intern': 'Magang', 'daily': 'Harian'};
  static const _gender = {'male': 'Laki-laki', 'female': 'Perempuan', 'L': 'Laki-laki', 'P': 'Perempuan'};
  static const _marital = {
    'single': 'Belum menikah',
    'married': 'Menikah',
    'divorced': 'Cerai hidup',
    'widowed': 'Cerai mati',
  };

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    try {
      final p = asMap(await ApiClient().get('/api/mobile/v1/me/profile'));
      if (mounted) setState(() => _p = p);
    } on ApiException catch (e) {
      if (mounted) setState(() => _error = e.message);
    }
  }

  String _v(String k, [Map<String, String>? labels]) {
    final v = '${_p?[k] ?? ''}'.trim();
    if (v.isEmpty) return '—';
    return labels?[v] ?? v;
  }

  String _date(String k) {
    final d = DateTime.tryParse('${_p?[k] ?? ''}');
    return d == null ? '—' : '${d.day} ${monthsLong[d.month - 1]} ${d.year}';
  }

  Widget _section(String title, List<(String, String)> rows) => Column(
    crossAxisAlignment: CrossAxisAlignment.stretch,
    children: [
      SectionLabel(title),
      AppCard(
        child: Column(children: [for (final (i, (l, v)) in rows.indexed) LineRow(l, v, last: i == rows.length - 1)]),
      ),
    ],
  );

  @override
  Widget build(BuildContext context) {
    return SubPage(
      title: 'Data pribadi',
      onRefresh: _load,
      children: [
        if (_error != null) Banner2(_error!),
        if (_p == null && _error == null) const Loading(),
        if (_p != null) ...[
          _section('Identitas', [
            ('Nama', _v('name')),
            ('No. karyawan', _v('employee_no')),
            ('NIK', _v('nik')),
            ('Tempat, tgl lahir', '${_v('birth_place')}, ${_date('birth_date')}'),
            ('Jenis kelamin', _v('gender', _gender)),
            ('Status nikah', _v('marital_status', _marital)),
          ]),
          _section('Kontak', [('Email', _v('email')), ('Telepon', _v('phone')), ('Alamat', _v('address'))]),
          _section('Pekerjaan', [
            ('Departemen', _v('department_name')),
            ('Jabatan', _v('position_name')),
            ('Cabang', _v('branch_name')),
            ('Shift', _v('shift_name')),
            ('Status', _v('employment_status', _employment)),
            ('Mulai bekerja', _date('join_date')),
          ]),
          _section('Pajak & BPJS', [
            ('NPWP', _v('npwp')),
            ('PTKP', _v('ptkp_status')),
            ('BPJS Kesehatan', _v('bpjs_kesehatan')),
            ('BPJS Ketenagakerjaan', _v('bpjs_ketenagakerjaan')),
          ]),
          _section('Rekening gaji', [
            ('Bank', _v('bank_name')),
            ('No. rekening', _v('bank_account_no')),
            ('Atas nama', _v('bank_account_name')),
          ]),
          const SizedBox(height: 12),
          Text('Data ini hanya bisa dibaca. Hubungi HR bila ada yang perlu diperbaiki.', style: mutedXs(context)),
        ],
      ],
    );
  }
}
