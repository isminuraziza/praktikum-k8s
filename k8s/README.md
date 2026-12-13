# Manifest Kubernetes

Manifest untuk MicroK8s. Nama file diberi nomor sesuai urutan deploy.

| File | Isi | Replika | Service |
| --- | --- | --- | --- |
| `01-redis.yaml` | Redis (`redis:7-alpine`), penyimpan penghitung kunjungan | 1 | ClusterIP `redis:6379` |
| `02-backend.yaml` | Backend Go | 3 | ClusterIP `backend:8080` |
| `03-frontend.yaml` | Frontend Svelte + nginx | 2 | NodePort **30080** |
| `04-hpa.yaml` | HorizontalPodAutoscaler untuk backend | 2–6 | — |

## Sebelum deploy: isi nama registry

Image di `02-backend.yaml` dan `03-frontend.yaml` memakai penanda `REGISTRY`. Ganti dengan registry lokal MicroK8s (jalankan dari folder `portal-krs`):

```bash
sed -i 's#REGISTRY#localhost:32000#g' k8s/*.yaml
grep image: k8s/*.yaml
```

Pastikan image sudah ada di registry (`curl http://localhost:32000/v2/_catalog`).

## Deploy

Urutan penting: frontend butuh Service `backend` sudah ada saat nginx start.

```bash
kubectl apply -f k8s/01-redis.yaml
kubectl apply -f k8s/02-backend.yaml
kubectl apply -f k8s/03-frontend.yaml
kubectl get all -l proyek=portal-krs
```

Buka `http://IP-VM:30080`. Semua objek diberi label `proyek: portal-krs`.

HPA dipasang terpisah, saat praktikum uji beban (butuh addon `metrics-server`):

```bash
kubectl apply -f k8s/04-hpa.yaml
kubectl get hpa backend --watch
```

## Hal penting di tiap manifest

**Backend (`02-backend.yaml`)**
- `resources.requests.cpu: 100m` wajib ada. HPA menghitung persentase CPU dari nilai ini.
- Strategi `RollingUpdate` dengan `maxSurge: 1` dan `maxUnavailable: 0`, jadi tidak ada Pod yang hilang saat update.
- `minReadySeconds: 5` membuat rolling update lebih mudah diamati.
- Readiness dan liveness probe memanggil `/healthz`.

**Frontend (`03-frontend.yaml`)**
- `BACKEND_URL=http://backend:8080` memberi tahu nginx ke mana meneruskan `/api/`.
- NodePort 30080 membuka aplikasi dari luar VM.

**HPA (`04-hpa.yaml`)**
- Target rata-rata CPU 50% dari request (50m dari 100m per Pod).
- `minReplicas: 2`, `maxReplicas: 6`.
- `scaleDown.stabilizationWindowSeconds: 120`. Bawaan Kubernetes 300 detik, dipersingkat supaya penurunan Pod bisa diamati di jam praktikum.

## Perintah berguna

```bash
kubectl set image deployment/backend backend=localhost:32000/portal-krs-backend:v2   # rolling update
kubectl rollout status deployment/backend
kubectl rollout undo deployment/backend                                              # rollback
kubectl scale deployment backend --replicas=5
kubectl top pods
kubectl describe hpa backend
```

## Membersihkan

```bash
kubectl delete -f k8s/
```
