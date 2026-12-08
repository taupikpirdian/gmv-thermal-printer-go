# Kontrak API Jumlah Browser yang Ter-pairing ke Agent

Status: **usulan untuk implementasi backend Laravel**. API dan pemanggilannya dari agent belum diimplementasikan.

Tujuan: agent mengetahui berapa browser yang masih ter-pairing ke dirinya. Cukup satu endpoint baca; proses pairing browser dilakukan oleh website yang menyimpan asosiasi browser–agent.

## Endpoint

```http
GET /api/v1/printer/agents/{device_id}/browser-pairings
Authorization: Bearer <agent_api_token>
Accept: application/json
```

Path parameter `device_id` wajib UUID dan diisi dengan Device ID persisten milik agent. Tidak ada request body atau query parameter. Backend menghitung browser yang ter-pairing berdasarkan `device_id` pada path, lalu memverifikasi bahwa token berhak mengakses device tersebut. Gunakan HTTPS; token API agent terpisah dari kredensial MQTT. Penerbitan token mengikuti mekanisme provisioning backend.

Contoh request untuk agent ini:

```http
GET /api/v1/printer/agents/02522128-f9ac-4fbf-98a4-0a0d206da19e/browser-pairings
Authorization: Bearer <agent_api_token>
Accept: application/json
```

## Respons sukses

`200 OK`, `Content-Type: application/json`, `Cache-Control: no-store`:

```json
{
  "device_id": "02522128-f9ac-4fbf-98a4-0a0d206da19e",
  "browser_count": 3,
  "checked_at": "2026-12-08T14:00:00Z"
}
```

| Field | Tipe | Arti |
| --- | --- | --- |
| `device_id` | string UUID | Identitas agent yang diminta pada path dan diotorisasi oleh token |
| `browser_count` | integer, minimal 0 | Jumlah browser unik dengan pairing aktif ke agent tersebut |
| `checked_at` | string RFC3339 UTC | Waktu backend menghitung jumlah tersebut |

Semua field wajib. Jika tidak ada browser yang ter-pairing, tetap kembalikan `200 OK` dengan `browser_count: 0`.

Definisi perhitungan:

- Hitung browser unik berdasarkan `browser_id` persisten yang digunakan website untuk pairing, bukan jumlah tab, koneksi MQTT, atau session login.
- Hanya hitung asosiasi ke `device_id` pada path yang sudah diotorisasi yang belum dicabut/dihapus dan belum kedaluwarsa, jika pairing mempunyai expiry.
- Beberapa record aktif untuk `browser_id` yang sama pada agent yang sama dihitung satu kali. Backend sebaiknya mencegah duplikasi pasangan browser–agent.
- Browser yang sedang ditutup atau offline tetap dihitung selama pairing masih aktif. Endpoint ini mengukur pairing tersimpan, bukan browser online.
- Satu browser berarti satu identitas profil/instalasi browser menurut website. Identitas harus persisten antar-reload dan tidak dibuat baru setiap tab. Menghapus penyimpanan browser atau menggunakan profil lain dapat menghasilkan identitas berbeda.

Asumsi implementasi: backend website sudah atau akan menyimpan relasi browser–agent beserta `browser_id` persisten. Jika data saat ini hanya menyimpan pasangan user–agent, jumlah browser belum dapat ditentukan secara akurat dari data tersebut.

## Pemakaian di agent

Panggil saat startup, lalu setiap **30 detik** dengan timeout **10 detik** dan maksimal satu request berjalan.

| Hasil | Tampilan agent |
| --- | --- |
| `browser_count > 0` | `Device pairing: paired` dan `Paired browsers: 3` sesuai jumlah aktual |
| `browser_count = 0` | `Device pairing: unpaired` dan `Paired browsers: 0` |
| API belum dikonfigurasi | `Device pairing: unavailable` |
| Pengecekan gagal | Tampilkan status pemeriksaan gagal dan tandai jumlah terakhir sebagai data lama beserta waktu pengecekannya |

Kegagalan request **tidak boleh diubah menjadi jumlah nol**. Pada startup sebelum respons sukses, jumlah belum diketahui. Agent wajib memvalidasi bahwa `device_id` respons sama dengan identitas lokal, `browser_count` integer nonnegatif, dan `checked_at` timestamp valid.

Untuk timeout/5xx, coba lagi setelah 30 detik. Untuk 429, tunggu sekurangnya `Retry-After`. Untuk 401/403, hentikan polling sampai konfigurasi kredensial diperbaiki. Status ini bersifat informatif dan tidak mengubah alur penerimaan atau pemrosesan print job.

## Respons error

```json
{
  "error": {
    "code": "UNAUTHENTICATED",
    "message": "Token agent tidak valid."
  }
}
```

| HTTP | `error.code` | Kondisi |
| --- | --- | --- |
| 401 | `UNAUTHENTICATED` | Token tidak diberikan, tidak valid, atau telah dicabut |
| 403 | `FORBIDDEN` | Token valid tetapi tidak mempunyai izin membaca pairing `device_id` pada path |
| 404 | `DEVICE_NOT_FOUND` | Device tidak terdaftar |
| 422 | `VALIDATION_ERROR` | `device_id` pada path bukan UUID yang valid |
| 429 | `RATE_LIMITED` | Melebihi batas; sertakan header `Retry-After` dalam detik |
| 500 | `INTERNAL_ERROR` | Gagal mengambil/menghitung data pairing |
| 503 | `SERVICE_UNAVAILABLE` | Layanan sementara tidak tersedia |

Usulan batas: **10 request/menit/agent**. Error tidak boleh berisi token atau detail internal database.

## Kriteria penerimaan backend

1. Request menggunakan Device ID agent pada path. Token agent A hanya boleh membaca agent A; request ke Device ID agent B ditolak dengan 403, tanpa mengembalikan jumlah browser B.
2. Tidak ada pairing menghasilkan `browser_count: 0`, bukan 404.
3. Tiga browser unik aktif menghasilkan `browser_count: 3`; tab atau record ganda tidak menambah jumlah.
4. Pairing yang dicabut/dihapus/kedaluwarsa tidak dihitung. Browser offline yang pairing-nya aktif tetap dihitung.
5. Respons memakai jumlah dari database saat request diproses, bukan angka tetap atau jumlah koneksi broker.
6. Gangguan database menghasilkan error; backend tidak boleh mengembalikan nol sebagai pengganti kegagalan.

## Perubahan agent berikutnya

Service pairing saat ini masih berorientasi request kode dan polling challenge, serta diinisialisasi dengan backend `nil`. Integrasi kontrak ini perlu mengganti alur tersebut dengan satu pembacaan jumlah browser, menyimpan jumlah/waktu pengecekan terakhir, dan memperbarui monitor/dashboard. Membuat API backend saja belum mengubah tampilan agent yang sekarang.
