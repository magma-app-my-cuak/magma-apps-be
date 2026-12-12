# Rehearsal Find My CUAK

## Jalankan verifikasi

Dari root repo, jalankan perintah berikut dengan Docker Engine aktif dan PowerShell 7.2 atau lebih baru.

```powershell
go test ./...
go vet ./...
pwsh -NoProfile -File tests/integration/rehearsal.ps1
```

Skrip membuat proyek Compose dan volume uji tersendiri. Port API loopback default 18080, dan dapat diganti dengan `-Port`. Kredensial acak ada di file env sementara. Skrip membersihkan stack dan volume uji miliknya setelah selesai. Gunakan `-KeepStack` untuk mempertahankan stack, file env, dan URL yang dicetak di terminal.

| Bukti | Pemeriksaan |
|---|---|
| Instalasi ulang | Migrasi naik, turun satu langkah, naik lagi, kemudian seed dua kali. |
| Scope operator | Operator A ditolak saat memilih Demo B. Detail keluarga bersama menyembunyikan B1. Token mobile dan cookie operator tidak saling menggantikan. |
| GPS dan check-in | A1 mengirim GPS baru dan data lama. GPS lama tidak menggantikan data terakhir. Permintaan check-in diikuti satu pembacaan dashboard. Skrip mencatat durasi keduanya, termasuk waktu jaringan API lokal. |
| Peta dan status | Filter radius memilih A1 pada KPI dan marker. A3 tetap SOS saat GPS basi. |
| Preview dan consent | Dua pengguna yang berbagi nomor menjadi satu penerima. Perubahan consent sebelum konfirmasi memicu `409` dengan pesan untuk membuat preview baru. |
| Gangguan MAGMA | Uji Go menyimulasikan upstream HTTP 503 setelah polling berhasil. Rehearsal Compose memasukkan snapshot yang sudah basi pada database uji dan memeriksa dashboard, marker, dan broadcast selama upstream tidak dikonfigurasi. |
| Redis dan worker | Hentikan Redis serta worker, konfirmasi satu batch dan ulangi dengan key sama atau berbeda. Nyalakan kembali layanan dan tunggu satu hasil. Periksa batch selesai setelah worker direstart. |
| Kegagalan SMS | Worker mock mencatat `failed` saat gagal dan `unknown` saat timeout. |
| Operasional | Periksa readiness API, waktu job, dan status pembacaan statistik Redis. |

## Hasil rehearsal lokal

Rehearsal lokal pada 12 Desember 2026 mencapai `PASS Sprint 5 Compose rehearsal` pada Docker Engine 28.4.0. Check-in A1 diikuti respons dashboard dalam 19 ms pada satu percobaan. Setelah Redis dan worker dinyalakan kembali, polling mencatat hasil `completed` dalam sekitar 5,1 detik. Mode mock `failed` dan `unknown` juga lulus.

## Jalankan stack demo

Gunakan konfigurasi demo lokal yang sudah dipakai sebelumnya.

```powershell
docker compose --env-file config/.env up --build -d
docker compose --env-file config/.env ps -a
docker compose --env-file config/.env exec worker wget -qO- http://127.0.0.1:9091/metrics
```

Migrator harus selesai dengan exit code 0. App memeriksa kesiapan PostgreSQL dan worker mengekspos health serta metrik di jaringan internal. Jika perlu reprovision di lingkungan demo baru, jalankan seed sebelum `provision-operator`. Untuk presentasi browser, periksa secara manual cookie operator, filter, atribusi, tile CARTO saat key valid, dan keterbacaan hasil SMS simulasi.

Saat menyiapkan rehearsal di VPS, gunakan satu worker scheduler, reverse proxy TLS yang menyajikan web operator dan API pada origin yang sama, serta backup terpisah untuk basis data. Compose lokal mengekspos API pada loopback. Siapkan `OPERATOR_WEB_ORIGIN` sesuai origin publik reverse proxy. Password operator, JWT secret, dan kredensial MAGMA tetap berasal dari konfigurasi host.

## Diagnostik

- Gunakan `request_id` untuk mencocokkan respons API dengan log. Kesalahan PostgreSQL menambahkan `sqlstate` pada log internal.
- `cuak_worker_job_duration_seconds` mengukur durasi per jenis job dan hasil. `cuak_worker_queue_tasks` memisahkan pending, active, scheduled, retry, dan archived. `cuak_worker_queue_oldest_pending_seconds` mengukur umur job pending tertua.
- `cuak_worker_queue_stats_up=0` berarti statistik antrean gagal dibaca. Sampel jumlah dan umur antrean dihilangkan untuk antrean tersebut.
- Gunakan hasil skrip dan pemeriksaan browser sebagai bukti rehearsal. Koneksi MAGMA live, tile CARTO dengan key, serta deploy VPS perlu diverifikasi pada lingkungan target.
