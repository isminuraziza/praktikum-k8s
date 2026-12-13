# Modul Praktikum Pertemuan 6 — Kubernetes dengan MicroK8s: Portal KRS Mini

Dec 12, 2026 · @Mukhlis

## Tujuan dan gambaran aplikasi

Di praktikum ini mahasiswa menjalankan aplikasi tiga service buatan sendiri, **Portal KRS Mini**, di cluster Kubernetes MicroK8s, lalu memantau semuanya lewat Dashboard. Praktikum memakai VM Ubuntu Server dari Pertemuan 5 dan melanjutkan Lab 1 serta Lab 2 di slide Pertemuan 6.

Setelah praktikum, mahasiswa mampu:

1. Memasang MicroK8s dan mengaktifkan addon yang dibutuhkan.
2. Mengemas aplikasi Go dan Svelte menjadi image Docker, lalu menjalankannya di Kubernetes.
3. Membuat Deployment dan Service (ClusterIP dan NodePort), serta membuktikan semuanya berjalan.
4. Menggunakan Dashboard untuk melihat Pod, membaca log, dan melakukan scaling.
5. Melakukan rolling update dan rollback, dan menguji self-healing.
6. Memasang Horizontal Pod Autoscaler, menguji beban dengan k6, dan membandingkan hasil tanpa HPA dan dengan HPA.

### Komponen aplikasi

| Service | Teknologi | Replika | Tipe Service | Port | Fungsi dalam praktikum |
| --- | --- | --- | --- | --- | --- |
| `frontend` | Svelte, disajikan nginx | 2 | NodePort | 80 → 30080 | Halaman Portal KRS yang dibuka dari browser. Meneruskan `/api/` ke backend. |
| `backend` | Go (tanpa library tambahan) | 3 | ClusterIP | 8080 | Menjawab dengan nama Pod dan versinya, sehingga pembagian beban terlihat. Punya endpoint beban CPU untuk HPA. |
| `redis` | Image resmi `redis:7-alpine` | 1 | ClusterIP | 6379 | Menyimpan penghitung pengunjung, dipakai bersama oleh semua Pod backend. |

### Endpoint backend

| Endpoint | Metode | Kegunaan |
| --- | --- | --- |
| `/healthz` | GET | Cek kesehatan untuk readiness dan liveness probe |
| `/api/info` | GET | Nama Pod, versi aplikasi, waktu, dan status koneksi ke Redis |
| `/api/kunjungan` | POST | Menambah penghitung pengunjung di Redis |
| `/api/beban?ms=200` | GET | Membuat CPU sibuk selama sekian milidetik, untuk menguji HPA |

### Arsitektur

Skema lengkap (arsitektur, urutan request, dan tahapan beban k6) ada di [SKEMA.md](SKEMA.md).

Browser hanya bisa menjangkau frontend (port 30080) dan Dashboard (port 10443). Backend dan Redis bertipe ClusterIP, jadi hanya bisa dipanggil dari dalam cluster lewat namanya.

### Struktur folder proyek

