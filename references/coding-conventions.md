# Konvensi Penulisan Kode Go

Baca referensi ini saat menulis atau meninjau implementasi fitur. Contoh memakai nama RescueByte; sesuaikan module path dan domain untuk proyek lain. Pola yang disebut aktual merujuk kode yang ada. Anjuran untuk kode baru tidak berarti seluruh kode lama sudah menerapkannya.

## Penamaan dan bentuk kode

| Kebutuhan | Pola | Contoh |
| --- | --- | --- |
| File | snake_case, sebut layer bila implementasi | `product_repository.go`, `product_dto.go` |
| Package | lowercase sesuai folder | `repository`, `service`, `controller` |
| Interface kontrak | Nama fitur + peran | `ProductRepository`, `ProductService` |
| Struct implementasi privat | lowerCamelCase + peran | `productRepository`, `productService`, `productController` |
| Constructor | `New` + fitur + peran | `NewProductRepository` |
| Registrasi controller | `Init` + fitur + `Controller` | `InitProductController` |
| Receiver | Singkat, konsisten per layer | `r` repository, `s` service, `c` controller |
| Dependensi | Fitur + peran | `productRepo`, `storeRepo`, `productService` |
| Input dan output | Nama sesuai kegunaan | `req`, `query`, `res`, `product`, `products` |
| Database | Nama operasi yang konsisten | `builder`, `query`, `args`, `result`, `rowsAffected`, `pgErr` |
| Context | `ctx`; context transaksi `txCtx` | `GetProductByID(ctx, id)` |
| Identifier | Pertahankan initialism | `userID`, `storeID`, `avatarURL`, `HTTPServer` |
| JSON/query/kolom database | snake_case | `store_id`, `created_at`, `avatar_url` |

Pilih nama spesifik jika beberapa nilai sejenis berada dalam satu scope: `orderID` dan `userID`, bukan `id1` dan `id2`. Nama `id` cukup jika hanya ada satu identitas yang jelas. Loop pendek boleh memakai `v` atau `img` seperti kode product; untuk body panjang gunakan nama domain.

Metode kontrak menyebut operasi dan objek: `CreateProduct`, `GetProductByID`, `GetProductsByStoreID`, `UpdateProductStatus`. Jangan menambahkan suffix `Impl` atau awalan interface `I` ke pola ini.

Gunakan `context.Context` sebagai parameter pertama untuk operasi I/O dan `error` sebagai return terakhir. Return pointer untuk satu entity yang bisa tidak ditemukan, slice untuk daftar, dan total count jika dibutuhkan pagination. Gunakan `var product entity.Product` untuk zero value; gunakan struct literal ketika mengisi field awal.

Kelompokkan import: standard library, dependency pihak ketiga, lalu module internal, dipisahkan baris kosong. Alias `sq` untuk Squirrel. Saat wiring banyak fitur, gunakan alias seperti `productRepo`, `productSvc`, dan `productCtr`. Jalankan `gofmt` pada file Go yang diubah.

Gunakan guard clause agar jalur sukses mudah dibaca:

```go
if err := s.validator.Validate(req); err != nil {
    return nil, err
}
product, err := s.productRepo.GetProductByID(ctx, productID)
if err != nil {
    return nil, err
}
// Lanjutkan aturan bisnis setelah input dan dependensi valid.
```

Gunakan `:=` saat mendeklarasikan nilai baru dan `=` ketika memakai variabel yang sudah ada. Hindari scope shadowing yang membuat error hilang, terutama pada callback transaksi. Error sementara pada `if err := ...` tetap sesuai pola proyek bila langsung dikembalikan.

## Penulisan repository

### Constructor dan kontrak

`repository.go` hanya mendeklarasikan struct dependensi dan constructor. Method query berada pada `<feature>_repository.go`. Constructor menerima `database.DBGetter`, mengembalikan interface di `domain/contracts`, dan tidak melakukan I/O.

