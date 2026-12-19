package main

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"strings"
)

type transactionStatusRequest struct {
	Hash string `json:"hash"`
}

func (a *API) transactionStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	defer r.Body.Close()

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	var input transactionStatusRequest
	if err := decoder.Decode(&input); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid transaction status request"})
		return
	}

	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid transaction status request"})
		return
	}

	hash := strings.TrimSpace(input.Hash)
	hashBytes, err := hex.DecodeString(hash)
	if err != nil || len(hashBytes) != 32 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Transaction hash must be 64 hexadecimal characters"})
		return
	}

	body, err := json.Marshal(transactionStatusRequest{Hash: hash})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not encode transaction status request"})
		return
	}

	request, err := http.NewRequest(
		http.MethodPost,
		a.nodeURL+"/v1/query/tx-by-hash",
		bytes.NewReader(body),
	)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not prepare transaction status query"})
		return
	}
	request.Header.Set("Content-Type", "application/json")

	response, err := a.client.Do(request)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "Transaction status service unavailable"})
		return
	}
	defer response.Body.Close()

	responseBody, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "Could not read transaction status response"})
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(response.StatusCode)
	_, _ = w.Write(responseBody)
}
