// Latar 3D meja kerja (Three.js): ruang rapat kantor. Presenter menunjuk grafik pertumbuhan di layar, peserta menyimak,
// satu orang tertidur dengan huruf ZzzZ melayang. Terang = siang dengan langit kota; gelap = malam, ruangan sudah kosong kecuali yang tertidur, layar menampilkan logo aplikasi.
// Dimuat dengan import dinamis dari EmptyBg.svelte supaya tidak membebani halaman lain.
import {
	AmbientLight, BoxGeometry, CanvasTexture, CapsuleGeometry, CircleGeometry, Color, CylinderGeometry, DirectionalLight, Group, HemisphereLight, Mesh, MeshBasicMaterial,
	MeshStandardMaterial, PerspectiveCamera, PlaneGeometry, PointLight, Scene, ShaderMaterial, SphereGeometry, Sprite, SpriteMaterial, SRGBColorSpace, Vector2, Vector3, WebGLRenderer
} from 'three';
import { brand } from '#lib/brand.svelte.ts';

// Pemandangan kota di jendela: dua lapis gedung; siang langit biru, malam jendela gedung menyala acak.
const UV_VERT = `varying vec2 vUv; void main(){ vUv=uv; gl_Position=projectionMatrix*modelViewMatrix*vec4(position,1.); }`;
const CITY = `precision highp float; varying vec2 vUv; uniform float uTime,uDay,uWin;
float hash(vec2 p){ p=fract(p*vec2(123.34,456.21)); p+=dot(p,p+45.32); return fract(p.x*p.y); }
vec3 layer(vec2 p,float k,float lo,float hi,float seed,vec3 wall,vec3 dark,inout float hit){
	float col=floor(p.x*k), bh=lo+hi*hash(vec2(col,seed)); if(p.y>bh) return vec3(0.); hit=1.;
	vec2 cell=vec2(p.x*k*5.,p.y*30.), g=fract(cell); float win=step(.3,g.x)*step(g.x,.7)*step(.3,g.y)*step(g.y,.72);
	float lit=step(.58,hash(floor(cell)+seed+floor(uTime*.05+hash(floor(cell))*9.)));
	vec3 day=mix(wall,wall*.8+vec3(.1,.16,.25),win), night=mix(dark,vec3(1.,.82,.45)*(.6+.4*hash(floor(cell)+3.)),win*lit);
	return mix(night,day,uDay);
}
void main(){
	vec2 p=vUv*vec2(uWin,1.); float h=vUv.y, a=0., b=0.;
	vec3 sky=mix(mix(vec3(.10,.14,.30),vec3(.01,.02,.07),h),mix(vec3(.82,.90,.98),vec3(.45,.68,.93),h),uDay);
	sky+=(1.-uDay)*vec3(.9,.95,1.)*step(.985,hash(floor(p*90.)))*step(.45,h);
	vec3 far=layer(p+vec2(.37,0.),9.,.25,.35,1.,vec3(.70,.78,.88),vec3(.05,.07,.13),a);
	vec3 near=layer(p,4.,.12,.45,7.,vec3(.56,.64,.76),vec3(.03,.04,.08),b);
	gl_FragColor=vec4(mix(mix(sky,far,a),near,b),1.);
}`;

// Material dengan isi sama dipakai bersama: ratusan objek kecil, jadi lebih sedikit material = lebih sedikit kerja per frame.
const mats = new Map<string, MeshStandardMaterial>();
const mat = (color: number, o: { e?: number; ei?: number; r?: number; m?: number } = {}) => {
	const k = `${color}|${o.e}|${o.ei}|${o.r}|${o.m}`;
	let m = mats.get(k);
	if (!m) mats.set(k, (m = new MeshStandardMaterial({ color, roughness: o.r ?? 0.8, metalness: o.m ?? 0, emissive: o.e ?? 0, emissiveIntensity: o.ei ?? 0 })));
	return m;
};
const box = (w: number, h: number, d: number, m: MeshStandardMaterial | MeshBasicMaterial, x: number, y: number, z: number) => { const b = new Mesh(new BoxGeometry(w, h, d), m); b.position.set(x, y, z); return b; };
const v3 = (x: number, y: number, z: number) => new Vector3(x, y, z);
function limb(a: Vector3, b: Vector3, r: number, m: MeshStandardMaterial) {
	const l = new Mesh(new CapsuleGeometry(r, a.distanceTo(b), 4, 10), m);
	l.position.copy(a).add(b).multiplyScalar(0.5); l.quaternion.setFromUnitVectors(v3(0, 1, 0), b.clone().sub(a).normalize()); return l;
}

