import 'dart:convert';
import 'dart:typed_data';
import 'dart:ui' as ui;

import 'package:flutter/material.dart';
import 'package:flutter/rendering.dart';

import '../../core/ui/widgets.dart';

/// Potong foto profil: geser (pan) dan cubit (zoom) di dalam bingkai persegi, lalu simpan.
/// Mengembalikan data URL PNG 400×400 lewat `Navigator.pop`.
class PhotoCropPage extends StatefulWidget {
  const PhotoCropPage({super.key, required this.bytes});

  final Uint8List bytes;

  @override
  State<PhotoCropPage> createState() => _PhotoCropPageState();
}

class _PhotoCropPageState extends State<PhotoCropPage> {
  static const _outPx = 400.0;
  final _boundary = GlobalKey();
  final _ctrl = TransformationController();
  ui.Image? _img;
  bool _saving = false;
  bool _placed = false; // posisi awal (tengah) sudah dipasang

  @override
  void initState() {
    super.initState();
    decodeImageFromList(widget.bytes).then((i) {
      if (mounted) setState(() => _img = i);
    });
  }

  @override
  void dispose() {
    _ctrl.dispose();
    super.dispose();
  }

  Future<void> _save(double side) async {
    setState(() => _saving = true);
    final ro = _boundary.currentContext!.findRenderObject()! as RenderRepaintBoundary;
    final shot = await ro.toImage(pixelRatio: _outPx / side);
    final png = await shot.toByteData(format: ui.ImageByteFormat.png);
    if (!mounted) return;
    Navigator.of(context).pop('data:image/png;base64,${base64Encode(png!.buffer.asUint8List())}');
  }

  @override
  Widget build(BuildContext context) {
    final img = _img;
    return Scaffold(
      backgroundColor: Colors.black,
      appBar: AppBar(
        backgroundColor: Colors.black,
        foregroundColor: Colors.white,
        title: const Text('Atur foto profil'),
      ),
      body: img == null
          ? const Center(child: CircularProgressIndicator())
          : LayoutBuilder(
              builder: (context, c) {
                final side = c.maxWidth - 48;
                // Sisi terpendek gambar = sisi bingkai, jadi bingkai selalu terisi (zoom minimal 1).
                final k = side / (img.width < img.height ? img.width : img.height);
                final w = img.width * k, h = img.height * k;
                if (!_placed) {
                  _placed = true;
                  _ctrl.value = Matrix4.translationValues(-(w - side) / 2, -(h - side) / 2, 0);
                }
                return Column(
                  children: [
                    const SizedBox(height: 24),
                    Center(
                      child: Stack(
                        children: [
                          RepaintBoundary(
                            key: _boundary,
                            child: SizedBox.square(
                              dimension: side,
                              child: ClipRect(
                                child: InteractiveViewer(
                                  transformationController: _ctrl,
                                  constrained: false,
                                  minScale: 1,
                                  maxScale: 5,
                                  boundaryMargin: EdgeInsets.zero,
                                  child: SizedBox(
                                    width: w,
                                    height: h,
                                    child: Image.memory(widget.bytes, fit: BoxFit.fill),
                                  ),
                                ),
                              ),
                            ),
                          ),
                          // Panduan lingkaran (tidak ikut tersimpan: di luar RepaintBoundary).
                          IgnorePointer(
                            child: Container(
                              width: side,
                              height: side,
                              decoration: BoxDecoration(
                                shape: BoxShape.circle,
                                border: Border.all(color: Colors.white70, width: 2),
                              ),
                            ),
                          ),
                        ],
                      ),
                    ),
                    const SizedBox(height: 16),
                    const Text(
                      'Geser untuk memposisikan, cubit untuk memperbesar.',
                      style: TextStyle(color: Colors.white70, fontSize: 13),
                    ),
                    const Spacer(),
                    SafeArea(
                      minimum: const EdgeInsets.fromLTRB(24, 0, 24, 16),
                      child: PrimaryButton(
                        'Simpan foto',
                        icon: Icons.check_rounded,
                        busy: _saving,
                        onPressed: () => _save(side),
                      ),
                    ),
                  ],
                );
              },
            ),
    );
  }
}
