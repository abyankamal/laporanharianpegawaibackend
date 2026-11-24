# API Guide — Laporan Harian Pegawai

Panduan resmi penggunaan REST API **Laporan Harian Pegawai** berdasarkan konfigurasi routing aktif di [`cmd/api/routes.go`](../cmd/api/routes.go).

---

## 1. Informasi Umum & Konvensi

### Base URL
Semua endpoint berada di bawah prefix `/api`, yang dibagi menjadi 3 grup:
- **Mobile**: `/api/mobile/...`
- **Web / Admin**: `/api/web/...`
- **Top-level RESTful Aliases**: `/api/...` (untuk beberapa resource umum seperti `/profile/password`, `/notifications`, dan `/izin`)

Contoh lokal: `http://localhost:5000/api`

### Autentikasi
Endpoint terproteksi menggunakan **JWT Bearer Token** pada header HTTP:
```http
Authorization: Bearer <access_token>
```

### Standar Format Response
Mengacu pada [`internal/handler/response.go`](../internal/handler/response.go):

**Sukses:**
```json
{
  "success": true,
  "status": "success",
  "message": "Pesan deskriptif",
  "data": {}
}
```

**Sukses dengan Pagination:**
```json
{
  "success": true,
  "status": "success",
  "message": "Data berhasil diambil",
  "data": [],
  "pagination": {
    "page": 1,
    "limit": 10,
    "total_items": 50,
    "total_pages": 5
  }
}
```

**Error:**
```json
{
  "success": false,
  "status": "error",
  "message": "Deskripsi error",
  "details": {}
}
```

### Rate Limiting & Idempotency
- **Login & Refresh Token** dilindungi oleh rate limiter (`LoginLimiter`, `RefreshTokenLimiter`).
- **Idempotency**: Endpoint `POST /api/mobile/reports` dan `POST /api/mobile/izin` menggunakan middleware `IdempotencyGuard`. Disarankan mengirim header unik `Idempotency-Key` (mis. UUID) untuk mencegah duplikasi data akibat *retry* jaringan.

### Role & Hak Akses
Role yang dikenali oleh middleware otorisasi:
- `staf` — Pegawai pelaksana.
- `kasi` — Kepala Seksi (atasan langsung staf seksi terkait).
- `sekertaris` / `sekretaris` — Sekretaris Kelurahan (mengelola user/staf, evaluasi, rekap, absensi, izin).
- `lurah` — Lurah (akses penuh manajemen tugas, user, persetujuan izin, rekap, evaluasi).
- `admin` — Administrator sistem (`/api/web/admin/...`).

---

## 2. Authentication

| Method | Endpoint | Akses | Keterangan |
|---|---|---|---|
| `POST` | `/api/mobile/login` | Public | Login aplikasi mobile |
| `POST` | `/api/mobile/refresh` | Public | Refresh access token mobile |
| `POST` | `/api/web/login` | Public | Login dashboard web |
| `POST` | `/api/web/refresh` | Public | Refresh access token web |

**Contoh Request Login:**
```json
{
  "nip": "198501012010011001",
  "password": "password123"
}
```

---

## 3. Profile, Directory & Dashboard

### Mobile (`/api/mobile`)
| Method | Endpoint | Akses | Keterangan |
|---|---|---|---|
| `GET` | `/api/mobile/profile` | Authenticated | Ambil profil user yang sedang login |
| `PUT` / `PATCH` | `/api/mobile/profile/change-password` | Authenticated | Ubah password pribadi |
| `PUT` / `PATCH` | `/api/mobile/profile/password` | Authenticated | Alias RESTful ubah password |
| `PUT` / `PATCH` | `/api/mobile/profile/change-photo` | Authenticated | Ubah foto profil (`multipart/form-data`) |
| `POST` / `PUT` / `PATCH` | `/api/mobile/profile/photo` | Authenticated | Alias RESTful ubah foto profil |
| `PUT` / `PATCH` | `/api/mobile/users/fcm-token` | Authenticated | Simpan/update FCM token perangkat |
| `PUT` / `PATCH` | `/api/mobile/profile/fcm-token` | Authenticated | Alias RESTful update FCM token |
| `GET` | `/api/mobile/dashboard/summary` | Authenticated | Ringkasan dashboard mobile |
| `GET` | `/api/mobile/rekan-kerja` | Authenticated | Daftar rekan kerja / pegawai |
| `GET` | `/api/mobile/pegawai` | Authenticated | Alias daftar pegawai |

