package gateway

import (
	"net/http"
	"slices"
	"strconv"
	"strings"

	"cloud.google.com/go/firestore"
	"google.golang.org/api/iterator"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"db-gateway/internal/middleware"
	"db-gateway/internal/response"
)

func (g *Gateway) requireFirestore(w http.ResponseWriter, r *http.Request) bool {
	if g.firestore != nil {
		return true
	}
	reqID := middleware.GetRequestID(r.Context())
	response.Fail(w, http.StatusServiceUnavailable, reqID, "firestore_disabled", "Cloud Firestore belum dikonfigurasi (set FIREBASE_PROJECT_ID / GOOGLE_APPLICATION_CREDENTIALS)")
	return false
}

func (g *Gateway) isFirestoreCollectionAllowed(collection string) bool {
	if len(g.cfg.FirestoreAllowedCollections) == 0 {
		return true
	}
	return slices.Contains(g.cfg.FirestoreAllowedCollections, collection)
}

func (g *Gateway) checkFirestoreCollection(w http.ResponseWriter, r *http.Request) (string, bool) {
	reqID := middleware.GetRequestID(r.Context())
	collection := strings.TrimSpace(r.PathValue("collection"))
	if collection == "" {
		response.Fail(w, http.StatusBadRequest, reqID, "invalid_collection", "nama collection wajib diisi")
		return "", false
	}
	if !g.isFirestoreCollectionAllowed(collection) {
		response.Fail(w, http.StatusForbidden, reqID, "forbidden_resource", "akses ke collection Firestore ini tidak diizinkan")
		return "", false
	}
	if !g.requireFirestore(w, r) {
		return "", false
	}
	return collection, true
}

func (g *Gateway) handleFirestoreCollections(w http.ResponseWriter, r *http.Request) {
	if !g.requireFirestore(w, r) {
		return
	}
	reqID := middleware.GetRequestID(r.Context())
	ctx, cancel := g.withTimeout(r.Context())
	defer cancel()

	iter := g.firestore.Collections(ctx)
	collections := make([]string, 0)
	for {
		col, err := iter.Next()
		if err == iterator.Done {
			break
		}
		if err != nil {
			response.Fail(w, http.StatusBadGateway, reqID, "firestore_error", err.Error())
			return
		}
		if g.isFirestoreCollectionAllowed(col.ID) {
			collections = append(collections, col.ID)
		}
	}

	response.JSON(w, http.StatusOK, reqID, map[string]any{
		"count":       len(collections),
		"collections": collections,
	})
}

func (g *Gateway) handleFirestoreListDocs(w http.ResponseWriter, r *http.Request) {
	reqID := middleware.GetRequestID(r.Context())
	collection, ok := g.checkFirestoreCollection(w, r)
	if !ok {
		return
	}

	limit := 50
	if rawLimit := strings.TrimSpace(r.URL.Query().Get("limit")); rawLimit != "" {
		n, err := strconv.Atoi(rawLimit)
		if err != nil || n <= 0 || n > 500 {
			response.Fail(w, http.StatusBadRequest, reqID, "invalid_query", "limit harus di antara 1 dan 500")
			return
		}
		limit = n
	}

	ctx, cancel := g.withTimeout(r.Context())
	defer cancel()

	q := g.firestore.Collection(collection).Query

	whereField := strings.TrimSpace(r.URL.Query().Get("whereField"))
	whereOp := strings.TrimSpace(r.URL.Query().Get("whereOp"))
	whereVal := r.URL.Query().Get("whereVal")
	if whereField != "" {
		if whereOp == "" {
			whereOp = "=="
		}
		switch whereOp {
		case "==", "!=", "<", "<=", ">", ">=":
			q = q.Where(whereField, whereOp, parseQueryScalar(whereVal))
		default:
			response.Fail(w, http.StatusBadRequest, reqID, "invalid_query", "whereOp harus salah satu dari ==, !=, <, <=, >, >=")
			return
		}
	}

	if orderBy := strings.TrimSpace(r.URL.Query().Get("orderBy")); orderBy != "" {
		dir := firestore.Asc
		if strings.EqualFold(r.URL.Query().Get("dir"), "desc") {
			dir = firestore.Desc
		}
		q = q.OrderBy(orderBy, dir)
	}

	q = q.Limit(limit)
	iter := q.Documents(ctx)
	defer iter.Stop()

	docs := make([]map[string]any, 0)
	for {
		snap, err := iter.Next()
		if err == iterator.Done {
			break
		}
		if err != nil {
			response.Fail(w, http.StatusBadGateway, reqID, "firestore_error", err.Error())
			return
		}
		docs = append(docs, map[string]any{
			"id":          snap.Ref.ID,
			"data":        snap.Data(),
			"create_time": snap.CreateTime,
			"update_time": snap.UpdateTime,
		})
	}

	response.JSON(w, http.StatusOK, reqID, map[string]any{
		"collection": collection,
		"count":      len(docs),
		"documents":  docs,
	})
}

