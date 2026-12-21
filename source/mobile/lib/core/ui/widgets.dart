import 'dart:math' as math;

import 'package:convex_bottom_bar/convex_bottom_bar.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import 'theme.dart';

/// Tinggi area yang ditutup nav melayang (68 + jarak bawah 22 + napas).
const navClearance = 110.0;

// ---------------------------------------------------------------- Status

enum StatusKind { ok, waiting, warn, fail, sos }

/// Status selalu ikon + label (tidak warna saja).
class StatusPill extends StatelessWidget {
  const StatusPill(this.kind, this.label, {super.key, this.compact = false});

  final StatusKind kind;
  final String label;
  final bool compact;

  static IconData iconFor(StatusKind k) => switch (k) {
    StatusKind.ok => Icons.check_circle_outline_rounded,
    StatusKind.waiting => Icons.schedule_rounded,
    StatusKind.warn => Icons.warning_amber_rounded,
    StatusKind.fail => Icons.cancel_outlined,
    StatusKind.sos => Icons.report_outlined, // oktagon
  };

  /// Status API umum → pill.
  static StatusPill api(Object? status) {
    switch ('$status') {
      case 'approved':
        return const StatusPill(StatusKind.ok, 'Disetujui');
      case 'paid':
      case 'settled':
        return const StatusPill(StatusKind.ok, 'Lunas');
      case 'active':
        return const StatusPill(StatusKind.ok, 'Aktif');
      case 'rejected':
        return const StatusPill(StatusKind.fail, 'Ditolak');
      case 'cancelled':
        return const StatusPill(StatusKind.fail, 'Dibatalkan');
      default:
        return const StatusPill(StatusKind.waiting, 'Menunggu');
    }
  }

  @override
  Widget build(BuildContext context) {
    final t = context.tk;
    final (bg, fg) = switch (kind) {
      StatusKind.ok => (t.okSoft, t.ok),
      StatusKind.waiting => (t.infoSoft, t.info),
      StatusKind.warn => (t.warnSoft, t.warn),
      StatusKind.fail => (t.failSoft, t.fail),
      StatusKind.sos => (t.bad, Colors.white),
    };
    return Semantics(
      label: 'Status: $label',
      excludeSemantics: true,
      child: Container(
        padding: EdgeInsets.fromLTRB(compact ? 5 : 8, 5, compact ? 7 : 10, 5),
        decoration: BoxDecoration(
          color: bg,
          borderRadius: BorderRadius.circular(99),
          boxShadow: kind == StatusKind.sos ? [BoxShadow(color: t.bad.withValues(alpha: .25), spreadRadius: 3)] : null,
        ),
        child: Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            Icon(iconFor(kind), size: 13, color: fg),
            const SizedBox(width: 5),
            Text(
              label,
              style: TextStyle(color: fg, fontSize: compact ? 10 : 11, fontWeight: FontWeight.w700),
            ),
          ],
        ),
      ),
    );
  }
}

/// Pill netral (`.p-n`): info non-status, mis. jenis pengajuan atau tahap.
class NeutralPill extends StatelessWidget {
  const NeutralPill(this.label, {super.key, this.icon});

  final String label;
  final IconData? icon;

  @override
  Widget build(BuildContext context) {
    final t = context.tk;
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 5),
      decoration: BoxDecoration(color: t.neutralBg, borderRadius: BorderRadius.circular(99)),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          if (icon != null) ...[Icon(icon, size: 13, color: t.cream), const SizedBox(width: 5)],
          Text(
            label,
            style: TextStyle(color: t.cream, fontSize: 11, fontWeight: FontWeight.w700, fontFeatures: tabular),
          ),
        ],
      ),
    );
  }
}

// ---------------------------------------------------------------- Permukaan

/// Efek tekan halus untuk semua yang bisa diketuk.
class Pressable extends StatefulWidget {
  const Pressable({super.key, required this.child, this.onTap, this.scale = .97});

  final Widget child;
  final VoidCallback? onTap;
  final double scale;

  @override
  State<Pressable> createState() => _PressableState();
}

class _PressableState extends State<Pressable> {
  bool _down = false;

  @override
  Widget build(BuildContext context) {
    if (widget.onTap == null) return widget.child;
    return GestureDetector(
      behavior: HitTestBehavior.opaque,
      onTapDown: (_) => setState(() => _down = true),
      onTapCancel: () => setState(() => _down = false),
      onTapUp: (_) => setState(() => _down = false),
      onTap: () {
        HapticFeedback.selectionClick();
        widget.onTap!();
      },
      child: AnimatedScale(
        scale: _down ? widget.scale : 1,
        duration: const Duration(milliseconds: 120),
        curve: Curves.easeOut,
        child: widget.child,
      ),
    );
  }
}

