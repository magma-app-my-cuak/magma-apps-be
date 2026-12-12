---
name: rescuebyte-architecture
description: Terapkan arsitektur backend Go berlapis ala RescueByte dan worker Asynq ala SIMABA. Gunakan saat merancang controller, service, repository, dependency injection, transaksi, queue handler, atau scheduled job.
---

# Pola Arsitektur Backend Go

Gunakan pola RescueByte sebagai acuan yang dapat diterapkan kembali pada backend Go lain. Ganti module path dan nama fitur sesuai proyek tujuan. Panduan ini menjelaskan cara menyusun aplikasi; teknologi dan aturan bisnis proyek tujuan tetap menentukan implementasinya.

Untuk detail cara menulis kode (penamaan variabel/import, pola query repository, mapping error, logging, serta urutan implementasi handler/service), baca [Konvensi Penulisan Kode](coding-conventions.md) saat mengimplementasikan atau meninjau fitur.

Untuk fitur background, gunakan pola SIMABA dengan entrypoint worker, queue, dan scheduler terpisah. Baca [Arsitektur Worker Go](worker-architecture.md) sebelum menambah producer, consumer, atau job berkala.

## 1. Bentuk arsitektur

Susun aplikasi berlapis dengan implementasi dikelompokkan per fitur. Kontrak bersama berada di `domain/contracts`, sedangkan perakitan dependensi dilakukan secara eksplisit di composition root.

```text
HTTP request
  -> middleware
  -> controller
  -> service
  -> repository / integration client
  -> database / external API
```

Controller bergantung pada kontrak service. Service bergantung pada kontrak repository dan interface utilitas yang diperlukan. Repository mengimplementasikan kontrak penyimpanan. Composition root mengimpor implementasi konkret dan menyambungkannya melalui constructor.

Pola ini memakai dependency inversion, tetapi implementasi RescueByte bukan Clean Architecture atau Hexagonal yang sepenuhnya ketat: service mengimpor abstraksi transaksi dari `internal/infra/database`, `domain/errx` menggunakan status Fiber, dan beberapa package `pkg` membaca konfigurasi infrastruktur. Jangan menganggap `domain` saat ini bebas dari seluruh dependensi luar.

## 2. Struktur direktori

```text
cmd/app/main.go                    # Bootstrap dan lifecycle proses
cmd/worker/main.go                 # Bootstrap consumer dan scheduler bila ada background job
config/                            # .env.example dan .env lokal
database/migrations/              # Pasangan migrasi SQL up/down
domain/
  contracts/<feature>_contracts.go # Interface service dan repository
  dto/<feature>_dto.go             # Request, query, response, mapping DTO
  entity/<feature>_entity.go       # Model persistensi dan hasil query
  enums/                           # Nilai domain bertipe
  errx/                            # Error aplikasi terstruktur
  helpers/pagination/              # Helper pagination bersama
internal/
  app/<feature>/
    controller/
      controller.go                # Struct dan registrasi route
      <feature>_controller.go       # HTTP handlers
    service/
      service.go                   # Struct dan constructor
      <feature>_service.go          # Use case dan aturan bisnis
    repository/
      repository.go                # Struct dan constructor
      <feature>_repository.go       # Query dan mapping error database
  infra/
    database/                      # Koneksi, interface DB, transaksi
    env/                           # Pembacaan konfigurasi
    redis/                         # Koneksi Redis bila diperlukan
    server/                        # Konfigurasi HTTP dan composition root
  middlewares/                     # Auth, roles, request ID, logger, CORS, recover
  queue/                           # Asynq producer, task handler, consumer dan scheduler adapter
  scheduler/                       # Daftar job periodik dan pengikatan job service
pkg/                               # Utilitas dan adapter integrasi
  helpers/http/response/           # Envelope respons
  helpers/http/error_handler/      # Pemetaan error ke HTTP
  helpers/pgerror/                  # Pemetaan error PostgreSQL
  validator/                       # Validasi dan custom rules
  jwt/, oauth/, uuid/, log/         # Utilitas pendukung
  midtrans/, supabase/              # Contoh client layanan eksternal
tests/unit/<feature>/             # Pengujian perilaku per fitur/utilitas
docs/                             # Dokumentasi API dan panduan proyek
```

Direktori `database`, `domain`, `tests`, dan `docs` berada di root proyek. Nama package Go mengikuti foldernya (`controller`, `service`, `repository`); gunakan alias import jika beberapa fitur memiliki nama package yang sama.

