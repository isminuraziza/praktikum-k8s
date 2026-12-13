# Portal KRS Mini

Aplikasi contoh untuk Praktikum Pertemuan 6: Kubernetes dengan MicroK8s.

| Service | Teknologi | Port | Keterangan |
| --- | --- | --- | --- |
| frontend | Svelte 5 + nginx | 80 (NodePort 30080) | Halaman portal, meneruskan `/api/` ke backend |
| backend | Go (standard library) | 8080 | `/api/info`, `/api/kunjungan`, `/api/beban`, `/healthz` |
| redis | redis:7-alpine | 6379 | Penghitung kunjungan |

## 1. Uji cepat dengan Docker Compose (tanpa Kubernetes)

```bash
docker compose up --build
# buka http://localhost:8080
docker compose up --build --scale backend=3   # coba 3 backend
docker compose down
```

## 2. Build dan push image (registry lokal MicroK8s)

Semua image disimpan di registry lokal `localhost:32000`, tanpa Docker Hub. Langkah lengkapnya (satu per satu) ada di bagian "Menyiapkan image dengan Docker" pada modul praktikum.

```bash
microk8s enable registry
REG=localhost:32000
docker build -t $REG/portal-krs-backend:v1 --build-arg VERSION=v1 ./backend && docker push $REG/portal-krs-backend:v1
docker build -t $REG/portal-krs-backend:v2 --build-arg VERSION=v2 ./backend && docker push $REG/portal-krs-backend:v2
docker build -t $REG/portal-krs-frontend:v1 ./frontend && docker push $REG/portal-krs-frontend:v1
```

Image yang dihasilkan:

- `localhost:32000/portal-krs-backend:v1`
- `localhost:32000/portal-krs-backend:v2` (untuk latihan rolling update)
- `localhost:32000/portal-krs-frontend:v1`

## 3. Deploy ke MicroK8s

```bash
sed -i 's#REGISTRY#localhost:32000#g' k8s/*.yaml
kubectl apply -f k8s/01-redis.yaml
kubectl apply -f k8s/02-backend.yaml
kubectl apply -f k8s/03-frontend.yaml
kubectl get all -l proyek=portal-krs
# buka http://IP-VM:30080
```

HPA (setelah addon metrics-server aktif):

```bash
kubectl apply -f k8s/04-hpa.yaml
kubectl get hpa backend --watch
```

## 4. Uji beban dengan k6 (war KRS)

k6 dijalankan dari **laptop**, bukan dari VM. Pasang k6 di laptop, lalu arahkan ke frontend di VM:

```bash
k6 run -e TARGET=http://IP-VM:30080 k6/war-krs.js
```

Kalau VirtualBox memakai NAT dengan port forwarding 30080, cukup `k6 run k6/war-krs.js` (bawaannya `http://localhost:30080`). Ubah beban dengan `-e VUS=15 -e MS=100`.

## 5. Menjalankan tanpa Docker (pengembangan)

```bash
# terminal 1 (butuh Go 1.22+)
cd backend && go run .

# terminal 2 (butuh Node.js 22)
cd frontend && npm install && npm run dev
```

Tanpa Redis, backend tetap berjalan tetapi penghitung kunjungan menampilkan pesan gagal.

## Membersihkan

```bash
kubectl delete -f k8s/
```