class AppCard extends StatelessWidget {
  const AppCard({
    super.key,
    required this.child,
    this.padding = const EdgeInsets.all(16),
    this.color,
    this.borderColor,
    this.gradient,
    this.radius = 22,
    this.onTap,
  });

  final Widget child;
  final EdgeInsetsGeometry padding;
  final Color? color;
  final Color? borderColor;
  final Gradient? gradient;
  final double radius;
  final VoidCallback? onTap;

  @override
  Widget build(BuildContext context) {
    final t = context.tk;
    return Pressable(
      onTap: onTap,
      scale: .985,
      child: AnimatedContainer(
        duration: const Duration(milliseconds: 250),
        padding: padding,
        decoration: BoxDecoration(
          color: gradient == null ? (color ?? t.card) : null,
          gradient: gradient,
          borderRadius: BorderRadius.circular(radius),
          border: Border.all(color: borderColor ?? (gradient == null ? t.line : Colors.transparent)),
        ),
        child: child,
      ),
    );
  }
}

/// Tile ikon 40×40. Di mode terang selalu netral; di gelap `.tile` = ember-soft kecuali [neutral].
class IconTile extends StatelessWidget {
  const IconTile(this.icon, {super.key, this.neutral = false, this.bg, this.fg, this.size = 40});

  final IconData icon;
  final bool neutral;
  final Color? bg, fg;
  final double size;

  @override
  Widget build(BuildContext context) {
    final t = context.tk;
    return Container(
      width: size,
      height: size,
      decoration: BoxDecoration(
        color: bg ?? (neutral ? t.neutralBg : t.tileBg),
        borderRadius: BorderRadius.circular(size * .325),
      ),
      child: Icon(icon, size: 20, color: fg ?? (neutral ? t.cream : t.tileFg)),
    );
  }
}

/// Inisial orang (`.who`), netral.
class WhoAvatar extends StatelessWidget {
  const WhoAvatar(this.text, {super.key});

  final String text;

  @override
  Widget build(BuildContext context) {
    final t = context.tk;
    return Container(
      width: 38,
      height: 38,
      alignment: Alignment.center,
      decoration: BoxDecoration(color: t.neutralBg, borderRadius: BorderRadius.circular(12)),
      child: Text(
        text,
        style: TextStyle(fontWeight: FontWeight.w800, fontSize: 13, color: t.cream),
      ),
    );
  }
}

class IconBtn extends StatelessWidget {
  const IconBtn(this.icon, {super.key, this.onTap, this.dot = false, this.tooltip, this.scrim = false});

  final IconData icon;
  final VoidCallback? onTap;
  final bool dot;
  final String? tooltip;
  final bool scrim;

  @override
  Widget build(BuildContext context) {
    final t = context.tk;
    final btn = Pressable(
      onTap: onTap,
      child: Container(
        width: 42,
        height: 42,
        decoration: BoxDecoration(
          color: scrim ? Colors.black.withValues(alpha: .42) : t.card,
          borderRadius: BorderRadius.circular(14),
          border: Border.all(color: scrim ? Colors.transparent : t.line),
        ),
        child: Stack(
          alignment: Alignment.center,
          children: [
            Icon(icon, size: 20, color: scrim ? const Color(0xFFF6EFE6) : t.cream),
            if (dot)
              Positioned(
                top: 9,
                right: 10,
                child: Container(
                  width: 8,
                  height: 8,
                  decoration: BoxDecoration(
                    // Mode terang: titik notifikasi merah, bukan hijau merek.
                    color: t.isLight ? t.bad : t.ember,
                    shape: BoxShape.circle,
                    border: Border.all(color: t.card, width: 2),
                  ),
                ),
              ),
          ],
        ),
      ),
    );
    return tooltip == null ? btn : Tooltip(message: tooltip!, child: btn);
  }
}

/// Header layar (`.hdr`): judul besar, opsional tombol kembali dan aksi kanan.
class ScreenHeader extends StatelessWidget {
  const ScreenHeader(this.title, {super.key, this.kicker, this.trailing, this.back = false, this.titleSuffix});

  final String title;
  final String? kicker;
  final Widget? trailing;
  final bool back;
  final Widget? titleSuffix;

