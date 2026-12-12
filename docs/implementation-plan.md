# Implementation Plan Backend Find My CUAK

**Target lomba:** dua hari untuk satu alur end-to-end yang bisa diulang dari perangkat mobile sampai hasil SMS simulasi di CUAK Command Center. Backend Go melayani kedua aplikasi. Web FE mengonsumsi API CARTO langsung untuk basemap. Backend memasok overlay MAGMA, batas area demo, dan data keluarga yang boleh dilihat operator.

## 1. Lingkup yang dikunci

| Untuk demo dua hari | Setelah demo |
|---|---|
| Mobile mengirim GPS, mengirim check-in Saya Aman, dan menampilkan status keluarga. Sertakan satu skenario SOS aktif dengan GPS basi agar perbedaan status terlihat. | Lengkapi seluruh FR-A/F/L/S yang belum masuk demo, termasuk rotasi sesi mobile penuh, pengelolaan perangkat, hapus akun, undangan QR/deep link, perpindahan koordinator, mode darurat grup lengkap, Ping Keluarga dan timeline lengkap. |
| Grup, anggota, sesi operator, cakupan akses, persetujuan monitoring dan SMS dari fixture yang jelas. Gunakan akun Firebase uji jika setup tersedia pada hari pertama. | Provisioning operator, persetujuan untuk data nyata, sumber batas administrasi yang disetujui, kebijakan retensi, dan audit produksi. |
| Dashboard operator, filter area dan radius, peta, daftar dan detail keluarga, preview penerima, konfirmasi manual, batch dan hasil SMS simulasi. | httpSMS live terbatas bila dibutuhkan, histori berfilter, serta AI Gemini P2. |
| MAGMA melalui backend. Sinkronkan gunung api, gempa dan gerakan tanah. Sajikan data tersimpan, status sumber, dan fixture fallback yang berlabel. Pakai geohazard per titik pada sampel demo dan cek cakupan WMS. | Perluas VAR/VEN/VONA, rules notifikasi bahaya, FCM/APNs, replay SOS P1, CCTV/helicorder, lokasi penting dan titik kumpul, offline pack dan WebSocket. |

Demo ini adalah irisan kebutuhan kedua PRD. P0 seperti push FCM, inbox, deduplikasi per versi bahaya, dan rapor risiko penuh untuk semua lokasi tetap masuk backlog implementasi. Pada waktu demo, kesiapan fitur MAGMA yang memerlukan akses eksternal diukur terpisah dari keberhasilan skenario fixture. SMS simulasi berjalan di worker yang sama dengan alur batch dan terlihat sebagai simulasi pada UI, audit, serta metrik demo.

## 2. Arsitektur dan konvensi Go

Gunakan pola RescueByte untuk layer fitur dan pola worker SIMABA untuk pekerjaan background. Satu codebase modular monolith menghasilkan dua binary. `cmd/app/main.go` menjalankan API Fiber. `cmd/worker/main.go` menjalankan consumer Asynq, scheduler, dan metrik worker. Build serta deploy keduanya sebagai service `app` dan `worker` dengan `Dockerfile` dan `Dockerfile.worker` masing-masing. Worker memproses sinkronisasi MAGMA, relay outbox dan SMS simulasi, lookup geohazard, serta pembersihan data berkala.

```mermaid
flowchart LR
    Mobile[Mobile] --> API[API Go]
    Web[Web operator] --> API
    Web --> Carto[CARTO Basemap]
    API --> DB[(PostGIS)]
    Worker[Worker Go] --> DB
    Worker --> MAGMA[MAGMA API]
    API <--> Cache[(Redis cache)]
    Worker <--> Cache
    Worker <-->|Scheduler dan consumer Asynq| Queue[(Redis queue)]
```

| Lokasi | Isi dan keputusan |
|---|---|
| `config/`, `internal/infra/env/` | Ikuti SIMABA dengan `config/.env.example` dan `config/.env`. Viper membaca file saat Go dijalankan dari root, dengan environment variable proses sebagai override. Compose memakai `--env-file config/.env` untuk interpolasi dan memasok konfigurasi ke service yang membutuhkannya. Pisahkan `REDIS_DB` dan `QUEUE_DB`, serta konfigurasi concurrency, pool DB worker, dan jadwal. |
| `cmd/app/main.go`, `cmd/worker/main.go` | API memasang route dan producer sesuai fitur. Worker menyusun DB pool, Redis, job service, handler, scheduler dan shutdown. Jalankan lokal dengan `go run ./cmd/app` dan `go run ./cmd/worker`. |
| `internal/infra/server/http_server.go` | Fiber, composition root HTTP, wiring manual. Middleware request ID → recover → request ID context → logging → CORS bila FE berbeda origin → autentikasi pada route group. |
| `internal/infra/database/`, `database/migrations/` | PostgreSQL 16 + PostGIS, pgx melalui sqlx, `DBGetter` dan `Transactor`, pasangan migrasi `.up.sql` / `.down.sql` lewat golang-migrate. |
| `domain/contracts/`, `domain/dto/`, `domain/entity/`, `domain/enums/`, `domain/errx/` | Interface per fitur, DTO HTTP, proyeksi DB bertag `db`, enum string untuk status, dan error domain terpusat. |
| `internal/app/<feature>/` | `controller/controller.go`, `service/service.go`, `repository/repository.go` untuk dependensi dan constructor. Metode di `<feature>_<layer>.go`. Buat layer sesuai kebutuhan fitur. |
| `internal/infra/redis/`, `internal/infra/monitoring/` | Client Redis cache dan queue dengan DB logis berbeda. Pasang metrik worker di `:9091` pada jaringan internal Compose. |
| `internal/queue/` | `queue_client.go` untuk producer, `queue_types.go` untuk task type, `<feature>_queue.go` untuk handler, `queue_worker.go` untuk `Server` dan `ServeMux`, `scheduler_queue.go` untuk adapter scheduler. |
| `internal/scheduler/` dan `internal/app/<feature>/service/` | `scheduler.NewJobs` membangun daftar `[]queue.ScheduledJob` untuk cron dan consumer. Setiap job service menjadi pemilik aturan bisnis dan menerima dependensi lewat constructor. |
| `pkg/magma/`, `pkg/sms/`, `pkg/log/`, `pkg/validator/`, `pkg/helpers/` | Adapter protokol MAGMA, adapter `mock` dan kelak `httpsms`, zerolog, validator, envelope dan pemetaan error PostgreSQL. |
| `docs/openapi.yaml`, `tests/unit/<feature>/`, `deploy/` | Kontrak OpenAPI 3 yang dibekukan bersama FE, fixture uji, Compose dan konfigurasi Caddy. |