Compile-time assertion boleh ditambahkan seperti pada repository review:

```go
var _ contracts.ReviewRepository = (*reviewRepository)(nil)
```

### Siklus satu query

1. Bangun SQL dengan Squirrel.
2. Panggil `PlaceholderFormat(sq.Dollar).ToSql()`.
3. Periksa error build sebelum eksekusi.
4. Eksekusi melalui `r.dbGetter(ctx)` dengan context yang sama.
5. Tangani error database atau rows affected sesuai kontrak.
6. Kembalikan data/error; mapping respons HTTP dilakukan di luar repository.

Contoh lookup berdasarkan ID, diadaptasi dari repository product dengan penambahan konteks error seperti pola review:

```go
func (r *productRepository) GetProductByID(ctx context.Context, id uuid.UUID) (*entity.Product, error) {
    query, args, err := sq.
        Select(productSelectFields...).
        From("products").
        Where(sq.Eq{"id": id}).
        PlaceholderFormat(sq.Dollar).
        ToSql()
    if err != nil {
        return nil, err
    }

    var product entity.Product
    err = r.dbGetter(ctx).GetContext(ctx, &product, query, args...)
    if err != nil {
        if errors.Is(err, sql.ErrNoRows) {
            return nil, errx.ErrProductNotFound.
                WithDetails(map[string]any{"id": id}).
                WithLocation("productRepository.GetProductByID")
        }
        return nil, err
    }
    return &product, nil
}
```

Gunakan `GetContext` untuk satu baris atau scalar count, `SelectContext` untuk slice, dan `ExecContext` untuk operasi yang tidak mengembalikan baris. Pilih kolom eksplisit. Daftar kolom yang dipakai berulang dapat disimpan sebagai `<feature>SelectFields`; query join dapat memakai helper select seperti `reviewSelect()`. Alias kolom hasil join harus cocok dengan tag `db` pada struct tujuan.

Jika DTO input bernama `query`, beri nama SQL `listSQL`, `countSQL`, atau `sqlQuery` agar tidak bertabrakan. Jangan menimpa filter input dengan string SQL.

### Insert dan batch insert

Tuliskan `Columns(...)` dan `Values(...)` dengan urutan yang sama. Untuk daftar panjang, pecah baris berdasarkan kelompok field agar mudah dibandingkan. Entity yang dibuat service membawa ID dan timestamp sesuai kebutuhan use case; jangan menggandakan pembangkitan ID di repository.

Untuk batch insert, kembalikan `nil` pada slice kosong, bangun satu insert builder, lalu tambahkan `Values` di loop. Eksekusi sekali setelah loop seperti `CreateProductVariants`. Batas transaksi untuk beberapa query tetap ditentukan service.

### Update dan delete

Gunakan `Set` eksplisit dan `Where` yang membatasi target. Jangan menjalankan update/delete tanpa filter kecuali operasi massal memang menjadi kontrak use case. Perbarui `updated_at` jika entitas menyediakannya; beberapa repository saat ini mengaturnya dengan `time.Now()`.

```go
result, err := r.dbGetter(ctx).ExecContext(ctx, query, args...)
if err != nil {
    return err
}
rowsAffected, err := result.RowsAffected()
if err != nil {
    return err
}
return helpers.CheckRowsAffected(rowsAffected, errx.ErrUserNotFound.
    WithDetails(map[string]any{"id": user.ID}).
    WithLocation("userRepository.UpdateUser"))
```

`CheckRowsAffected` mengembalikan error yang diberikan jika jumlah baris nol. Pilih makna nol berdasarkan operasinya: resource hilang, kondisi stok tidak terpenuhi, atau operasi idempoten. Jangan menyamakan semua hasil nol dengan not-found.

Untuk perubahan stok/saldo yang memerlukan syarat, masukkan syarat ke SQL agar pemeriksaan dan perubahan berlangsung atomik. Hindari pola baca nilai, cek di Go, lalu update tanpa syarat yang dapat dilanggar request bersamaan. Cocokkan error rows affected dengan kondisi bisnis itu.