type Look = { skin: number; shirt: number; pants: number; hair: number; style?: 'short' | 'long' | 'hijab'; tie?: number };

// Kepala menghadap +z; gaya rambut pendek, panjang, atau berhijab.
function head(l: Look, closed = false) {
	const g = new Group(), skin = mat(l.skin), hair = mat(l.hair), face = new Mesh(new SphereGeometry(0.12, 20, 16), skin);
	face.scale.set(0.92, 1.12, 1); g.add(face);
	const back = new Mesh(new SphereGeometry(l.style === 'hijab' ? 0.135 : 0.127, 20, 16), hair);
	back.position.set(0, 0.025, l.style === 'hijab' ? -0.03 : -0.022); back.scale.set(l.style === 'hijab' ? 1.02 : 0.95, 1.08, 0.98); g.add(back);
	if (l.style === 'long') g.add(limb(v3(0, 0.02, -0.08), v3(0, -0.2, -0.1), 0.1, hair));
	if (l.style === 'hijab') { const c = new Mesh(new CylinderGeometry(0.12, 0.21, 0.24, 20), hair); c.position.set(0, -0.15, -0.02); g.add(c); }
	const eye = mat(0x1d1d22), nose = new Mesh(new SphereGeometry(0.017, 8, 8), skin); nose.position.set(0, -0.01, 0.122); g.add(nose);
	for (const s of [-1, 1]) {
		const e = new Mesh(closed ? new BoxGeometry(0.03, 0.006, 0.01) : new SphereGeometry(0.013, 8, 8), eye); e.position.set(s * 0.042, 0.02, 0.112); g.add(e);
	}
	return g;
}

function chair(dark: boolean) {
	const g = new Group(), m = mat(dark ? 0x1f2633 : 0x2b3442, { r: 0.6 }), steel = mat(0x9aa3ad, { r: 0.4, m: 0.4 });
	g.add(box(0.5, 0.07, 0.48, m, 0, 0.45, 0), box(0.5, 0.38, 0.06, m, 0, 0.7, -0.25));
	const post = new Mesh(new CylinderGeometry(0.03, 0.03, 0.4, 8), steel); post.position.y = 0.22; g.add(post);
	for (let i = 0; i < 5; i++) { const a = (i / 5) * Math.PI * 2, leg = box(0.04, 0.03, 0.3, steel, Math.sin(a) * 0.15, 0.03, Math.cos(a) * 0.15); leg.rotation.y = a; g.add(leg); }
	return g;
}