PRD backend menyebut chi/sqlc sebagai rekomendasi. Plan memilih Fiber + pgx/sqlx + Squirrel sesuai referensi yang diminta. `go.mod` dan Go lokal sudah menyatakan `1.27.4`. Pakai versi yang sama pada image dan CI setelah build awal membuktikan ketersediaannya di lingkungan deploy. OpenAPI 3 tetap jadi kontrak lintas klien. Pakai YAML sebagai sumber utama selama demo, lalu cocokkan anotasi handler bila generator Swagger ditambahkan.

**Pola tiap fitur.** Definisikan DTO, entity, error, dan `contracts.<Feature>Service` / `contracts.<Feature>Repository`. Constructor `New<Feature>Repository` dan `New<Feature>Service` mengembalikan interface, memakai struct privat seperti `locationRepository`, serta menerima hanya dependensi yang dipakai. `Init<Feature>Controller` memasang route. Controller melakukan bind dan parse, mengambil claims, meneruskan `ctx.Context()` serta ID aktor eksplisit, lalu mengirim `response.SendResponse`. Service memvalidasi input, mengotorisasi resource, dan menetapkan transaksi. Repository memakai `r.dbGetter(ctx)`, Squirrel `sq.Dollar`, kolom eksplisit dan query parameterized. SQL PostGIS/CTE dapat ditulis langsung. Seluruh query dalam transaksi memakai `txCtx`. Error not-found dan constraint dipetakan secara spesifik ke `errx`. Gunakan `snake_case` pada nama file, JSON dan kolom, serta initialism Go seperti `userID`. Log terstruktur tanpa lokasi presisi, nomor lengkap, token, atau query string login provider.

| Fitur | Pemilik aturan dan batas dependensi |
|---|---|
| `auth`, `family` | Sesi mobile/operator, keanggotaan, persetujuan, dan batas peran. Auth menyampaikan jenis aktor. Service lain memeriksa akses resource setiap kali. |
| `location`, `safety` | Location memiliki GPS dan urutan update. Safety memiliki check-in, SOS dan status keselamatan. Mobile dan web memakai fakta yang sama melalui kontrak proyeksi. |
| `hazard`, `geoanalysis` | Hazard memiliki snapshot, normalisasi dan feed. Geoanalysis memiliki lookup per titik, cache grid dan jarak. Keduanya berbicara ke `pkg/magma` lewat kontrak sempit. |
| `monitoring` | Read model untuk web. Menyatukan filter, cakupan akses, status dan proyeksi dashboard/peta. Repository proyeksi boleh melakukan join baca antardomain yang disepakati. Mutasi tetap lewat service pemilik. |
| `broadcast` | Memakai kontrak seleksi dari monitoring, memeriksa izin SMS, membuat preview, batch, audit dan penyelesaian status. Adapter gateway menangani protokol. |
| `notification`, `places`, `realtime` | Pekerjaan setelah vertical slice demo. Konsumsi event terstruktur dan kontrak fitur yang sama. |

### 2.1 Worker, antrean dan jadwal demo

Di SIMABA, `queue.NewQueueClient` menyediakan enqueue bertipe, `queue.NewQueueWorker` membuat Asynq Server dan ServeMux, dan `scheduler.NewJobs` menyediakan jadwal beserta callback yang didaftarkan pada consumer. Worker CUAK mengikuti pembagian ini. Producer dan job service didefinisikan sebagai interface sempit, misalnya `BroadcastQueue` dan `BroadcastJobService`. Handler hanya decode payload, validasi, dan delegasi. Untuk task periodik, `scheduler.NewJobs` memakai kontrak job service yang sudah di-wire di `cmd/worker`, sehingga setiap jadwal dan consumer berasal dari satu daftar.