func (g *Gateway) handleFirestoreCreateDoc(w http.ResponseWriter, r *http.Request) {
	reqID := middleware.GetRequestID(r.Context())
	collection, ok := g.checkFirestoreCollection(w, r)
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

	colRef := g.firestore.Collection(collection)
	customID := strings.TrimSpace(r.URL.Query().Get("id"))

	if customID != "" {
		wr, err := colRef.Doc(customID).Create(ctx, payload)
		if err != nil {
			if status.Code(err) == codes.AlreadyExists {
				response.Fail(w, http.StatusConflict, reqID, "already_exists", "dokumen dengan ID tersebut sudah ada")
				return
			}
			response.Fail(w, http.StatusBadGateway, reqID, "firestore_error", err.Error())
			return
		}
		response.JSON(w, http.StatusCreated, reqID, map[string]any{
			"collection":  collection,
			"id":          customID,
			"update_time": wr.UpdateTime,
		})
		return
	}

	docRef, wr, err := colRef.Add(ctx, payload)
	if err != nil {
		response.Fail(w, http.StatusBadGateway, reqID, "firestore_error", err.Error())
		return
	}
	response.JSON(w, http.StatusCreated, reqID, map[string]any{
		"collection":  collection,
		"id":          docRef.ID,
		"update_time": wr.UpdateTime,
	})
}

func (g *Gateway) handleFirestoreGetDoc(w http.ResponseWriter, r *http.Request) {
	reqID := middleware.GetRequestID(r.Context())
	collection, ok := g.checkFirestoreCollection(w, r)
	if !ok {
		return
	}
	docID := strings.TrimSpace(r.PathValue("docID"))
	if docID == "" {
		response.Fail(w, http.StatusBadRequest, reqID, "invalid_path", "docID wajib diisi")
		return
	}

	ctx, cancel := g.withTimeout(r.Context())
	defer cancel()

	snap, err := g.firestore.Collection(collection).Doc(docID).Get(ctx)
	if err != nil {
		if status.Code(err) == codes.NotFound {
			response.Fail(w, http.StatusNotFound, reqID, "not_found", "dokumen Firestore tidak ditemukan")
			return
		}
		response.Fail(w, http.StatusBadGateway, reqID, "firestore_error", err.Error())
		return
	}

	response.JSON(w, http.StatusOK, reqID, map[string]any{
		"collection":  collection,
		"id":          snap.Ref.ID,
		"data":        snap.Data(),
		"create_time": snap.CreateTime,
		"update_time": snap.UpdateTime,
	})
}

func (g *Gateway) handleFirestoreSetDoc(w http.ResponseWriter, r *http.Request) {
	g.upsertFirestoreDoc(w, r, false)
}

func (g *Gateway) handleFirestorePatchDoc(w http.ResponseWriter, r *http.Request) {
	g.upsertFirestoreDoc(w, r, true)
}

func (g *Gateway) upsertFirestoreDoc(w http.ResponseWriter, r *http.Request, merge bool) {
	reqID := middleware.GetRequestID(r.Context())
	collection, ok := g.checkFirestoreCollection(w, r)
	if !ok {
		return
	}
	docID := strings.TrimSpace(r.PathValue("docID"))
	if docID == "" {
		response.Fail(w, http.StatusBadRequest, reqID, "invalid_path", "docID wajib diisi")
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

	var opts []firestore.SetOption
	if merge {
		opts = append(opts, firestore.MergeAll)
	}
	wr, err := g.firestore.Collection(collection).Doc(docID).Set(ctx, payload, opts...)
	if err != nil {
		response.Fail(w, http.StatusBadGateway, reqID, "firestore_error", err.Error())
		return
	}

	response.JSON(w, http.StatusOK, reqID, map[string]any{
		"collection":  collection,
		"id":          docID,
		"merged":      merge,
		"update_time": wr.UpdateTime,
	})
}

func (g *Gateway) handleFirestoreDeleteDoc(w http.ResponseWriter, r *http.Request) {
	reqID := middleware.GetRequestID(r.Context())
	collection, ok := g.checkFirestoreCollection(w, r)
	if !ok {
		return
	}
	docID := strings.TrimSpace(r.PathValue("docID"))
	if docID == "" {
		response.Fail(w, http.StatusBadRequest, reqID, "invalid_path", "docID wajib diisi")
		return
	}

	ctx, cancel := g.withTimeout(r.Context())
	defer cancel()

	wr, err := g.firestore.Collection(collection).Doc(docID).Delete(ctx)
	if err != nil {
		response.Fail(w, http.StatusBadGateway, reqID, "firestore_error", err.Error())
		return
	}
	response.JSON(w, http.StatusOK, reqID, map[string]any{
		"collection":  collection,
		"id":          docID,
		"status":      "deleted",
		"delete_time": wr.UpdateTime,
	})
}