  @override
  Widget build(BuildContext context) {
    final t = context.tk;
    return Padding(
      padding: const EdgeInsets.fromLTRB(2, 8, 2, 18),
      child: Row(
        children: [
          if (back) ...[
            IconBtn(Icons.arrow_back_rounded, tooltip: 'Kembali', onTap: () => Navigator.of(context).maybePop()),
            const SizedBox(width: 12),
          ],
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                if (kicker != null)
                  Text(
                    kicker!,
                    style: TextStyle(color: t.muted, fontSize: 11, fontWeight: FontWeight.w700, letterSpacing: .9),
                  ),
                Row(
                  children: [
                    Flexible(
                      child: Text(
                        title,
                        overflow: TextOverflow.ellipsis,
                        style: const TextStyle(fontSize: 22, fontWeight: FontWeight.w800, letterSpacing: -.4),
                      ),
                    ),
                    if (titleSuffix != null) ...[const SizedBox(width: 8), titleSuffix!],
                  ],
                ),
              ],
            ),
          ),
          ?trailing,
        ],
      ),
    );
  }
}

/// Judul seksi (`.sec`): huruf kapital kecil, opsional tautan kanan.
class SectionLabel extends StatelessWidget {
  const SectionLabel(this.text, {super.key, this.action, this.onAction, this.trailing});

  final String text;
  final String? action;
  final VoidCallback? onAction;
  final Widget? trailing;

  @override
  Widget build(BuildContext context) {
    final t = context.tk;
    return Padding(
      padding: const EdgeInsets.fromLTRB(4, 20, 4, 10),
      child: Row(
        children: [
          Expanded(
            child: Text(
              text.toUpperCase(),
              style: TextStyle(color: t.muted, fontSize: 13, fontWeight: FontWeight.w700, letterSpacing: 1),
            ),
          ),
          ?trailing,
          if (action != null)
            GestureDetector(
              onTap: onAction,
              child: Text(
                action!,
                style: TextStyle(
                  // Terang: tautan teks bergaris bawah, bukan hijau.
                  color: t.isLight ? t.cream : t.ember,
                  decoration: t.isLight ? TextDecoration.underline : null,
                  fontWeight: FontWeight.w600,
                  fontSize: 13,
                ),
              ),
            ),
        ],
      ),
    );
  }
}

/// Baris nilai bergaris putus-putus (`.ln`).
class LineRow extends StatelessWidget {
  const LineRow(this.label, this.value, {super.key, this.valueColor, this.strong = false, this.last = false});

  final String label;
  final String value;
  final Color? valueColor;
  final bool strong;
  final bool last;

  @override
  Widget build(BuildContext context) {
    final t = context.tk;
    return Container(
      padding: const EdgeInsets.symmetric(vertical: 9),
      decoration: BoxDecoration(
        border: last ? null : Border(bottom: BorderSide(color: t.line)),
      ),
      child: Row(
        children: [
          Expanded(
            child: Text(
              label,
              style: TextStyle(
                fontSize: 13,
                color: strong ? t.cream : t.muted,
                fontWeight: strong ? FontWeight.w700 : null,
              ),
            ),
          ),
          Text(
            value,
            style: TextStyle(fontSize: 13, fontWeight: FontWeight.w700, color: valueColor, fontFeatures: tabular),
          ),
        ],
      ),
    );
  }
}

/// Deret label + nilai kecil (`.kv`).
class KvRow extends StatelessWidget {
  const KvRow(this.items, {super.key});

  final List<(String, String)> items;

  @override
  Widget build(BuildContext context) {
    final t = context.tk;
    return Padding(
      padding: const EdgeInsets.only(top: 12),
      child: Wrap(
        spacing: 16,
        runSpacing: 8,
        children: [
          for (final (k, v) in items)
            Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(k, style: TextStyle(fontSize: 12, color: t.muted)),
                const SizedBox(height: 2),
                Text(
                  v,
                  style: TextStyle(fontSize: 14, fontWeight: FontWeight.w700, fontFeatures: tabular),
                ),
              ],
            ),
        ],
      ),
    );
  }
}

/// Kotak isian berlabel (`.fld`) yang bisa diketuk untuk memilih.
class FieldBox extends StatelessWidget {
  const FieldBox({super.key, required this.label, required this.value, this.onTap, this.mono = false, this.trailing});

  final String label;
  final String value;
  final VoidCallback? onTap;
  final bool mono;
  final Widget? trailing;

  @override
  Widget build(BuildContext context) {
    final t = context.tk;
    return Pressable(
      onTap: onTap,
      scale: .985,
      child: Container(
        padding: const EdgeInsets.fromLTRB(14, 10, 14, 10),
        decoration: BoxDecoration(
          color: t.card,
          borderRadius: BorderRadius.circular(16),
          border: Border.all(color: t.line),
        ),
        child: Row(
          children: [
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    label,
                    style: TextStyle(fontSize: 11, color: t.muted, fontWeight: FontWeight.w600),
                  ),
                  const SizedBox(height: 3),
                  Text(
                    value,
                    style: TextStyle(
                      fontSize: 14,
                      fontWeight: FontWeight.w700,
                      height: 1.35,
                      fontFeatures: mono ? tabular : null,
                    ),
                  ),
                ],
              ),
            ),
            ?trailing,
          ],
        ),
      ),
    );
  }
}