| Task type | Trigger dan queue | Kebijakan awal demo |
|---|---|---|
| `scheduled:sync_earthquakes`, `scheduled:sync_ground_movements` | Asynq Scheduler tiap dua menit, queue `scheduled` | Timeout total 60 detik per feed dan `MaxRetry=0` untuk task berkala. Tick berikutnya meneruskan sync. Retry HTTP terbatas sesuai budget dan `Retry-After`, dengan cooldown per feed agar beberapa tick tidak mencoba ulang terlalu dini. |
| `scheduled:sync_volcanoes` | Tiap 10 menit, queue `scheduled` | Timeout 60 detik. Isi snapshot awal saat DB kosong dengan job yang sama. Gunakan lease per feed agar pekerjaan yang masih aktif tidak tumpang tindih. |
| `scheduled:publish_outbox` | Tiap lima detik, queue `scheduled` | Ambil batch event kecil dengan lease. Publikasikan ke queue tujuan dengan `TaskID` stabil. Jika enqueue gagal, baris tersedia lagi setelah lease atau backoff. |
| `broadcast:send_batch` | Relay outbox, queue `default` | Payload berisi `batch_id`. Timeout awal dua menit dan maksimal tiga retry untuk kegagalan sementara. Muat state dari DB dan klaim recipient secara atomik. |
| `geoanalysis:check_location` | Cache miss terpilih, queue `default` | Payload berisi referensi sampel yang diizinkan. Deduplikasi lookup per grid, timeout awal 20 detik, maksimal dua retry yang tunduk pada pembatas upstream. |
| `scheduled:cleanup_locations` | Tiap jam, queue `scheduled` | Hapus histori di luar retensi 48 jam secara bertahap. Pertahankan lokasi terakhir sesuai kebijakan fitur. |

Jalankan satu replica `worker` dengan scheduler aktif untuk demo. Mulai dari concurrency 4 dan bobot queue `scheduled: 3`, `default: 2`. Sisihkan `critical` untuk job keselamatan setelah FCM masuk scope. Tentukan ulang kapasitas dari metrik antrean dan pool DB. `Unique`/`TaskID` membantu deduplikasi enqueue. Lease dan transisi DB menjaga idempotensi pekerjaan saat task dikirim ulang. Atur persistence Redis queue, matikan eviction untuk deployment demo yang berbagi instance, dan beri TTL pada cache. Saat SIGTERM, hentikan scheduler sebelum drain consumer, lalu hentikan metrik dan tutup koneksi. Set awal shutdown worker 50 detik dan `stop_grace_period` Compose 60 detik. Ekspor backlog, umur job, retry, durasi task, dan jumlah archived di endpoint internal.

## 3. Kontrak HTTP awal

Semua route produk di bawah `/api/v1`. Path di tabel berikut relatif terhadap prefix tersebut. Gunakan JSON sukses `{"request_id":"…","payload":{…}}`, error aplikasi di `payload.error`, dan dokumentasikan bentuk 422 validator dari referensi. UTC RFC 3339 untuk timestamp, meter untuk radius/jarak dan `[lng, lat]` untuk GeoJSON. List menggunakan cursor stabil dengan tie-breaker ID. Request/balasan mock FE memakai envelope yang sama. Route `/healthz`, `/readyz`, dan `/metrics` bersifat operasional.

| Route | Akses | Kontrak minimum demo |
|---|---|---|
| `POST /auth/login` | Mobile | Tukar Firebase ID token dengan JWT mobile. Firebase uji bila siap. Fixture identity terisolasi untuk latihan atau demo terkendali. |
| `GET /families`, `GET /families/{id}/map` | Mobile, anggota | Grup seed, anggota yang terlihat sesuai aturan, ringkasan GPS dan status. |
| `POST /locations` | Mobile | Terima satu atau batch ping dengan `client_event_id`, `lat`, `lng`, `accuracy_m`, `battery_pct`, `recorded_at`. Balasan membedakan diterima/duplikat/ditolak dan menyatakan GPS terbaru. |
| `POST /families/{id}/checkins`, `POST /families/{id}/sos`, `POST /sos/{id}/resolve` | Mobile, sesuai keanggotaan dan peran | Lokasi dan identitas konteks opsional sesuai use case. Check-in membawa pesan opsional maks. 140 karakter. `Idempotency-Key` untuk mutasi darurat. |
| `POST /operator/auth/login`, `GET /operator/me`, `POST /operator/auth/logout` | Operator | Operator demo diprovisi dengan password hash, sesi dapat dicabut. Letakkan web dan API di same-origin reverse proxy bila memungkinkan. Gunakan cookie `HttpOnly`, `Secure`, `SameSite=Lax`, cek origin/CSRF pada mutasi, serta TTL sesi. |
| `GET /operator/regions` | Operator | Hierarki kabupaten/kota → kecamatan dalam cakupan, sumber batas dan `boundary_version`. Sertakan GeoJSON terotorisasi untuk poligon demo. |
| `GET /operator/dashboard` | Operator | KPI dan baris per kecamatan, `as_of`, `freshness_cutoff`, filter efektif, serta status sumber. Jumlah SOS + aman + belum terkonfirmasi harus sama dengan pengguna unik. |
| `GET /operator/map` | Operator | `bbox`, `zoom`, filter wilayah dan radius. Kembalikan agregat/cluster pada zoom rendah dan marker minimal pada zoom detail jika berizin. Pisahkan batas wilayah, marker pengguna dan overlay bahaya. |
| `GET /operator/families`, `GET /operator/families/{id}` | Operator | List berprioritas status dan cursor, detail yang telah disaring. Kembalikan indikator ketercakupan tanpa membocorkan identitas di luar izin. |
| `GET /hazards/volcanoes`, `/hazards/earthquakes`, `/hazards/ground-movements`, `/hazards/nearby`, `/risk` | Klien terautentikasi | Snapshot normalisasi dengan koordinat bila tersedia dan `source`, `fetched_at`, `stale`, `coverage`, `data_mode`. Lookup risiko bisa memberi `pending` pada cache miss sambil menjadwalkan job. |
| `GET /operator/hazard-layers` dan route tile resmi bila siap | Operator | Manifest layer, atribusi, mode, URL overlay, serta keadaan tersedia/stale/tidak tersedia. FE mengonsumsi API CARTO di browser untuk basemap secara langsung. |
| `POST /operator/broadcasts/preview` | Operator | Filter yang sama seperti monitoring, isi pesan dan kategori, jumlah kandidat unik, nomor valid unik termasking, alasan pengecualian, estimasi segmen, `preview_id`, `expires_at`, `mode=simulation`. |
| `POST /operator/broadcasts`, `GET /operator/broadcasts/{id}` | Operator | Konfirmasi eksplisit dengan `preview_id` dan `Idempotency-Key`. `202` untuk batch yang diterima internal. Polling status batch selama demo. |