### Not-found dan constraint

Gunakan `errors.Is(err, sql.ErrNoRows)`, bukan membandingkan teks error. Tetapkan semantik lookup dengan jelas:

- Lookup resource yang harus ada: kembalikan error not-found.
- Lookup opsional: boleh `nil, nil`; `GetUserByEmail` dan `GetUserByProviderID` saat ini memakai pola ini. Pemanggil wajib memeriksa hasil nil.
- Daftar kosong: kembalikan slice kosong dan count nol, bukan error not-found. Inisialisasi `make([]entity.Review, 0)` seperti review untuk respons array kosong bila itu kontrak API.

Gunakan `errors.As` untuk mendeteksi `*pgconn.PgError`. Cocokkan kode **dan nama constraint** jika error perlu spesifik untuk relasi/field tertentu. Ambil nama constraint dari migrasi yang berlaku, bukan perkiraan nama tabel. `pgerror.HandlePgError` menerima daftar mapping dan mengembalikan nil jika tidak ada yang cocok; teruskan error asli dalam kasus tersebut.

Tambahkan `WithError(err)` saat membungkus kegagalan database agar penyebabnya tetap tersedia untuk logging. `WithLocation` memakai pola `"<struct>.<Method>"` untuk lokasi repository. Lokasi validasi field dapat memakai `"body.<field>"`; keduanya sudah ada di kode saat ini.

### Filter, sorting, pagination, dan join

Bangun filter hanya untuk parameter yang terisi. Untuk daftar berpaginasi, gunakan filter yang sama pada query data dan count; count tidak diberi limit/offset. Pada join yang menggandakan baris, periksa kebutuhan `COUNT(DISTINCT ...)` seperti daftar product.

Normalisasi pagination di service memakai helper bersama sebelum diteruskan ke repository. Terapkan `Limit`/`Offset` sesuai kontrak fitur; jangan menghitung ulang dengan aturan berbeda di setiap repository. Sorting untuk pagination sebaiknya memiliki tie-breaker stabil, seperti `created_at DESC, id DESC` pada review.

Nilai input masuk melalui parameter SQL (`sq.Eq`, placeholder, atau `sq.Expr` dengan args). Nama kolom, arah sort, dan fragmen `ORDER BY` dipilih dari opsi internal yang diizinkan; placeholder SQL tidak mengamankan nama kolom. Jangan meneruskan string sort mentah dari request ke `OrderBy` atau menyusun nilai input dengan `fmt.Sprintf`.

## Penulisan service dan controller

Service memulai dengan validasi, mengambil data yang diperlukan, lalu memeriksa aturan bisnis/kepemilikan sebelum mutasi. Inject hanya dependensi yang digunakan. Gunakan satu batas transaksi untuk perubahan yang harus konsisten dan teruskan `txCtx` ke semua repository di dalamnya.

Gunakan `dto.FormatTo...Response` atau mapper setempat untuk pemetaan yang berulang; jangan menyisipkan tag/format respons HTTP ke query repository. Jangan mengabaikan error UUID, client, atau commit transaksi.

Controller mengikuti urutan: ambil claims bila diperlukan, bind input, parse ID, panggil service, return response. Kegagalan bind/parse dikembalikan sebagai `ErrBadRequest.WithError(err)`. Handler meneruskan error service tanpa membuat envelope error sendiri. Cocokkan anotasi Swagger dengan status dan payload aktual.

## Logging

### API yang tersedia

Gunakan wrapper `pkg/log` berbasis zerolog dengan field terstruktur:

```go
log.Ctx(ctx).Info(log.Fields{
    "order_id": order.ID,
    "store_id": order.StoreID,
}, "[Order] Order created")
```