// ---------------------------------------------------------------- Kontrol

class Segmented<T> extends StatelessWidget {
  const Segmented({super.key, required this.options, required this.value, required this.onChanged});

  final List<(T, String)> options;
  final T value;
  final ValueChanged<T> onChanged;

  @override
  Widget build(BuildContext context) {
    final t = context.tk;
    final idx = math.max(0, options.indexWhere((o) => o.$1 == value));
    return Container(
      height: 44,
      padding: const EdgeInsets.all(4),
      decoration: BoxDecoration(
        color: t.card,
        borderRadius: BorderRadius.circular(16),
        border: Border.all(color: t.line),
      ),
      child: LayoutBuilder(
        builder: (context, c) {
          final w = c.maxWidth / options.length;
          return Stack(
            children: [
              AnimatedPositioned(
                duration: const Duration(milliseconds: 260),
                curve: Curves.easeOutCubic,
                left: w * idx,
                top: 0,
                bottom: 0,
                width: w,
                child: Container(
                  decoration: BoxDecoration(color: t.cream, borderRadius: BorderRadius.circular(12)),
                ),
              ),
              Row(
                children: [
                  for (final (v, label) in options)
                    Expanded(
                      child: Semantics(
                        selected: v == value,
                        button: true,
                        child: GestureDetector(
                          behavior: HitTestBehavior.opaque,
                          onTap: () {
                            HapticFeedback.selectionClick();
                            onChanged(v);
                          },
                          child: Center(
                            child: AnimatedDefaultTextStyle(
                              duration: const Duration(milliseconds: 200),
                              style: TextStyle(
                                fontFamily: 'PlusJakartaSans',
                                fontSize: 13,
                                fontWeight: FontWeight.w700,
                                color: v == value ? t.ink : t.muted,
                              ),
                              child: Text(label, maxLines: 1, overflow: TextOverflow.fade, softWrap: false),
                            ),
                          ),
                        ),
                      ),
                    ),
                ],
              ),
            ],
          );
        },
      ),
    );
  }
}

/// Tombol utama bergradien (`.btn-em`) atau garis (`.btn-ghost`).
class PrimaryButton extends StatelessWidget {
  const PrimaryButton(
    this.label, {
    super.key,
    this.icon,
    this.onPressed,
    this.busy = false,
    this.ghost = false,
    this.color,
    this.height = 52,
  });

  final String label;
  final IconData? icon;
  final VoidCallback? onPressed;
  final bool busy;
  final bool ghost;
  final Color? color;
  final double height;

  @override
  Widget build(BuildContext context) {
    final t = context.tk;
    final enabled = onPressed != null && !busy;
    // Nonaktif = abu-abu padat (bukan transparan) agar tetap jelas di atas latar gelap/kamera.
    final off = !enabled && !busy && !ghost;
    final fg = ghost ? (color ?? t.cream) : (off ? t.muted : t.onEmber);
    return Semantics(
      button: true,
      enabled: enabled,
      label: label,
      excludeSemantics: true,
      child: Pressable(
        onTap: enabled ? onPressed : null,
        child: AnimatedOpacity(
          duration: const Duration(milliseconds: 200),
          opacity: enabled || busy || off ? 1 : .45,
          child: Container(
            height: height,
            decoration: BoxDecoration(
              color: off ? t.line : null,
              gradient: ghost || off ? null : t.emberGradient,
              borderRadius: BorderRadius.circular(16),
              border: ghost ? Border.all(color: t.line) : null,
              boxShadow: ghost || !enabled
                  ? null
                  : [
                      BoxShadow(
                        color: t.ember.withValues(alpha: .45),
                        blurRadius: 30,
                        offset: const Offset(0, 12),
                        spreadRadius: -10,
                      ),
                    ],
            ),
            child: Row(
              mainAxisAlignment: MainAxisAlignment.center,
              children: [
                if (busy)
                  SizedBox(width: 18, height: 18, child: CircularProgressIndicator(strokeWidth: 2, color: fg))
                else ...[
                  if (icon != null && ghost) ...[Icon(icon, size: 20, color: fg), const SizedBox(width: 8)],
                  Text(
                    label,
                    style: TextStyle(color: fg, fontWeight: FontWeight.w700, fontSize: 15),
                  ),
                  if (icon != null && !ghost) ...[const SizedBox(width: 8), Icon(icon, size: 20, color: fg)],
                ],
              ],
            ),
          ),
        ),
      ),
    );
  }
}