Status kontrak minimum: `401` sesi tidak sah, `403` jenis aktor atau scope ditolak, `404` resource detail yang tidak boleh diketahui, `409` preview berubah/kedaluwarsa atau key sama dengan isi berbeda, `422` nilai invalid, `429` rate limit. FE membedakan daftar kosong, data stale, layanan gagal, dan data simulasi. Dokumentasikan contoh respons serta kredensial fixture melalui jalur tim yang sesuai.

## 4. Data, lokasi, dan akses operator

| Migrasi | Tabel atau kebutuhan utama |
|---|---|
| `000001_identity_family` | `users`, `families`, `family_members`, `operator_accounts`, `operator_sessions`, `operator_region_scopes`, `user_consents`. PK komposit keanggotaan, ID Firebase unik, serta persetujuan monitoring dan SMS terpisah. |
| `000002_spatial_location_safety` | `regions` (kode, induk, `geometry(MultiPolygon,4326)`, sumber/versi/mode), `locations`, `member_last_location`, `checkins`, `sos_events`. Simpan `recorded_at` dan `received_at` terpisah. GiST pada titik/poligon dan indeks waktu pada histori. |
| `000003_mobile_mutations` | Idempotensi check-in dan SOS berdasarkan pengguna, operasi, serta `Idempotency-Key`. Simpan hash input dan respons dalam transaksi yang sama dengan mutasi. |
| `000004_magma` | `volcanoes`, `earthquakes`, `ground_movements`, `hazard_sync_state`; ID sumber unik per jenis, JSONB asli, proyeksi terstruktur, waktu sumber dan waktu fetch, serta versi material. |
| `000005_broadcast` | `broadcast_previews`, `broadcast_batches`, `broadcast_recipients`, `outbox_events`, `audit_events`. Unique `(operator_id, idempotency_key)`, unique satu batch per preview, dan unique `(batch_id, phone_hash)` menggunakan HMAC atas E.164. |

**Lokasi.** Validasi koordinat, akurasi, ukuran batch, jam perangkat, toleransi future skew, dan sampel di luar jendela retensi. Deduplikasi melalui `(user_id, client_event_id)`. Update lokasi terakhir secara kondisional berdasarkan `recorded_at` dan tie-breaker stabil, sehingga upload saat offline tidak menimpa GPS lebih baru. Buat cleaner histori 48 jam. Terapkan jeda dan mode berbagi per grup saat membentuk proyeksi. Check-in/SOS dalam satu grup tidak mengungkapkan posisi ke grup lain atau operator tanpa izin yang berlaku. Untuk status keluarga mobile, tetapkan pemetaan eksplisit merah SOS, hijau check-in aktif, kuning paparan/ping tertunda, putih offline. Jika online tanpa sinyal keselamatan, kembalikan status `unconfirmed` dan `location_freshness` terpisah, lalu kunci warna netral bersama mobile di hari pertama.

**Status web.** Gunakan tiga kolom berbeda `safety_status`, `location_freshness`, `hazard_exposure`. SOS aktif tetap terlihat saat GPS basi untuk pengguna yang sudah berada dalam cakupan yang dapat dibuktikan. Check-in aman berlaku pada konteks yang sesuai, default 6 jam, dan dapat hidup berdampingan dengan paparan bahaya. GPS basi default setelah 30 menit berdasarkan `recorded_at`. Status keluarga aman hanya jika cakupan lengkap dan semua anggota relevan telah mengonfirmasi. Untuk pengguna tanpa GPS yang bisa dibuktikan di wilayah, jangan memasukkan mereka ke KPI wilayah atau target. Jumlah `location_unknown` hanya ditampilkan jika tersedia populasi administratif yang sah dan terotorisasi sebagai pembanding. Pada demo tanpa populasi itu, tampilkan `null` dengan keterangan cakupan dan gunakan label di fixture pengujian untuk memastikan kasus ini ditolak.