Contoh ini adalah anjuran untuk kode baru ketika peristiwa tersebut perlu dicatat; bukan kewajiban menambahkan log sukses di setiap metode. Wrapper juga menyediakan `log.Info`, `log.Warn`, dan `log.Error` tanpa context, yang saat ini dipakai bootstrap, middleware, dan client.

`log.Ctx(ctx)` menambahkan request ID jika tersedia di context. `RequestIDContext()` mengisinya untuk request HTTP. Informasi user baru ikut jika context diberi `log.WithUser`; `RequireAuth()` saat ini hanya menyimpan claims di Fiber locals, sehingga user ID tidak otomatis muncul pada context logger.

### Pemilihan level dan isi

- `Info`: lifecycle proses atau peristiwa bisnis penting yang berguna untuk penelusuran.
- `Warn`: kondisi abnormal yang masih dapat ditangani, misalnya input provider yang ditolak.
- `Error`: kegagalan operasi yang memerlukan investigasi.
- `Debug`/`Trace`: diagnostik rinci melalui `log.Ctx(ctx)` bila diperlukan.
- `Fatal`/`Panic`: kegagalan bootstrap yang tidak dapat dilanjutkan; jangan gunakan untuk kegagalan request normal.

Gunakan pesan ringkas dengan konteks komponen seperti `[Server]`, `[Payment]`, atau `[HTTP]`, sesuai pola log proyek. Letakkan nilai dinamis pada `log.Fields`, bukan gabungkan semuanya ke string pesan. Key memakai snake_case: `request_id`, `user_id`, `order_id`, `error`, `error_code`, `location`, `status_code`, `latency`.

Catat identifier dan hasil operasi yang relevan. Jangan mencatat password, token, authorization header, secret provider, atau seluruh body request. Pilih field yang dibutuhkan dari payload integrasi sebelum logging.

### Penempatan log

Error handler HTTP sudah mencatat error terstruktur, database, Fiber, dan error internal; middleware mencatat ringkasan request. Untuk kode baru, hindari mencatat error yang sama di controller, service, dan repository hanya untuk meneruskannya lagi. Tambahkan konteks dengan `WithError`/`WithDetails`/`WithLocation`; beri log tambahan bila ada informasi peristiwa yang tidak tersedia pada batas HTTP atau bila error ditangani tanpa diteruskan.

Repository biasanya mengembalikan error. Service mencatat peristiwa bisnis yang relevan. Adapter dapat mencatat kegagalan provider secara selektif. Bootstrap memakai logger tanpa request context. Di luar HTTP, tentukan batas pencatatan error pada pemanggil operasi tersebut.

## Penulisan job worker

Gunakan `Type<Feature><Action>` untuk konstanta task dan nilai `<feature>:<action>`. Nama metode producer mengikuti `Enqueue<Action>` dan handler `Handle<Action>`. Simpan DTO job dengan field `snake_case`. Gunakan deskripsi operasi yang sama pada producer, registrasi mux, dan handler agar mudah ditelusuri. Lihat [arsitektur worker](worker-architecture.md) untuk wiring scheduler dan kebijakan retry.

Handler mengembalikan `asynq.SkipRetry` yang dibungkus dengan konteks pada payload invalid. Job service menerima `ctx` dan DTO, sehingga dapat diuji secara langsung tanpa membuat task Asynq. Gunakan field log seperti `task_type`, `batch_id`, `queue` dan `retry_count` sesuai konteks. Saat worker menangani payload lokasi atau broadcast, catat identifier yang diperlukan dan hindari log payload utuh.

## Pemeriksaan sebelum menyelesaikan fitur

Periksa bahwa constructor dan kontrak cocok, input tidak masuk ke SQL sebagai fragmen mentah, semantik nil/not-found jelas, error tidak diabaikan, dan seluruh operasi atomik memakai `txCtx`. Periksa juga tag DB terhadap hasil select serta kontrak DTO terhadap respons handler. Jalankan `gofmt` dan pengujian perilaku yang relevan; regenerate Swagger bila kontrak HTTP berubah.