/// Garis tahap approval (`.steps`).
class StepsBar extends StatelessWidget {
  const StepsBar({super.key, required this.total, required this.done, this.failed = false});

  final int total;
  final int done;
  final bool failed;

  @override
  Widget build(BuildContext context) {
    final t = context.tk;
    return Row(
      children: [
        for (var i = 0; i < total; i++) ...[
          if (i > 0) const SizedBox(width: 4),
          Expanded(
            child: TweenAnimationBuilder<double>(
              tween: Tween(begin: 0, end: 1),
              duration: Duration(milliseconds: 400 + i * 120),
              builder: (_, v, _) => Container(
                height: 4,
                decoration: BoxDecoration(
                  borderRadius: BorderRadius.circular(4),
                  color: Color.lerp(
                    t.line,
                    i < done
                        ? t.ok
                        : i == done
                        ? (failed ? t.fail : (t.isLight ? t.info : t.ember))
                        : t.line,
                    v,
                  ),
                ),
              ),
            ),
          ),
        ],
      ],
    );
  }
}

/// Cincin progres bergradien merek (`.ring`), beranimasi saat muncul.
class RingProgress extends StatelessWidget {
  const RingProgress({super.key, required this.value, required this.label, this.size = 66});

  final double value;
  final String label;
  final double size;

  @override
  Widget build(BuildContext context) {
    final t = context.tk;
    return SizedBox(
      width: size,
      height: size,
      child: TweenAnimationBuilder<double>(
        tween: Tween(begin: 0, end: value.clamp(0, 1)),
        duration: const Duration(milliseconds: 900),
        curve: Curves.easeOutCubic,
        builder: (_, v, _) => CustomPaint(
          painter: _RingPainter(v, t),
          child: Center(
            child: Text(
              label,
              style: const TextStyle(fontSize: 15, fontWeight: FontWeight.w700, fontFeatures: tabular),
            ),
          ),
        ),
      ),
    );
  }
}

class _RingPainter extends CustomPainter {
  _RingPainter(this.v, this.t);

  final double v;
  final ErayaTokens t;

  @override
  void paint(Canvas canvas, Size size) {
    final stroke = size.width * 9 / 84;
    final rect = Offset.zero & size;
    final r = rect.deflate(stroke / 2 + size.width * 4 / 84);
    canvas.drawArc(
      r,
      0,
      math.pi * 2,
      false,
      Paint()
        ..style = PaintingStyle.stroke
        ..strokeWidth = stroke
        ..color = t.line,
    );
    if (v <= 0) return;
    canvas.drawArc(
      r,
      -math.pi / 2,
      math.pi * 2 * v,
      false,
      Paint()
        ..style = PaintingStyle.stroke
        ..strokeWidth = stroke
        ..strokeCap = StrokeCap.round
        ..shader = LinearGradient(colors: [t.ember, t.ember2]).createShader(rect),
    );
  }

  @override
  bool shouldRepaint(_RingPainter old) => old.v != v || old.t != t;
}

/// Animasi presensi di samping jam beranda: gelombang radar + cincin progres jam kerja,
/// ikon & keterangan mengikuti status (belum masuk / sedang bekerja / selesai).
class PresenceBeacon extends StatefulWidget {
  const PresenceBeacon({
    super.key,
    required this.color,
    required this.icon,
    required this.caption,
    this.progress,
    this.offline = false,
  });

  final Color color;
  final IconData icon;
  final String caption;
  final double? progress;
  final bool offline;

  @override
  State<PresenceBeacon> createState() => _PresenceBeaconState();
}

class _PresenceBeaconState extends State<PresenceBeacon> with SingleTickerProviderStateMixin {
  late final _c = AnimationController(vsync: this, duration: const Duration(milliseconds: 2600))..repeat();

  @override
  void dispose() {
    _c.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final t = context.tk;
    final c = widget.color;
    return Semantics(
      label: widget.caption,
      excludeSemantics: true,
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          SizedBox(
            width: 92,
            height: 92,
            child: AnimatedBuilder(
              animation: _c,
              builder: (_, child) =>
                  CustomPaint(painter: _BeaconPainter(_c.value, c, t.line, widget.progress), child: child),
              child: Center(
                child: Container(
                  width: 46,
                  height: 46,
                  decoration: BoxDecoration(
                    shape: BoxShape.circle,
                    color: c.withValues(alpha: .16),
                    border: Border.all(color: c.withValues(alpha: .45)),
                  ),
                  child: Icon(widget.offline ? Icons.cloud_off_rounded : widget.icon, color: c, size: 24),
                ),
              ),
            ),
          ),
          const SizedBox(height: 4),
          Text(
            widget.caption,
            textAlign: TextAlign.center,
            style: TextStyle(fontSize: 11, fontWeight: FontWeight.w700, color: c, fontFeatures: tabular),
          ),
        ],
      ),
    );
  }
}