**Filter terpusat.** Satu `MonitoringFilter` berisi `city_id`, `district_id`, `center_lat`, `center_lng`, `radius_m`, `as_of` dan cutoff GPS. Validasi relasi induk wilayah. Gabungkan scope operator, persetujuan, izin detail, aturan berbagi, poligon wilayah memakai `ST_Covers`, lalu radius memakai `ST_DWithin` pada `geography` dengan unit meter. Tambahkan indeks GiST yang cocok untuk ekspresi geography bila query plan membutuhkannya. Tetapkan tie-breaker untuk titik di batas dua kecamatan dan pakai klasifikasi yang sama di semua jalur. KPI menghitung pengguna dan grup unik secara terpisah. Detail lintas wilayah hanya boleh menandai di luar filter bila masih dalam scope operator. Uji radius tambah filter sebagai irisan, dan peta berbasis `bbox` sebagai pembatas tampilan saja. Cegah cache lintas operator. Audit baca detail, preview dan send dengan ID aktor, scope, tindakan, waktu dan hasil.

**Batas wilayah demo.** Koleksi MAGMA `area/provinces`, `area/provinces/{id}/cities`, `area/cities/{id}/districts` berisi ID dan nama. Sampel tersebut tidak menyediakan poligon kecamatan. Karena belum ada dataset batas, seed satu wilayah demo dengan dua poligon sintetis ber-ID `demo-*`, lalu pakai garis yang sama untuk peta, query PostGIS, dan preview. Centring demo usulan di sekitar Semeru. Poligon berlabel **SIMULASI** dan disimpan terpisah dari data wilayah yang kelak resmi. Gunakan konfigurasi agar instalasi non-demo menolak seed dan cakupan sintetis.

**Pembagian tanggung jawab peta.** FE memanggil CARTO langsung untuk basemap dengan konfigurasi key yang sesuai dan atribusi CARTO/OpenStreetMap. FE menambahkan GeoJSON anggota dan batas serta layer MAGMA dari kontrak backend. API Go tidak mem-proxy tile CARTO atau meneruskan koordinat individu ke CARTO. Penentuan wilayah, radius, scope dan penerima ada di PostGIS. Jika basemap gagal, dashboard, tabel keluarga dan preview tetap dapat dipakai. Jika MAGMA saja yang gagal, basemap dan data keluarga tetap tampil dengan status overlay yang jelas.

## 5. Integrasi MAGMA berdasarkan koleksi Postman

| Endpoint sumber | Yang terverifikasi di koleksi | Implementasi |
|---|---|---|
| `POST /api/login/stakeholder?app_id=…&secret_key=…` | Bearer, `days_remaining`, `expired_at`; masa berlaku ikut langganan sampai awal hari UTC berikutnya. Satu login sukses per jam, 10 percobaan gagal per jam. | Redis menyimpan token dan expiry. Pakai singleflight dan koordinasi lintas proses agar reset/poller paralel tidak memicu login ganda. `401` evaluasi token dan paling banyak satu login ulang/replay bila cooldown mengizinkan. `403` perlakukan sebagai konfigurasi/kredensial. Hindari log URL mentah. |
| `GET /api/v2/volcano/list`, `/volcano/list/status-date` | `/list` berupa array langsung dengan `ga_code`, koordinat, status dan `since`. `/status-date` memakai bentuk ringkasan berbeda. | Key `ga_code`; simpan status dan tanggal yang tersedia. Deteksi perubahan material. Enrichment VAR `/volcano/var/{code}`, VEN dan VONA sesudah jalur marker stabil. Radius/sektor resmi hanya bila sumber memberi bentuk yang dapat dipakai atau setelah verifikasi. |
| `GET /api/v2/earthquake-tsunami/latest`, `/earthquake-tsunami/filter` | Latest `success` + satu `data`, ID UUID, koordinat, boolean tsunami, rekomendasi dan deskripsi HTML, zona sumber. Filter mempunyai bentuk daftar tersendiri. | Simpan ID dan `occurred_at` berdasarkan zona sumber. Simpan nilai tsunami yang tersedia dan flag kualitas untuk field hilang. Pertahankan HTML asli di DB, sajikan teks/butir terstruktur. Lakukan backfill terbatas saat cold start atau jeda polling agar dua kejadian di antara poll tidak hilang. |
| `GET /api/v2/ground-movement/latest`, `/ground-movement/filter` | Latest membungkus `data.laporan` dan `data.rekomendasi`; sampel latest tidak memberi titik langsung dan `peta` null. Sampel filter memuat lat/lng, wilayah dan pagination. | Upsert dengan `laporan.id`, perkaya dari daftar filter bila tersedia. Marker hanya saat koordinat sah. Jika hanya ada informasi wilayah, sajikan ringkasan wilayah. Tangani rekomendasi bentuk array. |
| `GET /api/public/geohazard/my-location?lat=&lng=` | No auth. Batas lat −11.5–6.5 dan lng 94.5–141.5. Lima key zona: `volcano`, `volcano_advisory`, `ground_movement`, `earthquake`, `tsunami`. Nilai null eksplisit berarti di luar zona terpetakan untuk key tersebut. | Sebuah lookup untuk lima kategori. Bedakan null eksplisit, field hilang, di luar coverage, dan timeout. Pertahankan disclaimer advisory MAGMA. Cache per grid 100–200 m sebagai pendekatan demo, singleflight dan TTL lebih pendek untuk advisory. Untuk titik kumpul/detail dekat batas, gunakan lookup koordinat asli sebelum membuat kesimpulan. |
| `GET /api/public/geohazard/map-layer/layers`, `/map-layer/wms` | Publik. Discovery mengembalikan workspace dan list layer kosong. Nama layer produksi lewat kanal resmi. WMS mencantumkan `1.1.1`, `srs`, `tiled=true`, dan bbox sejajar grid; balasan GetMap berupa image. | Verifikasi nama/izin layer dan satu tile nyata di M0. Jika tersedia, manifest berisi layer allowlist. Jika perlu proxy, gunakan host/provider tetap dan tile bounds tervalidasi, cache dan timeout. Bila belum tersedia, tampilkan marker/ringkasan resmi dan status WMS tidak tersedia. |
| `GET /api/v2/volcano/visual`, `/volcano/visual/{id}/detail`, `/volcano/helicorder`, `/volcano/helicorder/{scnl}/detail` | List paginated; visual menggunakan ID sensor, helicorder memakai SCNL. Koleksi memuat contoh detail. | P1. Batasi relevansi lokasi dan cek akses URL media. Gunakan URL dari provider terverifikasi, serta allowlist host bila kelak melakukan proxy. |

