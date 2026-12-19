package contract

import (
	"encoding/hex"
	"encoding/json"
	"log"
	"math/rand"
	"net/http"
	"strconv"
)

/*
The plugin's own read-only HTTP server for AgentShield data.

GET /v1/query/vaults[?owner=<hex>][&height=<uint64>]
GET /v1/query/allowances[?owner=<hex>][&agent=<hex>][&height=<uint64>]
*/

type vaultJSON struct {
	Owner          string `json:"owner"`
	Balance        uint64 `json:"balance"`
	TotalDeposited uint64 `json:"totalDeposited"`
	TotalWithdrawn uint64 `json:"totalWithdrawn"`
}

type allowanceJSON struct {
	Owner        string `json:"owner"`
	Agent        string `json:"agent"`
	MaxPerTx     uint64 `json:"maxPerTx"`
	WindowCap    uint64 `json:"windowCap"`
	WindowBlocks uint64 `json:"windowBlocks"`
	ExpiryHeight uint64 `json:"expiryHeight"`
	WindowStart  uint64 `json:"windowStart"`
	WindowSpent  uint64 `json:"windowSpent"`
	TotalSpent   uint64 `json:"totalSpent"`
	SpendCount   uint64 `json:"spendCount"`
}

// StartRPCServer() launches the plugin's own HTTP server
func (p *Plugin) StartRPCServer() {
	// resolve the listen address from config
	addr := p.config.RPCAddress
	// if no address is configured, the RPC server is disabled
	if addr == "" {
		log.Println("plugin RPC server disabled (no rpcAddress configured)")
		return
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/query/vaults", p.handleQueryVaults)
	mux.HandleFunc("/v1/query/allowances", p.handleQueryAllowances)
	log.Printf("plugin RPC server (%s) listening on %s (AgentShield routes registered)", PluginBuild, addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Printf("plugin RPC server error: %v", err)
	}
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

// queryEntries() runs a detached read and returns the raw state entries
func (p *Plugin) queryEntries(w http.ResponseWriter, r *http.Request, read *PluginStateReadRequest) ([]*PluginStateEntry, bool) {
	height, _ := strconv.ParseUint(r.URL.Query().Get("height"), 10, 64) // 0 = latest committed
	resp, pErr := p.QueryState(height, read)
	if pErr != nil {
		http.Error(w, pErr.Error(), http.StatusInternalServerError)
		return nil, false
	}
	if resp.Error != nil {
		http.Error(w, resp.Error.Error(), http.StatusInternalServerError)
		return nil, false
	}
	var entries []*PluginStateEntry
	for _, res := range resp.Results {
		entries = append(entries, res.Entries...)
	}
	return entries, true
}

// parseAddress() decodes a 20-byte hex address query parameter
func parseAddress(w http.ResponseWriter, r *http.Request, name string) ([]byte, bool, bool) {
	v := r.URL.Query().Get(name)
	if v == "" {
		return nil, false, true
	}
	b, err := hex.DecodeString(v)
	if err != nil || len(b) != 20 {
		http.Error(w, "bad "+name+": expected 40 hex characters", http.StatusBadRequest)
		return nil, false, false
	}
	return b, true, true
}

// GET /v1/query/vaults
func (p *Plugin) handleQueryVaults(w http.ResponseWriter, r *http.Request) {
	owner, hasOwner, ok := parseAddress(w, r, "owner")
	if !ok {
		return
	}
	read := &PluginStateReadRequest{Ranges: []*PluginRangeRead{{QueryId: rand.Uint64(), Prefix: VaultPrefix(), Limit: 1000}}}
	if hasOwner {
		read = &PluginStateReadRequest{Keys: []*PluginKeyRead{{QueryId: rand.Uint64(), Key: KeyForVault(owner)}}}
	}
	entries, ok := p.queryEntries(w, r, read)
	if !ok {
		return
	}
	out := []vaultJSON{}
	for _, e := range entries {
		if len(e.Value) == 0 {
			continue
		}
		v := new(Vault)
		if err := Unmarshal(e.Value, v); err != nil {
			continue
		}
		out = append(out, vaultJSON{
			Owner: hex.EncodeToString(v.OwnerAddress), Balance: v.Balance,
			TotalDeposited: v.TotalDeposited, TotalWithdrawn: v.TotalWithdrawn,
		})
	}
	writeJSON(w, map[string]any{"vaults": out, "count": len(out)})
}

// GET /v1/query/allowances
func (p *Plugin) handleQueryAllowances(w http.ResponseWriter, r *http.Request) {
	owner, hasOwner, ok := parseAddress(w, r, "owner")
	if !ok {
		return
	}
	agent, hasAgent, ok := parseAddress(w, r, "agent")
	if !ok {
		return
	}
	var read *PluginStateReadRequest
	switch {
	case hasOwner && hasAgent:
		read = &PluginStateReadRequest{Keys: []*PluginKeyRead{{QueryId: rand.Uint64(), Key: KeyForAllowance(owner, agent)}}}
	case hasOwner:
		read = &PluginStateReadRequest{Ranges: []*PluginRangeRead{{QueryId: rand.Uint64(), Prefix: JoinLenPrefix(allowancePrefix, owner), Limit: 1000}}}
	default:
		read = &PluginStateReadRequest{Ranges: []*PluginRangeRead{{QueryId: rand.Uint64(), Prefix: AllowancePrefix(), Limit: 1000}}}
	}
	entries, ok := p.queryEntries(w, r, read)
	if !ok {
		return
	}
	out := []allowanceJSON{}
	for _, e := range entries {
		if len(e.Value) == 0 {
			continue
		}
		a := new(Allowance)
		if err := Unmarshal(e.Value, a); err != nil {
			continue
		}
		out = append(out, allowanceJSON{
			Owner: hex.EncodeToString(a.OwnerAddress), Agent: hex.EncodeToString(a.AgentAddress),
			MaxPerTx: a.MaxPerTx, WindowCap: a.WindowCap, WindowBlocks: a.WindowBlocks,
			ExpiryHeight: a.ExpiryHeight, WindowStart: a.WindowStart, WindowSpent: a.WindowSpent,
			TotalSpent: a.TotalSpent, SpendCount: a.SpendCount,
		})
	}
	writeJSON(w, map[string]any{"allowances": out, "count": len(out)})
}