### Web (`/api/web`) & Root Alias (`/api`)
| Method | Endpoint | Akses | Keterangan |
|---|---|---|---|
| `GET` | `/api/web/profile` | Authenticated | Profil user web yang sedang login |
| `GET` | `/api/web/dashboard/summary` | Authenticated | Ringkasan dashboard web |
| `PUT` / `PATCH` | `/api/profile/password` | Authenticated | Alias root ubah password |

---

## 4. Laporan Harian (Reports)

### Mobile (`/api/mobile/reports`)
| Method | Endpoint | Akses | Keterangan |
|---|---|---|---|
| `POST` | `/api/mobile/reports` | Authenticated | Buat laporan baru (`IdempotencyGuard`) |
| `GET` | `/api/mobile/reports` | Authenticated | Daftar laporan (sesuai hierarki role) |
| `GET` | `/api/mobile/reports/recap` | Authenticated | Rekap laporan |
| `GET` | `/api/mobile/reports/:id` | Authenticated | Detail laporan |
| `PUT` / `PATCH` | `/api/mobile/reports/:id` | Authenticated | Edit laporan |
| `DELETE` | `/api/mobile/reports/:id` | Authenticated | Hapus laporan |
| `GET` | `/api/mobile/reports/recap-pegawai` | `lurah`, `sekertaris`, `admin` | Rekap laporan per pegawai |
| `GET` | `/api/mobile/reports/export` | `lurah`, `sekertaris`, `admin` | Export data laporan |
| `GET` | `/api/mobile/reports/export/excel` | `lurah`, `sekertaris`, `admin` | Export rekap laporan ke Excel |
| `GET` | `/api/mobile/reports/export/pdf` | `lurah`, `sekertaris`, `admin` | Export laporan ke PDF |
| `GET` | `/api/mobile/reports/export/attachments` | `lurah`, `sekertaris`, `admin` | Export lampiran bukti laporan |
| `PUT` / `PATCH` | `/api/mobile/reports/evaluate` | `lurah`, `sekertaris` | Evaluasi / verifikasi laporan bawahan |

### Web (`/api/web/reports` & `/api/web/admin/reports`)
| Method | Endpoint | Akses | Keterangan |
|---|---|---|---|
| `GET` | `/api/web/reports` | Authenticated | Daftar laporan |
| `POST` | `/api/web/reports` | Authenticated | Buat laporan |
| `GET` | `/api/web/reports/summary` | Authenticated | Ringkasan rekap laporan |
| `GET` | `/api/web/reports/:id` | Authenticated | Detail laporan |
| `PUT` / `PATCH` | `/api/web/reports/:id` | Authenticated | Edit laporan |
| `DELETE` | `/api/web/reports/:id` | Authenticated | Hapus laporan |
| `GET` | `/api/web/reports/recap` | `lurah`, `sekertaris`, `admin` | Rekap laporan pegawai |
| `GET` | `/api/web/reports/export` | `lurah`, `sekertaris`, `admin` | Export laporan |
| `GET` | `/api/web/reports/export/excel` | `lurah`, `sekertaris`, `admin` | Export Excel |
| `GET` | `/api/web/reports/export/pdf` | `lurah`, `sekertaris`, `admin` | Export PDF |
| `GET` | `/api/web/reports/export/attachments` | `lurah`, `sekertaris`, `admin` | Export lampiran |
| `PUT` / `PATCH` | `/api/web/reports/evaluate` | `lurah`, `sekertaris`, `admin` | Evaluasi laporan |

