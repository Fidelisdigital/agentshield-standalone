package main

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"math"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

type API struct {
	pluginURL string
	nodeURL   string
	networkID uint64
	chainID   uint64
	fee       uint64
	client    *http.Client
}

type SigningContext struct {
	Height    uint64 `json:"height"`
	Time      uint64 `json:"time"`
	Fee       uint64 `json:"fee"`
	NetworkID uint64 `json:"networkID"`
	ChainID   uint64 `json:"chainID"`
}

type SignedTransaction struct {
	Type          string                     `json:"type"`
	Msg           map[string]json.RawMessage `json:"msg"`
	Signature     Signature                  `json:"signature"`
	Time          uint64                     `json:"time"`
	CreatedHeight uint64                     `json:"createdHeight"`
	Fee           uint64                     `json:"fee"`
	Memo          string                     `json:"memo"`
	NetworkID     uint64                     `json:"networkID"`
	ChainID       uint64                     `json:"chainID"`
}

type Signature struct {
	PublicKey string `json:"publicKey"`
	Signature string `json:"signature"`
}

func env(name, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(name)); value != "" {
		return value
	}
	return fallback
}

func envUint(name string, fallback uint64) uint64 {
	value := strings.TrimSpace(os.Getenv(name))
	if value == "" {
		return fallback
	}
	n, err := strconv.ParseUint(value, 10, 64)
	if err != nil {
		log.Fatalf("Invalid %s value", name)
	}
	return n
}

func main() {
	api := &API{
		pluginURL: strings.TrimRight(env("AGENTSHIELD_PLUGIN_URL", "http://127.0.0.1:50010"), "/"),
		nodeURL:   strings.TrimRight(env("AGENTSHIELD_RPC_URL", "http://127.0.0.1:50002"), "/"),
		networkID: envUint("AGENTSHIELD_NETWORK_ID", 1),
		chainID:   envUint("AGENTSHIELD_CHAIN_ID", 1),
		fee:       envUint("AGENTSHIELD_TX_FEE", 10000),
		client:    &http.Client{Timeout: 10 * time.Second},
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/health", api.health)
	mux.HandleFunc("/api/v1/context", api.context)
	mux.HandleFunc("/api/v1/vaults", api.vaults)
	mux.HandleFunc("/api/v1/allowances", api.allowances)
	mux.HandleFunc("/api/v1/transactions", api.transactions)
	mux.HandleFunc("/api/v1/transactions/status", api.transactionStatus)

	server := &http.Server{
		Addr:              env("AGENTSHIELD_API_ADDR", "127.0.0.1:8082"),
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	log.Printf("AgentShield API listening on %s", server.Addr)
	log.Printf("Node RPC: %s", api.nodeURL)
	log.Printf("Plugin RPC: %s", api.pluginURL)

	log.Fatal(server.ListenAndServe())
}

func (a *API) health(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"service": "AgentShield API",
	})
}

