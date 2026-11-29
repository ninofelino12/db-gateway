package gateway

import (
	"errors"
	"net/http"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"db-gateway/internal/middleware"
	"db-gateway/internal/response"
)

// DeviceModel adalah contoh model ORM untuk tabel devices di Neon PostgreSQL.
type DeviceModel struct {
	ID        uint      `gorm:"primaryKey;autoIncrement" json:"id"`
	Name      string    `gorm:"size:255;not null" json:"name"`
	Status    string    `gorm:"size:50" json:"status"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// TableName menentukan nama tabel secara eksplisit.
func (DeviceModel) TableName() string {
	return "devices"
}

func initGORM(dsn string) (*gorm.DB, error) {
	if dsn == "" {
		return nil, errors.New("dsn kosong")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		return nil, err
	}
	return db, nil
}

// handleNeonORMListDevices menangani pengambilan data devices menggunakan GORM.
func (g *Gateway) handleNeonORMListDevices(w http.ResponseWriter, r *http.Request) {
	reqID := middleware.GetRequestID(r.Context())
	if g.dbORM == nil {
		response.Fail(w, http.StatusServiceUnavailable, reqID, "orm_disabled", "GORM belum diinisialisasi")
		return
	}

	var devices []DeviceModel
	ctx, cancel := g.withTimeout(r.Context())
	defer cancel()

	if err := g.dbORM.WithContext(ctx).Find(&devices).Error; err != nil {
		response.Fail(w, http.StatusBadGateway, reqID, "gorm_error", err.Error())
		return
	}

	response.JSON(w, http.StatusOK, reqID, map[string]any{
		"count":   len(devices),
		"devices": devices,
	})
}
