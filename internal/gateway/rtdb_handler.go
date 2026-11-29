package gateway

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"firebase.google.com/go/v4/db"

	"db-gateway/internal/middleware"
	"db-gateway/internal/response"
)

func (g *Gateway) requireRTDB(w http.ResponseWriter, r *http.Request) bool {
	if g.rtdb != nil {
		return true
	}
	reqID := middleware.GetRequestID(r.Context())
	response.Fail(w, http.StatusServiceUnavailable, reqID, "rtdb_disabled", "Firebase RTDB belum dikonfigurasi (set FIREBASE_DATABASE_URL)")
	return false
}

func cleanRTDBPath(raw string) (string, error) {
	trimmed := strings.Trim(strings.TrimSpace(raw), "/")
	if strings.Contains(trimmed, "..") {
		return "", fmt.Errorf("path RTDB tidak boleh mengandung '..'")
	}
	for _, seg := range strings.Split(trimmed, "/") {
		if strings.ContainsAny(seg, ".#$[]") {
			return "", fmt.Errorf("segmen path RTDB tidak boleh mengandung karakter . # $ [ ]")
		}
	}
	return trimmed, nil
}

func (g *Gateway) rtdbRef(path string) *db.Ref {
	if path == "" {
		return g.rtdb.NewRef("/")
	}
	return g.rtdb.NewRef(path)
}

func (g *Gateway) isRTDBPathAllowed(path string) bool {
	if len(g.cfg.RTDBAllowedPrefixes) == 0 {
		return true
	}
	if path == "" {
		return false
	}
	for _, rawPrefix := range g.cfg.RTDBAllowedPrefixes {
		prefix := strings.Trim(strings.TrimSpace(rawPrefix), "/")
		if prefix == "" {
			continue
		}
		if path == prefix || strings.HasPrefix(path, prefix+"/") {
			return true
		}
	}
	return false
}

func (g *Gateway) checkRTDBAccess(w http.ResponseWriter, r *http.Request, requireNonEmpty bool) (string, bool) {
	reqID := middleware.GetRequestID(r.Context())
	path, err := cleanRTDBPath(r.PathValue("path"))
	if err != nil || (requireNonEmpty && path == "") {
		msg := "path RTDB tidak valid"
		if err != nil {
			msg = err.Error()
		} else {
			msg = "path RTDB wajib diisi untuk operasi ini"
		}
		response.Fail(w, http.StatusBadRequest, reqID, "invalid_path", msg)
		return "", false
	}
	if !g.isRTDBPathAllowed(path) {
		response.Fail(w, http.StatusForbidden, reqID, "forbidden_resource", "akses ke path RTDB ini tidak diizinkan")
		return "", false
	}
	if !g.requireRTDB(w, r) {
		return "", false
	}
	return path, true
}

func (g *Gateway) handleRTDBGet(w http.ResponseWriter, r *http.Request) {
	reqID := middleware.GetRequestID(r.Context())
	path, ok := g.checkRTDBAccess(w, r, false)
	if !ok {
		return
	}

	ctx, cancel := g.withTimeout(r.Context())
	defer cancel()

	ref := g.rtdbRef(path)
	qParams := r.URL.Query()

	if strings.EqualFold(qParams.Get("shallow"), "true") {
		var val any
		if err := ref.GetShallow(ctx, &val); err != nil {
			response.Fail(w, http.StatusBadGateway, reqID, "rtdb_error", err.Error())
			return
		}
		response.JSON(w, http.StatusOK, reqID, map[string]any{
			"path":  "/" + path,
			"value": val,
		})
		return
	}

	orderBy := strings.TrimSpace(qParams.Get("orderBy"))
	if orderBy != "" {
		var q *db.Query
		switch orderBy {
		case "$key", "key":
			q = ref.OrderByKey()
		case "$value", "value":
			q = ref.OrderByValue()
		default:
			q = ref.OrderByChild(orderBy)
		}

		if eq := qParams.Get("equalTo"); eq != "" {
			q = q.EqualTo(parseQueryScalar(eq))
		}
		if ltf := qParams.Get("limitToFirst"); ltf != "" {
			n, err := strconv.Atoi(ltf)
			if err != nil || n <= 0 {
				response.Fail(w, http.StatusBadRequest, reqID, "invalid_query", "limitToFirst harus berupa bilangan bulat positif")
				return
			}
			q = q.LimitToFirst(n)
		}
		if ltl := qParams.Get("limitToLast"); ltl != "" {
			n, err := strconv.Atoi(ltl)
			if err != nil || n <= 0 {
				response.Fail(w, http.StatusBadRequest, reqID, "invalid_query", "limitToLast harus berupa bilangan bulat positif")
				return
			}
			q = q.LimitToLast(n)
		}

		nodes, err := q.GetOrdered(ctx)
		if err != nil {
			response.Fail(w, http.StatusBadGateway, reqID, "rtdb_error", err.Error())
			return
		}
		items := make([]map[string]any, 0, len(nodes))
		for _, n := range nodes {
			var v any
			if err := n.Unmarshal(&v); err != nil {
				response.Fail(w, http.StatusBadGateway, reqID, "rtdb_error", err.Error())
				return
			}
			items = append(items, map[string]any{
				"key":   n.Key(),
				"value": v,
			})
		}
		response.JSON(w, http.StatusOK, reqID, map[string]any{
			"path":  "/" + path,
			"count": len(items),
			"items": items,
		})
		return
	}

	var val any
	if err := ref.Get(ctx, &val); err != nil {
		response.Fail(w, http.StatusBadGateway, reqID, "rtdb_error", err.Error())
		return
	}
	response.JSON(w, http.StatusOK, reqID, map[string]any{
		"path":  "/" + path,
		"value": val,
	})
}

