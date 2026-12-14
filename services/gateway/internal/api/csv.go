package api

import (
	"io"
	"net/http"
	"strconv"
	"strings"

	ledgerv1 "github.com/m0ssador/learning-go/functions/gateway/ledger/v1"
)

const maxCSVBytes = 1 << 20

func (h *Handler) ImportCSV(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	workers := defaultBulkWorkers
	if raw := r.URL.Query().Get("workers"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 {
			writeError(w, http.StatusBadRequest, "invalid workers")
			return
		}
		workers = n
	}
	content, err := readCSV(w, r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid csv")
		return
	}
	summary, err := h.client.ImportTransactionsCSV(r.Context(), &ledgerv1.ImportCSVRequest{
		Content: content,
		Workers: int32(workers),
	})
	if err != nil {
		writeRPCError(w, err, "import csv")
		return
	}
	writeJSON(w, http.StatusOK, bulkFromProto(summary))
}

func (h *Handler) ExportCSV(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	resp, err := h.client.ExportTransactionsCSV(r.Context(), &ledgerv1.ExportCSVRequest{
		From: r.URL.Query().Get("from"),
		To:   r.URL.Query().Get("to"),
	})
	if err != nil {
		writeRPCError(w, err, "export csv")
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="transactions.csv"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(resp.GetContent())
}

func readCSV(w http.ResponseWriter, r *http.Request) ([]byte, error) {
	r.Body = http.MaxBytesReader(w, r.Body, maxCSVBytes)
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
		if err := r.ParseMultipartForm(maxCSVBytes); err != nil {
			return nil, err
		}
		file, _, err := r.FormFile("file")
		if err != nil {
			return nil, err
		}
		defer file.Close()
		return io.ReadAll(io.LimitReader(file, maxCSVBytes+1))
	}
	return io.ReadAll(r.Body)
}
