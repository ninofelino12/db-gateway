# DB Gateway Middleware (Go)

Unified REST API Gateway berbasis Go (`net/http`) untuk mengakses **Firebase Realtime Database (RTDB)**, **Cloud Firestore**, dan **Neon PostgreSQL** melalui satu pintu dengan layer middleware lengkap.

## Fitur Middleware

1. **Request ID (`X-Request-ID`)** — membuat/meneruskan ID unik di setiap request & respons JSON.
2. **Panic Recovery** — menangkap panic handler dan mengembalikan JSON `500` yang rapi.
3. **Structured Logging (`slog` JSON)** — mencatat method, path, status, ukuran respons, durasi (`duration_ms`), dan IP client.
4. **CORS** — header CORS dan penanganan preflight `OPTIONS`.
5. **Rate Limiting** — token-bucket per client IP (`RATE_LIMIT_RPS`, `RATE_LIMIT_BURST`).
6. **Authentication (`AUTH_MODE`)** — mendukung mode:
   - `off`: tanpa autentikasi (cocok untuk local dev).
   - `api_key`: validasi `X-API-Key` atau `Authorization: Bearer <api_key>`.
   - `firebase`: verifikasi Firebase ID Token (`Authorization: Bearer <jwt>`).
   - `any`: lolos jika salah satu (API key **atau** Firebase ID token) valid.
   - `both`: wajib memiliki API key **dan** Firebase ID token valid.
7. **In-Memory TTL Cache (`CACHE_ENABLED`)** — opsional untuk request `GET` ke RTDB/Firestore/Neon dengan *auto-invalidation* saat ada operasi tulis (`POST`/`PUT`/`PATCH`/`DELETE`) pada backend terkait.
8. **Resource Allowlist** — opsional via env (`RTDB_ALLOWED_PREFIXES`, `FIRESTORE_ALLOWED_COLLECTIONS`, `NEON_ALLOWED_TABLES`) untuk membatasi path/collection/tabel yang boleh diakses.

*(Endpoint `GET /health` dan `GET /ready` selalu dilewatkan dari Auth & Rate Limit agar probe infrastruktur berjalan normal.)*

## Struktur Folder

```text
db-gateway/
├── cmd/gateway/main.go
├── internal/
│   ├── config/config.go
│   ├── response/json.go
│   ├── middleware/
│   │   ├── chain.go
│   │   ├── request_id.go
│   │   ├── recovery.go
│   │   ├── logging.go
│   │   ├── cors.go
│   │   ├── ratelimit.go
│   │   └── auth.go
│   └── gateway/
│       ├── gateway.go
│       ├── rtdb_handler.go
│       ├── firestore_handler.go
│       └── neon_handler.go
├── .env.example
└── go.mod
```

## Menjalankan

1. Salin konfigurasi contoh:
   ```bash
   cp .env.example .env
   ```
2. Isi variabel yang dibutuhkan di `.env` (backend yang tidak diisi otomatis berstatus `disabled` tanpa menghentikan backend lainnya):
   - **RTDB**: `FIREBASE_DATABASE_URL` + `GOOGLE_APPLICATION_CREDENTIALS`
   - **Firestore**: `FIREBASE_PROJECT_ID` + `GOOGLE_APPLICATION_CREDENTIALS`
   - **Neon**: `NEON_DATABASE_URL` (atau `DATABASE_URL`)
3. Jalankan server:
   ```bash
   go run ./cmd/gateway
   ```
   atau build binary:
   ```bash
   go build -o db-gateway ./cmd/gateway
   ./db-gateway
   ```

## Daftar Endpoint

### System & Auth
- `GET /health` — status server dan daftar backend aktif/nonaktif
- `GET /ready` — readiness check (melakukan ping ke Neon jika aktif)
- `GET /api/v1/me` — cek identitas terautentikasi dari middleware

### Firebase RTDB
- `GET /api/v1/rtdb/{path...}` — baca node (opsional `?shallow=true`, `?orderBy=$key|$value|field&equalTo=...&limitToFirst=10&limitToLast=10`)
- `PUT /api/v1/rtdb/{path...}` — set / timpa node
- `POST /api/v1/rtdb/{path...}` — push child baru (auto-generated key)
- `PATCH /api/v1/rtdb/{path...}` — update sebagian field
- `DELETE /api/v1/rtdb/{path...}` — hapus node

### Cloud Firestore
- `GET /api/v1/firestore/collections` — daftar root collection
- `GET /api/v1/firestore/{collection}` — list dokumen (opsional `?limit=50&whereField=...&whereOp===&whereVal=...&orderBy=...&dir=asc|desc`)
- `POST /api/v1/firestore/{collection}` — tambah dokumen (opsional `?id=customID`)
- `GET /api/v1/firestore/{collection}/{docID}` — ambil dokumen
- `PUT /api/v1/firestore/{collection}/{docID}` — replace dokumen
- `PATCH /api/v1/firestore/{collection}/{docID}` — merge/update field dokumen
- `DELETE /api/v1/firestore/{collection}/{docID}` — hapus dokumen

### Neon PostgreSQL
- `GET /api/v1/neon/tables` — daftar tabel & view non-sistem
- `GET /api/v1/neon/tables/{table}` — list baris (`?limit=50&offset=0&orderBy=id&dir=asc|desc`)
- `GET /api/v1/neon/tables/{table}/{id}` — ambil 1 baris berdasarkan primary key (`?pk=id`)
- `POST /api/v1/neon/tables/{table}` — insert baris JSON (`RETURNING *`)
- `PATCH /api/v1/neon/tables/{table}/{id}` — update baris berdasarkan primary key (`?pk=id`, `RETURNING *`)
- `DELETE /api/v1/neon/tables/{table}/{id}` — hapus baris berdasarkan primary key (`?pk=id`)
- `POST /api/v1/neon/query` — eksekusi SQL custom terparameterisasi `{"sql": "...", "args": [...]}` (hanya aktif jika `NEON_ALLOW_RAW_SQL=true`)
- `GET /api/v1/neon/orm/devices` — list devices menggunakan Go ORM (GORM)

## Contoh Request

```bash
# Health check
curl -s http://localhost:8080/health | jq

# Baca data RTDB dengan API Key
curl -s -H "X-API-Key: dev-secret-key-1" \
  http://localhost:8080/api/v1/rtdb/devices/esp32-01

# Buat dokumen Firestore
curl -s -X POST \
  -H "X-API-Key: dev-secret-key-1" \
  -H "Content-Type: application/json" \
  -d '{"name":"Sensor Suhu","active":true}' \
  http://localhost:8080/api/v1/firestore/devices

# Insert baris ke Neon PostgreSQL (tabel public.devices)
curl -s -X POST \
  -H "X-API-Key: dev-secret-key-1" \
  -H "Content-Type: application/json" \
  -d '{"name":"ESP32-Gate","status":"online"}' \
  http://localhost:8080/api/v1/neon/tables/devices
```
