# Arsitektur Worker Go

Gunakan `simaba-2026-be` sebagai referensi worker Asynq. Pertahankan pola RescueByte untuk fitur HTTP, repository, DTO, dan transaksi. Terapkan konfigurasi berdasarkan kebutuhan proyek dan beban yang diukur.

## Struktur dan alur aktual SIMABA

| File rujukan | Tanggung jawab |
|---|---|
| `cmd/app/main.go`, `internal/infra/server/http_server.go` | Bootstrap HTTP dan producer `NewQueueClient(redisClients.Queue)`, diteruskan lewat wiring ke service yang perlu enqueue. |
| `cmd/worker/main.go` | Bootstrap koneksi DB worker, Redis cache dan Redis queue. Susun repository, job service, handler, scheduler, dan lifecycle proses. Sediakan metrik worker pada port internal 9091. |
| `domain/contracts/<feature>_contracts.go` | Definisikan interface producer dan job service per fitur, seperti `MaintenanceQueue` dan `MaintenanceJobService`. |
| `internal/queue/queue_types.go`, `queue_client.go` | Task type `<fitur>:<aksi>` dan metode enqueue bertipe. Serialisasi DTO dan atur antrean, timeout, retry, serta retensi per job. |
| `internal/queue/<feature>_queue.go` | Decode payload, petakan error permanen misalnya payload rusak ke `asynq.SkipRetry`, lalu panggil job service. |
| `internal/queue/queue_worker.go` | Buat Asynq Server dan ServeMux, daftarkan task handler, atur bobot antrean/concurrency, dan pasang middleware metrik. |
| `internal/scheduler/scheduler.go`, `internal/queue/scheduler_queue.go` | `scheduler.NewJobs` menghasilkan daftar deklaratif `[]queue.ScheduledJob`. Worker mendaftarkan handler ke mux. Asynq Scheduler mendaftarkan jadwal dari daftar yang sama dan memasukkan task ke queue `scheduled`. |
| `Dockerfile`, `Dockerfile.worker`, file Compose, `Taskfile.yml` | Build `./cmd/app` dan `./cmd/worker` terpisah. Jalankan keduanya sebagai service Compose dan sediakan perintah worker untuk pengembangan. |

## Menerapkan pola pada fitur baru

1. Definisikan DTO job di `domain/dto` dan kontrak producer/job service di `domain/contracts`. Kirim ID dan metadata minimum untuk mengambil record yang diperlukan di database. Gunakan `context.Context` sebagai parameter pertama.
2. Taruh aturan bisnis pada `internal/app/<feature>/service/<feature>_job_service.go`. Gunakan repository dan `txCtx` untuk operasi atomik. Panggilan provider berada di luar transaksi DB, dengan state dan pemulihan kegagalan yang eksplisit.
3. Tambahkan task type di `queue_types.go`, metode `Enqueue<Operation>` pada producer, handler `Handle<Operation>` pada `<feature>_queue.go`, dan registrasi di `queue_worker.go`. Handler memvalidasi payload, memanggil satu use case, dan meneruskan error transient untuk retry. Log task type dan identifier tanpa payload mentah, nomor, GPS, atau kredensial.
4. Untuk job periodik, definisikan `Type`, `Spec`, `Timeout`, `MaxRetry`, `Retention`, dan `Handler` pada daftar scheduler. Daftarkan consumer dan scheduler dari daftar yang sama. Tetapkan satu scheduler aktif untuk deployment awal. `Unique` membantu menekan task berulang dalam jendela tertentu. Pakai kunci eksekusi/lease atau operasi idempoten bila dua tick tidak boleh bekerja bersamaan.
5. Untuk pekerjaan yang harus mengikuti commit DB, simpan perubahan domain dan outbox dalam satu transaksi. Relay mengklaim outbox dengan lease, enqueue memakai `TaskID` stabil, dan menandai publikasi sesudah enqueue berhasil. Jika relay terhenti setelah publish, penanganan konflik `TaskID` dan cek state domain memungkinkan replay. Efek bisnis tetap idempoten karena Asynq dapat mengantar task ulang. Bedakan hasil ambigu dari kegagalan definitif saat job memanggil provider eksternal.
6. Pisahkan Redis queue dari cache secara logis, dan gunakan pengaturan persistence/eviction yang sesuai untuk queue. Jalankan worker dengan pool DB dan concurrency sendiri. Atur timeout job dan shutdown berdasarkan kapasitas deployment. Saat menerima SIGTERM, hentikan scheduler, hentikan pengambilan job dan beri kesempatan job aktif selesai, lalu tutup endpoint metrik dan koneksi. Buat `stop_grace_period` lebih panjang dari batas shutdown worker.
7. Uji registrasi consumer/scheduler, payload invalid, retry transient, replay/outbox, shutdown dan kegagalan provider. Pantau durasi, retry, umur job tertua dan antrean archived. Jika pembacaan statistik gagal, sajikan status kolektor gagal agar antrean tidak tampak kosong.