> **Catatan:** Seluruh endpoint `/api/web/reports/*` di atas juga tersedia di prefix `/api/web/admin/reports/*` khusus `admin`.

---

## 5. Tugas Pokok (Tasks) & Penilaian (Reviews)

### Tasks
| Method | Endpoint | Akses | Keterangan |
|---|---|---|---|
| `GET` | `/api/mobile/my-tasks` | Authenticated | Daftar tugas milik user yang login |
| `GET` | `/api/mobile/tasks/:id` | Authenticated (Lurah / Assignee) | Detail tugas |
| `POST` | `/api/mobile/tasks` | `lurah` | Buat tugas baru |
| `GET` | `/api/mobile/tasks` | `lurah` | Daftar semua tugas |
| `PUT` / `PATCH` | `/api/mobile/tasks/:id` | `lurah` | Update tugas |
| `DELETE` | `/api/mobile/tasks/:id` | `lurah` | Hapus tugas |
| `POST` | `/api/web/tasks` | `lurah` | Buat tugas baru (Web) |
| `GET` | `/api/web/tasks` | `lurah` | Daftar semua tugas (Web) |
| `PUT` / `PATCH` | `/api/web/tasks/:id` | `lurah` | Update tugas (Web) |
| `DELETE` | `/api/web/tasks/:id` | `lurah` | Hapus tugas (Web) |

### Reviews
| Method | Endpoint | Akses | Keterangan |
|---|---|---|---|
| `GET` | `/api/mobile/reviews` | Authenticated | Daftar penilaian yang diterima |
| `POST` | `/api/mobile/reviews` | `lurah`, `sekertaris` | Beri penilaian (Mobile) |
| `GET` | `/api/mobile/reviews/submissions` | `lurah`, `sekertaris` | Riwayat penilaian yang diberikan |
| `POST` | `/api/web/reviews` | `lurah`, `sekertaris` | Beri penilaian (Web) |
| `GET` | `/api/web/reviews/submissions` | `lurah`, `sekertaris` | Riwayat penilaian yang diberikan (Web) |

---

## 6. Absensi & Perizinan (Izin/Sakit/Cuti)

### Absensi
| Method | Endpoint | Akses | Keterangan |
|---|---|---|---|
| `POST` | `/api/mobile/absensi/check-in` | Authenticated | Check-in harian (validasi geofencing & jam kerja) |
| `POST` | `/api/mobile/absensi/check-out` | Authenticated | Check-out harian |
| `GET` | `/api/mobile/absensi/today` | Authenticated | Status absensi hari ini |
| `GET` | `/api/mobile/absensi/recap` | Authenticated | Rekap absensi bulanan pribadi |
| `GET` | `/api/mobile/absensi/recap/all` | `lurah`, `sekertaris` | Rekap absensi seluruh pegawai |
| `GET` | `/api/mobile/absensi/export/pdf` | Authenticated (sesuai role di handler) | Export PDF absensi |
| `GET` | `/api/web/absensi/recap` | `lurah`, `sekertaris`, `admin` | Rekap absensi seluruh pegawai (Web) |
| `GET` | `/api/web/absensi/export/pdf` | `lurah`, `sekertaris`, `admin` | Export PDF absensi (Web) |

