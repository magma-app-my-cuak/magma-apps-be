# CI/CD Find My CUAK

Workflow GitHub Actions menjalankan `go test -v -cover ./...` pada pull
request ke `main` dan saat push ke `main`. Push yang lulus membangun dua image
untuk Linux amd64.

| Image | Isi |
| --- | --- |
| `ghcr.io/<owner>/<repo>-app` | API dan binary migrasi |
| `ghcr.io/<owner>/<repo>-worker` | Worker dan scheduler |

Kedua image mendapat tag `latest` dan SHA commit. VPS menarik digest yang
dihasilkan build, sehingga app, migrator, dan worker berasal dari commit yang
sama. Publish dan deploy melewati commit yang sudah tertinggal dari `main`.

## Siapkan VPS

1. Gunakan user SSH yang bisa menjalankan `docker info` dan `docker compose
   version`. Deployment memakai Compose dengan dukungan `!reset` dan `--wait`.
2. Pastikan folder repo di VPS memiliki `config/.env` yang sudah diisi untuk
   lingkungan target. Path bawaan adalah `$HOME/magma-apps-be`. Isi repository
   variable `DEPLOY_PATH` dengan path absolut jika memakai lokasi lain.
3. Gunakan nama proyek Compose yang sama dengan stack yang sudah berjalan di
   VPS agar database dan Redis memakai volume yang sama. Jika sebelumnya stack
   dijalankan dengan `-p` atau `COMPOSE_PROJECT_NAME` khusus, simpan nama itu
   sebagai `COMPOSE_PROJECT_NAME` di `config/.env`.

Workflow mengirim konfigurasi Compose dari revisi yang diterbitkan lewat SSH.
VPS menulis konfigurasi release di direktori sementara `config/deploy-release.*`
di dalam folder proyek. Pastikan user SSH dapat menulis di folder `config/`.
Deploy memakai `config/.env` milik VPS untuk pull image, menunggu PostGIS dan
Redis, menjalankan migrasi, lalu update app dan worker dengan health check.
Provisioning operator dan seed mengikuti panduan demo jika database masih baru.

## Ambil key dan isi GitHub Secrets

Tambahkan secret di **Settings → Secrets and variables → Actions → New
repository secret**.

| Nama | Isi dan asalnya |
| --- | --- |
| `SSH_HOST` | IP publik atau hostname VPS dari panel provider. |
| `SSH_USER` | Username yang dipakai saat SSH ke Ubuntu dan punya akses Docker. |
| `SSH_PORT` | Port dari konfigurasi SSH di VPS. Kosong berarti workflow memakai 22. |
| `SSH_KEY` | Isi lengkap file private key deployment yang kamu buat di laptop. |
| `SSH_PASSPHRASE` | Passphrase private key jika kamu memasangnya. |
| `SSH_FINGERPRINT` | Fingerprint SHA256 **host key VPS**, diambil dari sesi SSH atau konsol VPS yang sudah kamu percayai. |

Buat pasangan key khusus CI/CD di laptop. Jika memakai PowerShell:

```powershell
New-Item -ItemType Directory -Force "$HOME/.ssh" | Out-Null
ssh-keygen -t ed25519 -C "cuak-github-actions" -f "$HOME/.ssh/cuak-deploy"
```

Salin satu baris dari `cuak-deploy.pub` ke
`~/.ssh/authorized_keys` milik `SSH_USER` di VPS. Buat folder jika diperlukan:

```bash
mkdir -p ~/.ssh
chmod 700 ~/.ssh
nano ~/.ssh/authorized_keys
chmod 600 ~/.ssh/authorized_keys
```

File `cuak-deploy` tanpa ekstensi `.pub` adalah isi `SSH_KEY`. Uji pasangan
key dari laptop:

```powershell
ssh -i "$HOME/.ssh/cuak-deploy" -p 22 ubuntu@IP_VPS
```

Ambil fingerprint host key yang dipilih client deploy dari konsol VPS atau
sesi SSH tepercaya. Driver SSH pada workflow memprioritaskan ECDSA sebelum
Ed25519 jika server menawarkan keduanya. Untuk VPS Ubuntu dengan host key
ECDSA aktif, simpan bagian `SHA256:...` dari perintah ini:

```bash
ssh-keygen -lf /etc/ssh/ssh_host_ecdsa_key.pub -E sha256
```

Kalau VPS hanya menawarkan Ed25519, gunakan
`/etc/ssh/ssh_host_ed25519_key.pub`. Pastikan host key itu milik server SSH
yang melayani kombinasi `SSH_HOST` dan `SSH_PORT`.

`GITHUB_TOKEN` dibuat otomatis oleh GitHub Actions. Workflow memakainya dengan
izin `packages: write` saat publish dan `packages: read` saat VPS menarik image.
Jika nama package GHCR sudah ada, pastikan repo workflow diberi akses ke package
tersebut di pengaturan GitHub Packages.

Sesudah secret siap, push workflow ke `main` dan lihat job di tab **Actions**.
Setelah job deploy sukses, cek endpoint `/readyz` dan `/docs` pada URL yang
dipakai pengguna.
