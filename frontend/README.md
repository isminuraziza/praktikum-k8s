# Frontend — Portal KRS Mini

Halaman web dibuat dengan **Svelte 5** dan **Vite**, disajikan oleh **nginx** di port **80**. Di cluster dibuka lewat NodePort **30080**.

## Fitur halaman

- Tombol **Tambah kunjungan** (memanggil `/api/kunjungan`).
- Info Pod backend dan frontend yang sedang melayani, beserta versinya.
- Centang **Pantau terus** untuk melihat batang per Pod backend. Jumlah batang ikut bertambah saat HPA menambah Pod.

## Cara kerja nginx

Konfigurasi ada di `nginx.conf.template`:

| Path | Perilaku |
| --- | --- |
| `/` | Aplikasi Svelte (single page app) |
| `/api/...` | Diteruskan ke backend lewat `BACKEND_URL` |
| `/healthz` | Jawaban `ok`, untuk readiness dan liveness probe |
| `/frontend-info` | Nama Pod frontend dalam JSON |

`BACKEND_URL` (bawaan `http://backend:8080`) dibaca saat container start. Nginx resmi mengganti `${BACKEND_URL}` di template. Karena nama `backend` baru dicari saat nginx start, **deploy backend lebih dulu** sebelum frontend.

## Build image

Jalankan dari folder induk (`portal-krs`), dengan registry lokal MicroK8s:

```bash
REG=localhost:32000
docker build -t $REG/portal-krs-frontend:v1 ./frontend
docker push $REG/portal-krs-frontend:v1
```

Dockerfile memakai dua tahap: `node:22-alpine` untuk `npm ci` dan `npm run build`, lalu `nginx:1.27-alpine` yang menyajikan hasil build.

## Pengembangan tanpa Docker

Butuh Node.js 22. Jalankan backend dulu di port 8080 (lihat `backend/README.md`), lalu:

```bash
cd frontend
npm install
npm run dev
```

Vite meneruskan `/api` ke `http://localhost:8080` (diatur di `vite.config.js`).

## Struktur

```
frontend/
├── src/
│   ├── App.svelte           # Seluruh tampilan
│   └── main.js
├── index.html
├── vite.config.js
├── nginx.conf.template
└── Dockerfile
```

Untuk menambah warna versi baru (misalnya `v3`), ubah `WARNA_VERSI` di `src/App.svelte`.