**Budget upstream.** Koleksi menyatakan `/api/v2` 60 request/menit dan 5.000/hari per `app_id`, reset 00.00 UTC. Lookup titik publik 60 request/detik per IP. Mulai dengan gempa dan gerakan tanah tiap dua menit serta daftar gunung tiap 10 menit, sekitar 1.584 request/hari sebelum status tambahan, backfill dan retry. Sisakan headroom, beri pembatas terpisah untuk v2/login/lookup publik, dan hormati `Retry-After` pada 429. Panggilan berulang berjalan di worker dengan timeout, backoff dan circuit breaker. `GET` aman dapat diulang dengan batas. Jangan retry login agresif. Konfirmasi kuota akun dan hak atribusi/publikasi sebelum demo live.

**Stale dan sumber.** PostgreSQL memegang snapshot terakhir yang tervalidasi. Redis mempercepat baca dan mengatur rate limit. `fetched_at` diperbarui setelah fetch dan validasi berhasil walau isi sama. Hash perubahan hanya memasukkan field material dan mengecualikan waktu fetch. Cold start dan backfill histori menyimpan data tanpa melepas banjir notifikasi. Jika refresh gagal, tampilkan snapshot terakhir dan keadaan feed. Tanpa snapshot, tampilkan `unavailable`. Fixture dan live punya `data_mode` serta identitas sumber terpisah. Mobile dan FE tidak memperoleh kredensial MAGMA. Siapkan fixture minimal berbasis contoh publik untuk array gunung, gempa, nested gerakan tanah, lookup dengan null dan 429. Jangan menyimpan token contoh dari Postman.

## 6. Broadcast simulasi dan konsistensi transaksi

1. **Preview.** Pakai filter dan scope yang sama dengan monitoring. Hanya GPS terkini masuk target default. Beri alasan untuk GPS basi, izin SMS tidak ada/dicabut, nomor kosong/tidak valid, dan duplikat. Normalisasi E.164, hitung pengguna dan nomor unik secara terpisah. Validasi pesan dan kategori. Tambah prefiks `[SIMULASI CUAK]` sebelum estimasi segmen GSM-7/UCS-2. Simpan `preview_id` dengan operator, hash filter, hash pesan, mode, daftar penerima versi snapshot dan expiry usulan lima menit.
2. **Konfirmasi.** Dalam satu transaksi, kunci preview, revalidasi sesi/scope/consent/target dan bandingkan set penerima. Untuk demo, perubahan set sekecil apa pun menghasilkan `409` dan membutuhkan preview baru. Untuk klik ganda, key dan isi yang sama mengembalikan batch yang sudah terbentuk. Gunakan constraint batch-per-preview untuk tab ganda dengan key berbeda. Simpan batch, penerima, audit dan outbox dalam commit yang sama.
3. **Job.** API berhenti setelah commit batch dan outbox. Scheduler memicu `scheduled:publish_outbox`. Relay mengambil event dengan lease, enqueue `broadcast:send_batch` memakai `TaskID` dari ID outbox, lalu mencatat publikasi. Jika relay mati setelah enqueue, cek konflik `TaskID` dan state batch saat memproses ulang event. Handler `BroadcastQueue.HandleSendBatch` meneruskan `batch_id` ke job service. Job service mengklaim recipient secara atomik dan mengecek ulang izin sebelum dispatch. Mode demo memakai adapter mock deterministik. Simpan state agar retry melanjutkan penerima yang belum selesai. Untuk job archived, tampilkan kegagalan operasional dan lakukan pemulihan dari state DB. Uji partial failure dan timeout yang menghasilkan `unknown`.
4. **Hasil.** Simpan `queued`, `accepted`, `sent`, `delivered`, `failed`, `unknown` per penerima. UI menerima hitungan status dan `mode=simulation` pada semua respons. Masking berlaku juga pada hasil. Saat SMS live kelak diaktifkan, respons HTTP gateway memetakan ke `accepted` saja. `sent` dan `delivered` memerlukan bukti provider atau webhook terverifikasi. `request_id` gateway dipakai untuk korelasi, dan kemampuan dedup provider harus dibuktikan sebelum retry timeout. Reconcile hasil ambigu sebelum kirim ulang. Webhook terverifikasi, idempotent dan tahan event out-of-order.

