# k6 — Uji beban "war KRS"

Skenario uji beban yang meniru mahasiswa berebut KRS. **Dijalankan dari laptop**, bukan dari VM, supaya k6 tidak ikut memakai CPU dan RAM cluster.

## Skenario (`war-krs.js`)

| Tahap | Durasi | Pengguna virtual (VU) |
| --- | --- | --- |
| Naik | 30 detik | 0 → `VUS` |
| Puncak | 3 menit | `VUS` |
| Turun | 30 detik | `VUS` → 0 |

Setiap VU memanggil `GET /api/beban?ms=100` lewat frontend, lalu jeda 0,5 detik. Uji dianggap **lulus** kalau request gagal di bawah 1% dan p(95) waktu respons di bawah 1 detik.

## Pasang k6 di laptop

```bash
# macOS
brew install k6

# Windows (PowerShell)
winget install k6 --source winget
```

Untuk Linux, ikuti panduan instalasi resmi k6 di situs Grafana. Cek dengan `k6 version`.

## Menjalankan

Pastikan aplikasi terjangkau dari laptop dulu:

```bash
curl http://IP-VM:30080/api/info
```

Lalu jalankan k6:

```bash
k6 run -e TARGET=http://IP-VM:30080 k6/war-krs.js
```

Kalau VirtualBox memakai NAT dengan port forwarding 30080, `TARGET` boleh dikosongkan (bawaannya `http://localhost:30080`):

```bash
k6 run k6/war-krs.js
```

## Variabel

| Variabel | Bawaan | Keterangan |
| --- | --- | --- |
| `TARGET` | `http://localhost:30080` | Alamat frontend (bukan backend) |
| `VUS` | `10` | Jumlah pengguna virtual di puncak |
| `MS` | `100` | Lama CPU backend sibuk per request, dalam milidetik |

Contoh beban lebih berat:

```bash
k6 run -e TARGET=http://IP-VM:30080 -e VUS=15 -e MS=150 k6/war-krs.js
```

## Cara memakainya untuk uji HPA

1. Kunci backend di 2 Pod: `kubectl scale deployment backend --replicas=2`
2. Jalankan k6 dan catat ringkasannya (**uji tanpa HPA**).
3. Pasang HPA: `kubectl apply -f k8s/04-hpa.yaml`
4. Jalankan k6 lagi dengan `VUS` dan `MS` yang sama (**uji dengan HPA**).
5. Pantau di terminal lain: `kubectl get hpa backend --watch`

Bandingkan `http_req_duration` (avg dan p(95)), `http_reqs` per detik, dan `http_req_failed` dari kedua uji.

## Kalau ada masalah

| Gejala | Solusi |
| --- | --- |
| `connection refused` atau timeout | Cek `curl` ke `IP-VM:30080`. Di NAT pastikan port forwarding sudah dibuat |
| Banyak status 502 atau 503 | `kubectl get pods -l proyek=portal-krs`, tunggu semua Pod `Running` |
| Pod baru `Pending` saat load | Turunkan `-e VUS=6`, VM kekurangan CPU atau RAM |
| `REPLICAS` HPA tidak naik | Naikkan `-e VUS=15`, cek `kubectl top pods` |