class _BeaconPainter extends CustomPainter {
  _BeaconPainter(this.v, this.color, this.track, this.progress);

  final double v;
  final Color color, track;
  final double? progress;

  @override
  void paint(Canvas canvas, Size size) {
    final o = size.center(Offset.zero);
    final maxR = size.width / 2;
    // Dua gelombang radar berselang setengah periode.
    for (final phase in [v, (v + .5) % 1]) {
      canvas.drawCircle(
        o,
        26 + (maxR - 26) * phase,
        Paint()
          ..style = PaintingStyle.stroke
          ..strokeWidth = 2
          ..color = color.withValues(alpha: (1 - phase) * .5),
      );
    }
    if (progress == null) return;
    final r = Rect.fromCircle(center: o, radius: 30);
    final ring = Paint()
      ..style = PaintingStyle.stroke
      ..strokeWidth = 4
      ..strokeCap = StrokeCap.round;
    canvas.drawArc(r, 0, math.pi * 2, false, ring..color = track);
    canvas.drawArc(r, -math.pi / 2, math.pi * 2 * progress!.clamp(0, 1), false, ring..color = color);
  }

  @override
  bool shouldRepaint(_BeaconPainter o) => o.v != v || o.color != color || o.progress != progress;
}

// ---------------------------------------------------------------- Nav bawah

class NavItem {
  const NavItem(this.icon, this.label);
  final IconData icon;
  final String label;
}

/// Nav bawah [ConvexAppBar] gaya "fixed": lengkung (convex) tetap di tengah untuk tombol absen
/// (item `null` = posisi tombol, harus di tengah). Tab aktif: ikon membesar + garis aksen.
/// Tombol absen: kotak membulat berisi ikon + label; warna mengikuti status presensi.
class FloatingNav extends StatefulWidget {
  const FloatingNav({
    super.key,
    required this.items,
    required this.current,
    required this.onTap,
    required this.onFab,
    this.fabIcon = Icons.login_rounded,
    this.fabLabel = 'Absen',
    this.fabColor,
  });

  final List<NavItem?> items;
  final int current;
  final ValueChanged<int> onTap;
  final VoidCallback onFab;
  final IconData fabIcon;
  final String fabLabel;

  /// null = gradien merek.
  final Color? fabColor;

  @override
  State<FloatingNav> createState() => _FloatingNavState();
}

class _FloatingNavState extends State<FloatingNav> {
  final _bar = GlobalKey<ConvexAppBarState>();

  int get _fabAt => widget.items.indexOf(null);
  int _slotOf(int tab) => tab >= _fabAt ? tab + 1 : tab;

  @override
  void didUpdateWidget(FloatingNav old) {
    super.didUpdateWidget(old);
    // Tab diganti dari luar (mis. tombol "Semua" di beranda): geser penanda nav.
    final slot = _slotOf(widget.current);
    if (_bar.currentState?.currentIndex != slot) _bar.currentState?.animateTo(slot);
  }

  @override
  Widget build(BuildContext context) {
    final t = context.tk;
    assert(_fabAt == widget.items.length ~/ 2, 'tombol absen harus di tengah');
    return ConvexAppBar.builder(
      key: _bar,
      count: widget.items.length,
      initialActiveIndex: _slotOf(widget.current),
      backgroundColor: t.card,
      shadowColor: Colors.black.withValues(alpha: t.isLight ? .10 : .45),
      elevation: 10,
      cornerRadius: 26,
      height: 64,
      top: -30,
      curveSize: 100,
      curve: Curves.easeOutBack,
      // Tombol tengah bukan tab: jalankan aksi absen, jangan pindahkan pilihan.
      onTapNotify: (i) {
        if (i == _fabAt) {
          widget.onFab();
          return false;
        }
        return true;
      },
      onTap: (i) => widget.onTap(i > _fabAt ? i - 1 : i),
      itemBuilder: _NavBuilder(
        items: widget.items,
        tokens: t,
        fab: _NavFab(icon: widget.fabIcon, label: widget.fabLabel, color: widget.fabColor),
      ),
    );
  }
}

class _NavBuilder extends DelegateBuilder {
  _NavBuilder({required this.items, required this.tokens, required this.fab});

  final List<NavItem?> items;
  final ErayaTokens tokens;
  final Widget fab;

  @override
  bool fixed() => true;

