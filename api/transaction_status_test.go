package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const testTransactionHash = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func TestTransactionStatusReturnsNodeResult(t *testing.T) {
	nodeResponse := `{"txHash":"` + testTransactionHash + `","messageType":"agent_spend","height":12,"index":0,"committed":false}`

	node := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("node method = %s, want POST", r.Method)
		}
		if r.URL.Path != "/v1/query/tx-by-hash" {
			t.Errorf("node path = %s", r.URL.Path)
		}

		var input transactionStatusRequest
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			t.Errorf("decode node request: %v", err)
		}
		if input.Hash != testTransactionHash {
			t.Errorf("node hash = %s", input.Hash)
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(nodeResponse))
	}))
	defer node.Close()

	api := &API{
		nodeURL: node.URL,
		client:  node.Client(),
	}

	request := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/transactions/status",
		strings.NewReader(`{"hash":"`+testTransactionHash+`"}`),
	)
	recorder := httptest.NewRecorder()

	api.transactionStatus(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", recorder.Code, recorder.Body.String())
	}
	if recorder.Body.String() != nodeResponse {
		t.Fatalf("response mismatch: got %s", recorder.Body.String())
	}
}

func TestTransactionStatusPreservesNodeNotFound(t *testing.T) {
	node := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":"transaction not found"}`))
	}))
	defer node.Close()

	api := &API{nodeURL: node.URL, client: node.Client()}
	request := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/transactions/status",
		strings.NewReader(`{"hash":"`+testTransactionHash+`"}`),
	)
	recorder := httptest.NewRecorder()

	api.transactionStatus(recorder, request)

	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", recorder.Code)
	}
	if !strings.Contains(recorder.Body.String(), "transaction not found") {
		t.Fatalf("unexpected response: %s", recorder.Body.String())
	}
}

func TestTransactionStatusRejectsInvalidRequests(t *testing.T) {
	api := &API{}

	tests := []struct {
		name   string
		method string
		body   string
		want   int
	}{
		{"wrong method", http.MethodGet, "", http.StatusMethodNotAllowed},
		{"invalid hash length", http.MethodPost, `{"hash":"abcd"}`, http.StatusBadRequest},
		{"invalid hash characters", http.MethodPost, `{"hash":"zzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz"}`, http.StatusBadRequest},
		{"unknown field", http.MethodPost, `{"hash":"` + testTransactionHash + `","extra":true}`, http.StatusBadRequest},
		{"malformed JSON", http.MethodPost, `{"hash":`, http.StatusBadRequest},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(
				test.method,
				"/api/v1/transactions/status",
				strings.NewReader(test.body),
			)
			recorder := httptest.NewRecorder()

			api.transactionStatus(recorder, request)

			if recorder.Code != test.want {
				t.Fatalf("status = %d, want %d: %s", recorder.Code, test.want, recorder.Body.String())
			}
		})
	}
}
