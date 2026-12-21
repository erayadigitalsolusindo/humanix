import 'dart:convert';

import 'package:flutter/material.dart';

import '../../core/network/api_client.dart';
import '../../core/storage/token_store.dart';
import '../../core/session.dart';
import '../../core/ui/widgets.dart';

/// Profil akun sendiri: ubah nama, ganti email (kode verifikasi ke email baru), ganti kata sandi,
/// verifikasi email (tautan) dan MFA TOTP (`/auth/verify-email/send`, `/auth/mfa/setup|enable|disable`).
/// Endpoint `/api/v1/auth/profile`, `/auth/email-change`, `/auth/email-change/confirm`, `/auth/password`.
class AccountSettingsPage extends StatefulWidget {
  const AccountSettingsPage({super.key});

  @override
  State<AccountSettingsPage> createState() => _AccountSettingsPageState();
}

class _AccountSettingsPageState extends State<AccountSettingsPage> {
  final _api = ApiClient();
  final _name = TextEditingController(text: TokenStore.accountName ?? '');
  final _newEmail = TextEditingController();
  final _emailPass = TextEditingController();
  final _code = TextEditingController();
  final _curPass = TextEditingController();
  final _newPass = TextEditingController();
  final _confirmPass = TextEditingController();
  final _mfaCode = TextEditingController();

  /// `security` dari `/auth/me`: email_verified, mfa_enabled, has_password.
  Map<String, dynamic>? _security;
  Map<String, dynamic>? _mfaSetup; // secret, otpauth_url, qr_code (data URL PNG)

  @override
  void initState() {
    super.initState();
    _loadSecurity();
  }

  Future<void> _loadSecurity() async {
    try {
      final me = asMap(await _api.get('/api/v1/auth/me'));
      if (mounted && me['security'] is Map) setState(() => _security = asMap(me['security']));
    } catch (_) {
      // Bagian keamanan disembunyikan bila gagal dimuat; fitur lain tetap jalan.
    }
  }

  void _sendVerification() => _run('verify', () async {
    await _api.post('/api/v1/auth/verify-email/send');
    return 'Tautan verifikasi dikirim ke email Anda (berlaku 24 jam).';
  });

  void _startMfa() => _run('mfa', () async {
    final res = asMap(await _api.post('/api/v1/auth/mfa/setup'));
    _mfaCode.clear();
    setState(() => _mfaSetup = res);
    return 'Pindai kode QR di aplikasi autentikator, lalu masukkan kode 6 digit.';
  });

  void _toggleMfa(bool enable) => _run('mfa', () async {
    await _api.post('/api/v1/auth/mfa/${enable ? 'enable' : 'disable'}', body: {'code': _mfaCode.text.trim()});
    _mfaCode.clear();
    _mfaSetup = null;
    await _loadSecurity();
    return enable ? 'MFA aktif. Login berikutnya meminta kode autentikator.' : 'MFA dimatikan.';
  });