  @override
  Widget build(BuildContext context, int index, bool active) {
    final it = items[index];
    if (it == null) return Center(child: fab);
    final t = tokens;
    return Semantics(
      selected: active,
      button: true,
      label: it.label,
      excludeSemantics: true,
      child: Column(
        mainAxisAlignment: MainAxisAlignment.center,
        children: [
          AnimatedScale(
            scale: active ? 1.15 : 1,
            duration: const Duration(milliseconds: 260),
            curve: Curves.easeOutBack,
            child: Icon(it.icon, size: 22, color: active ? t.ember : t.muted),
          ),
          const SizedBox(height: 4),
          Text(
            it.label,
            maxLines: 1,
            style: TextStyle(
              fontSize: 10.5,
              fontWeight: active ? FontWeight.w800 : FontWeight.w600,
              color: active ? t.cream : t.muted,
            ),
          ),
          const SizedBox(height: 3),
          AnimatedContainer(
            duration: const Duration(milliseconds: 260),
            width: active ? 18 : 0,
            height: 3,
            decoration: BoxDecoration(
              borderRadius: BorderRadius.circular(2),
              gradient: LinearGradient(colors: [t.ember, t.ember2]),
            ),
          ),
        ],
      ),
    );
  }
}

/// Tombol absen tengah: kotak membulat dengan cahaya yang "bernapas" agar mudah ditemukan.
class _NavFab extends StatefulWidget {
  const _NavFab({required this.icon, required this.label, required this.color});

  final IconData icon;
  final String label;
  final Color? color;

  @override
  State<_NavFab> createState() => _NavFabState();
}

class _NavFabState extends State<_NavFab> with SingleTickerProviderStateMixin {
  late final _c = AnimationController(vsync: this, duration: const Duration(milliseconds: 1800))..repeat(reverse: true);

