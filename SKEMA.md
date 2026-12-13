# Skema Portal KRS Mini

Skema ini menampilkan alur dari uji beban k6 di laptop sampai Redis di dalam cluster MicroK8s. Mermaid tampil otomatis di GitHub.

## 1. Arsitektur dan jalur request

```mermaid
flowchart LR
    subgraph LAPTOP["Laptop"]
        K6["k6<br/>k6/war-krs.js<br/>10 VU, 4 menit"]
        BR["Browser"]
    end

    subgraph VM["VM Ubuntu · MicroK8s"]
        subgraph CL["Cluster Kubernetes"]
            FSVC{{"Service frontend<br/>NodePort 30080"}}
            subgraph FD["Deployment frontend · 2 Pod"]
                F1["Pod nginx + Svelte"]
                F2["Pod nginx + Svelte"]
            end
            BSVC{{"Service backend<br/>ClusterIP :8080"}}
            subgraph BD["Deployment backend · 3 Pod, HPA 2-6"]
                B1["Pod Go"]
                B2["Pod Go"]
                B3["Pod Go"]
            end
            RSVC{{"Service redis<br/>ClusterIP :6379"}}
            R1[("Pod Redis<br/>1 replika")]
            HPA["HPA backend<br/>target CPU 50%"]
        end
        REGI["Registry lokal<br/>localhost:32000"]
    end

    K6 -- "GET /api/beban?ms=100" --> FSVC
    BR -- "http://IP-VM:30080" --> FSVC
    FSVC --> F1 & F2
    F1 & F2 -- "/api/ proxy_pass<br/>http://backend:8080" --> BSVC
    BSVC --> B1 & B2 & B3
    B1 & B2 & B3 -- "redis:6379" --> RSVC
    RSVC --> R1
    HPA -. "mengatur replika" .-> BD
    REGI -. "pull image" .-> FD
    REGI -. "pull image" .-> BD
```

## 2. Urutan request saat uji beban

```mermaid
sequenceDiagram
    participant K as k6 (laptop)
    participant S as Service frontend :30080
    participant N as Pod frontend (nginx)
    participant BS as Service backend :8080
    participant G as Pod backend (Go)
    participant H as HPA

    K->>S: GET /api/beban?ms=100
    S->>N: pilih salah satu dari 2 Pod
    N->>BS: proxy_pass http://backend:8080
    BS->>G: pilih salah satu dari 3 Pod
    G-->>G: CPU sibuk 100 ms
    G-->>N: 200 OK
    N-->>K: 200 OK
    K-->>K: sleep 0.5 detik, ulangi
    H->>G: baca CPU rata-rata
    Note over H,G: di atas 50% maka tambah Pod (maks 6),<br/>turun lagi setelah 120 detik stabil
```

## 3. Tahapan beban k6

```mermaid
flowchart LR
    A["0-30 dtk<br/>naik 0 ke 10 VU<br/>KRS dibuka"] --> B["30 dtk-3,5 mnt<br/>bertahan 10 VU<br/>puncak war KRS"] --> C["3,5-4 mnt<br/>turun ke 0 VU<br/>KRS ditutup"]
```

Batas lulus k6: `http_req_failed < 1%` dan `p(95) http_req_duration < 1000 ms`.

## Ringkasan komponen

| Komponen | Jenis | Replika | Port | Dijangkau dari |
| --- | --- | --- | --- | --- |
| frontend | Deployment + Service NodePort | 2 | 80 (node 30080) | Browser dan k6 di laptop |
| backend | Deployment + Service ClusterIP + HPA | 3 (HPA 2-6) | 8080 | Pod frontend |
| redis | Deployment + Service ClusterIP | 1 | 6379 | Pod backend |
| k6 | Program di laptop | - | - | Menembak frontend :30080 |