### Izin / Sakit / Cuti
| Method | Endpoint | Akses | Keterangan |
|---|---|---|---|
| `POST` | `/api/mobile/izin` | Authenticated | Ajukan izin (`IdempotencyGuard`) |
| `GET` | `/api/mobile/izin` | Authenticated | Daftar pengajuan izin pribadi |
| `GET` | `/api/mobile/izin/pending` | `lurah` | Daftar pengajuan izin menunggu persetujuan |
| `PUT` / `PATCH` | `/api/mobile/izin/:id/approve` | `lurah` | Setujui/tolak pengajuan izin |
| `PATCH` | `/api/mobile/izin/:id` | `lurah` | Alias RESTful approve izin |
| `GET` | `/api/web/izin` | `admin`, `lurah`, `sekertaris` | Daftar semua pengajuan izin |
| `POST` | `/api/web/izin` | `admin`, `lurah`, `sekertaris` | Catat izin oleh admin/pejabat |
| `GET` | `/api/web/izin/pending` | `admin`, `lurah`, `sekertaris` | Daftar izin pending |
| `PUT` / `PATCH` | `/api/web/izin/:id/approve` | `admin`, `lurah`, `sekertaris` | Setujui/tolak izin |
| `PATCH` | `/api/web/izin/:id` | `admin`, `lurah`, `sekertaris` | Alias RESTful approve izin |
| `PUT` / `PATCH` | `/api/izin/:id/approve` | `lurah`, `admin` | Alias root approve izin |
| `PATCH` | `/api/izin/:id` | `lurah`, `admin` | Alias root approve izin |

---

## 7. Notifikasi

| Method | Endpoint | Akses | Keterangan |
|---|---|---|---|
| `GET` | `/api/mobile/notifications` | Authenticated | Daftar notifikasi pribadi |
| `GET` | `/api/mobile/notifications/:id` | Authenticated | Detail notifikasi |
| `PUT` / `PATCH` | `/api/mobile/notifications/:id/read` | Authenticated | Tandai notifikasi sudah dibaca |
| `PATCH` | `/api/mobile/notifications/:id` | Authenticated | Alias RESTful tandai dibaca |
| `GET` | `/api/notifications` | Authenticated | Alias root daftar notifikasi |
| `GET` | `/api/notifications/:id` | Authenticated | Alias root detail notifikasi |
| `PUT` / `PATCH` | `/api/notifications/:id/read` | Authenticated | Alias root tandai dibaca |
| `PATCH` | `/api/notifications/:id` | Authenticated | Alias root tandai dibaca |

---

## 8. Manajemen User & Reassign Supervisor (`/api/web/users`)

Seluruh endpoint di bawah ini dapat diakses oleh role **`lurah`** dan **`sekertaris`**.

| Method | Endpoint | Keterangan |
|---|---|---|
| `GET` | `/api/web/users` | Daftar semua user |
| `GET` | `/api/web/users/supervisors` | Daftar atasan (mendukung query `?role=`) |
| `GET` | `/api/web/users/:id` | Detail user |
| `POST` | `/api/web/users` | Buat user baru |
| `PUT` / `PATCH` | `/api/web/users/:id` | Update data user (termasuk opsi auto-reassign) |
| `POST` / `PUT` / `PATCH` | `/api/web/users/reassign-supervisor` | Pindahkan `supervisor_id` bawahan secara massal |
| `PUT` / `PATCH` | `/api/web/users/:id/reset-password` | Reset password user |
| `PUT` / `PATCH` | `/api/web/users/:id/password` | Alias RESTful reset password |
| `DELETE` | `/api/web/users/:id` | Hapus user beserta cleanup data terkait |

### Reassign Supervisor Sekaligus (`reassign-supervisor`)
Digunakan ketika terjadi pergantian pejabat (misalnya Sekretaris baru menggantikan Sekretaris lama) agar seluruh staf di bawahnya langsung berpindah ke pejabat baru dalam satu request.

- **Endpoint**: `PATCH /api/web/users/reassign-supervisor` (juga mendukung `POST` / `PUT`)
- **Request Body**:
  ```json
  {
    "from_supervisor_id": 5,
    "to_supervisor_id": 10,
    "user_ids": []
  }
  ```
  - `to_supervisor_id` *(wajib)*: ID pejabat/atasan baru (harus memiliki role `lurah`, `sekertaris`/`sekretaris`, `kasi`, `atasan`, atau `admin`).
  - `from_supervisor_id` *(opsional jika `user_ids` diisi)*: ID atasan lama; semua bawahannya akan dipindahkan ke `to_supervisor_id`.
  - `user_ids` *(opsional)*: Jika diisi, hanya user dengan ID tersebut yang dipindahkan.
