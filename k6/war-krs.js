// Skenario k6 "war KRS": pengguna naik bertahap, bertahan di puncak, lalu turun.
//
// Dijalankan dari laptop (bukan dari VM), lewat frontend di NodePort 30080:
//   k6 run -e TARGET=http://IP-VM:30080 k6/war-krs.js
//
// Kalau VirtualBox memakai NAT dengan port forwarding 30080, cukup:
//   k6 run k6/war-krs.js          (TARGET bawaan: http://localhost:30080)
//
// Variabel yang bisa diubah dengan -e:
//   TARGET  alamat frontend             (bawaan: http://localhost:30080)
//   VUS     jumlah pengguna di puncak   (bawaan: 10)
//   MS      lama CPU sibuk per request  (bawaan: 100 milidetik)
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
  // Batas "lulus". Kalau terlampaui, k6 menandai uji ini gagal (tanda ✗ di ringkasan).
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
