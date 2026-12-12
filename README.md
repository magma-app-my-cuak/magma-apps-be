# Find My CUAK Backend

Backend Go untuk aplikasi mobile dan CUAK Command Center. Sprint 1 menyediakan API Fiber, worker Asynq, PostgreSQL/PostGIS, Redis, migrasi dan seed demo.

## Dokumentasi API

Saat backend berjalan, buka [Swagger UI](http://localhost:8080/docs) untuk
membaca kontrak dan mencoba endpoint. Spesifikasi mentah tersedia di
[/openapi.yaml](http://localhost:8080/openapi.yaml). Di VPS, gunakan origin
HTTPS backend. Swagger UI dan spesifikasi disertakan di binary aplikasi.

Untuk endpoint operator, jalankan login operator di Swagger UI. Browser
menyimpan cookie sesi dan mengirimkannya pada request operator berikutnya.
Untuk endpoint mobile, ambil access token dari login mobile lalu masukkan ke
otorisasi `MobileBearer`.

## CI/CD dan deploy VPS

Lihat [panduan CI/CD](docs/deployment.md) untuk menyiapkan GitHub Secrets,
akses SSH, dan deployment otomatis ke Ubuntu.

## Menjalankan Sprint 1

Dari root proyek, salin `config/.env.example` ke `config/.env` dengan PowerShell. Nilai contoh ditujukan untuk development lokal. Docker Compose memakai `DB_USER`, `DB_PASS`, dan `DB_NAME` untuk inisialisasi PostGIS dan koneksi aplikasi. Pada volume yang sudah terinisialisasi, gunakan kredensial yang sesuai dengan database tersebut.

```powershell
Copy-Item config/.env.example config/.env
```

```sh
docker compose --env-file config/.env up --build -d
docker compose --env-file config/.env ps -a
curl http://localhost:8080/healthz
curl http://localhost:8080/readyz
docker compose --env-file config/.env run --rm seed
```

Compose menjalankan migrasi sebelum API dan worker. Seed bersifat opt-in dan aman dijalankan kembali tanpa mengganti lokasi yang telah diperbarui. Gunakan database kosong untuk rehearsal yang perlu mengulang waktu GPS awal.

Worker menggunakan dua DB logis Redis untuk cache dan antrean. Tunggu hingga satu siklus job berjalan, lalu periksa metrik dari jaringan Compose.

```sh
docker compose --env-file config/.env exec worker wget -qO- http://127.0.0.1:9091/metrics
```

Metrik `cuak_worker_job_runs_total{result="success",task_type="scheduled:check_dependencies"}` bertambah ketika consumer berhasil memproses job scheduler. Port API pada Compose lokal hanya dibuka untuk loopback. Database dan Redis diakses lewat jaringan Compose.

## Pengembangan

Gunakan Go sesuai `go.mod`. Jalankan perintah dari root proyek agar API, worker, dan migrator membaca `config/.env`. Variabel proses dapat menimpa nilai file. Isi `DB_HOST`, `DB_PORT`, `DB_USER`, `DB_PASS`, dan `DB_NAME` sesuai PostgreSQL/PostGIS yang dijangkau dari host. Pool API memakai `DB_MAX_*` dan pool worker memakai `WORKER_DB_MAX_*` serta `DB_MAX_LIFETIME_CONNECTION` yang sama. `REDIS_ADDR` default `localhost:6379`, `REDIS_DB` default `0`, dan `QUEUE_DB` default `1`.

```powershell
$env:DB_HOST = 'localhost'
$env:DB_PORT = '5432'
$env:REDIS_ADDR = 'localhost:6379'
```

Gunakan nilai yang sesuai dengan database lokalmu. Compose bawaan menjangkau PostGIS dan Redis melalui jaringan internal container.

```sh
go test ./...
go vet ./...
go run ./cmd/migrate up
go run ./cmd/app
```

Di terminal terpisah jalankan `go run ./cmd/worker`. Untuk memasang fixture pada database pengembangan, set `DEMO_MODE=true` lalu jalankan `go run ./cmd/migrate seed-demo`. Perintah `go run ./cmd/migrate down-one` membatalkan satu migrasi berikut tabel yang dibuat oleh migrasi tersebut. Jalankan terhadap database uji bila sedang memverifikasi rollback.

## Sprint 2

Semua endpoint produk memakai prefix `/api/v1`. API operasional tersedia di `/healthz`, `/readyz`, dan `/metrics`.

`MountMiddlewares()` di HTTP server memasang middleware umum sebelum route. CORS operator dikonfigurasi di `internal/middlewares/cors.go` dan hanya dipasang untuk `/api/v1/operator` ketika `OPERATOR_WEB_ORIGIN` terisi. Controller mendaftarkan guard autentikasi, pengecekan origin, dan rate limiter pada route yang membutuhkannya.

- Untuk login Firebase, isi `FIREBASE_PROJECT_ID` dan `MOBILE_JWT_SECRET` dengan secret unik minimal 32 byte. Kirim Firebase ID token ke `POST /api/v1/auth/login` lewat field `id_token`. Login pertama membuat user lokal. Grup muncul setelah user menjadi anggota.
- Untuk rehearsal, jalankan `seed-demo`, lalu isi `APP_ENV=development`, `DEMO_MODE=true`, dan `DEMO_MOBILE_TOKEN` dengan token unik minimal 32 byte yang berbeda dari JWT secret. Kirim token melalui field `demo_token` untuk masuk sebagai fixture A1.
- Untuk operator, isi `OPERATOR_USERNAME`, `OPERATOR_PASSWORD`, dan `OPERATOR_REGION_ID` untuk provisioning. Setelah seed demo, wilayah `demo-a` tersedia. Gunakan `docker compose --env-file config/.env run --rm migrate /app/migrate provision-operator` atau `go run ./cmd/migrate provision-operator`. Menjalankan provisioning ulang memperbarui password, menambahkan cakupan yang dipilih, dan mencabut sesi lama.
- Jika FE operator memakai origin berbeda pada pengembangan lokal, isi `OPERATOR_WEB_ORIGIN` dengan origin FE secara persis dan kirim request dengan kredensial. Browser menyimpan cookie `cuak_operator`. Klien HTTP manual perlu mengirim `Origin` yang sama untuk login dan logout.
- `POST /api/v1/locations` menerima satu sampel atau objek `locations` dengan maksimum 100 sampel. Tanggal memakai RFC 3339. `POST /api/v1/families/{id}/checkins`, `POST /api/v1/families/{id}/sos`, dan `POST /api/v1/sos/{id}/resolve` memerlukan header `Idempotency-Key`. Koordinator keluarga dapat menyelesaikan SOS.

[Implementation plan](docs/implementation-plan.md) · [OpenAPI](docs/openapi.yaml)

## Sprint 3

Setelah migrasi dan seed, masuk sebagai operator dengan cakupan demo-a.
Gunakan cookie operator untuk GET /api/v1/operator/dashboard?district_id=demo-a.
Fixture awal memuat 3 pengguna unik, 2 keluarga, 1 SOS aktif dan 1 GPS basi.
Sesudah A1 mengirim check-in tanpa context_id, KPI menampilkan 1 aman dan 1 belum terkonfirmasi.

- Dashboard mengembalikan filter efektif, KPI seluruh seleksi, agregat kecamatan dan metadata hazard_sources.
- Map menerima filter yang sama, ditambah bbox (west,south,east,north) dan zoom. Bbox hanya memotong marker tampilan. Pada zoom di bawah 12, pakai visible_by_district dan poligon wilayah. Pada zoom 12 ke atas, overlay members adalah GeoJSON. Gunakan urutan koordinat [lng, lat].
- List keluarga memberikan next_cursor. Detail mencatat akses dan hanya mengembalikan anggota yang memenuhi scope, consent, sharing, dan filter. coverage_complete menandai apakah semua anggota keluarga terlihat.
- Web memuat basemap CARTO langsung dan menampilkan atribusi CARTO/OpenStreetMap. Kirim cookie pada request ke API. Gunakan regions, members, dan hazard_feeds sebagai overlay terpisah. Item gerakan tanah tanpa koordinat dapat ditampilkan sebagai ringkasan. Status WMS saat ini unavailable.
- Isi MAGMA_APP_ID dan MAGMA_SECRET_KEY pada worker untuk polling live, dengan interval 2 menit untuk gempa dan gerakan tanah serta 10 menit untuk gunung api. Feed live terakhir tetap tersedia selama gangguan upstream dan berubah menjadi stale saat melebihi TTL. Bila belum ada snapshot live, development dengan DEMO_MODE=true dapat memakai snapshot simulasi dari seed.

Buka http://localhost:8080/demo/command-center pada development dengan DEMO_MODE=true.
Biarkan OPERATOR_WEB_ORIGIN kosong untuk demo satu origin, atau samakan dengan origin URL demo.
Masukkan API key CARTO untuk browser di pengaturan peta bila tersedia. Key disimpan di memori halaman.
Overlay poligon, anggota, dan bahaya tetap bisa dilihat ketika tile dasar tidak dimuat.

## Sprint 4

Build dan jalankan ulang stack dengan konfigurasi lokal. Service migrate
menerapkan migrasi 000005 sebelum app dan worker dimulai.

    docker compose --env-file config/.env up --build -d

1. Buka Command Center sebagai operator. Terapkan filter, misalnya Kecamatan Demo A.
2. Di Broadcast SMS simulasi, pilih kategori, tulis pesan, lalu klik Preview penerima.
   Preview menampilkan pengguna, nomor unik tersamarkan, alasan pengecualian,
   dan estimasi segmen. Preview berlaku 5 menit, dengan batas 25 nomor unik.
3. Klik Konfirmasi simulasi. API menerima batch dalam antrean. Panel hasil
   melakukan polling hingga worker menyelesaikannya.
4. Pada seed yang masih segar, A1 dan A2 punya nomor fixture yang sama dan
   menghasilkan satu penerima. Jika GPS fixture sudah basi, kirim lokasi
   terbaru sebelum membuat preview. Konfirmasi mengembalikan 409 jika
   penerima berubah atau preview kedaluwarsa.

Kontrak API memakai POST /api/v1/operator/broadcasts/preview, POST
/api/v1/operator/broadcasts dengan Idempotency-Key dan preview_id, serta
GET /api/v1/operator/broadcasts/{id}. Pengulangan konfirmasi mengembalikan
batch yang sama untuk preview tersebut.

Worker menjalankan relay outbox setiap 5 detik. Default mock adalah success.
Atur BROADCAST_MOCK_OUTCOME di env worker ke failure, timeout, atau partial
(bergantian sukses/gagal, perlu sedikitnya dua nomor unik) untuk skenario lain.
Buat ulang worker setelah mengganti setting. Status timeout ditampilkan sebagai
unknown. Worker hanya melakukan simulasi lokal. Nomor disimpan di batch
sebagai HMAC dan nomor tersamarkan. HMAC diturunkan dari MOBILE_JWT_SECRET,
jadi gunakan secret yang sama pada app dan worker sepanjang rehearsal.

## Sprint 5

Jalankan rehearsal terisolasi dengan PowerShell 7.2+ dan Docker Engine aktif:

    pwsh -NoProfile -File tests/integration/rehearsal.ps1

Lihat [panduan rehearsal](docs/rehearsal.md) untuk skenario gangguan,
pengukuran refresh, metrik worker, dan langkah deployment demo.
