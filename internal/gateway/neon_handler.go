package gateway

import (
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"db-gateway/internal/middleware"
	"db-gateway/internal/response"
)

var identPattern = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*$`)

func (g *Gateway) requireNeon(w http.ResponseWriter, r *http.Request) bool {
	if g.neon != nil {
		return true
	}
	reqID := middleware.GetRequestID(r.Context())
	response.Fail(w, http.StatusServiceUnavailable, reqID, "neon_disabled", "Neon PostgreSQL belum dikonfigurasi (set NEON_DATABASE_URL / DATABASE_URL)")
	return false
}

func parseQualifiedTable(raw string) (pgx.Identifier, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, errors.New("nama tabel wajib diisi")
	}
	parts := strings.Split(trimmed, ".")
	switch len(parts) {
	case 1:
		if !identPattern.MatchString(parts[0]) {
			return nil, fmt.Errorf("nama tabel tidak valid: %q", raw)
		}
		return pgx.Identifier{"public", parts[0]}, nil
	case 2:
		if !identPattern.MatchString(parts[0]) || !identPattern.MatchString(parts[1]) {
			return nil, fmt.Errorf("nama schema.tabel tidak valid: %q", raw)
		}
		return pgx.Identifier{parts[0], parts[1]}, nil
	default:
		return nil, fmt.Errorf("format tabel harus 'tabel' atau 'schema.tabel': %q", raw)
	}
}

func validateIdent(name string) (string, error) {
	trimmed := strings.TrimSpace(name)
	if !identPattern.MatchString(trimmed) {
		return "", fmt.Errorf("identifier kolom tidak valid: %q", name)
	}
	return pgx.Identifier{trimmed}.Sanitize(), nil
}

func (g *Gateway) isNeonTableAllowed(tableIdent pgx.Identifier) bool {
	if len(g.cfg.NeonAllowedTables) == 0 {
		return true
	}
	if len(tableIdent) != 2 {
		return false
	}
	qualified := tableIdent[0] + "." + tableIdent[1]
	for _, raw := range g.cfg.NeonAllowedTables {
		allowed := strings.TrimSpace(raw)
		if allowed == "" {
			continue
		}
		if !strings.Contains(allowed, ".") {
			allowed = "public." + allowed
		}
		if strings.EqualFold(allowed, qualified) {
			return true
		}
	}
	return false
}

func (g *Gateway) checkNeonTable(w http.ResponseWriter, r *http.Request) (pgx.Identifier, bool) {
	reqID := middleware.GetRequestID(r.Context())
	tableIdent, err := parseQualifiedTable(r.PathValue("table"))
	if err != nil {
		response.Fail(w, http.StatusBadRequest, reqID, "invalid_table", err.Error())
		return nil, false
	}
	if !g.isNeonTableAllowed(tableIdent) {
		response.Fail(w, http.StatusForbidden, reqID, "forbidden_resource", "akses ke tabel Neon ini tidak diizinkan")
		return nil, false
	}
	if !g.requireNeon(w, r) {
		return nil, false
	}
	return tableIdent, true
}

func (g *Gateway) handleNeonListTables(w http.ResponseWriter, r *http.Request) {
	if !g.requireNeon(w, r) {
		return
	}
	reqID := middleware.GetRequestID(r.Context())
	ctx, cancel := g.withTimeout(r.Context())
	defer cancel()

	rows, err := g.neon.Query(ctx, `
		SELECT table_schema, table_name, table_type
		FROM information_schema.tables
		WHERE table_schema NOT IN ('pg_catalog', 'information_schema')
		ORDER BY table_schema, table_name`)
	if err != nil {
		response.Fail(w, http.StatusBadGateway, reqID, "neon_error", err.Error())
		return
	}
	defer rows.Close()

	type tableInfo struct {
		Schema string `json:"schema"`
		Name   string `json:"name"`
		Type   string `json:"type"`
	}
	tables := make([]tableInfo, 0)
	for rows.Next() {
		var t tableInfo
		if err := rows.Scan(&t.Schema, &t.Name, &t.Type); err != nil {
			response.Fail(w, http.StatusInternalServerError, reqID, "neon_scan_error", err.Error())
			return
		}
		if g.isNeonTableAllowed(pgx.Identifier{t.Schema, t.Name}) {
			tables = append(tables, t)
		}
	}
	if err := rows.Err(); err != nil {
		response.Fail(w, http.StatusBadGateway, reqID, "neon_error", err.Error())
		return
	}

	response.JSON(w, http.StatusOK, reqID, map[string]any{
		"count":  len(tables),
		"tables": tables,
	})
}

func (g *Gateway) handleNeonListRows(w http.ResponseWriter, r *http.Request) {
	reqID := middleware.GetRequestID(r.Context())
	tableIdent, ok := g.checkNeonTable(w, r)
	if !ok {
		return
	}

	limit := 50
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n <= 0 || n > 500 {
			response.Fail(w, http.StatusBadRequest, reqID, "invalid_query", "limit harus di antara 1 dan 500")
			return
		}
		limit = n
	}

	offset := 0
	if raw := strings.TrimSpace(r.URL.Query().Get("offset")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 0 {
			response.Fail(w, http.StatusBadRequest, reqID, "invalid_query", "offset harus >= 0")
			return
		}
		offset = n
	}

	orderClause := ""
	if orderBy := strings.TrimSpace(r.URL.Query().Get("orderBy")); orderBy != "" {
		colQuoted, err := validateIdent(orderBy)
		if err != nil {
			response.Fail(w, http.StatusBadRequest, reqID, "invalid_query", err.Error())
			return
		}
		dir := "ASC"
		if strings.EqualFold(r.URL.Query().Get("dir"), "desc") {
			dir = "DESC"
		}
		orderClause = fmt.Sprintf(" ORDER BY %s %s", colQuoted, dir)
	}

	query := fmt.Sprintf("SELECT * FROM %s%s LIMIT $1 OFFSET $2", tableIdent.Sanitize(), orderClause)
	ctx, cancel := g.withTimeout(r.Context())
	defer cancel()

	rows, err := g.neon.Query(ctx, query, limit, offset)
	if err != nil {
		response.Fail(w, http.StatusBadGateway, reqID, "neon_error", err.Error())
		return
	}
	defer rows.Close()

	result, err := scanRowsToMaps(rows)
	if err != nil {
		response.Fail(w, http.StatusInternalServerError, reqID, "neon_scan_error", err.Error())
		return
	}

	response.JSON(w, http.StatusOK, reqID, map[string]any{
		"table":  strings.Join(tableIdent, "."),
		"limit":  limit,
		"offset": offset,
		"count":  len(result),
		"rows":   result,
	})
}

func (g *Gateway) handleNeonGetRow(w http.ResponseWriter, r *http.Request) {
	reqID := middleware.GetRequestID(r.Context())
	tableIdent, ok := g.checkNeonTable(w, r)
	if !ok {
		return
	}
	idVal := strings.TrimSpace(r.PathValue("id"))
	if idVal == "" {
		response.Fail(w, http.StatusBadRequest, reqID, "invalid_id", "id wajib diisi")
		return
	}
	pkCol := strings.TrimSpace(r.URL.Query().Get("pk"))
	if pkCol == "" {
		pkCol = "id"
	}
	pkQuoted, err := validateIdent(pkCol)
	if err != nil {
		response.Fail(w, http.StatusBadRequest, reqID, "invalid_query", err.Error())
		return
	}

	query := fmt.Sprintf("SELECT * FROM %s WHERE %s = $1 LIMIT 1", tableIdent.Sanitize(), pkQuoted)
	ctx, cancel := g.withTimeout(r.Context())
	defer cancel()

	rows, err := g.neon.Query(ctx, query, parseQueryScalar(idVal))
	if err != nil {
		response.Fail(w, http.StatusBadGateway, reqID, "neon_error", err.Error())
		return
	}
	defer rows.Close()

	result, err := scanRowsToMaps(rows)
	if err != nil {
		response.Fail(w, http.StatusInternalServerError, reqID, "neon_scan_error", err.Error())
		return
	}
	if len(result) == 0 {
		response.Fail(w, http.StatusNotFound, reqID, "not_found", "baris data tidak ditemukan")
		return
	}

	response.JSON(w, http.StatusOK, reqID, map[string]any{
		"table": strings.Join(tableIdent, "."),
		"row":   result[0],
	})
}

func (g *Gateway) handleNeonInsertRow(w http.ResponseWriter, r *http.Request) {
	reqID := middleware.GetRequestID(r.Context())
	tableIdent, ok := g.checkNeonTable(w, r)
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

	cols := make([]string, 0, len(payload))
	for k := range payload {
		cols = append(cols, k)
	}
	sort.Strings(cols)

	quotedCols := make([]string, 0, len(cols))
	placeholders := make([]string, 0, len(cols))
	args := make([]any, 0, len(cols))
	for i, c := range cols {
		q, err := validateIdent(c)
		if err != nil {
			response.Fail(w, http.StatusBadRequest, reqID, "invalid_column", err.Error())
			return
		}
		quotedCols = append(quotedCols, q)
		placeholders = append(placeholders, fmt.Sprintf("$%d", i+1))
		args = append(args, payload[c])
	}

	query := fmt.Sprintf(
		"INSERT INTO %s (%s) VALUES (%s) RETURNING *",
		tableIdent.Sanitize(),
		strings.Join(quotedCols, ", "),
		strings.Join(placeholders, ", "),
	)

	ctx, cancel := g.withTimeout(r.Context())
	defer cancel()

	rows, err := g.neon.Query(ctx, query, args...)
	if err != nil {
		response.Fail(w, http.StatusBadGateway, reqID, "neon_error", err.Error())
		return
	}
	defer rows.Close()

	result, err := scanRowsToMaps(rows)
	if err != nil {
		response.Fail(w, http.StatusInternalServerError, reqID, "neon_scan_error", err.Error())
		return
	}

	var row any
	if len(result) > 0 {
		row = result[0]
	}
	response.JSON(w, http.StatusCreated, reqID, map[string]any{
		"table": strings.Join(tableIdent, "."),
		"row":   row,
	})
}

func (g *Gateway) handleNeonUpdateRow(w http.ResponseWriter, r *http.Request) {
	reqID := middleware.GetRequestID(r.Context())
	tableIdent, ok := g.checkNeonTable(w, r)
	if !ok {
		return
	}
	idVal := strings.TrimSpace(r.PathValue("id"))
	if idVal == "" {
		response.Fail(w, http.StatusBadRequest, reqID, "invalid_id", "id wajib diisi")
		return
	}
	pkCol := strings.TrimSpace(r.URL.Query().Get("pk"))
	if pkCol == "" {
		pkCol = "id"
	}
	pkQuoted, err := validateIdent(pkCol)
	if err != nil {
		response.Fail(w, http.StatusBadRequest, reqID, "invalid_query", err.Error())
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

	cols := make([]string, 0, len(payload))
	for k := range payload {
		cols = append(cols, k)
	}
	sort.Strings(cols)

	setParts := make([]string, 0, len(cols))
	args := make([]any, 0, len(cols)+1)
	for i, c := range cols {
		q, err := validateIdent(c)
		if err != nil {
			response.Fail(w, http.StatusBadRequest, reqID, "invalid_column", err.Error())
			return
		}
		setParts = append(setParts, fmt.Sprintf("%s = $%d", q, i+1))
		args = append(args, payload[c])
	}
	args = append(args, parseQueryScalar(idVal))

	query := fmt.Sprintf(
		"UPDATE %s SET %s WHERE %s = $%d RETURNING *",
		tableIdent.Sanitize(),
		strings.Join(setParts, ", "),
		pkQuoted,
		len(args),
	)

	ctx, cancel := g.withTimeout(r.Context())
	defer cancel()

	rows, err := g.neon.Query(ctx, query, args...)
	if err != nil {
		response.Fail(w, http.StatusBadGateway, reqID, "neon_error", err.Error())
		return
	}
	defer rows.Close()

	result, err := scanRowsToMaps(rows)
	if err != nil {
		response.Fail(w, http.StatusInternalServerError, reqID, "neon_scan_error", err.Error())
		return
	}
	if len(result) == 0 {
		response.Fail(w, http.StatusNotFound, reqID, "not_found", "baris data tidak ditemukan")
		return
	}

	response.JSON(w, http.StatusOK, reqID, map[string]any{
		"table": strings.Join(tableIdent, "."),
		"row":   result[0],
	})
}

func (g *Gateway) handleNeonDeleteRow(w http.ResponseWriter, r *http.Request) {
	reqID := middleware.GetRequestID(r.Context())
	tableIdent, ok := g.checkNeonTable(w, r)
	if !ok {
		return
	}
	idVal := strings.TrimSpace(r.PathValue("id"))
	if idVal == "" {
		response.Fail(w, http.StatusBadRequest, reqID, "invalid_id", "id wajib diisi")
		return
	}
	pkCol := strings.TrimSpace(r.URL.Query().Get("pk"))
	if pkCol == "" {
		pkCol = "id"
	}
	pkQuoted, err := validateIdent(pkCol)
	if err != nil {
		response.Fail(w, http.StatusBadRequest, reqID, "invalid_query", err.Error())
		return
	}

	query := fmt.Sprintf("DELETE FROM %s WHERE %s = $1", tableIdent.Sanitize(), pkQuoted)
	ctx, cancel := g.withTimeout(r.Context())
	defer cancel()

	tag, err := g.neon.Exec(ctx, query, parseQueryScalar(idVal))
	if err != nil {
		response.Fail(w, http.StatusBadGateway, reqID, "neon_error", err.Error())
		return
	}
	if tag.RowsAffected() == 0 {
		response.Fail(w, http.StatusNotFound, reqID, "not_found", "baris data tidak ditemukan")
		return
	}

	response.JSON(w, http.StatusOK, reqID, map[string]any{
		"table":         strings.Join(tableIdent, "."),
		"rows_affected": tag.RowsAffected(),
		"status":        "deleted",
	})
}

func (g *Gateway) handleNeonRawQuery(w http.ResponseWriter, r *http.Request) {
	if !g.requireNeon(w, r) {
		return
	}
	reqID := middleware.GetRequestID(r.Context())
	if !g.cfg.NeonAllowRawSQL {
		response.Fail(w, http.StatusForbidden, reqID, "raw_sql_disabled", "endpoint raw SQL dinonaktifkan (set NEON_ALLOW_RAW_SQL=true untuk mengaktifkan)")
		return
	}

	var req struct {
		SQL  string `json:"sql"`
		Args []any  `json:"args"`
	}
	if err := response.DecodeJSON(w, r, g.cfg.MaxBodyBytes, &req); err != nil {
		response.Fail(w, http.StatusBadRequest, reqID, "invalid_json", err.Error())
		return
	}
	if strings.TrimSpace(req.SQL) == "" {
		response.Fail(w, http.StatusBadRequest, reqID, "empty_sql", "field sql wajib diisi")
		return
	}

	ctx, cancel := g.withTimeout(r.Context())
	defer cancel()

	rows, err := g.neon.Query(ctx, req.SQL, req.Args...)
	if err != nil {
		response.Fail(w, http.StatusBadGateway, reqID, "neon_error", err.Error())
		return
	}
	defer rows.Close()

	result, err := scanRowsToMaps(rows)
	if err != nil {
		response.Fail(w, http.StatusInternalServerError, reqID, "neon_scan_error", err.Error())
		return
	}

	response.JSON(w, http.StatusOK, reqID, map[string]any{
		"count": len(result),
		"rows":  result,
	})
}

func scanRowsToMaps(rows pgx.Rows) ([]map[string]any, error) {
	fields := rows.FieldDescriptions()
	result := make([]map[string]any, 0)
	for rows.Next() {
		vals, err := rows.Values()
		if err != nil {
			return nil, err
		}
		rowMap := make(map[string]any, len(fields))
		for i, f := range fields {
			rowMap[string(f.Name)] = vals[i]
		}
		result = append(result, rowMap)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}