- **Response (`200 OK`)**:
  ```json
  {
    "success": true,
    "status": "success",
    "message": "Supervisor bawahan berhasil dipindahkan",
    "data": {
      "affected_rows": 4
    }
  }
  ```

### Auto-Reassign saat Update User (`PUT/PATCH /api/web/users/:id`)
Endpoint `UpdateUser` juga mendukung pemindahan bawahan otomatis saat pergantian pejabat:
- Jika `role` user diubah menjadi `sekertaris` / `sekretaris`, bawahan dari pejabat sekretaris sebelumnya otomatis dipindahkan ke user ini.
- Atau kirim `reassign_from_supervisor_id` untuk memindahkan seluruh bawahan dari ID supervisor tertentu ke user yang sedang diupdate.
- Atau kirim `reassign_to_supervisor_id` untuk memindahkan seluruh bawahan milik user yang sedang diupdate ke supervisor baru.

---

## 9. Administrasi Sistem (`/api/web/admin`)

Seluruh endpoint berikut dilindungi oleh `middleware.AdminOnly()` (khusus **`admin`**).

| Modul | Method | Endpoint | Keterangan |
|---|---|---|---|
| **Pegawai** | `GET` | `/api/web/admin/pegawai` | Daftar pegawai |
| | `POST` | `/api/web/admin/pegawai` | Tambah pegawai |
| | `PUT` / `PATCH` | `/api/web/admin/pegawai/:id` | Update pegawai |
| | `PUT` / `PATCH` | `/api/web/admin/pegawai/:id/reset-password` | Reset password pegawai |
| | `PUT` / `PATCH` | `/api/web/admin/pegawai/:id/password` | Alias reset password pegawai |
| | `DELETE` | `/api/web/admin/pegawai/:id` | Hapus pegawai |
| **Jabatan** | `GET` | `/api/web/admin/jabatan` | Daftar jabatan |
| | `GET` | `/api/web/admin/jabatan/:id` | Detail jabatan |
| | `POST` | `/api/web/admin/jabatan` | Tambah jabatan |
| | `PUT` / `PATCH` | `/api/web/admin/jabatan/:id` | Update jabatan |
| | `DELETE` | `/api/web/admin/jabatan/:id` | Hapus jabatan |
| **Jam Kerja** | `GET` | `/api/web/admin/jam-kerja` | Pengaturan jam kerja |
| | `PUT` / `PATCH` | `/api/web/admin/jam-kerja` | Update jam kerja |
| **Hari Libur** | `GET` | `/api/web/admin/hari-libur` | Daftar hari libur |
| | `POST` | `/api/web/admin/hari-libur` | Tambah hari libur |
| | `PUT` / `PATCH` | `/api/web/admin/hari-libur/:id` | Update hari libur |
| | `DELETE` | `/api/web/admin/hari-libur/:id` | Hapus hari libur |
| **Geofencing** | `GET` | `/api/web/admin/geofencing` | Pengaturan koordinat & radius absensi |
| | `PUT` / `PATCH` | `/api/web/admin/geofencing` | Update pengaturan geofencing |
| **Supervisor Lurah** | `GET` | `/api/web/admin/supervisor-lurah` | Pengaturan data atasan Lurah (Camat) |
| | `PUT` / `PATCH` | `/api/web/admin/supervisor-lurah` | Update data atasan Lurah |
| **Pengumuman** | `GET` | `/api/web/admin/pengumuman` | Daftar pengumuman |
| | `POST` | `/api/web/admin/pengumuman` | Buat pengumuman |
| | `PUT` / `PATCH` | `/api/web/admin/pengumuman/:id` | Update pengumuman |
| | `DELETE` | `/api/web/admin/pengumuman/:id` | Hapus pengumuman |
