import 'dart:async';

import 'package:flutter/material.dart';

import '../../core/network/api_client.dart';
import '../../core/ui/format.dart';
import '../../core/ui/theme.dart';
import '../../core/ui/widgets.dart';
import '../requests/requests_repository.dart';

/// Timesheet dari time tracker (`/api/v1/time-entries?mine=1`).
class TimesheetPage extends StatefulWidget {
  const TimesheetPage({super.key});

  @override
  State<TimesheetPage> createState() => _TimesheetPageState();
}

class _TimesheetPageState extends State<TimesheetPage> {
  final _repo = RequestsRepository();
  final _task = TextEditingController();
  List<Map<String, dynamic>> _items = const [];
  bool _loading = true;
  bool _busy = false;
  String? _error;
  Timer? _tick;

  @override
  void initState() {
    super.initState();
    _load();
    _tick = Timer.periodic(const Duration(seconds: 1), (_) {
      if (mounted && _running != null) setState(() {});
    });
  }

  @override
  void dispose() {
    _tick?.cancel();
    _task.dispose();
    super.dispose();
  }

  Map<String, dynamic>? get _running {
    final r = _items.where((e) => e['ended_at'] == null);
    return r.isEmpty ? null : r.first;
  }

  Future<void> _load() async {
    try {
      final items = await _repo.myTimeEntries();
      if (mounted) setState(() => _items = items);
    } on ApiException catch (e) {
      if (mounted) setState(() => _error = e.message);
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  Future<void> _run(Future<void> Function() f) async {
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      await f();
      await _load();
    } on ApiException catch (e) {
      if (mounted) setState(() => _error = e.message);
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  int _minutes(Map<String, dynamic> e) {
    if (e['minutes'] is num) return (e['minutes'] as num).toInt();
    final s = parseLocal(e['started_at']);
    final end = parseLocal(e['ended_at']) ?? DateTime.now();
    return s == null ? 0 : end.difference(s).inMinutes;
  }

  @override
  Widget build(BuildContext context) {
    final t = context.tk;
    final now = DateTime.now();
    final monday = DateTime(now.year, now.month, now.day).subtract(Duration(days: now.weekday - 1));
    final perDay = List<int>.filled(7, 0);
    for (final e in _items) {
      final s = parseLocal(e['started_at']);
      if (s == null) continue;
      final idx = DateTime(s.year, s.month, s.day).difference(monday).inDays;
      if (idx >= 0 && idx < 7) perDay[idx] += _minutes(e);
    }
    final week = perDay.fold<int>(0, (a, b) => a + b);
    final peak = perDay.fold<int>(1, (a, b) => b > a ? b : a);
    final today = _items.where((e) {
      final s = parseLocal(e['started_at']);
      return s != null && ymd(s) == ymd(now) && e['ended_at'] != null;
    }).toList();
    final run = _running;
    final runSecs = run == null
        ? 0
        : DateTime.now().difference(parseLocal(run['started_at']) ?? DateTime.now()).inSeconds;
    String two(int n) => n.toString().padLeft(2, '0');

    return SubPage(
      title: 'Timesheet',
      onRefresh: _load,
      children: [
        if (_error != null) Banner2(_error!),
        AppCard(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                'Minggu ini · ${dateShort(monday)} – ${dateShort(monday.add(const Duration(days: 6)))}',
                style: mutedXs(context),
              ),
              Text(
                durationHm(week),
                style: const TextStyle(fontSize: 22, fontWeight: FontWeight.w700, fontFeatures: tabular),
              ),
              const SizedBox(height: 14),
              SizedBox(
                height: 96,
                child: Row(
                  crossAxisAlignment: CrossAxisAlignment.end,
                  children: [
                    for (var i = 0; i < 7; i++) ...[
                      if (i > 0) const SizedBox(width: 8),
                      Expanded(
                        child: Column(
                          mainAxisAlignment: MainAxisAlignment.end,
                          children: [
                            Expanded(
                              child: Align(
                                alignment: Alignment.bottomCenter,
                                child: TweenAnimationBuilder<double>(
                                  tween: Tween(begin: 0, end: (perDay[i] / peak).clamp(.04, 1.0)),
                                  duration: Duration(milliseconds: 500 + i * 60),
                                  curve: Curves.easeOutCubic,
                                  builder: (_, v, _) => FractionallySizedBox(
                                    heightFactor: v,
                                    child: Tooltip(
                                      message: durationHm(perDay[i]),
                                      child: Container(
                                        decoration: BoxDecoration(
                                          color: i == now.weekday - 1 ? t.cream : t.soft(t.cream, .16),
                                          borderRadius: BorderRadius.circular(8),
                                        ),
                                      ),
                                    ),
                                  ),
                                ),
                              ),
                            ),
                            const SizedBox(height: 6),
                            Text(
                              const ['S', 'S', 'R', 'K', 'J', 'S', 'M'][i],
                              style: TextStyle(fontSize: 10, color: t.muted, fontWeight: FontWeight.w700),
                            ),
                          ],
                        ),
                      ),
                    ],
                  ],
                ),
              ),
            ],
          ),
        ),
        const SizedBox(height: 10),
        AnimatedSwitcher(
          duration: const Duration(milliseconds: 250),
          child: run != null
              ? AppCard(
                  key: const ValueKey('run'),
                  padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 12),
                  child: Row(
                    children: [
                      Expanded(
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            Text('SEDANG BERJALAN', style: mutedXs(context).copyWith(fontWeight: FontWeight.w700)),
                            Text('${run['task']}', style: titleMd),
                            if ('${run['note'] ?? ''}'.isNotEmpty) Text('${run['note']}', style: mutedXs(context)),
                          ],
                        ),
                      ),
                      Text(
                        '${two(runSecs ~/ 3600)}:${two(runSecs ~/ 60 % 60)}:${two(runSecs % 60)}',
                        style: const TextStyle(fontSize: 18, fontWeight: FontWeight.w700, fontFeatures: tabular),
                      ),
                      const SizedBox(width: 10),
                      Semantics(
                        button: true,
                        label: 'Hentikan',
                        child: Pressable(
                          onTap: _busy ? null : () => _run(() => _repo.stopTimer('${run['id']}')),
                          child: Container(
                            width: 42,
                            height: 42,
                            decoration: BoxDecoration(
                              gradient: t.emberGradient,
                              borderRadius: BorderRadius.circular(14),
                            ),
                            child: Icon(Icons.stop_rounded, color: t.onEmber),
                          ),
                        ),
                      ),
                    ],
                  ),
                )
              : Column(
                  key: const ValueKey('start'),
                  children: [
                    TextField(
                      controller: _task,
                      decoration: const InputDecoration(labelText: 'Sedang mengerjakan apa?'),
                      onSubmitted: (_) => _start(),
                    ),
                    const SizedBox(height: 8),
                    PrimaryButton('Mulai timer', icon: Icons.play_arrow_rounded, busy: _busy, onPressed: _start),
                  ],
                ),
        ),
        const SectionLabel('Hari ini'),
        if (_loading) const Loading(),
        if (!_loading && today.isEmpty)
          const EmptyNote('Belum ada entri selesai hari ini.', icon: Icons.timer_outlined),
        for (final (i, e) in today.indexed) ...[
          if (i > 0) const SizedBox(height: 8),
          FadeIn(
            index: i,
            child: RowCard(
              leading: const IconTile(Icons.description_outlined, neutral: true),
              title: '${e['task']}',
              subtitle:
                  '${timeOf(e['started_at'])} – ${timeOf(e['ended_at'])}${'${e['note'] ?? ''}'.isNotEmpty ? ' · ${e['note']}' : ''}',
              trailing: Text(
                durationHm(_minutes(e)),
                style: const TextStyle(fontWeight: FontWeight.w700, fontSize: 12, fontFeatures: tabular),
              ),
            ),
          ),
        ],
      ],
    );
  }

  void _start() {
    final task = _task.text.trim();
    if (task.isEmpty) {
      setState(() => _error = 'Isi nama pekerjaan dulu.');
      return;
    }
    _run(() async {
      await _repo.startTimer(task);
      _task.clear();
    });
  }
}
