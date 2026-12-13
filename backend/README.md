# Backend — Portal KRS Mini

API kecil berbahasa Go, hanya memakai standard library (tanpa dependensi luar). Berjalan di port **8080** dan dipakai frontend lewat Service `backend` di cluster.

## Endpoint

| Endpoint | Metode | Fungsi |
| --- | --- | --- |
| `/healthz` | GET | Cek kesehatan, dipakai readiness dan liveness probe |
| `/api/info` | GET | Nama Pod, versi, status Redis, dan waktu server |
| `/api/kunjungan` | POST | Menambah penghitung kunjungan di Redis, lalu mengembalikan totalnya |
| `/api/beban?ms=N` | GET | Membuat CPU sibuk selama `N` milidetik (bawaan 200, maksimum 2000). Dipakai untuk menguji HPA |

## Konfigurasi

| Variabel | Bawaan | Keterangan |
| --- | --- | --- |
| `REDIS_ADDR` | `redis:6379` | Alamat Redis. Di cluster berisi nama Service `redis` |
| `PORT` | `8080` | Port yang didengarkan server |

Tanpa Redis, backend tetap berjalan. Hanya `/api/kunjungan` yang melaporkan kegagalan.

## Versi aplikasi

Label versi (`v1`, `v2`, ...) tidak ditulis di kode, tetapi diisi saat build lewat `--build-arg VERSION`. Dengan begitu satu kode menghasilkan beberapa image untuk latihan rolling update.

## Build image

Jalankan dari folder induk (`portal-krs`), dengan registry lokal MicroK8s:

```bash
REG=localhost:32000
docker build -t $REG/portal-krs-backend:v1 --build-arg VERSION=v1 ./backend
docker push $REG/portal-krs-backend:v1
```

Dockerfile memakai *multi-stage build*: tahap pertama mengompilasi dengan `golang:1.24-alpine`, tahap kedua memakai `scratch` dan hanya berisi satu file biner (sekitar 6 MB). Karena itu image ini tidak punya shell, dan **Exec** di Dashboard sengaja gagal.

## Jalankan tanpa Docker

Butuh Go 1.22 atau lebih baru:

```bash
cd backend
go run .
curl http://localhost:8080/api/info
curl "http://localhost:8080/api/beban?ms=100"
```