Untuk SOS, simpan kejadian dan status bersama outbox agar polling/riwayat tetap dapat dipakai bila Redis berhenti sementara. Setelah FCM masuk scope, pisahkan metrik waktu sampai accepted FCM dari waktu diterima perangkat uji. Target p95 perangkat <5 detik perlu pengukuran end-to-end. Gunakan jalur prioritas terpisah dari sinkronisasi MAGMA dan batch SMS.

## 7. Sprint demo dua hari

| Sprint dan waktu | Paket kerja | Selesai jika |
|---|---|---|
| **1. Fondasi — hari 1 pagi** | Bootstrap dua entrypoint Go, `Dockerfile` dan `Dockerfile.worker`, Redis queue dan scheduler Asynq, Compose app+worker+PostGIS+Redis, migrasi 1–2, seed, dan OpenAPI operasional. | API lulus health/readiness; satu task probe berjalan dari scheduler ke consumer dan tercatat di metrik; migrasi dan seed bisa dijalankan ulang secara aman. |
| **2. Identitas dan data mobile — hari 1 siang** | Sesi operator, Firebase/identitas demo, lokasi batch dan check-in/SOS. Tetapkan akses per grup/wilayah dan kontrak klien. | GPS lama tidak menimpa data baru, check-in muncul di DB, dan akses di luar scope ditolak. |
| **3. Monitoring dan MAGMA — hari 1 sore** | Dashboard, peta, detail keluarga, filter PostGIS, integrasi FE langsung ke CARTO, adapter/poller MAGMA dan marker. Gunakan fixture ketika akses live belum siap. | Check-in mobile tampil setelah refresh, peta dan KPI konsisten, sumber/stale/simulasi dibedakan. |
| **4. Broadcast simulasi — hari 2 pagi** | Preview, konfirmasi, transaksi batch/outbox, scheduler relay, handler broadcast dan adapter mock. | `202` menghasilkan batch `queued`, worker memperbarui hasil, klik ganda idempoten, dan preview berubah menghasilkan `409`. |
| **5. Integrasi dan rehearsal — hari 2 siang–sore** | Uji kontrak, kegagalan provider, isolasi scope, recovery worker, pengukuran refresh, dan deploy rehearsal. | Skenario bisa diulang dari seed, worker pulih setelah restart, dan dashboard serta SMS simulasi berfungsi saat MAGMA putus. |

### Sprint 1 di workspace

- `cmd/app` menyediakan `/healthz`, `/readyz`, dan `/metrics`. Readiness API memeriksa PostgreSQL. Worker memiliki pool koneksi dan endpoint metrik sendiri.
- `cmd/worker` mendaftarkan `scheduled:check_dependencies` lewat scheduler Asynq. Job menguji DB dan cache, dan hasil eksekusinya muncul pada `cuak_worker_job_runs_total`.
- `cmd/migrate` menjalankan `up`, `down-one`, dan `seed-demo`. Seed memerlukan `DEMO_MODE=true` dan memakai ID stabil, wilayah sintetis serta data keluarga fiktif. Provisioning kredensial operator masuk Sprint 2.
- `compose.yaml` menjalankan migrasi sebelum API dan worker. Kontrak operasional tersedia di `docs/openapi.yaml`. Lihat `README.md` untuk menjalankan stack, seed dan pengujian.

Verifikasi yang sudah lulus mencakup build Go, `go vet`, health/readiness, alur Asynq scheduler → Redis pengujian → consumer, serta validasi konfigurasi Compose. Eksekusi migrasi dan seed masih perlu diverifikasi pada PostgreSQL/PostGIS karena Docker Engine lokal belum dapat dijangkau.

**Jalur kritis**: seed + identitas → GPS/check-in → read model wilayah → preview → batch/outbox → hasil simulasi. Modul MAGMA dan integrasi CARTO dapat divalidasi independen, tetapi peta dan status sumber tetap diperiksa sebelum rehearsal. Utamakan satu alur lengkap jika waktu mulai ketat. Sesudah demo, selesaikan P0 mobile yang tersisa, harden izin/operator dan integrasi resmi, lanjutkan P1 realtime/preparedness, lalu P2 AI berbasis agregat dengan review operator.

### Skenario yang dipakai saat rehearsal

1. Seed satu operator dengan cakupan Kecamatan Demo A, dua grup, dan lima pengguna. A1 ber-GPS terkini dalam Demo A dan anggota dua grup. A2 ber-GPS terkini di Demo A, berbagi nomor fixture dengan A1. A3 punya SOS aktif dan GPS basi di Demo A. A4 tanpa GPS. B1 berada di Demo B dan bergabung dengan salah satu grup yang sama.
2. A1 mengirim GPS baru dan check-in dari mobile. Operator memuat ulang dashboard Demo A. Ekspektasi awal `3 pengguna unik`, `2 grup unik`, `1 aman`, `1 SOS`, `1 belum terkonfirmasi`, dan `1 GPS basi`. A4 dan B1 tidak masuk hitungan. Detail tidak mengungkap B1 ke operator Demo A. Lokasi A1 dapat tetap memiliki badge paparan.
3. Operator memilih Demo A, membuka preview pesan simulasi, meninjau `2 pengguna dengan GPS terkini`, `1 nomor unik`, `1 GPS basi`, lalu mengonfirmasi. Klik kedua mengembalikan batch yang sama. Hasil akhir menampilkan satu recipient simulasi. Ulangi dari seed dengan mock gagal dan pastikan UI menampilkan kegagalan secara eksplisit.
4. Putuskan koneksi upstream MAGMA setelah snapshot tersedia. Tunjukkan metadata data terakhir dan status stale, sementara tabel keluarga dan batch simulasi masih berfungsi. Gunakan waktu fixture atau TTL demo yang pendek agar transisi bisa dipertunjukkan tanpa menunggu TTL reguler.

