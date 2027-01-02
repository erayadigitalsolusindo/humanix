# ML Kit membuat registrar lewat refleksi. Aturan bawaannya tidak menjaga konstruktor, sehingga R8 (AGP 9) membuangnya
# dan deteksi wajah gagal di build rilis.
-keep class * implements com.google.firebase.components.ComponentRegistrar { <init>(); }