// Orang duduk menghadap +z dengan lengan di atas meja; pose 'sleep' menelungkup di atas lengan.
function sitter(l: Look, dark: boolean, pose: 'listen' | 'notes' | 'sleep' = 'listen') {
	const g = new Group(), shirt = mat(l.shirt), pants = mat(l.pants), skin = mat(l.skin), shoe = mat(0x23201e);
	g.add(chair(dark));
	for (const s of [-1, 1]) {
		g.add(limb(v3(s * 0.1, 0.53, -0.05), v3(s * 0.12, 0.53, 0.36), 0.075, pants), limb(v3(s * 0.12, 0.52, 0.38), v3(s * 0.13, 0.1, 0.44), 0.055, pants));
		g.add(box(0.1, 0.06, 0.2, shoe, s * 0.13, 0.04, 0.5));
	}
	const body = new Group(); g.add(body);
	const sleep = pose === 'sleep', top = sleep ? v3(0, 0.88, 0.22) : v3(0, 0.95, -0.08);
	body.add(limb(v3(0, 0.6, -0.07), top, 0.16, shirt));
	if (l.tie) body.add(limb(v3(0, top.y + 0.02, top.z + 0.15), v3(0, 0.72, sleep ? 0.2 : 0.08), 0.022, mat(l.tie)));
	const h = head(l, sleep);
	if (sleep) { h.position.set(0.02, 0.98, 0.5); h.rotation.set(1.15, 0, 0.5); } else h.position.set(0, 1.27, -0.06);
	body.add(h);
	if (!sleep) body.add(limb(v3(0, 1.08, -0.07), v3(0, 1.16, -0.06), 0.045, skin));
	const arms = [-1, 1].map((s) => {
		const a = new Group(), sh = sleep ? v3(s * 0.2, 0.96, 0.2) : v3(s * 0.2, 1.0, -0.07), el = sleep ? v3(s * 0.28, 0.84, 0.48) : v3(s * 0.25, 0.8, 0.14);
		const hand = sleep ? v3(s * -0.1, 0.86, 0.5) : pose === 'notes' && s > 0 ? v3(0.12, 0.81, 0.45) : v3(s * 0.12, 0.81, 0.42);
		a.add(limb(sh, el, 0.05, shirt), limb(el, hand, 0.037, skin)); body.add(a); return a;
	});
	return { g, head: h, body, arms };
}

function presenter(l: Look) {
	const g = new Group(), shirt = mat(l.shirt), pants = mat(l.pants), skin = mat(l.skin), shoe = mat(0x23201e);
	for (const s of [-1, 1]) g.add(limb(v3(s * 0.1, 0.95, 0), v3(s * 0.11, 0.1, 0.02), 0.065, pants), box(0.1, 0.06, 0.22, shoe, s * 0.11, 0.04, 0.06));
	g.add(limb(v3(0, 1.02, 0), v3(0, 1.42, 0), 0.17, shirt), limb(v3(0, 1.55, 0), v3(0, 1.65, 0.01), 0.045, skin));
	if (l.tie) g.add(limb(v3(0, 1.55, 0.16), v3(0, 1.2, 0.17), 0.022, mat(l.tie)));
	const h = head(l); h.position.set(0, 1.78, 0.01); g.add(h);
	// Lengan kiri (-x) terangkat menunjuk layar; lengan kanan memegang pointer di samping badan.
	const point = new Group(); point.position.set(-0.22, 1.5, 0);
	point.add(limb(v3(0, 0, 0), v3(-0.3, 0.05, 0.12), 0.05, shirt), limb(v3(-0.3, 0.05, 0.12), v3(-0.58, 0.14, 0.2), 0.037, skin));
	g.add(point, limb(v3(0.22, 1.5, 0), v3(0.26, 1.2, 0.05), 0.05, shirt), limb(v3(0.26, 1.2, 0.05), v3(0.24, 0.98, 0.14), 0.037, skin));
	return { g, head: h, point };
}

