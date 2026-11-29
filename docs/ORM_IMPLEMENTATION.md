# Dokumentasi Implementasi Go ORM (GORM) pada DB Gateway

Panduan ini mendokumentasikan cara mengintegrasikan dan mengimplementasikan **Go ORM** (khususnya menggunakan **GORM**, ORM paling populer di Go) pada proyek **DB Gateway** ini.

---

## Panduan Implementasi GORM dengan Neon PostgreSQL

Meskipun DB Gateway saat ini menggunakan `github.com/jackc/pgx/v5/pgxpool` untuk performa tinggi dan kueri SQL fleksibel, Anda dapat dengan mudah menambahkan ORM seperti **GORM** (`gorm.io/gorm`) jika membutuhkan pemetaan objek relasional (ORM), migrasi otomatis, atau relasi model yang kompleks.

---

### Langkah 1: Instalasi Paket GORM
Tambahkan driver GORM PostgreSQL ke `go.mod`:
```bash
go get gorm.io/gorm
go get gorm.io/driver/postgres
```

---

### Langkah 2: Inisialisasi GORM di Konfigurasi / Gateway (`internal/gateway/gateway.go`)
Anda dapat menginisialisasi GORM di struct `Gateway` agar dapat diakses oleh handler. GORM mendukung penggunaan koneksi `*sql.DB` yang ada atau koneksi langsung via DSN.

```go
import (
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

type Gateway struct {
	cfg        config.Config
	logger     *slog.Logger
	rtdb       *db.Client
	firestore  *firestore.Client
	authClient *auth.Client
	neon       *pgxpool.Pool
	dbORM      *gorm.DB // Tambahan instance GORM
}
```

Di dalam fungsi `New()`:
```go
	if cfg.NeonDatabaseURL != "" {
		// Inisialisasi GORM menggunakan DSN Neon
		ormDB, err := gorm.Open(postgres.Open(cfg.NeonDatabaseURL), &gorm.Config{})
		if err != nil {
			return nil, fmt.Errorf("gorm.Open: %w", err)
		}
		gw.dbORM = ormDB
		logger.Info("GORM untuk Neon PostgreSQL berhasil diinisialisasi")
	}
```

---

### Langkah 3: Membuat Model Data (Struct)
Buat definisi model struct sesuai dengan tabel di database Neon Anda (misalnya di `internal/gateway/models.go` atau direktori baru `internal/models/`):

```go
package gateway

import (
	"time"
)

type DeviceModel struct {
	ID        uint      `gorm:"primaryKey;autoIncrement" json:"id"`
	Name      string    `gorm:"size:255;not null" json:"name"`
	Status    string    `gorm:"size:50" json:"status"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// TableName menentukan nama tabel secara eksplisit
func (DeviceModel) TableName() string {
	return "devices"
}
```

---

### Langkah 4: Membuat Handler GORM (`internal/gateway/neon_orm_handler.go`)
Contoh implementasi handler baru menggunakan GORM untuk melakukan query, insert, atau migrasi otomatis:

```go
package gateway

import (
	"net/http"

	"db-gateway/internal/middleware"
	"db-gateway/internal/response"
)

// handleNeonORMListDevices contoh handler menggunakan GORM
func (g *Gateway) handleNeonORMListDevices(w http.ResponseWriter, r *http.Request) {
	reqID := middleware.GetRequestID(r.Context())
	if g.dbORM == nil {
		response.Fail(w, http.StatusServiceUnavailable, reqID, "orm_disabled", "GORM belum diinisialisasi")
		return
	}

	var devices []DeviceModel
	ctx, cancel := g.withTimeout(r.Context())
	defer cancel()

	// Menggunakan GORM dengan context
	if err := g.dbORM.WithContext(ctx).Find(&devices).Error; err != nil {
		response.Fail(w, http.StatusBadGateway, reqID, "gorm_error", err.Error())
		return
	}

    response.JSON(w, http.StatusOK, reqID, map[string]any{
		"count":   len(devices),
		"devices": devices,
	})
}
```

---

### Langkah 5: Registrasi Endpoint di Router (`internal/gateway/gateway.go`)
Daftarkan endpoint baru di dalam metode pendaftaran HTTP Mux:

```go
mux.HandleFunc("GET /api/v1/neon/orm/devices", g.handleNeonORMListDevices)
```

---

### Keuntungan & Pertimbangan
1. **Auto Migration**: GORM menyediakan `db.AutoMigrate(&Model{})` yang memudahkan sinkronisasi struct Go dengan skema tabel PostgreSQL di Neon.
2. **Relations**: Mendukung relasi `HasMany`, `BelongsTo`, `Many2Many` secara otomatis.
3. **Performa**: Untuk operasi CRUD sederhana berkecepatan tinggi, `pgxpool` bawaan gateway sudah sangat optimal; gunakan ORM jika kompleksitas relasi data menuntut abstraksi yang lebih tinggi.