Buat hanya layer yang diperlukan. Di RescueByte, `auth` memakai repository user, `storage` memakai client Supabase tanpa repository database, `enum` tidak memiliki repository, dan service review tidak menerima transactor. Jangan membuat repository atau dependensi transaksi kosong hanya agar semua fitur terlihat seragam.

## 3. Tanggung jawab dan batas layer

| Layer | Tanggung jawab | Batas |
| --- | --- | --- |
| Controller | Bind body/query, parse parameter, ambil identitas dari claims, panggil service, kirim respons | Jangan menulis query atau mengelola transaksi |
| Service | Validasi input, aturan bisnis, pengecekan kepemilikan, koordinasi repository/client, mapping respons, transaksi | Jangan menerima `fiber.Ctx` atau membentuk respons HTTP langsung |
| Repository | Query, scan entity/proyeksi, mapping not-found dan constraint database | Jangan membaca claims atau menentukan otorisasi pengguna |
| Integration client | Protokol HTTP/SDK, autentikasi provider, serialisasi, error transport | Jangan mengatur alur bisnis aplikasi |
| Composition root | Membuat koneksi, adapter, repository, service, middleware, controller | Jangan memuat implementasi use case |

Gunakan `context.Context` pada operasi service/repository/client yang melakukan I/O. Controller meneruskan `ctx.Context()`; ID aktor diberikan sebagai argumen eksplisit. Kontrak mengikuti kebutuhan fitur, bukan generic CRUD yang dipaksakan.

Repository umumnya menerima entity dan mengembalikan entity/proyeksi. Implementasi saat ini juga memakai DTO query dan beberapa DTO hasil agregasi dalam kontrak repository; jangan mengklaim pemisahan DTO dan persistensi sepenuhnya ketat.

## 4. Pemisahan file dan dependency injection

Pisahkan deklarasi dependensi dari implementasi metode:

- `repository/repository.go`: struct privat dan `New<Feature>Repository(...) contracts.<Feature>Repository`.
- `service/service.go`: struct privat dan `New<Feature>Service(...) contracts.<Feature>Service`.
- `controller/controller.go`: struct privat dan `Init<Feature>Controller(router, service, middleware)` untuk memasang route.
- File `<feature>_<layer>.go`: metode implementasi. Handler HTTP juga menyimpan anotasi Swagger.

Contoh repository mengikuti bentuk yang dipakai proyek:

```go
// internal/app/product/repository/repository.go
package repository

type productRepository struct {
    dbGetter database.DBGetter
}

func NewProductRepository(dbGetter database.DBGetter) contracts.ProductRepository {
    return &productRepository{dbGetter: dbGetter}
}
```

Cuplikan menghilangkan import; gunakan module path proyek tujuan untuk `contracts` dan `database`.

Di `internal/infra/server/http_server.go`, susun wiring dalam urutan berikut:

1. Siapkan interface utilitas/client, `DBGetter`, dan `Transactor`.
2. Buat repository dengan `DBGetter`.
3. Buat service dengan repository/client dan utilitas yang dibutuhkan.
4. Buat middleware dengan dependensinya.
5. Buat route group dan panggil `Init<Feature>Controller`.

Service lintas fitur di RescueByte umumnya bekerja melalui kontrak repository fitur lain, bukan membuat repository sendiri. Constructor tidak membuka koneksi baru. Tidak ada framework DI; wiring manual membuat dependensi terlihat dan mudah diganti saat pengujian.

Sebagian utilitas saat ini tersedia sebagai instance package (`validator.Validator`, `jwt.JWT`, dan lainnya), tetapi diteruskan ke service melalui constructor. Pertahankan akses dependensi bisnis secara eksplisit.

## 5. Entity, DTO, enum, dan validasi

- **Entity** di `domain/entity`: bentuk penyimpanan dengan tag `db`, nullable field, serta proyeksi hasil join jika dibutuhkan. Jangan langsung menjadikan seluruh entity sebagai kontrak API.
- **DTO** di `domain/dto`: request, query, response, payload integrasi eksternal, dan fungsi mapping seperti `FormatToReviewResponse`. Gunakan tag `json`, `query`, dan `validate` sesuai kebutuhan.
- **Client di `pkg`** menangani integrasi. DTO payload Midtrans berada di `domain/dto`, sedangkan konfigurasi client dan struct implementasi tetap berada di package client. Aturan DTO tidak berarti semua struct harus dipindahkan ke domain.
- **Validasi** dilakukan service melalui interface validator; controller menangani kegagalan parsing/binding. Aturan lintas field dapat memakai `CustomValidate()` sesuai dukungan `pkg/validator`.
- **Pagination** memakai helper bersama untuk normalisasi limit/page/offset dan metadata. Ikuti DTO fitur yang sedang dikembangkan; respons daftar saat ini belum seluruhnya memakai envelope daftar yang sama.