// Layar presentasi digambar di kanvas. Siang: grafik yang batangnya tumbuh tiap siklus lalu diam (kanvas hanya digambar ulang saat tumbuh).
// Malam: rapat sudah bubar, layar menampilkan logo aplikasi.
function chartScreen(dark: boolean) {
	const cv = document.createElement('canvas'); cv.width = 1024; cv.height = 576;
	const c = cv.getContext('2d')!, tex = new CanvasTexture(cv); tex.colorSpace = SRGBColorSpace;
	const V = [32, 41, 38, 55, 68, 86], Y = ['2021', '2022', '2023', '2024', '2025', '2026'];
	const bg = '#ffffff', ink = '#1b3e5e', grid = '#e3ebf5', bars = ['#9cc4ee', '#2d659a'];
	let shown = -1;
	function draw(p: number) {
		if (Math.abs(p - shown) < 0.004) return; shown = p;
		c.fillStyle = bg; c.fillRect(0, 0, 1024, 576);
		c.strokeStyle = grid; c.lineWidth = 2;
		for (let i = 0; i <= 4; i++) { c.beginPath(); c.moveTo(90, 490 - i * 95); c.lineTo(980, 490 - i * 95); c.stroke(); }
		c.fillStyle = ink; c.font = '600 26px sans-serif'; c.textAlign = 'center';
		const pts: [number, number][] = [];
		V.forEach((v, i) => {
			const x = 170 + i * 140, hgt = v * 4.4 * Math.min(1, Math.max(0, p * 1.6 - i * 0.12)), gr = c.createLinearGradient(0, 490 - hgt, 0, 490);
			gr.addColorStop(0, bars[1]); gr.addColorStop(1, bars[0]); c.fillStyle = gr; c.fillRect(x - 40, 490 - hgt, 80, hgt);
			c.fillStyle = ink; c.fillText(Y[i], x, 530); pts.push([x, 490 - hgt - 30]);
		});
		c.strokeStyle = '#16a34a'; c.lineWidth = 7; c.lineJoin = 'round'; c.beginPath(); pts.forEach(([x, y], i) => (i ? c.lineTo(x, y) : c.moveTo(x, y))); c.stroke();
		c.fillStyle = c.strokeStyle; pts.forEach(([x, y]) => { c.beginPath(); c.arc(x, y, 10, 0, 7); c.fill(); });
		c.globalAlpha = Math.min(1, Math.max(0, p * 3 - 2)); c.font = '800 64px sans-serif'; c.textAlign = 'left'; c.fillText('+28% ▲', 110, 90); c.globalAlpha = 1;
		tex.needsUpdate = true;
	}
	function logo() {
		const bgr = c.createRadialGradient(512, 288, 40, 512, 288, 620); bgr.addColorStop(0, '#16335c'); bgr.addColorStop(1, '#050b18');
		c.fillStyle = bgr; c.fillRect(0, 0, 1024, 576); tex.needsUpdate = true;
		const img = new Image();
		img.onload = () => {
			const k = Math.min(780 / img.naturalWidth, 440 / img.naturalHeight), w = img.naturalWidth * k, h = img.naturalHeight * k;
			// Garis tepi putih seperti logo di header mode gelap (app.css .logo).
			c.filter = 'drop-shadow(2px 0 0 #fff) drop-shadow(-2px 0 0 #fff) drop-shadow(0 2px 0 #fff) drop-shadow(0 -2px 0 #fff) drop-shadow(0 0 24px rgba(120,180,255,.6))';
			c.drawImage(img, 512 - w / 2, 288 - h / 2, w, h); c.filter = 'none'; tex.needsUpdate = true;
		};
		img.src = brand.logo || '/logo.webp';
	}
	if (dark) logo(); else draw(0);
	const g = new Group();
	g.add(box(3.3, 1.95, 0.08, mat(0x1a1d23, { r: 0.4 }), 0, 0, 0));
	const s = new Mesh(new PlaneGeometry(3.12, 1.755), new MeshBasicMaterial({ map: tex })); s.position.z = 0.045; g.add(s);
	return { g, tick: (t: number) => { if (!dark) draw(Math.min(1, (t % 12) / 4)); } };
}