Semua kode ada di rilis GitHub berikut: [https://github.com/isminuraziza/praktikum-k8s/releases/tag/v0.0.1](https://github.com/isminuraziza/praktikum-k8s/releases/tag/v0.0.1). Pada VM, kode diunduh dengan `wget` (lihat bagian "Menyiapkan image dengan Docker").

```text
portal-krs/
├── backend/            # API Go
│   ├── main.go
│   ├── go.mod
│   └── Dockerfile
├── frontend/           # Svelte + nginx
│   ├── src/App.svelte
│   ├── src/main.js
│   ├── index.html
│   ├── package.json
│   ├── package-lock.json
│   ├── vite.config.js
│   ├── nginx.conf.template
│   └── Dockerfile
├── k8s/                # Manifest Kubernetes
│   ├── 01-redis.yaml
│   ├── 02-backend.yaml
│   ├── 03-frontend.yaml
│   └── 04-hpa.yaml
├── k6/                 # Uji beban "war KRS" (dijalankan dari laptop)
│   └── war-krs.js
├── docker-compose.yml  # Uji cepat tanpa Kubernetes
└── README.md
```

## Persiapan: VM dan MicroK8s

Semua praktikum berjalan di VM Ubuntu Server dari Pertemuan 5, dengan MicroK8s sebagai cluster Kubernetes satu node. Dashboard dan aplikasi dibuka dari browser di laptop.

### Spesifikasi VM

| Komponen | Minimal | Disarankan |
| --- | --- | --- |
| vCPU | 2 | 2–4 |
| RAM | 4 GB | 6 GB |
| Disk kosong | 20 GB | 30 GB |
| OS | Ubuntu Server 22.04 | Ubuntu Server 24.04 |
| Docker | Sudah terpasang (Pertemuan 5) | — |

Matikan VM dulu sebelum mengubah CPU dan RAM di VirtualBox (Settings → System).

### Jaringan VM

Ubuntu Server tidak punya browser, jadi aplikasi (port 30080) dan Dashboard (port 10443) dibuka dari laptop lewat IP VM. Pilih salah satu cara:

- **Bridged Adapter (disarankan).** VirtualBox → Settings → Network → Adapter 1 → *Bridged Adapter*, lalu pilih kartu jaringan yang dipakai laptop (Wi-Fi atau Ethernet). VM mendapat IP dari jaringan yang sama dengan laptop. Beberapa jaringan Wi-Fi kampus atau kantor memblokir ini, dan VM tidak mendapat IP. Kalau begitu, pakai NAT dengan port forwarding.
- **NAT dengan port forwarding.** Tetap NAT, lalu di Advanced → Port Forwarding tambahkan aturan: host 30080 → guest 30080, dan host 10443 → guest 10443. Aksesnya lewat `localhost` di laptop. Kalau mau SSH dari laptop, tambahkan juga host 2222 → guest 22.

Cek IP VM setelah boot:

```bash
hostname -I
```

Catat IP pertama (misalnya `192.168.1.25`). Di modul ini IP tersebut ditulis sebagai `IP-VM`. Pada NAT dengan port forwarding, ganti `IP-VM` dengan `localhost`.

Uji koneksi dari laptop setelah aplikasi dideploy (Praktikum 1). Kalau ini gagal, k6 di Praktikum 4 juga akan gagal:

```bash
curl http://IP-VM:30080/api/info
```

### Langkah 1 — Instal MicroK8s

```bash
sudo snap install microk8s --classic
```

Tambahkan user ke grup `microk8s` supaya tidak perlu `sudo` setiap kali:

```bash
sudo usermod -a -G microk8s $USER
mkdir -p ~/.kube
sudo chown -f -R $USER ~/.kube
newgrp microk8s
```

Tunggu sampai MicroK8s siap:

```bash
microk8s status --wait-ready
```

Output yang diharapkan diawali `microk8s is running`.

### Langkah 2 — Aktifkan addon

```bash
microk8s enable dns
microk8s enable dashboard
microk8s enable metrics-server
microk8s enable registry
```

| Addon | Kegunaan |
| --- | --- |
| `dns` | Service bisa dipanggil dengan nama (`backend`, `redis`) |
| `dashboard` | Tampilan web untuk melihat dan mengelola cluster |
| `metrics-server` | Mengukur CPU dan RAM Pod. Wajib untuk HPA dan grafik di Dashboard |
| `registry` | Registry image lokal di `localhost:32000`. Semua image dibangun di VM dan disimpan di sini, tanpa Docker Hub |

### Langkah 3 — Buat alias `kubectl`

Perintah bawaan MicroK8s adalah `microk8s kubectl`. Buat alias supaya perintah di slide bisa dipakai apa adanya:

```bash
sudo snap alias microk8s.kubectl kubectl
```

### Langkah 4 — Cek cluster

```bash
kubectl get nodes
kubectl get pods -A
```

Node harus berstatus `Ready`. Semua Pod di namespace `kube-system` harus `Running` (Pod dashboard berada di namespace `kube-system` atau `kubernetes-dashboard`, tergantung versi MicroK8s).

Setelah sekitar satu menit, cek metrik:

```bash
kubectl top nodes
```

Kalau muncul angka CPU dan memori, metrics-server sudah bekerja.

> Laptop Windows atau macOS tanpa VM bisa memakai installer MicroK8s yang menjalankan Multipass. Namun modul ini mengasumsikan VM Ubuntu dari Pertemuan 5 supaya semua mahasiswa memakai lingkungan yang sama.

## Menyiapkan image dengan Docker

Kubernetes hanya menjalankan image, jadi kode Go dan Svelte dibungkus dulu dengan `docker build`. Kedua Dockerfile memakai *multi-stage build*: tahap pertama mengompilasi kode, tahap kedua hanya membawa hasil jadinya. Hasilnya, image backend hanya berisi satu file biner Go berukuran sekitar 6 MB.

### Langkah 1 — Unduh kode ke VM

Kode praktikum ada di halaman rilis [https://github.com/isminuraziza/praktikum-k8s/releases/tag/v0.0.1](https://github.com/isminuraziza/praktikum-k8s/releases/tag/v0.0.1). Di VM, unduh dengan `wget`:

```bash
wget https://github.com/isminuraziza/praktikum-k8s/archive/refs/tags/v0.0.1.tar.gz
tar xzf v0.0.1.tar.gz
mv praktikum-k8s-0.0.1 portal-krs
cd portal-krs
```

Perintah `mv` mengganti nama folder hasil ekstrak menjadi `portal-krs`, supaya sesuai dengan perintah-perintah di modul ini.

### Langkah 2 — Uji cepat dengan Docker Compose (opsional)

Langkah ini mengulang materi Pertemuan 5 dan memastikan kodenya benar sebelum masuk Kubernetes.

```bash
docker compose up --build -d
curl http://localhost:8080/api/info
```

Output yang diharapkan berupa JSON seperti ini:

```json
{"layanan":"portal-krs-backend","pod":"3f2c9a1b7d4e","redis":"terhubung","versi":"v1","waktu":"09:15:02"}
```

Kalau jaringan VM memakai Bridged Adapter, halaman juga bisa dibuka dari laptop di `http://IP-VM:8080`. Matikan lagi sebelum lanjut:

```bash
docker compose down
```

### Langkah 3 — Build dan push image ke registry lokal

Semua image dibangun di VM dan disimpan di registry bawaan MicroK8s (`localhost:32000`). Tidak ada akun atau Docker Hub yang dibutuhkan. Jalankan perintah satu per satu dari folder `portal-krs`.

Pastikan registry aktif:

```bash
microk8s enable registry
```

Docker menolak push ke registry tanpa HTTPS secara bawaan. Daftarkan `localhost:32000` sebagai registry yang diperbolehkan:

```bash
sudo mkdir -p /etc/docker
echo '{ "insecure-registries": ["localhost:32000"] }' | sudo tee /etc/docker/daemon.json
sudo systemctl restart docker
```

Simpan nama registry ke variabel supaya perintah berikutnya pendek:

```bash
export REG=localhost:32000
echo $REG
```

Perintah `echo` harus menampilkan `localhost:32000`. Variabel `REG` hanya hidup di terminal yang sedang dipakai. Jika SSH terputus atau membuka terminal baru, jalankan `export REG=localhost:32000` lagi. Kalau `$REG` kosong, Docker menolak dengan pesan `invalid reference format`.

Build dan push **backend v1**:

```bash
docker build -t $REG/portal-krs-backend:v1 --build-arg VERSION=v1 ./backend
docker push $REG/portal-krs-backend:v1
```

Build dan push **backend v2** (untuk latihan rolling update):

```bash
docker build -t $REG/portal-krs-backend:v2 --build-arg VERSION=v2 ./backend
docker push $REG/portal-krs-backend:v2
```

Build dan push **frontend v1**:

```bash
docker build -t $REG/portal-krs-frontend:v1 ./frontend
docker push $REG/portal-krs-frontend:v1
```

Cek isi registry. Perintah ini harus menampilkan kedua nama repository:

```bash
curl http://localhost:32000/v2/_catalog
curl http://localhost:32000/v2/portal-krs-backend/tags/list
```

Output yang diharapkan:

```json
{"repositories":["portal-krs-backend","portal-krs-frontend"]}
{"name":"portal-krs-backend","tags":["v1","v2"]}
```

### Langkah 4 — Isi nama registry di manifest

Manifest di folder `k8s/` masih memakai kata `REGISTRY` sebagai penanda. Ganti dengan registry lokal:

```bash
sed -i 's#REGISTRY#localhost:32000#g' k8s/*.yaml
```

Cek hasilnya:

```bash
grep image: k8s/*.yaml
```

### Langkah 5 — Siapkan image Redis (opsional, untuk VM tanpa internet)

Image `redis:7-alpine` ditarik dari Docker Hub tanpa login. Kalau VM tidak punya akses internet saat praktikum, tarik dulu sekali lalu masukkan ke registry lokal:

```bash
docker pull redis:7-alpine
docker tag redis:7-alpine $REG/redis:7-alpine
docker push $REG/redis:7-alpine
```

Lalu ubah baris `image:` di `k8s/01-redis.yaml` menjadi `localhost:32000/redis:7-alpine`.

## Praktikum 1 — Deploy tiga service dan buktikan berjalan

Tujuan: ketiga service berjalan, saling terhubung lewat nama Service, dan halaman Portal KRS terbuka dari browser laptop. Waktu sekitar 25 menit.

### Langkah 1 — Deploy Redis

```bash
kubectl apply -f k8s/01-redis.yaml
kubectl get pods -l app=redis
```

Tunggu sampai kolom `STATUS` bernilai `Running` dan `READY` bernilai `1/1`.

### Langkah 2 — Deploy backend

```bash
kubectl apply -f k8s/02-backend.yaml
kubectl rollout status deployment/backend
kubectl get deploy,rs,pods -l app=backend
```

Perhatikan tiga lapis yang dibahas di slide: satu Deployment, satu ReplicaSet, dan tiga Pod.

### Langkah 3 — Deploy frontend

Frontend diterapkan setelah backend, karena nginx mencari Service `backend` saat container dinyalakan.

```bash
kubectl apply -f k8s/03-frontend.yaml
kubectl rollout status deployment/frontend
```

### Langkah 4 — Lihat semua objek

Semua objek diberi label `proyek=portal-krs`, jadi bisa ditampilkan sekaligus:

```bash
kubectl get all -l proyek=portal-krs
```

Yang diharapkan muncul:

| Jenis | Jumlah | Keterangan |
| --- | --- | --- |
| Pod | 6 | 1 redis, 3 backend, 2 frontend, semuanya `Running` |
| Service | 3 | `redis` dan `backend` bertipe ClusterIP, `frontend` bertipe NodePort `80:30080/TCP` |
| Deployment | 3 | Kolom `READY` 1/1, 3/3, dan 2/2 |
| ReplicaSet | 3 | Satu untuk setiap Deployment |

### Langkah 5 — Bukti 1: buka dari browser laptop

Buka `http://IP-VM:30080` (atau `http://localhost:30080` kalau memakai NAT dengan port forwarding).

Halaman Portal KRS Mini menampilkan tiga kartu: nama Pod frontend, nama Pod backend yang menjawab, dan total kunjungan dari Redis. Klik **Kirim** dengan pilihan 50 request. Akan muncul tiga batang biru, satu per Pod backend, dengan jumlah yang kurang lebih seimbang. Itulah load balancing oleh Service.

Refresh halaman beberapa kali. Nama Pod frontend juga berganti-ganti di antara dua Pod, dan total kunjungan terus bertambah walaupun dilayani Pod backend yang berbeda.

### Langkah 6 — Bukti 2: panggil Service dari dalam cluster

Jalankan Pod sementara berisi busybox:

```bash
kubectl run uji --rm -it --image=busybox:1.36 --restart=Never -- sh
```

Di dalam shell Pod tersebut:

```bash
nslookup backend
for i in 1 2 3 4 5 6; do wget -qO- http://backend:8080/api/info; echo; done
exit
```

`nslookup` menunjukkan nama `backend` diterjemahkan DNS cluster menjadi satu IP Service. Enam request tersebut dijawab oleh Pod yang berganti-ganti.

Uji juga Redis lewat namanya:

```bash
kubectl run uji-redis --rm -it --image=redis:7-alpine --restart=Never -- redis-cli -h redis ping
kubectl run uji-redis --rm -it --image=redis:7-alpine --restart=Never -- redis-cli -h redis get portal-krs:kunjungan
```

Perintah pertama dijawab `PONG`. Perintah kedua menampilkan angka yang sama dengan total kunjungan di halaman.

### Langkah 7 — Bukti 3: Service menunjuk ke Pod yang mana?

```bash
kubectl get pods -l app=backend -o wide
kubectl get endpointslices -l kubernetes.io/service-name=backend
```

IP di kolom `ENDPOINTS` sama dengan IP ketiga Pod backend. Service memilih Pod berdasarkan label `app: backend`, bukan berdasarkan nama Pod.

### Pertanyaan analisis

1. Kenapa frontend memanggil backend lewat `http://backend:8080`, bukan lewat IP Pod?
2. Kenapa `backend` dan `redis` cukup bertipe ClusterIP, sedangkan `frontend` harus NodePort?
3. Total kunjungan tetap konsisten walaupun request dilayani Pod backend yang berbeda. Apa yang terjadi kalau penghitung disimpan di memori masing-masing Pod backend?

## Praktikum 2 — Menjelajah Dashboard MicroK8s

Tujuan: melihat isi cluster lewat tampilan web, membaca log, masuk ke dalam Pod, dan melakukan scaling tanpa mengetik perintah. Waktu sekitar 20 menit.

Siapkan dua sesi terminal ke VM (misalnya dua jendela SSH). Terminal 1 menjalankan proxy dashboard, terminal 2 untuk perintah `kubectl`.

### Langkah 1 — Jalankan proxy dashboard

Di terminal 1:

```bash
microk8s dashboard-proxy
```

Perintah ini menampilkan **token** untuk login, lalu membuka port 10443 di VM. Salin tokennya dan biarkan terminal ini tetap berjalan.

Kalau token tidak muncul, buat token secara manual di terminal 2:

```bash
kubectl create token default --duration=24h
```

### Langkah 2 — Login dari browser laptop

1. Buka `https://IP-VM:10443` (atau `https://localhost:10443` kalau memakai NAT dengan port forwarding). Perhatikan: **https**, bukan http.
2. Browser menampilkan peringatan sertifikat karena dashboard memakai sertifikat buatan sendiri. Pilih *Advanced* lalu *Proceed* / *Lanjutkan*.
3. Pilih metode **Token**, tempel token dari langkah 1, lalu klik *Sign in*.
4. Pastikan pilihan namespace di bagian atas adalah `default`.

### Langkah 3 — Tur dashboard

Kerjakan setiap baris, lalu ambil tangkapan layar untuk laporan.

| No | Menu di dashboard | Yang dilakukan | Yang terlihat |
| --- | --- | --- | --- |
| 1 | Workloads | Buka halaman ringkasan | 3 Deployment, 3 ReplicaSet, dan 6 Pod, semuanya hijau |
| 2 | Workloads → Pods | Lihat kolom CPU dan memori | Pemakaian CPU dan RAM tiap Pod, diambil dari metrics-server |
| 3 | Pods → salah satu Pod `backend-…` → ikon **Logs** | Di browser lain, klik **Kirim** di Portal KRS | Baris log `GET /api/info` bertambah di Pod tersebut |
| 4 | Pods → salah satu Pod `frontend-…` → ikon **Exec** | Ketik `cat /etc/nginx/conf.d/default.conf` | Baris `proxy_pass http://backend:8080;` hasil isian environment variable |
| 5 | Pods → Pod `backend-…` → **Exec** | Coba buka shell | Gagal. Image backend dibangun dari `scratch`, isinya hanya satu file biner, tanpa shell |
| 6 | Service → Services → `frontend` | Lihat detail | Tipe NodePort, port 30080, dan daftar Pod tujuannya |
| 7 | Cluster → Nodes | Lihat sekilas | Satu node, kapasitas CPU dan memori VM |

### Langkah 4 — Scaling dari dashboard

1. Di Portal KRS, centang **Pantau terus**.
2. Di dashboard, buka Workloads → Deployments → `backend`, klik ikon titik tiga → **Scale**, ubah jumlahnya menjadi 5, lalu simpan.
3. Dalam beberapa detik, grafik di Portal KRS berubah dari 3 menjadi 5 batang.
4. Cek juga dari terminal 2: `kubectl get pods -l app=backend`.
5. Kembalikan ke 3 replika lewat dashboard.

### Pertanyaan analisis

1. Kenapa Pod backend tidak bisa dimasuki lewat Exec, sedangkan Pod frontend bisa? Apa untungnya image tanpa shell?
2. Scaling lewat dashboard dan lewat `kubectl scale` sama-sama mengubah satu nilai di objek Deployment. Nilai apa itu?

## Praktikum 3 — Self-healing, rolling update, dan rollback

Tujuan: membuktikan Kubernetes menjaga jumlah Pod, mengganti versi aplikasi tanpa mematikan layanan, dan kembali ke versi lama. Waktu sekitar 25 menit.

Selama praktikum ini, biarkan Portal KRS terbuka dengan **Pantau terus** dicentang. Semua perubahan akan terlihat langsung di grafik.

### Langkah 1 — Self-healing Pod backend

```bash
kubectl get pods -l app=backend
kubectl delete pod NAMA-POD-BACKEND
kubectl get pods -l app=backend -w
```

Ganti `NAMA-POD-BACKEND` dengan salah satu nama dari perintah pertama. Tekan `Ctrl+C` untuk berhenti mengamati. ReplicaSet langsung membuat Pod pengganti dengan nama baru, dan nama baru itu juga muncul di grafik Portal KRS.

### Langkah 2 — Self-healing Pod Redis

Catat dulu total kunjungan di Portal KRS, lalu hapus Pod Redis:

```bash
kubectl delete pod -l app=redis
kubectl get pods -l app=redis -w
```

Setelah Pod Redis baru `Running`, klik **Tambah kunjungan**. Total kunjungan kembali mulai dari 1. Pod-nya pulih, tetapi datanya hilang, karena Redis di praktikum ini tidak memakai penyimpanan permanen (PersistentVolume).

### Langkah 3 — Rolling update ke v2

Simpan nama registry ke variabel supaya perintahnya pendek (kalau terminalmu baru dibuka, variabel ini perlu dibuat ulang):

```bash
export REG=localhost:32000
```

Jalankan update dan amati prosesnya:

```bash
kubectl set image deployment/backend backend=$REG/portal-krs-backend:v2
kubectl annotate deployment/backend kubernetes.io/change-cause="update ke v2"
kubectl rollout status deployment/backend
```

Yang terlihat di Portal KRS: batang biru (v1) diganti satu per satu oleh batang oranye (v2), dan label di pojok kanan atas berubah menjadi `backend v2`. Karena manifest memakai `maxUnavailable: 0` dan readiness probe, jumlah request gagal seharusnya nol atau sangat sedikit.

Lihat juga dua ReplicaSet yang sekarang ada:

```bash
kubectl get rs -l app=backend
```

ReplicaSet lama tetap disimpan dengan 0 Pod. Itulah yang memungkinkan rollback.

### Langkah 4 — Riwayat dan rollback

```bash
kubectl rollout history deployment/backend
kubectl rollout undo deployment/backend
kubectl rollout status deployment/backend
```

Grafik kembali biru semua, dan label kembali menjadi `backend v1`.

### Langkah 5 — Update yang gagal

Simulasikan kesalahan: update ke image `v3` yang tidak pernah dibuat.

```bash
kubectl set image deployment/backend backend=$REG/portal-krs-backend:v3
kubectl get pods -l app=backend
```

Satu Pod baru berstatus `ErrImagePull` lalu `ImagePullBackOff`, tetapi ketiga Pod lama tetap `Running` dan Portal KRS tetap melayani. Rollout berhenti di situ karena Pod baru tidak pernah siap. Pulihkan dengan:

```bash
kubectl rollout undo deployment/backend
```

### Pertanyaan analisis

1. Kenapa data kunjungan hilang saat Pod Redis dihapus, padahal Pod backend yang dihapus tidak menyebabkan masalah apa pun?
2. Selama rolling update, berapa jumlah Pod backend paling banyak yang berjalan bersamaan? Hubungkan dengan nilai `maxSurge` dan `maxUnavailable` di `02-backend.yaml`.
3. Pada Langkah 5, kenapa layanan tetap berjalan walaupun image yang diminta tidak ada?

## Praktikum 4 — HPA dan uji beban "war KRS" dengan k6

Tujuan: memberi beban yang sama pada backend dua kali, pertama tanpa HPA lalu dengan HPA, dan membandingkan hasilnya dengan angka dari k6. Waktu sekitar 40 menit.

**k6** adalah alat uji beban buatan Grafana. Skenarionya ditulis dalam JavaScript (`k6/war-krs.js`), dan di akhir uji k6 menampilkan ringkasan waktu respons, jumlah request, dan request yang gagal. Di praktikum ini k6 dijalankan dari **laptop** (bukan dari VM), lewat jaringan menuju frontend di `IP-VM:30080`. Dengan begitu k6 tidak ikut memakai CPU dan RAM VM, sehingga hasil uji hanya mencerminkan beban pada cluster.

Setiap request k6 memanggil `/api/beban?ms=100` lewat frontend (nginx meneruskannya ke backend), yang membuat CPU backend sibuk selama 100 milidetik. Endpoint ini menggantikan php-apache di Lab 2 slide.

### Skenario war-krs.js

| Tahap | Durasi | Pengguna virtual (VU) | Analogi |
| --- | --- | --- | --- |
| Naik | 30 detik | 0 → 10 | KRS dibuka, mahasiswa berdatangan |
| Puncak | 3 menit | 10 | Semua berebut kelas |
| Turun | 30 detik | 10 → 0 | KRS ditutup |

Setiap VU mengirim satu request, menunggu jawaban, lalu jeda 0,5 detik sebelum request berikutnya. Uji dianggap **lulus** kalau request gagal di bawah 1% dan 95% request selesai di bawah 1 detik (`p(95)<1000`).

Jumlah VU dan lama beban bisa diubah lewat opsi `-e` (`VUS` dan `MS`) tanpa mengubah skrip. Contoh: `k6 run -e VUS=6 -e MS=100 ...`.

### Langkah 1 — Pastikan metrik tersedia

```bash
kubectl top pods -l app=backend
```

Kalau muncul `metrics not available yet`, tunggu satu menit lalu coba lagi.

### Langkah 2 — Pasang k6 di laptop

Pasang k6 di laptop (bukan di VM). Pilih sesuai sistem operasi laptop:

```bash
# macOS
brew install k6

# Windows (PowerShell)
winget install k6 --source winget
```

Untuk Linux (Ubuntu/Debian), ikuti panduan instalasi resmi k6 di situs Grafana. Cek hasilnya, lalu salin folder `k6/` dari proyek ke laptop kalau belum ada:

```bash
k6 version
```

Pastikan laptop bisa menjangkau aplikasi. Ganti `IP-VM` dengan IP VM (atau `localhost` kalau memakai NAT port forwarding):

```bash
curl "http://IP-VM:30080/api/beban?ms=100"
```

Simpan alamat itu ke variabel supaya perintah berikutnya pendek:

```bash
# Linux / macOS
export TARGET=http://IP-VM:30080

# Windows (PowerShell)
$env:TARGET = "http://IP-VM:30080"
```

### Langkah 3 — Uji 1: tanpa HPA

Kunci backend di 2 Pod, lalu jalankan k6:

```bash
kubectl scale deployment backend --replicas=2
```

Lalu jalankan k6 **dari laptop**:

```bash
k6 run -e TARGET=$TARGET k6/war-krs.js
```

Di PowerShell, tulis `-e TARGET=$env:TARGET`.

Selama sekitar 4 menit uji berjalan, centang **Pantau terus** di Portal KRS: hanya ada 2 batang, dan tombol terasa lambat. Di dashboard, kolom CPU kedua Pod backend tinggi.

Setelah selesai, k6 mencetak ringkasan di terminal laptop. Catat angkanya ke tabel perbandingan di Langkah 7.

### Langkah 4 — Membaca ringkasan k6

| Baris di ringkasan | Artinya |
| --- | --- |
| `checks` | Persentase jawaban yang lolos pemeriksaan `status 200` |
| `http_req_duration` | Waktu respons. Perhatikan `avg` (rata-rata) dan `p(95)`: 95% request lebih cepat dari angka ini |
| `http_req_failed` | Persentase request yang gagal |
| `http_reqs` | Jumlah request total, dan di sebelahnya jumlah per detik |
| `vus_max` | Jumlah pengguna virtual paling banyak |
| Tanda ✓ / ✗ di bagian threshold | ✓ berarti batas lulus terpenuhi, ✗ berarti terlampaui |

### Langkah 5 — Pasang HPA

```bash
kubectl apply -f k8s/04-hpa.yaml
kubectl get hpa backend
```

| Pengaturan di `04-hpa.yaml` | Nilai | Artinya |
| --- | --- | --- |
| `minReplicas` | 2 | Backend tidak pernah kurang dari 2 Pod |
| `maxReplicas` | 6 | Backend tidak pernah lebih dari 6 Pod |
| `averageUtilization` | 50 | Target rata-rata CPU 50% dari request, yaitu 50m dari 100m per Pod |
| `scaleDown.stabilizationWindowSeconds` | 120 | Tunggu 2 menit sebelum mengurangi Pod. Bawaannya 5 menit, dipersingkat agar muat di jam praktikum |

Perintah ini setara dengan `kubectl autoscale deployment backend --cpu-percent=50 --min=2 --max=6` di slide, ditambah pengaturan waktu scale-down. Kolom `TARGETS` harus menunjukkan angka seperti `cpu: 1%/50%`, bukan `<unknown>`.

### Langkah 6 — Uji 2: dengan HPA

Siapkan tiga tempat pengamatan:

- **Terminal 1:** `kubectl get hpa backend --watch`
- **Portal KRS:** centang **Pantau terus**
- **Dashboard:** Workloads → Pods

Di laptop, jalankan k6 dengan skenario yang sama persis:

```bash
k6 run -e TARGET=$TARGET k6/war-krs.js
```

Yang akan terlihat dalam 1–3 menit:

1. Kolom `TARGETS` naik jauh di atas 50%.
2. Kolom `REPLICAS` bertambah dari 2, bisa sampai 6.
3. Pod `backend-…` baru muncul di dashboard dan sebagai batang baru di Portal KRS.

HPA menghitung jumlah Pod dengan rumus dari slide:

```latex
\text{replika baru} = \left\lceil \text{replika sekarang} \times \frac{\text{CPU sekarang}}{\text{CPU target}} \right\rceil
```

Contoh: 2 Pod dengan rata-rata CPU 150% menjadi ⌈2 × 150 / 50⌉ = 6 Pod.

Setelah k6 selesai, catat ringkasannya ke tabel di Langkah 7.

### Langkah 7 — Bandingkan hasilnya

Salin tabel ini ke laporan dan isi dengan angka dari kedua uji:

| Metrik | Uji 1: tanpa HPA (2 Pod) | Uji 2: dengan HPA |
| --- | --- | --- |
| Jumlah Pod backend paling banyak | 2 |  |
| `http_req_duration` rata-rata |  |  |
| `http_req_duration` p(95) |  |  |
| `http_reqs` per detik |  |  |
| `http_req_failed` |  |  |
| Threshold lulus (✓ / ✗) |  |  |

Yang biasanya terlihat: pada Uji 2, p(95) lebih kecil dan jumlah request per detik lebih besar, karena beban dibagi ke lebih banyak Pod. Bagian awal Uji 2 tetap lambat, karena HPA butuh waktu untuk mengukur CPU dan menyalakan Pod baru.

Kalau VM terlalu lemah dan Pod baru berstatus `Pending`, turunkan `VUS` menjadi 6 (`-e VUS=6`). Kalau `REPLICAS` tidak naik sama sekali, naikkan menjadi 15 (`-e VUS=15`). Jalankan ulang k6 dengan nilai baru, dan ulangi kedua uji dengan nilai yang sama supaya perbandingannya adil.

### Langkah 8 — Amati Pod berkurang

Setelah k6 selesai, CPU langsung turun, tetapi jumlah Pod baru berkurang sekitar 2 menit kemudian, sampai kembali ke 2. Lihat catatan keputusan HPA:

```bash
kubectl describe hpa backend
```

Bagian `Events` di bawah berisi baris `New size: ...` beserta alasannya.

### Alternatif dan pengayaan

**Tanpa k6.** Kalau k6 tidak bisa dipasang di laptop, pakai load generator sederhana dari busybox yang berjalan di dalam cluster (tanpa ringkasan angka), lalu hentikan dengan `Ctrl+C`:

```bash
kubectl run beban --rm -it --image=busybox:1.36 --restart=Never -- /bin/sh -c "while true; do wget -q -O /dev/null 'http://backend:8080/api/beban?ms=200'; done"
```

**Catatan jalur uji.** Karena k6 berjalan dari laptop, request melewati jaringan VirtualBox dan nginx frontend sebelum sampai ke backend. Waktu responsnya sedikit lebih besar dibanding uji dari dalam cluster. Ini tidak masalah, selama Uji 1 dan Uji 2 memakai jalur dan nilai `VUS` yang sama.

### Langkah 9 — Membersihkan

Setelah laporan selesai, hapus semua objek praktikum:

```bash
kubectl delete -f k8s/
```

Untuk mematikan MicroK8s sementara agar VM lebih ringan: `microk8s stop`. Nyalakan lagi dengan `microk8s start`.

### Pertanyaan analisis

1. Bandingkan p(95) Uji 1 dan Uji 2. Apa penyebab perbedaannya?
2. Kenapa bagian awal Uji 2 tetap lambat walaupun HPA sudah terpasang?
3. Kenapa HPA menunggu lebih lama sebelum menurunkan jumlah Pod dibanding saat menaikkannya?
4. Apa yang terjadi pada kolom `TARGETS` kalau bagian `resources.requests.cpu` dihapus dari `02-backend.yaml`? Kenapa?
5. Kenapa `minReplicas` sebaiknya 2, bukan 1, untuk layanan seperti portal KRS?

## Troubleshooting

Langkah pertama untuk hampir semua masalah Pod: `kubectl describe pod NAMA-POD` (lihat bagian `Events` paling bawah) dan `kubectl logs NAMA-POD`.

| Gejala | Penyebab yang paling mungkin | Solusi |
| --- | --- | --- |
| `Insufficient permissions to access MicroK8s` | User belum masuk grup `microk8s` | Jalankan `sudo usermod -a -G microk8s $USER`, lalu `newgrp microk8s` atau logout dan login lagi |
| `docker: permission denied` saat build | User belum masuk grup `docker` | `sudo usermod -aG docker $USER`, lalu logout dan login lagi |
| Pod `ErrImagePull` atau `ImagePullBackOff` | Kata `REGISTRY` di manifest belum diganti, nama image salah, atau image belum di-push ke registry lokal | Cek dengan `grep image: k8s/*.yaml`. Perbaiki, lalu `kubectl apply` ulang file tersebut |
| `ImagePullBackOff` dengan `localhost:32000` | Addon registry belum aktif atau image belum di-push | `microk8s enable registry`, lalu `curl http://localhost:32000/v2/_catalog` |
| Pod `CrashLoopBackOff`, log berisi `exec format error` | Arsitektur image (amd64/arm64) tidak cocok dengan VM | Build ulang image di VM yang arsitekturnya sama dengan cluster (perintah `docker build` di Langkah 3 selalu mengikuti arsitektur VM) |
| Pod frontend `CrashLoopBackOff`, log berisi `host not found in upstream "backend"` | Frontend dibuat sebelum Service `backend` ada | Terapkan `02-backend.yaml`, lalu `kubectl rollout restart deployment/frontend` |
| Kartu Redis di Portal KRS menampilkan "redis tidak bisa dihubungi" | Pod Redis belum siap atau Service `redis` belum dibuat | `kubectl get pods,svc -l proyek=portal-krs`, pastikan Pod redis `Running` |
| `IP-VM:30080` tidak terbuka dari laptop | VM memakai NAT tanpa port forwarding, IP salah, atau firewall | Cek bagian "Jaringan VM". Kalau `ufw` aktif: `sudo ufw allow 30080/tcp` dan `sudo ufw allow 10443/tcp` |
| Dashboard tidak terbuka | `microk8s dashboard-proxy` tidak berjalan, atau Pod dashboard belum siap | Pastikan terminal 1 masih menjalankan proxy. Cek `kubectl get pods -A` dan cari Pod dengan nama dashboard |
| `dashboard-proxy` gagal | Perbedaan versi addon dashboard | Cari Service-nya: `kubectl get svc -A` (cari nama dashboard), lalu `kubectl port-forward -n NAMESPACE service/NAMA-SERVICE 10443:443 --address 0.0.0.0` |
| Token ditolak di halaman login | Token kedaluwarsa atau tersalin tidak utuh | Buat token baru: `kubectl create token default --duration=24h` |
| HPA `TARGETS` berisi `<unknown>` | metrics-server belum siap, atau Deployment tidak punya `resources.requests.cpu` | Tunggu 1–2 menit, cek `kubectl top pods`. Pastikan bagian `requests` ada di `02-backend.yaml` |
| Pod baru `Pending` saat HPA menambah Pod | CPU atau RAM VM tidak cukup (`Insufficient cpu` di Events) | Tambah CPU/RAM VM, atau turunkan `maxReplicas` di `04-hpa.yaml` |
| `npm ci` gagal atau image dasar gagal diunduh saat `docker build` | Koneksi internet putus saat mengunduh dependensi | Ulangi build. Image dasar (`golang`, `node`, `nginx`) ditarik dari internet, jadi pastikan VM terhubung saat build |

### Masalah khusus k6

| Gejala | Penyebab yang paling mungkin | Solusi |
| --- | --- | --- |
| `connection refused` atau `i/o timeout` di k6, `curl` dari laptop juga gagal | Laptop tidak bisa menjangkau VM | Cek `hostname -I` di VM. Pada NAT pastikan port forwarding 30080 sudah dibuat dan pakai `localhost`. Pada Bridged, cek firewall laptop dan pastikan satu jaringan |
| Banyak `request failed` dengan status 502 atau 503 | Pod backend atau frontend belum siap | `kubectl get pods -l proyek=portal-krs`, tunggu sampai semua `Running` dan `1/1` |
| `k6: command not found` | k6 belum terpasang di laptop | Ulangi Langkah 2 di Praktikum 4 |
| k6 memakai alamat `http://backend:8080` dan gagal | Variabel `TARGET` belum diisi | Jalankan dengan `-e TARGET=http://IP-VM:30080` |
| `REPLICAS` HPA tidak naik padahal k6 berjalan | Beban terlalu ringan, atau metrics-server belum siap | Naikkan `-e VUS=15`, cek `kubectl top pods` dan `kubectl get hpa backend` |

## Tugas dan laporan

Laporan dikumpulkan per mahasiswa dan masuk komponen **Praktikum / Laporan Lab**, sama seperti yang disebutkan di slide penutup Pertemuan 6.

### Isi laporan (praktikum di kelas)

- [ ] Tangkapan layar `kubectl get all -l proyek=portal-krs` dengan 6 Pod `Running`
- [ ] Portal KRS di browser laptop, dengan grafik 3 Pod backend
- [ ] Output `wget` dari Pod busybox (nama Pod berganti-ganti) dan `PONG` dari Redis
- [ ] Dashboard: halaman Workloads, log Pod backend, dan Exec di Pod frontend
- [ ] Rolling update: Portal KRS saat batang biru dan oranye tampil bersamaan, serta output `kubectl rollout history`
- [ ] Update gagal: output `kubectl get pods` yang menunjukkan `ImagePullBackOff` sementara Pod lama tetap `Running`
- [ ] HPA: tabel perbandingan Uji 1 dan Uji 2 beserta ringkasan k6 keduanya, `kubectl get hpa backend --watch` saat `REPLICAS` naik lalu turun, plus bagian `Events` dari `kubectl describe hpa backend`
- [ ] Jawaban semua pertanyaan analisis di Praktikum 1 sampai 4

### Tugas di rumah (membangun image sendiri)

1. Ulangi Langkah 3 dan 4 di bagian "Menyiapkan image" dari awal di VM milikmu sendiri, lalu deploy ulang dari registry lokal.
2. Ubah `frontend/src/App.svelte`: tambahkan NIM kamu di judul halaman, dan tambahkan warna untuk versi baru di `WARNA_VERSI`, misalnya `v3: '#16a34a'`.
3. Build dan push frontend versi baru, lalu lakukan rolling update frontend:

```bash
docker build -t localhost:32000/portal-krs-frontend:v2 ./frontend
docker push localhost:32000/portal-krs-frontend:v2
kubectl set image deployment/frontend frontend=localhost:32000/portal-krs-frontend:v2
```

4. Build backend versi `v3`, lalu lakukan rolling update backend:

```bash
docker build -t localhost:32000/portal-krs-backend:v3 --build-arg VERSION=v3 ./backend
docker push localhost:32000/portal-krs-backend:v3
kubectl set image deployment/backend backend=localhost:32000/portal-krs-backend:v3
```

5. Lampirkan tangkapan layar Portal KRS yang menampilkan NIM dan batang berwarna `v3`.

Dikumpulkan: \[tanggal dan jam\] · Lewat: \[LMS / email\]

## Lampiran: kode utama

Berikut file terpenting untuk dibahas di kelas. Semua file, termasuk `frontend/src/App.svelte`, `package-lock.json`, dan `README.md`, ada di rilis GitHub di atas.

### backend/main.go

```go
// Portal KRS Mini - backend
// API kecil tanpa library tambahan (hanya standard library Go).
package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata" // zona waktu ikut di dalam biner (image scratch tidak punya tzdata)
)

// version diisi saat build: go build -ldflags "-X main.version=v2"
var version = "v1"

var (
	podName   string
	redisAddr string
)

func main() {
	podName, _ = os.Hostname()
	redisAddr = getenv("REDIS_ADDR", "redis:6379")
	port := getenv("PORT", "8080")

	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("ok"))
	})
	mux.HandleFunc("/api/info", handleInfo)
	mux.HandleFunc("/api/kunjungan", handleKunjungan)
	mux.HandleFunc("/api/beban", handleBeban)

	log.Printf("Portal KRS backend %s berjalan di Pod %s, port %s (redis: %s)", version, podName, port, redisAddr)
	log.Fatal(http.ListenAndServe(":"+port, logRequest(mux)))
}

func handleInfo(w http.ResponseWriter, r *http.Request) {
	redisStatus := "terhubung"
	if err := redisPing(); err != nil {
		redisStatus = "gagal: " + err.Error()
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"pod":     podName,
		"versi":   version,
		"waktu":   time.Now().Format("15:04:05"),
		"redis":   redisStatus,
		"layanan": "portal-krs-backend",
	})
}

func handleKunjungan(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "gunakan metode POST"})
		return
	}
	total, err := redisIncr("portal-krs:kunjungan")
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{
			"error": "redis tidak bisa dihubungi: " + err.Error(),
			"pod":   podName,
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"kunjungan": total, "pod": podName, "versi": version})
}

// handleBeban menyibukkan CPU, mirip php-apache di contoh resmi HPA.
func handleBeban(w http.ResponseWriter, r *http.Request) {
	ms, err := strconv.Atoi(r.URL.Query().Get("ms"))
	if err != nil || ms <= 0 {
		ms = 200
	}
	if ms > 2000 {
		ms = 2000
	}
	start := time.Now()
	deadline := start.Add(time.Duration(ms) * time.Millisecond)
	x := 0.0
	for time.Now().Before(deadline) {
		for i := 0; i < 10000; i++ {
			x += math.Sqrt(float64(i))
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"pod":        podName,
		"versi":      version,
		"ms":         time.Since(start).Milliseconds(),
		"hasil":      int64(x) % 1000,
		"keterangan": "CPU sudah disibukkan",
	})
}

// ---------- Klien Redis mini (protokol RESP): cukup untuk PING dan INCR ----------

func redisCommand(args ...string) (string, error) {
	conn, err := net.DialTimeout("tcp", redisAddr, 800*time.Millisecond)
	if err != nil {
		return "", err
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(time.Second))

	var b strings.Builder
	fmt.Fprintf(&b, "*%d\r\n", len(args))
	for _, a := range args {
		fmt.Fprintf(&b, "$%d\r\n%s\r\n", len(a), a)
	}
	if _, err := conn.Write([]byte(b.String())); err != nil {
		return "", err
	}
	line, err := bufio.NewReader(conn).ReadString('\n')
	if err != nil {
		return "", err
	}
	line = strings.TrimRight(line, "\r\n")
	if line == "" {
		return "", errors.New("balasan kosong dari redis")
	}
	switch line[0] {
	case '+', ':':
		return line[1:], nil
	case '-':
		return "", errors.New(line[1:])
	default:
		return "", fmt.Errorf("balasan redis tidak dikenal: %q", line)
	}
}

func redisPing() error {
	reply, err := redisCommand("PING")
	if err != nil {
		return err
	}
	if reply != "PONG" {
		return fmt.Errorf("balasan PING tidak terduga: %s", reply)
	}
	return nil
}

func redisIncr(key string) (int64, error) {
	reply, err := redisCommand("INCR", key)
	if err != nil {
		return 0, err
	}
	return strconv.ParseInt(reply, 10, 64)
}

// ---------- Utilitas ----------

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func logRequest(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		if r.URL.Path != "/healthz" {
			log.Printf("%s %s dari %s (%s)", r.Method, r.URL.RequestURI(), r.RemoteAddr, time.Since(start).Round(time.Millisecond))
		}
	})
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
```

### backend/Dockerfile

```dockerfile
# ---------- Tahap 1: build ----------
FROM golang:1.24-alpine AS build
WORKDIR /src

# VERSION menentukan label versi yang tampil di aplikasi (v1 / v2)
ARG VERSION=v1

COPY go.mod ./
COPY main.go ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /out/backend .

# ---------- Tahap 2: image akhir yang sangat kecil ----------
FROM scratch
COPY --from=build /out/backend /backend
ENV TZ=Asia/Jakarta
USER 65534:65534
EXPOSE 8080
ENTRYPOINT ["/backend"]
```

### frontend/Dockerfile

```dockerfile
# ---------- Tahap 1: build aplikasi Svelte ----------
FROM node:22-alpine AS build
WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci
COPY . .
RUN npm run build

# ---------- Tahap 2: sajikan file statis dengan nginx ----------
FROM nginx:1.27-alpine
# Alamat Service backend di dalam cluster (bisa diganti lewat env)
ENV BACKEND_URL=http://backend:8080
COPY nginx.conf.template /etc/nginx/templates/default.conf.template
COPY --from=build /app/dist /usr/share/nginx/html
EXPOSE 80
```

### frontend/nginx.conf.template

```nginx
server {
    listen 80;
    root /usr/share/nginx/html;

    # Cek kesehatan untuk probe Kubernetes
    location = /healthz {
        access_log off;
        default_type text/plain;
        return 200 'ok';
    }

    # Menampilkan nama Pod frontend yang sedang melayani
    location = /frontend-info {
        default_type application/json;
        add_header Cache-Control no-store;
        return 200 '{"pod":"$hostname"}';
    }

    # Semua /api/... diteruskan ke Service backend (lewat DNS Kubernetes)
    location /api/ {
        proxy_pass ${BACKEND_URL};
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_connect_timeout 3s;
        proxy_read_timeout 10s;
    }

    # Aplikasi Svelte (single page app)
    location / {
        try_files $uri $uri/ /index.html;
    }
}
```

### k8s/02-backend.yaml

```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: backend
  labels:
    app: backend
    proyek: portal-krs
spec:
  replicas: 3
  minReadySeconds: 5
  strategy:
    type: RollingUpdate
    rollingUpdate:
      maxSurge: 1
      maxUnavailable: 0
  selector:
    matchLabels:
      app: backend
  template:
    metadata:
      labels:
        app: backend
        proyek: portal-krs
    spec:
      containers:
        - name: backend
          image: REGISTRY/portal-krs-backend:v1
          ports:
            - containerPort: 8080
          env:
            - name: REDIS_ADDR
              value: "redis:6379"
          resources:
            requests:            # wajib ada agar HPA bisa menghitung persentase CPU
              cpu: 100m
              memory: 32Mi
            limits:
              cpu: 500m
              memory: 64Mi
          readinessProbe:
            httpGet:
              path: /healthz
              port: 8080
            initialDelaySeconds: 2
            periodSeconds: 5
          livenessProbe:
            httpGet:
              path: /healthz
              port: 8080
            initialDelaySeconds: 5
            periodSeconds: 10
---
apiVersion: v1
kind: Service
metadata:
  name: backend
  labels:
    proyek: portal-krs
spec:
  type: ClusterIP
  selector:
    app: backend
  ports:
    - port: 8080
      targetPort: 8080
```

`01-redis.yaml` dan `03-frontend.yaml` memakai pola yang sama: satu Deployment dan satu Service. Bedanya, Service frontend bertipe `NodePort` dengan `nodePort: 30080`.

### k8s/04-hpa.yaml

```yaml
apiVersion: autoscaling/v2
kind: HorizontalPodAutoscaler
metadata:
  name: backend
  labels:
    proyek: portal-krs
spec:
  scaleTargetRef:
    apiVersion: apps/v1
    kind: Deployment
    name: backend
  minReplicas: 2
  maxReplicas: 6
  metrics:
    - type: Resource
      resource:
        name: cpu
        target:
          type: Utilization
          averageUtilization: 50
  behavior:
    scaleDown:
      stabilizationWindowSeconds: 120   # bawaan 300 detik
```

### k6/war-krs.js

```javascript
import http from 'k6/http';
import { check, sleep } from 'k6';

const TARGET = __ENV.TARGET || 'http://localhost:30080';
const VUS = parseInt(__ENV.VUS || '10', 10);
const MS = __ENV.MS || '100';

export const options = {
  stages: [
    { duration: '30s', target: VUS }, // KRS dibuka: pengguna berdatangan
    { duration: '3m', target: VUS },  // puncak: semua berebut kelas
    { duration: '30s', target: 0 },   // KRS ditutup
  ],
  // Batas "lulus". Kalau terlampaui, k6 menandai uji ini gagal.
  thresholds: {
    http_req_failed: ['rate<0.01'],     // request gagal di bawah 1%
    http_req_duration: ['p(95)<1000'],  // 95% request selesai di bawah 1 detik
  },
};

export default function () {
  const res = http.get(`${TARGET}/api/beban?ms=${MS}`);
  check(res, {
    'status 200': (r) => r.status === 200,
  });
  sleep(0.5); // jeda antar-klik satu pengguna
}
```

### docker-compose.yml

```yaml
services:
  redis:
    image: redis:7-alpine

  backend:
    build:
      context: ./backend
      args:
        VERSION: v1
    environment:
      REDIS_ADDR: redis:6379
    depends_on:
      - redis

  frontend:
    build: ./frontend
    environment:
      BACKEND_URL: http://backend:8080
    ports:
      - "8080:80"
    depends_on:
      - backend
```