Ada dua pola enum aktual; pilih berdasarkan representasi domain dan database:

1. Rich enum berbasis `int16`, misalnya role, gender, dan active status: tipe `Idx`, `Key`, metadata label lokal, map lookup, `Scan`, `Value`, dan `IsValidIdx`. Daftarkan melalui `RegisterEnum` jika perlu diekspos lewat enum API dan digunakan sebagai tag validasi. Validator otomatis menggunakan `IsValidIdx` untuk tipe yang mendukungnya.
2. Enum berbasis string, misalnya `OrderStatus`, `PaymentMethod`, dan `PaymentStatus`. Gunakan konstanta bertipe dan validasi yang sesuai; jangan memaksakan pola rich enum atau registrasi metadata pada semua enum.

## 6. Akses database dan transaksi

RescueByte menggunakan PostgreSQL melalui pgx + sqlx. Repository membangun query dengan Squirrel dan placeholder `sq.Dollar`; SQL langsung dapat digunakan bila diperlukan. Selalu parameterisasikan nilai input.

Repository menyimpan `database.DBGetter`, bukan membuka transaksi sendiri. `DBGetter(ctx)` mengembalikan interface `database.DB` yang dipenuhi oleh `*sqlx.DB` dan `*sqlx.Tx`:

- Context biasa menghasilkan koneksi DB.
- Context dari transaksi menghasilkan transaksi yang sama.

Service menentukan batas transaksi untuk operasi yang perlu atomik:

```go
err := s.transactor.WithinTransaction(ctx, func(txCtx context.Context) error {
    if err := s.orderRepo.CreateOrder(txCtx, order); err != nil {
        return err
    }
    return s.orderRepo.CreateOrderItems(txCtx, items)
})
```

Gunakan `txCtx` untuk **seluruh** operasi repository yang termasuk transaksi. Callback mengembalikan error untuk rollback, atau `nil` untuk commit. Implementasi juga rollback ketika panic lalu meneruskan panic. Pemanggilan bersarang memakai transaksi yang sudah ada, tanpa savepoint atau commit independen.

Transaksi database tidak mengembalikan efek samping API eksternal. Tentukan urutan pemanggilan client dan penanganan kegagalan secara eksplisit; jangan menjanjikan atomicity lintas database dan provider.

Terjemahkan `sql.ErrNoRows` menjadi error domain yang tepat. Untuk update/delete, periksa rows affected bila nol berarti resource tidak ditemukan. Gunakan pemetaan constraint PostgreSQL untuk pesan aplikasi yang relevan, seperti pola repository review dan `pkg/helpers/pgerror`.

## 7. Autentikasi dan otorisasi

Pasang autentikasi pada route/group yang membutuhkan pengguna. Dalam implementasi Fiber saat ini:

- `RequireAuth()` memvalidasi Bearer access token dan menyimpan nilai `jwt.Claims` di `ctx.Locals("claims")`.
- `RequireRoles(...)` memerlukan claims dari autentikasi sebelumnya.
- `OptionalAuth()` melanjutkan request meskipun token tidak tersedia atau tidak valid.

Middleware role tidak menggantikan pemeriksaan kepemilikan resource di service. Teruskan ID aktor, serta role bila diperlukan, lalu cek akses berdasarkan data resource. Jangan berasumsi endpoint merchant otomatis dilindungi role seller: RescueByte saat ini memakai `RequireRoles` pada perubahan role user, sementara sejumlah operasi merchant memakai autentikasi dan pengecekan kepemilikan di service.

Webhook provider dapat memiliki mekanisme autentikasi sendiri. Contohnya webhook Midtrans diverifikasi oleh service melalui signature, bukan JWT pengguna. Ikuti kebutuhan endpoint, jangan memasang autentikasi pengguna secara seragam pada seluruh route.

## 8. Respons dan error handling

Handler mengembalikan error service langsung ke error handler terpusat. Untuk sukses, gunakan `response.SendResponse(ctx, status, payload)` dengan status yang sesuai operasi:

```json
{"request_id":"...","payload":{}}
```