func (g *Gateway) handleRTDBSet(w http.ResponseWriter, r *http.Request) {
	reqID := middleware.GetRequestID(r.Context())
	path, ok := g.checkRTDBAccess(w, r, true)
	if !ok {
		return
	}

	var payload any
	if err := response.DecodeJSON(w, r, g.cfg.MaxBodyBytes, &payload); err != nil {
		response.Fail(w, http.StatusBadRequest, reqID, "invalid_json", err.Error())
		return
	}

	ctx, cancel := g.withTimeout(r.Context())
	defer cancel()

	if err := g.rtdbRef(path).Set(ctx, payload); err != nil {
		response.Fail(w, http.StatusBadGateway, reqID, "rtdb_error", err.Error())
		return
	}
	response.JSON(w, http.StatusOK, reqID, map[string]any{
		"path":   "/" + path,
		"status": "set",
	})
}

func (g *Gateway) handleRTDBPush(w http.ResponseWriter, r *http.Request) {
	reqID := middleware.GetRequestID(r.Context())
	path, ok := g.checkRTDBAccess(w, r, false)
	if !ok {
		return
	}

	var payload any
	if err := response.DecodeJSON(w, r, g.cfg.MaxBodyBytes, &payload); err != nil {
		response.Fail(w, http.StatusBadRequest, reqID, "invalid_json", err.Error())
		return
	}

	ctx, cancel := g.withTimeout(r.Context())
	defer cancel()

	childRef, err := g.rtdbRef(path).Push(ctx, payload)
	if err != nil {
		response.Fail(w, http.StatusBadGateway, reqID, "rtdb_error", err.Error())
		return
	}
	response.JSON(w, http.StatusCreated, reqID, map[string]any{
		"key":  childRef.Key,
		"path": childRef.Path,
	})
}

func (g *Gateway) handleRTDBUpdate(w http.ResponseWriter, r *http.Request) {
	reqID := middleware.GetRequestID(r.Context())
	path, ok := g.checkRTDBAccess(w, r, true)
	if !ok {
		return
	}

	var payload map[string]any
	if err := response.DecodeJSON(w, r, g.cfg.MaxBodyBytes, &payload); err != nil {
		response.Fail(w, http.StatusBadRequest, reqID, "invalid_json", err.Error())
		return
	}
	if len(payload) == 0 {
		response.Fail(w, http.StatusBadRequest, reqID, "empty_payload", "body JSON tidak boleh kosong")
		return
	}

	ctx, cancel := g.withTimeout(r.Context())
	defer cancel()

	if err := g.rtdbRef(path).Update(ctx, payload); err != nil {
		response.Fail(w, http.StatusBadGateway, reqID, "rtdb_error", err.Error())
		return
	}
	response.JSON(w, http.StatusOK, reqID, map[string]any{
		"path":   "/" + path,
		"status": "updated",
	})
}

func (g *Gateway) handleRTDBDelete(w http.ResponseWriter, r *http.Request) {
	reqID := middleware.GetRequestID(r.Context())
	path, ok := g.checkRTDBAccess(w, r, true)
	if !ok {
		return
	}

	ctx, cancel := g.withTimeout(r.Context())
	defer cancel()

	if err := g.rtdbRef(path).Delete(ctx); err != nil {
		response.Fail(w, http.StatusBadGateway, reqID, "rtdb_error", err.Error())
		return
	}
	response.JSON(w, http.StatusOK, reqID, map[string]any{
		"path":   "/" + path,
		"status": "deleted",
	})
}

func parseQueryScalar(raw string) any {
	if raw == "true" {
		return true
	}
	if raw == "false" {
		return false
	}
	if n, err := strconv.ParseInt(raw, 10, 64); err == nil {
		return n
	}
	if f, err := strconv.ParseFloat(raw, 64); err == nil {
		return f
	}
	return raw
}