func (a *API) context(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	request, err := http.NewRequest(
		http.MethodPost,
		a.nodeURL+"/v1/query/height",
		bytes.NewBufferString("{}"),
	)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not prepare node query"})
		return
	}
	request.Header.Set("Content-Type", "application/json")

	response, err := a.client.Do(request)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "Node height query unavailable"})
		return
	}
	defer response.Body.Close()

	if response.StatusCode < 200 || response.StatusCode >= 300 {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "Node rejected height query"})
		return
	}

	var result struct {
		Height uint64 `json:"height"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&result); err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "Invalid node height response"})
		return
	}

	writeJSON(w, http.StatusOK, SigningContext{
		Height:    result.Height,
		Time:      uint64(time.Now().UnixMicro()),
		Fee:       a.fee,
		NetworkID: a.networkID,
		ChainID:   a.chainID,
	})
}

func (a *API) vaults(w http.ResponseWriter, r *http.Request) {
	a.proxyQuery(w, r, "/v1/query/vaults", "owner")
}

func (a *API) allowances(w http.ResponseWriter, r *http.Request) {
	a.proxyQuery(w, r, "/v1/query/allowances", "owner", "agent")
}

func (a *API) proxyQuery(w http.ResponseWriter, r *http.Request, path string, addressParams ...string) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	query := url.Values{}
	for _, name := range addressParams {
		value := r.URL.Query().Get(name)
		if value == "" {
			continue
		}
		if !validAddress(value) {
			http.Error(w, "invalid "+name+" address", http.StatusBadRequest)
			return
		}
		query.Set(name, strings.ToLower(strings.TrimPrefix(value, "0x")))
	}

	if height := r.URL.Query().Get("height"); height != "" {
		if _, err := strconv.ParseUint(height, 10, 64); err != nil {
			http.Error(w, "invalid height", http.StatusBadRequest)
			return
		}
		query.Set("height", height)
	}

	target := a.pluginURL + path
	if encoded := query.Encode(); encoded != "" {
		target += "?" + encoded
	}

	response, err := a.client.Get(target)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "AgentShield query service unavailable"})
		return
	}
	defer response.Body.Close()

	body, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "Could not read query response"})
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(response.StatusCode)
	_, _ = w.Write(body)
}

func (a *API) transactions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	defer r.Body.Close()

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	var tx SignedTransaction
	if err := decoder.Decode(&tx); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid signed transaction JSON"})
		return
	}

	if err := validateTransaction(tx); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	body, err := json.Marshal(tx)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Could not encode transaction"})
		return
	}

	request, err := http.NewRequest(http.MethodPost, a.nodeURL+"/v1/tx", bytes.NewReader(body))
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not prepare transaction"})
		return
	}
	request.Header.Set("Content-Type", "application/json")

	response, err := a.client.Do(request)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "Transaction service unavailable"})
		return
	}
	defer response.Body.Close()

	responseBody, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "Could not read transaction response"})
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(response.StatusCode)
	_, _ = w.Write(responseBody)
}

func validateTransaction(tx SignedTransaction) error {
	allowed := map[string]bool{
		"deposit":          true,
		"set_allowance":    true,
		"agent_spend":      true,
		"revoke_allowance": true,
		"withdraw":         true,
	}
	if !allowed[tx.Type] {
		return errors.New("unsupported AgentShield transaction type")
	}

	if tx.Time == 0 || tx.NetworkID == 0 || tx.ChainID == 0 {
		return errors.New("transaction signing metadata is incomplete")
	}
	if tx.NetworkID != envUint("AGENTSHIELD_NETWORK_ID", 1) ||
		tx.ChainID != envUint("AGENTSHIELD_CHAIN_ID", 1) {
		return errors.New("transaction network or chain ID does not match this API")
	}

	if !isHex(tx.Signature.PublicKey, 96) {
		return errors.New("BLS public key must be 96 hexadecimal characters")
	}
	if !isHex(tx.Signature.Signature, 192) {
		return errors.New("BLS signature must be 192 hexadecimal characters")
	}

	requiredAddresses := map[string][]string{
		"deposit":          {"ownerAddress"},
		"withdraw":         {"ownerAddress"},
		"set_allowance":    {"ownerAddress", "agentAddress"},
		"agent_spend":      {"agentAddress", "ownerAddress", "toAddress"},
		"revoke_allowance": {"ownerAddress", "agentAddress"},
	}

	for _, field := range requiredAddresses[tx.Type] {
		raw, ok := tx.Msg[field]
		if !ok {
			return errors.New("missing transaction address: " + field)
		}
		var value string
		if err := json.Unmarshal(raw, &value); err != nil || !validAddress(value) {
			return errors.New("invalid transaction address: " + field)
		}
	}

	requiredNumbers := map[string][]string{
		"deposit":       {"amount"},
		"withdraw":      {"amount"},
		"agent_spend":   {"amount"},
		"set_allowance": {"maxPerTx", "windowCap", "windowBlocks", "expiryHeight"},
	}

	for _, field := range requiredNumbers[tx.Type] {
		raw, ok := tx.Msg[field]
		if !ok {
			return errors.New("missing transaction number: " + field)
		}
		var value json.Number
		decoder := json.NewDecoder(bytes.NewReader(raw))
		decoder.UseNumber()
		if err := decoder.Decode(&value); err != nil {
			return errors.New("invalid transaction number: " + field)
		}
		n, err := strconv.ParseUint(value.String(), 10, 64)
		if err != nil {
			return errors.New("invalid transaction number: " + field)
		}
		if field != "expiryHeight" && n == 0 {
			return errors.New(field + " must be greater than zero")
		}
	}

	if tx.Type == "set_allowance" {
		maxPerTx, err1 := rawUint(tx.Msg["maxPerTx"])
		windowCap, err2 := rawUint(tx.Msg["windowCap"])
		if err1 != nil || err2 != nil || maxPerTx > windowCap {
			return errors.New("maxPerTx cannot exceed windowCap")
		}
	}

	return nil
}

func rawUint(raw json.RawMessage) (uint64, error) {
	var value json.Number
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(&value); err != nil {
		return 0, err
	}
	return strconv.ParseUint(value.String(), 10, 64)
}

func validAddress(value string) bool {
	value = strings.TrimPrefix(strings.ToLower(value), "0x")
	return isHex(value, 40)
}

func isHex(value string, length int) bool {
	if len(value) != length {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

// Keep the compiler honest if a platform's JSON decoder changes behavior.
var _ = math.MaxInt64