Definisikan error aplikasi bersama di `domain/errx` memakai `errx.NewError(statusCode, code, message)`. Deklarasi ini berupa variabel `*RequestError`, bukan konstanta Go. Tambahkan konteks dengan `WithError`, `WithDetails`, `WithLocation`, atau `WithMessage`; metode tersebut membuat salinan sehingga definisi bersama tidak perlu dimutasi.

Error handler di `pkg/helpers/http/error_handler` membedakan error validasi, `RequestError`, error PostgreSQL, error Fiber, dan error tak dikenal. Format aktual perlu dipertahankan saat mengembangkan API:

- `RequestError` dibungkus dalam `payload.error`.
- `validator.MultiError` menghasilkan HTTP 422 dengan `message`, `error`, dan `error_code` langsung di `payload`.
- Detail error internal untuk `RequestError` disertakan di luar mode production; jangan menambahkan serialisasi error mentah sendiri di controller.

## 9. Bootstrap dan infrastruktur

`cmd/app/main.go` menangani lifecycle: timezone UTC, bahasa enum, koneksi database/Redis, pemasangan middleware/route, server, dan graceful shutdown. `internal/infra/env` memuat konfigurasi dengan Viper. Migrasi dijalankan terpisah dari startup aplikasi.

Ikuti tata letak SIMABA untuk konfigurasi. Simpan template di `config/.env.example`, baca `config/.env` dengan Viper saat proses dijalankan dari root, dan prioritaskan environment variable proses. Untuk Compose gunakan `--env-file config/.env` untuk interpolasi dan `env_file` pada service yang membutuhkan konfigurasi. Abaikan env aktif dari Git dan build context.

Konfigurasi Fiber, JSON encoder/decoder, timeout, dan error handler berada di server. Urutan middleware aktual: request ID, recover, penyimpanan request ID ke context, logger, lalu CORS.

Tambahkan infrastruktur sesuai pemakaian nyata. Redis saat ini dibuat dan diteruskan ke `MountRoutes`, tetapi belum dipakai oleh repository/service bisnis. Jangan mengasumsikan cache, queue, atau session Redis sudah tersedia hanya karena koneksinya ada.

## 10. Alur menambah fitur atau memakai pola ini di proyek baru

1. Tentukan use case, input/output, aturan bisnis, dan kebutuhan penyimpanan/integrasi.
2. Buat entity, DTO, enum bila diperlukan, serta error domain.
3. Definisikan kontrak service dan repository sesuai operasi yang dibutuhkan.
4. Tambahkan pasangan migrasi `.up.sql`/`.down.sql` jika skema berubah. Periksa seluruh urutan migrasi; nama tabel awal bisa berbeda dari hasil akhirnya, seperti `comments` yang kemudian menjadi `reviews`.
5. Implementasikan repository dengan `DBGetter`, query terparameterisasi, dan pemetaan error.
6. Implementasikan service dengan validasi, otorisasi resource, mapping DTO, dan transaksi bila diperlukan.
7. Implementasikan handler dan registrasi route; pilih autentikasi/otorisasi sesuai use case.
8. Sambungkan implementasi di composition root. Sesuaikan bootstrap/config hanya jika ada dependensi baru.
   Untuk background job, sambungkan job service dan handler di `cmd/worker`; ikuti panduan worker untuk producer, retry, dan scheduler.
9. Uji perilaku yang relevan: validasi, aturan akses, kegagalan dependensi, atau konsistensi transaksi. Pengujian unit RescueByte berada di `tests/unit/<feature>` dan memakai interface untuk mock/fake.
10. Perbarui anotasi API dan dokumentasi yang terdampak. Jalankan formatter, pengujian, serta generator Swagger bila kontrak HTTP berubah.

Perintah yang tersedia di RescueByte: `task dev`, `task build`, `task swagger`, `task migrate:create -- nama_migrasi`, `task migrate:up`, `task migrate:down`, dan `task docker:up`. Pengujian Go memakai `go test ./...`; belum ada task khusus test. Di proyek baru, sesuaikan perintah dengan toolchain proyek tersebut.

Saat membutuhkan contoh implementasi, baca file fitur yang paling dekat dengan pekerjaan: `product` untuk operasi multi-entity, `order` untuk orkestrasi transaksi, `review` untuk kepemilikan dan mapping constraint, atau `storage` untuk integrasi tanpa repository. Jadikan kode aktif sebagai sumber kebenaran jika dokumentasi berbeda.