  Widget _securityCard(BuildContext context) {
    final sec = _security!;
    final verified = sec['email_verified'] == true;
    final mfa = sec['mfa_enabled'] == true;
    final qr = '${_mfaSetup?['qr_code'] ?? ''}';
    return AppCard(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Row(
            children: [
              const Expanded(child: Text('Email terverifikasi', style: titleSm)),
              StatusPill(verified ? StatusKind.ok : StatusKind.warn, verified ? 'Ya' : 'Belum', compact: true),
            ],
          ),
          if (!verified) ...[
            const SizedBox(height: 8),
            PrimaryButton(
              'Kirim tautan verifikasi',
              ghost: true,
              busy: _busy == 'verify',
              onPressed: _busy == null ? _sendVerification : null,
            ),
          ],
          if (sec['has_password'] == true) ...[
            const SizedBox(height: 14),
            Row(
              children: [
                const Expanded(child: Text('MFA (aplikasi autentikator)', style: titleSm)),
                StatusPill(mfa ? StatusKind.ok : StatusKind.waiting, mfa ? 'Aktif' : 'Nonaktif', compact: true),
              ],
            ),
            if (!mfa && _mfaSetup == null) ...[
              const SizedBox(height: 8),
              PrimaryButton(
                'Aktifkan MFA',
                icon: Icons.verified_user_outlined,
                busy: _busy == 'mfa',
                onPressed: _busy == null ? _startMfa : null,
              ),
            ],
            if (_mfaSetup != null) ...[
              const SizedBox(height: 10),
              if (qr.startsWith('data:image/png;base64,'))
                Center(child: Image.memory(base64Decode(qr.split(',').last), width: 180, height: 180)),
              const SizedBox(height: 6),
              Text('Kunci manual', style: mutedXs(context)),
              SelectableText(
                '${_mfaSetup!['secret']}',
                style: const TextStyle(fontWeight: FontWeight.w700, letterSpacing: 2),
              ),
            ],
            if (_mfaSetup != null || mfa) ...[
              const SizedBox(height: 8),
              TextField(
                controller: _mfaCode,
                keyboardType: TextInputType.number,
                maxLength: 6,
                autofillHints: const [AutofillHints.oneTimeCode],
                decoration: const InputDecoration(labelText: 'Kode 6 digit'),
              ),
              PrimaryButton(
                mfa ? 'Matikan MFA' : 'Konfirmasi & aktifkan',
                busy: _busy == 'mfa',
                onPressed: _busy == null ? () => _toggleMfa(!mfa) : null,
              ),
            ],
          ],
        ],
      ),
    );
  }

  String? _busy; // 'name' | 'email' | 'password'
  bool _codeSent = false;
  String? _error;
  String? _notice;

  @override
  void dispose() {
    for (final c in [_name, _newEmail, _emailPass, _code, _curPass, _newPass, _confirmPass, _mfaCode]) {
      c.dispose();
    }
    super.dispose();
  }

  Future<void> _run(String what, Future<String> Function() action) async {
    FocusScope.of(context).unfocus();
    setState(() {
      _busy = what;
      _error = null;
      _notice = null;
    });
    try {
      final msg = await action();
      if (mounted) setState(() => _notice = msg);
    } on ApiException catch (e) {
      if (mounted) setState(() => _error = e.message);
    } finally {
      if (mounted) setState(() => _busy = null);
    }
  }

  Future<void> _saveAccount(Map<String, dynamic> acc) =>
      TokenStore.saveProfile(name: acc['name'] as String?, email: acc['email'] as String?, roleName: TokenStore.role);

  void _saveName() => _run('name', () async {
    final acc = asMap(await _api.request('PUT', '/api/v1/auth/profile', body: {'name': _name.text.trim()}));
    await _saveAccount(acc);
    return 'Nama disimpan.';
  });

  void _requestCode() => _run('email', () async {
    final email = _newEmail.text.trim();
    await _api.post('/api/v1/auth/email-change', body: {'email': email, 'current_password': _emailPass.text});
    _emailPass.clear();
    setState(() => _codeSent = true);
    return 'Kode verifikasi dikirim ke $email. Berlaku 15 menit.';
  });

  void _confirmCode() => _run('email', () async {
    final acc = asMap(await _api.post('/api/v1/auth/email-change/confirm', body: {'code': _code.text.trim()}));
    await _saveAccount(acc);
    _code.clear();
    _newEmail.clear();
    setState(() => _codeSent = false);
    return 'Email diganti. Gunakan email baru untuk masuk.';
  });

  void _changePassword() {
    if (_newPass.text.length < 8) {
      setState(() => _error = 'Kata sandi baru minimal 8 karakter.');
      return;
    }
    if (_newPass.text != _confirmPass.text) {
      setState(() => _error = 'Konfirmasi kata sandi tidak sama.');
      return;
    }
    _run('password', () async {
      await _api.request(
        'PUT',
        '/api/v1/auth/password',
        body: {'current_password': _curPass.text, 'new_password': _newPass.text},
      );
      for (final c in [_curPass, _newPass, _confirmPass]) {
        c.clear();
      }
      return 'Kata sandi diganti. Sesi di perangkat lain sudah dikeluarkan.';
    });
  }

  Widget _pass(TextEditingController c, String label, {bool isNew = false}) => TextField(
    controller: c,
    obscureText: true,
    autofillHints: [isNew ? AutofillHints.newPassword : AutofillHints.password],
    decoration: InputDecoration(labelText: label),
  );

  @override
  Widget build(BuildContext context) {
    return SubPage(
      title: 'Profil akun',
      children: [
        if (_error != null) Banner2(_error!),
        if (_notice != null) Banner2(_notice!, kind: StatusKind.ok),
        const SectionLabel('Nama'),
        AppCard(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              TextField(
                controller: _name,
                maxLength: 200,
                textCapitalization: TextCapitalization.words,
                decoration: const InputDecoration(labelText: 'Nama lengkap'),
              ),
              const SizedBox(height: 6),
              PrimaryButton('Simpan nama', busy: _busy == 'name', onPressed: _busy == null ? _saveName : null),
            ],
          ),
        ),
        const SectionLabel('Email'),
        AppCard(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Text('Email sekarang', style: mutedXs(context)),
              const SizedBox(height: 2),
              Text(TokenStore.accountEmail ?? '-', style: const TextStyle(fontWeight: FontWeight.w700, fontSize: 14)),
              const SizedBox(height: 10),
              if (!_codeSent) ...[
                TextField(
                  controller: _newEmail,
                  keyboardType: TextInputType.emailAddress,
                  autofillHints: const [AutofillHints.email],
                  decoration: const InputDecoration(labelText: 'Email baru'),
                ),
                const SizedBox(height: 8),
                _pass(_emailPass, 'Kata sandi saat ini'),
                const SizedBox(height: 12),
                PrimaryButton(
                  'Kirim kode verifikasi',
                  icon: Icons.mark_email_unread_outlined,
                  busy: _busy == 'email',
                  onPressed: _busy == null ? _requestCode : null,
                ),
              ] else ...[
                Text('Masukkan kode 6 digit yang dikirim ke ${_newEmail.text.trim()}.', style: mutedXs(context)),
                const SizedBox(height: 8),
                TextField(
                  controller: _code,
                  keyboardType: TextInputType.number,
                  maxLength: 6,
                  autofillHints: const [AutofillHints.oneTimeCode],
                  style: const TextStyle(fontSize: 20, letterSpacing: 6, fontWeight: FontWeight.w700),
                  decoration: const InputDecoration(labelText: 'Kode verifikasi'),
                ),
                const SizedBox(height: 6),
                PrimaryButton(
                  'Verifikasi & ganti email',
                  busy: _busy == 'email',
                  onPressed: _busy == null ? _confirmCode : null,
                ),
                const SizedBox(height: 8),
                PrimaryButton(
                  'Ubah alamat / kirim ulang',
                  ghost: true,
                  onPressed: _busy == null ? () => setState(() => _codeSent = false) : null,
                ),
              ],
            ],
          ),
        ),
        if (_security != null) ...[const SectionLabel('Keamanan'), _securityCard(context)],
        const SectionLabel('Kata sandi'),
        AppCard(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              _pass(_curPass, 'Kata sandi saat ini'),
              const SizedBox(height: 8),
              _pass(_newPass, 'Kata sandi baru (min. 8 karakter)', isNew: true),
              const SizedBox(height: 8),
              _pass(_confirmPass, 'Ulangi kata sandi baru', isNew: true),
              const SizedBox(height: 8),
              Text('Sesi di perangkat lain akan dikeluarkan. Sesi ini tetap aktif.', style: mutedXs(context)),
              const SizedBox(height: 12),
              PrimaryButton(
                'Ganti kata sandi',
                icon: Icons.lock_reset_rounded,
                busy: _busy == 'password',
                onPressed: _busy == null ? _changePassword : null,
              ),
            ],
          ),
        ),
      ],
    );
  }
}