  @override
  void dispose() {
    _c.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final t = context.tk;
    final c = widget.color;
    final glow = c ?? t.ember;
    final fg = c == null ? t.onEmber : Colors.white;
    return Semantics(
      button: true,
      label: widget.label,
      excludeSemantics: true,
      child: AnimatedBuilder(
        animation: _c,
        builder: (_, child) => AnimatedContainer(
          duration: const Duration(milliseconds: 300),
          width: 66,
          height: 60,
          decoration: BoxDecoration(
            gradient: c == null
                ? t.emberGradient
                : LinearGradient(
                    colors: [Color.lerp(c, Colors.white, .12)!, Color.lerp(c, Colors.black, .22)!],
                    begin: Alignment.topLeft,
                    end: Alignment.bottomRight,
                  ),
            borderRadius: BorderRadius.circular(20),
            border: Border.all(color: Colors.white.withValues(alpha: .22)),
            boxShadow: [
              BoxShadow(
                color: glow.withValues(alpha: .30 + .30 * _c.value),
                blurRadius: 14 + 12 * _c.value,
                offset: const Offset(0, 6),
                spreadRadius: -4,
              ),
            ],
          ),
          child: child,
        ),
        child: AnimatedSwitcher(
          duration: const Duration(milliseconds: 260),
          transitionBuilder: (w, a) => ScaleTransition(
            scale: a,
            child: FadeTransition(opacity: a, child: w),
          ),
          child: Column(
            key: ValueKey(widget.label),
            mainAxisAlignment: MainAxisAlignment.center,
            children: [
              Icon(widget.icon, color: fg, size: 22),
              const SizedBox(height: 2),
              Text(
                widget.label,
                maxLines: 1,
                style: TextStyle(fontSize: 10.5, fontWeight: FontWeight.w800, color: fg),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

// ---------------------------------------------------------------- Lain-lain

/// Muncul pelan dari bawah, berurutan menurut [index].
class FadeIn extends StatelessWidget {
  const FadeIn({super.key, required this.child, this.index = 0});

  final Widget child;
  final int index;

  @override
  Widget build(BuildContext context) {
    return TweenAnimationBuilder<double>(
      tween: Tween(begin: 0, end: 1),
      duration: Duration(milliseconds: 380 + math.min(index, 8) * 60),
      curve: Curves.easeOutCubic,
      builder: (_, v, child) => Opacity(
        opacity: v,
        child: Transform.translate(offset: Offset(0, (1 - v) * 14), child: child),
      ),
      child: child,
    );
  }
}

/// Pesan sukses/galat di dalam layar.
class Banner2 extends StatelessWidget {
  const Banner2(this.text, {super.key, this.kind = StatusKind.fail});

  final String text;
  final StatusKind kind;

  @override
  Widget build(BuildContext context) {
    final t = context.tk;
    final c = switch (kind) {
      StatusKind.ok => t.ok,
      StatusKind.warn => t.warn,
      StatusKind.waiting => t.info,
      _ => t.fail,
    };
    return Container(
      margin: const EdgeInsets.only(bottom: 12),
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(color: t.soft(c), borderRadius: BorderRadius.circular(14)),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Icon(StatusPill.iconFor(kind), size: 18, color: c),
          const SizedBox(width: 8),
          Expanded(
            child: Text(
              text,
              style: TextStyle(color: c, fontWeight: FontWeight.w600, fontSize: 13),
            ),
          ),
        ],
      ),
    );
  }
}

/// Penanda data contoh untuk layar yang belum punya backend.
class SampleBadge extends StatelessWidget {
  const SampleBadge({super.key});

  @override
  Widget build(BuildContext context) {
    return const StatusPill(StatusKind.warn, 'Data contoh');
  }
}

class EmptyNote extends StatelessWidget {
  const EmptyNote(this.text, {super.key, this.icon = Icons.inbox_outlined});

  final String text;
  final IconData icon;

  @override
  Widget build(BuildContext context) {
    final t = context.tk;
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 28),
      child: Column(
        children: [
          Icon(icon, size: 32, color: t.muted),
          const SizedBox(height: 8),
          Text(
            text,
            textAlign: TextAlign.center,
            style: TextStyle(color: t.muted, fontSize: 13),
          ),
        ],
      ),
    );
  }
}

class Loading extends StatelessWidget {
  const Loading({super.key});

  @override
  Widget build(BuildContext context) => const Padding(
    padding: EdgeInsets.all(32),
    child: Center(child: CircularProgressIndicator()),
  );
}

TextStyle mutedXs(BuildContext c) => TextStyle(color: c.tk.muted, fontSize: 11);
TextStyle mutedSm(BuildContext c) => TextStyle(color: c.tk.muted, fontSize: 12);
const titleSm = TextStyle(fontWeight: FontWeight.w700, fontSize: 13);
const titleMd = TextStyle(fontWeight: FontWeight.w700, fontSize: 14);

/// Baris kartu umum: tile/avatar + judul/subjudul + trailing.
class RowCard extends StatelessWidget {
  const RowCard({
    super.key,
    this.leading,
    required this.title,
    this.subtitle,
    this.trailing,
    this.onTap,
    this.borderColor,
    this.padding = const EdgeInsets.symmetric(horizontal: 14, vertical: 12),
  });

  final Widget? leading;
  final String title;
  final String? subtitle;
  final Widget? trailing;
  final VoidCallback? onTap;
  final Color? borderColor;
  final EdgeInsets padding;

  @override
  Widget build(BuildContext context) {
    return AppCard(
      padding: padding,
      onTap: onTap,
      borderColor: borderColor,
      child: Row(
        children: [
          if (leading != null) ...[leading!, const SizedBox(width: 12)],
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(title, style: titleSm, maxLines: 2, overflow: TextOverflow.ellipsis),
                if (subtitle != null && subtitle!.isNotEmpty) ...[
                  const SizedBox(height: 2),
                  Text(subtitle!, style: mutedXs(context), maxLines: 2, overflow: TextOverflow.ellipsis),
                ],
              ],
            ),
          ),
          if (trailing != null) ...[const SizedBox(width: 8), trailing!],
        ],
      ),
    );
  }
}

/// Kerangka layar turunan: header dengan tombol kembali, isi bergulir, tombol bawah opsional (`.foot`).
class SubPage extends StatelessWidget {
  const SubPage({
    super.key,
    required this.title,
    required this.children,
    this.kicker,
    this.trailing,
    this.footer,
    this.onRefresh,
    this.titleSuffix,
    this.tab = false,
  });

  /// Dipakai sebagai tab di kerangka utama: tanpa tombol kembali, beri ruang untuk nav melayang.
  final bool tab;
  final String title;
  final String? kicker;
  final Widget? trailing;
  final Widget? titleSuffix;
  final List<Widget> children;
  final Widget? footer;
  final Future<void> Function()? onRefresh;

  @override
  Widget build(BuildContext context) {
    final list = ListView(
      padding: EdgeInsets.fromLTRB(
        18,
        6,
        18,
        tab
            ? navClearance + MediaQuery.paddingOf(context).bottom
            : footer == null
            ? 28
            : 100,
      ),
      children: [
        ScreenHeader(title, back: !tab, kicker: kicker, trailing: trailing, titleSuffix: titleSuffix),
        ...children,
      ],
    );
    return Scaffold(
      body: SafeArea(
        child: onRefresh == null ? list : RefreshIndicator(onRefresh: onRefresh!, child: list),
      ),
      bottomNavigationBar: footer == null
          ? null
          : SafeArea(minimum: const EdgeInsets.fromLTRB(18, 0, 18, 18), child: footer!),
    );
  }
}