// Huruf ZzzZ dari kanvas, melayang naik-pudar bergiliran di atas kepala yang tidur.
function snore(dark: boolean) {
	const cv = document.createElement('canvas'); cv.width = cv.height = 128;
	const c = cv.getContext('2d')!; c.font = '900 110px sans-serif'; c.textAlign = 'center'; c.textBaseline = 'middle';
	c.lineWidth = 10; c.strokeStyle = dark ? '#0b1626' : '#ffffff'; c.strokeText('Z', 64, 68); c.fillStyle = '#ffffff'; c.fillText('Z', 64, 68);
	const tex = new CanvasTexture(cv); tex.colorSpace = SRGBColorSpace;
	const g = new Group(), size = [0.55, 0.34, 0.4, 0.66];
	const zs = size.map(() => { const s = new Sprite(new SpriteMaterial({ map: tex, color: new Color(dark ? 0xbfe0ff : 0x2d659a), transparent: true, depthWrite: false })); g.add(s); return s; });
	return {
		g,
		tick: (t: number) => zs.forEach((s, i) => {
			const u = (t * 0.22 + i * 0.25) % 1;
			s.position.set(u * 0.7 + Math.sin(u * 9 + i) * 0.06, u * 1.3, 0); s.scale.setScalar(size[i] * (0.55 + u * 0.7)); s.material.opacity = Math.sin(Math.PI * u);
		})
	};
}