## 8. Verifikasi dan kriteria siap demo

| Skenario | Bukti kelulusan |
|---|---|
| Tiga dimensi status | Fixture pengguna aman-terpapar, SOS-GPS basi, dan belum konfirmasi menghasilkan kombinasi yang benar. Status eksklusif berjumlah sama dengan anggota unik. |
| GPS dan geografi | Batch lama, titik di batas poligon, perubahan kecamatan, pengguna multi-grup dan radius gabungan menghasilkan pemilihan yang sama pada KPI, peta, keluarga, dan preview. |
| Akses dan persetujuan | Operator area A gagal melihat anggota area B. Akun mobile gagal masuk route operator. Pencabutan izin setelah preview mencegah pengiriman. |
| MAGMA | Adapter diuji dengan `httptest` untuk login, 401, 403, 429, bentuk JSON, waktu lokal, null vs field hilang, partial feed, dan stale fallback. Pisahkan hasil smoke test nyata dari fixture. |
| Cartography | FE menampilkan basemap CARTO dan atribusi. Overlay MAGMA dan poligon simulasi dibedakan. Jika salah satu provider gagal, state dan fungsi lain tetap benar. |
| Broadcast | Double click, concurrent submit, provider mock timeout dan restart worker tidak menggandakan batch/penerima. Hasil partial dan simulasi mudah dikenali. |
| Worker | Satu jadwal terdaftar untuk tiap task periodik. Redis putus setelah commit tidak menghilangkan outbox. Restart setelah enqueue sebelum penandaan publikasi tidak menggandakan efek bisnis. Shutdown menghentikan scheduler, dan job yang tertunda dapat diproses setelah restart. |
| Operasional | `go test ./...`, `go vet ./...`, Compose dari DB kosong, migrasi up/down pada DB uji, log tanpa PII, health/readiness, dan VPS dapat menjalankan API/worker terpisah. |

Dashboard awal ≤3 detik dan endpoint baca cache p95 <300 ms adalah target ukur, bukan hasil saat ini. Catat durasi refresh mobile → web pada polling usulan 30 detik, `magma_last_success_at` per feed, jumlah kegagalan provider, umur outbox dan hitungan status batch per mode. Setelah demo, jalankan uji beban PRD dengan 1.000 pengguna dan interval GPS dua menit. Jadwalkan migrasi sebelum startup, siapkan seed idempoten, healthcheck container, TLS Caddy, graceful shutdown, dan backup DB terpisah untuk deploy.

## 9. Keputusan dan ketergantungan yang masih perlu diverifikasi

| Item | Default plan | Dampak bila berbeda |
|---|---|---|
| Akses MAGMA stakeholder dan WMS | Uji satu login dan reuse token bila kredensial tersedia. Gunakan fixture saat endpoint tidak bisa diuji. WMS hanya bila layer resmi bisa diakses. | Menentukan berapa overlay yang bisa ditampilkan live. |
| Mobile auth dan API yang sudah siap | Firebase Google uji pada jalur normal. Siapkan identitas fixture berbatas untuk demo jika perlu, dengan namespace dan flag demo. | Jika integrasi mobile lambat, gunakan klien uji untuk rehearsal dan verifikasi mobile lagi sebelum demo. |
| Validitas status aman lintas grup | Konfirmasi konteks kejadian di safety read model, dengan default 6 jam untuk check-in biasa. | Mengubah agregasi keluarga dan monitoring per kejadian. |
| Dataset wilayah resmi | Gunakan dua poligon sintetis untuk demo. Ganti melalui import berversi ketika sumber disetujui. | Demo filter tetap dapat diuji. Pemakaian data nyata membutuhkan batas yang disahkan. |
| CARTO | Browser FE mengakses CARTO langsung. Pilihan style dan key milik tim FE. | Hanya memengaruhi basemap. Sumber data bahaya dan aturan seleksi tetap berada di backend. |
| SMS live | SMS simulasi merupakan target yang telah dipilih. | Pengujian gateway, Android pengirim, SIM dan webhook menjadi pekerjaan lanjutan. |

### Acuan

- PRD Backend Find My CUAK v0.1, PRD FE CUAK Command Center v1.1, dan MAGMA OPEN API v2 Public Postman Collection, lampiran proyek.
- [Pola arsitektur Go](../references/SKILL.md) dan [konvensi Go](../references/coding-conventions.md).
- [Arsitektur worker](../references/worker-architecture.md), berdasarkan `cmd/app/main.go`, `cmd/worker/main.go`, `internal/queue/`, `internal/scheduler/`, dan `Dockerfile.worker` dari `simaba-2026-be`.
- [CARTO Basemaps](https://docs.carto.com/faqs/carto-basemaps).
- [httpSMS API](https://docs.httpsms.com/) dan [dokumentasi webhook](https://docs.httpsms.com/webhooks/introduction).
