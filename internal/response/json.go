package response

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
)

// Envelope adalah format respons JSON terstandar untuk seluruh endpoint gateway.
type Envelope struct {
	OK        bool   `json:"ok"`
	RequestID string `json:"request_id,omitempty"`
	Data      any    `json:"data,omitempty"`
	Error     *Error `json:"error,omitempty"`
}

// Error merepresentasikan detail error API yang terstruktur.
type Error struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// JSON menulis respons JSON sukses dengan status HTTP tertentu.
func JSON(w http.ResponseWriter, status int, requestID string, data any) {
	write(w, status, Envelope{
		OK:        true,
		RequestID: requestID,
		Data:      data,
	})
}

// Fail menulis respons JSON error dengan kode dan pesan terstruktur.
func Fail(w http.ResponseWriter, status int, requestID, code, message string) {
	write(w, status, Envelope{
		OK:        false,
		RequestID: requestID,
		Error: &Error{
			Code:    code,
			Message: message,
		},
	})
}

// DecodeJSON mem-parsing body JSON dengan batas ukuran dan menolak trailing garbage.
func DecodeJSON(w http.ResponseWriter, r *http.Request, maxBytes int64, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dst); err != nil {
		return err
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return errors.New("request body harus berisi satu objek JSON yang valid")
	}
	return nil
}

func write(w http.ResponseWriter, status int, payload Envelope) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