function meetingRoom(dark: boolean) {
	const scene = new Scene(), camera = new PerspectiveCamera(45, 1, 0.1, 100), uTime = { value: 0 }, WALL = -3.5;
	scene.background = new Color(dark ? 0x0a0f1c : 0xeef1f5);
	const wallM = mat(dark ? 0x4a5160 : 0xf7f8fa, { r: 0.95 }), floorM = mat(dark ? 0x2c3442 : 0xc9b79a, { r: 0.9 }), wood = mat(dark ? 0x5a4030 : 0x8a6244, { r: 0.55 });
	const floor = new Mesh(new PlaneGeometry(60, 30).rotateX(-Math.PI / 2), floorM); floor.receiveShadow = true; scene.add(floor);
	const wall = new Mesh(new PlaneGeometry(60, 12), wallM); wall.position.set(0, 6, WALL); wall.receiveShadow = true; scene.add(wall);
	scene.add(box(60, 0.14, 0.04, mat(dark ? 0x2a303b : 0xd5dae1), 0, 0.07, WALL + 0.02));

	// Jendela kota di dinding belakang kanan, dengan kusen.
	const win = new Group(), WW = 3.8, WH = 2.4, frame = mat(dark ? 0x2b313c : 0xf7f8fa, { r: 0.5 });
	win.add(new Mesh(new PlaneGeometry(WW, WH), new ShaderMaterial({ vertexShader: UV_VERT, fragmentShader: CITY, uniforms: { uTime, uDay: { value: dark ? 0 : 1 }, uWin: { value: WW / WH } } })));
	for (const x of [-WW / 2, -WW / 6, WW / 6, WW / 2]) win.add(box(0.07, WH + 0.07, 0.08, frame, x, 0, 0.03));
	for (const y of [-WH / 2, WH / 2]) win.add(box(WW + 0.07, 0.07, 0.08, frame, 0, y, 0.03));
	win.add(box(WW + 0.3, 0.06, 0.2, frame, 0, -WH / 2 - 0.05, 0.1));
	scene.add(win);

	const screen = chartScreen(dark); scene.add(screen.g);

	// Jam dinding mengikuti waktu sebenarnya.
	const clock = new Group(); clock.add(new Mesh(new CylinderGeometry(0.32, 0.32, 0.05, 32).rotateX(Math.PI / 2), mat(0x2b3442)), new Mesh(new CircleGeometry(0.28, 32).translate(0, 0, 0.03), mat(0xfafafa, { e: 0xffffff, ei: dark ? 0.2 : 0 })));
	const hand = (len: number, w: number) => { const p = new Group(), m = box(w, len, 0.01, mat(0x1b1d22), 0, len / 2 - 0.03, 0.04); p.add(m); clock.add(p); return p; };
	const hh = hand(0.16, 0.025), mh = hand(0.24, 0.016); scene.add(clock);

	// Meja rapat berbentuk stadion, kaki tengah, dan barang di atasnya.
	const table = new Group(), TL = 3.8, TD = 1.5, top = 0.76;
	table.add(box(TL, 0.06, TD, wood, 0, top, 0));
	for (const s of [-1, 1]) { const e = new Mesh(new CylinderGeometry(TD / 2, TD / 2, 0.06, 32), wood); e.position.set(s * TL / 2, top, 0); table.add(e); }
	for (const s of [-1, 1]) table.add(box(0.12, top, 0.5, mat(0x3a3f48, { r: 0.5, m: 0.3 }), s * 1.3, top / 2, 0));
	const silver = mat(0xc4cad2, { r: 0.35, m: 0.4 }), paper = mat(0xfbfbf8), cup = mat(0xffffff, { r: 0.4 }), coffee = mat(0x3b2416);
	const laptop = (x: number, z: number, ry: number) => {
		const l = new Group(); l.add(box(0.36, 0.018, 0.25, silver, 0, 0.01, 0));
		const lid = new Group(); lid.position.z = -0.12; lid.rotation.x = -0.3; lid.add(box(0.36, 0.24, 0.012, silver, 0, 0.12, 0), box(0.32, 0.2, 0.002, new MeshBasicMaterial({ color: dark ? 0x8fc2ff : 0x5a7fa8 }), 0, 0.12, 0.007));
		l.add(lid); l.position.set(x, top + 0.03, z); l.rotation.y = ry; table.add(l);
	};
	laptop(-0.6, -0.45, Math.PI); laptop(1.2, -0.45, Math.PI + 0.15); laptop(1.4, 0.42, 0);
	for (const [x, z, r] of [[-0.4, 0.35, 0.2], [0.85, -0.1, -0.3], [2.3, 0.05, 0.6], [-1.6, 0.2, -0.4]]) { const p = box(0.24, 0.004, 0.32, paper, x, top + 0.033, z); p.rotation.y = r; table.add(p); }
	for (const [x, z] of [[-1.25, -0.35], [0.4, -0.38], [-0.05, 0.45], [1.85, 0.4], [2.55, 0.25]]) {
		const m = new Mesh(new CylinderGeometry(0.045, 0.04, 0.1, 16), cup); m.position.set(x, top + 0.08, z);
		const cf = new Mesh(new CircleGeometry(0.04, 16).rotateX(-Math.PI / 2), coffee); cf.position.y = 0.045; m.add(cf); table.add(m);
	}
	table.position.set(0.3, 0, 0.6); scene.add(table);

	// Peserta: dua menghadap kamera, dua membelakangi, satu di ujung meja tertidur.
	const Y = 0;
	const a = sitter({ skin: 0xc68b62, shirt: 0xf4f6f8, pants: 0x2f3a4c, hair: 0x1e1612, tie: 0x2d659a }, dark);
	const b = sitter({ skin: 0xe0ad84, shirt: 0x3b7cb4, pants: 0x2c2f36, hair: 0x6b4f3a, style: 'hijab' }, dark, 'notes');
	const c = sitter({ skin: 0xa8714c, shirt: 0x6a8f5a, pants: 0x3a3330, hair: 0x241a14, style: 'long' }, dark);
	const d = sitter({ skin: 0xd59c74, shirt: 0xb4563f, pants: 0x262b33, hair: 0x18120e }, dark);
	const z = sitter({ skin: 0xbf835a, shirt: 0xe9d9b8, pants: 0x4a4038, hair: 0x2a1d16, tie: 0x8a2a2a }, dark, 'sleep');
	// Koordinat relatif meja; sisi belakang menghadap +z (ke kamera), sisi depan diputar 180°, ujung kanan menghadap -x.
	a.g.position.set(-0.6, Y, -1.05); b.g.position.set(1.2, Y, -1.05);
	c.g.position.set(-0.3, Y, 1.05); d.g.position.set(1.4, Y, 1.05); c.g.rotation.y = d.g.rotation.y = Math.PI;
	z.g.position.set(2.95, Y, 0); z.g.rotation.y = -Math.PI / 2;
	for (const p of [a, b, c, d, z]) table.add(p.g);
	const pres = presenter({ skin: 0xc98d64, shirt: 0x1f3550, pants: 0x1f2329, hair: 0x15110e, tie: 0xd9a63a }); scene.add(pres.g);
	// Malam: semua sudah pulang, kursi kosong; tinggal yang tertidur.
	if (dark) { pres.g.visible = false; for (const p of [a, b, c, d]) p.g.children.slice(1).forEach((o) => (o.visible = false)); }
	const zzz = snore(dark); scene.add(zzz.g);

	// Tanaman pot di pojok.
	const plant = new Group(); plant.add(box(0.5, 0.55, 0.5, mat(dark ? 0x3a3f48 : 0xf2f2ef, { r: 0.6 }), 0, 0.275, 0));
	const leaf = mat(dark ? 0x24553a : 0x3f8f55);
	for (let i = 0; i < 7; i++) { const s = new Mesh(new SphereGeometry(0.28 - i * 0.015, 12, 10), leaf); s.position.set(Math.sin(i * 2.4) * 0.18, 0.75 + i * 0.16, Math.cos(i * 2.4) * 0.15); plant.add(s); }
	scene.add(plant);

	// Lampu gantung di atas meja: malam menyala dan jadi sumber cahaya utama.
	const lamps = [-0.8, 1.4].map((x) => {
		const l = new Group(), shade = new Mesh(new CylinderGeometry(0.12, 0.38, 0.22, 24, 1, true), mat(0x1f242c, { r: 0.5 }));
		l.add(shade, new Mesh(new CircleGeometry(0.36, 24).rotateX(Math.PI / 2).translate(0, -0.1, 0), new MeshBasicMaterial({ color: dark ? 0xfff0cc : 0xe8e8e0 })));
		l.add(box(0.01, 2.5, 0.01, mat(0x222222), 0, 1.35, 0)); l.position.set(x, 2.55, 0); table.add(l); return l;
	});

	if (dark) {
		scene.add(new AmbientLight(0x34426a, 1.6), new HemisphereLight(0x4a5a8a, 0x2a2018, 0.9));
		for (const l of lamps) { const p = new PointLight(0xffd59a, 18, 9, 1.5); p.position.y = -0.3; l.add(p); }
		const glow = new PointLight(0x6fa8ff, 5, 6, 1.6); glow.position.set(0, 0, 1.2); screen.g.add(glow);
		const city = new PointLight(0xffc56a, 2, 5, 1.8); city.position.set(0, 0, 1); win.add(city);
	} else {
		scene.add(new HemisphereLight(0xffffff, 0xd9d3c8, 1.5));
		const sun = new DirectionalLight(0xfff4e0, 2.2); sun.position.set(6, 10, 7); sun.target.position.set(0, 0, 0.5); scene.add(sun, sun.target);
		const sc = sun.shadow.camera; sc.left = sc.bottom = -8; sc.right = sc.top = 8; sc.far = 40;
		sun.castShadow = true; sun.shadow.mapSize.set(1024, 1024); sun.shadow.normalBias = 0.02;
		for (const o of [table, pres.g, plant]) o.traverse((m) => { m.castShadow = m.receiveShadow = true; });
	}

	const headPos = new Vector3();
	return {
		scene, camera, eye: v3(0.2, 2.9, 7.2), look: v3(0.3, 1.45, -3.5),
		resize(aspect: number) {
			// Layar presentasi di kiri, jendela di kanan; merapat ke tengah di layar sempit.
			const x = Math.min(2.3 * aspect, 5);
			screen.g.position.set(-x + 0.6, 2.4, WALL + 0.06); win.position.set(x - 0.4, 2.55, WALL + 0.01);
			clock.position.set(-0.2, 3.5, WALL + 0.04); plant.position.set(x + 0.6, 0, WALL + 0.6);
			pres.g.position.set(-x + 2.5, 0, WALL + 1.3); pres.g.rotation.y = -0.48;
		},
		tick(t: number) {
			uTime.value = t; screen.tick(t);
			const now = new Date(), m = now.getMinutes() + now.getSeconds() / 60;
			mh.rotation.z = -(m / 60) * Math.PI * 2; hh.rotation.z = -(((now.getHours() % 12) + m / 60) / 12) * Math.PI * 2;
			// Presenter bergantian menoleh ke layar dan ke peserta sambil menggerakkan tangan penunjuk.
			const turn = (Math.sin(t * 0.5) + 1) / 2;
			pres.head.rotation.y = 0.35 - 1.5 * turn; pres.point.rotation.z = 0.15 * Math.sin(t * 1.3) - 0.1 * turn; pres.point.rotation.y = 0.2 * Math.sin(t * 0.7);
			a.head.rotation.set(0.05, -0.7 + 0.1 * Math.sin(t * 0.4), 0);
			b.head.rotation.set(0.45, 0.1, 0); b.arms[1].rotation.y = 0.06 * Math.sin(t * 6); b.arms[1].rotation.x = 0.02 * Math.sin(t * 9);
			c.head.rotation.set(0, 0.5 + 0.08 * Math.sin(t * 0.6), 0);
			d.head.rotation.set(0.12 * Math.max(0, Math.sin(t * 1.6)), 0.35, 0);
			z.body.rotation.x = 0.015 * Math.sin(t * 1.4); // napas pelan
			z.head.getWorldPosition(headPos); zzz.g.position.copy(headPos).add(v3(0.05, 0.25, 0.1)); zzz.tick(t);
		}
	};
}

export function createScene(canvas: HTMLCanvasElement, opts: { dark: () => boolean; paused: () => boolean }) {
	const gl = new WebGLRenderer({ canvas, antialias: true, powerPreference: 'low-power' });
	gl.autoClear = false;
	gl.shadowMap.enabled = true;
	gl.setPixelRatio(1); // latar di balik jendela: resolusi layar penuh × 1 sudah cukup tajam, piksel ekstra hanya membebani GPU
	const still = matchMedia('(prefers-reduced-motion: reduce)').matches, worlds: Record<string, ReturnType<typeof meetingRoom>> = {}, mouse = new Vector2(), drift = new Vector2();
	let width = 0, height = 0, raf = 0, last = -1, shown = '', alive = true;
	function frame(ms: number) {
		if (!alive) return;
		raf = requestAnimationFrame(frame);
		const key = opts.dark() ? 'n' : 'd', w = canvas.clientWidth, h = canvas.clientHeight, fresh = key !== shown || w !== width || h !== height;
		// 30 gambar per detik cukup; berhenti saat tertutup jendela penuh atau pengguna mematikan animasi.
		if (!w || !h || (!fresh && (opts.paused() || still || ms - last < 32))) return;
		last = ms; shown = key;
		const s = (worlds[key] ??= meetingRoom(key === 'n')), t = 20 + ms / 1000, aspect = w / h;
		if (w !== width || h !== height) { gl.setSize(w, h, false); width = w; height = h; }
		s.camera.aspect = aspect; s.camera.updateProjectionMatrix();
		s.resize(aspect);
		drift.lerp(mouse, 0.04);
		s.camera.position.set(s.eye.x + drift.x * 0.35, s.eye.y - drift.y * 0.15, s.eye.z);
		s.camera.lookAt(s.look); s.camera.updateMatrixWorld();
		s.tick(t);
		gl.clear(); gl.render(s.scene, s.camera);
	}
	const move = (e: PointerEvent) => mouse.set((e.clientX / innerWidth) * 2 - 1, (e.clientY / innerHeight) * 2 - 1);
	window.addEventListener('pointermove', move);
	raf = requestAnimationFrame(frame);
	return () => {
		alive = false; cancelAnimationFrame(raf); window.removeEventListener('pointermove', move);
		mats.clear();
		for (const s of Object.values(worlds)) s.scene.traverse((o) => {
			const m = o as Mesh; m.geometry?.dispose();
			(Array.isArray(m.material) ? m.material : [m.material]).forEach((x) => { (x as MeshBasicMaterial | undefined)?.map?.dispose(); x?.dispose(); });
		});
		gl.dispose();
	};
}
