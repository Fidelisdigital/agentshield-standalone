package main

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/canopy-network/go-plugin/contract"
	"github.com/canopy-network/go-plugin/crypto"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/anypb"
)

// agentctl: a small test client for AgentShield. It signs transactions with keys from the node's keystore
// and talks to the node RPC (queries and /v1/tx), the admin RPC (keystore) and the plugin RPC (vaults, allowances).

var (
	rpcURL, adminURL, pluginURL, password string
	fee, networkID, chainID               uint64
	waitBlocks                            int
)

type keyGroup struct {
	Address    string `json:"address"`
	PublicKey  string `json:"publicKey"`
	PrivateKey string `json:"privateKey"`
}

func main() {
	flag.StringVar(&rpcURL, "rpc", "http://localhost:50002", "node query RPC url")
	flag.StringVar(&adminURL, "admin", "http://localhost:50003", "node admin RPC url")
	flag.StringVar(&pluginURL, "plugin", "http://localhost:50010", "plugin RPC url")
	flag.StringVar(&password, "pw", "", "keystore password")
	flag.Uint64Var(&fee, "fee", 10000, "transaction fee in uCNPY")
	flag.Uint64Var(&networkID, "network", 1, "network id")
	flag.Uint64Var(&chainID, "chain", 1, "chain id")
	flag.IntVar(&waitBlocks, "wait", 2, "blocks to wait after sending a transaction (0 = do not wait)")
	flag.Usage = usage
	flag.Parse()
	args := flag.Args()
	if len(args) == 0 {
		usage()
		os.Exit(1)
	}
	if err := run(args[0], args[1:]); err != nil {
		fmt.Println("ERROR:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Println(`usage: agentctl [flags] <command> [args]

flags: -pw <keystore password> -fee 10000 -wait 2 -rpc -admin -plugin

commands:
  newkey <nickname>
  height
  balance <address>
  send <from> <to> <amount>
  deposit <owner> <amount>
  allow <owner> <agent> <maxPerTx> <windowCap> <windowBlocks> <expiryHeight|0>
  spend <agent> <owner> <to> <amount>
  revoke <owner> <agent>
  withdraw <owner> <amount>
  vaults [owner]
  allowances [owner] [agent]`)
}

func need(args []string, n int, cmd string) error {
	if len(args) != n {
		return fmt.Errorf("'%s' needs %d arguments, got %d (run with no command for usage)", cmd, n, len(args))
	}
	return nil
}

func run(cmd string, a []string) error {
	switch cmd {
	case "newkey":
		if err := need(a, 1, cmd); err != nil {
			return err
		}
		return newKey(a[0])
	case "height":
		h, err := height()
		if err != nil {
			return err
		}
		fmt.Println("height:", h)
		return nil
	case "balance":
		if err := need(a, 1, cmd); err != nil {
			return err
		}
		return balance(a[0])
	case "send":
		if err := need(a, 3, cmd); err != nil {
			return err
		}
		from, to, amt := mustAddr(a[0]), mustAddr(a[1]), mustUint(a[2])
		if from == nil || to == nil {
			return fmt.Errorf("addresses must be 40 hex characters")
		}
		return submit(a[0], "send", "type.googleapis.com/types.MessageSend",
			&contract.MessageSend{FromAddress: from, ToAddress: to, Amount: amt},
			map[string]any{"fromAddress": a[0], "toAddress": a[1], "amount": float64(amt)})
	case "deposit":
		if err := need(a, 2, cmd); err != nil {
			return err
		}
		owner, amt := mustAddr(a[0]), mustUint(a[1])
		if owner == nil {
			return fmt.Errorf("owner must be 40 hex characters")
		}
		return submit(a[0], "deposit", "type.googleapis.com/types.MessageDeposit",
			&contract.MessageDeposit{OwnerAddress: owner, Amount: amt},
			map[string]any{"ownerAddress": a[0], "amount": float64(amt)})
	case "allow":
		if err := need(a, 6, cmd); err != nil {
			return err
		}
		owner, agent := mustAddr(a[0]), mustAddr(a[1])
		maxTx, cap, blocks, expiry := mustUint(a[2]), mustUint(a[3]), mustUint(a[4]), mustUint(a[5])
		if owner == nil || agent == nil {
			return fmt.Errorf("addresses must be 40 hex characters")
		}
		return submit(a[0], "set_allowance", "type.googleapis.com/types.MessageSetAllowance",
			&contract.MessageSetAllowance{OwnerAddress: owner, AgentAddress: agent, MaxPerTx: maxTx,
				WindowCap: cap, WindowBlocks: blocks, ExpiryHeight: expiry},
			map[string]any{"ownerAddress": a[0], "agentAddress": a[1], "maxPerTx": float64(maxTx),
				"windowCap": float64(cap), "windowBlocks": float64(blocks), "expiryHeight": float64(expiry)})
	case "spend":
		if err := need(a, 4, cmd); err != nil {
			return err
		}
		agent, owner, to, amt := mustAddr(a[0]), mustAddr(a[1]), mustAddr(a[2]), mustUint(a[3])
		if agent == nil || owner == nil || to == nil {
			return fmt.Errorf("addresses must be 40 hex characters")
		}
		return submit(a[0], "agent_spend", "type.googleapis.com/types.MessageAgentSpend",
			&contract.MessageAgentSpend{AgentAddress: agent, OwnerAddress: owner, ToAddress: to, Amount: amt},
			map[string]any{"agentAddress": a[0], "ownerAddress": a[1], "toAddress": a[2], "amount": float64(amt)})
	case "revoke":
		if err := need(a, 2, cmd); err != nil {
			return err
		}
		owner, agent := mustAddr(a[0]), mustAddr(a[1])
		if owner == nil || agent == nil {
			return fmt.Errorf("addresses must be 40 hex characters")
		}
		return submit(a[0], "revoke_allowance", "type.googleapis.com/types.MessageRevokeAllowance",
			&contract.MessageRevokeAllowance{OwnerAddress: owner, AgentAddress: agent},
			map[string]any{"ownerAddress": a[0], "agentAddress": a[1]})
	case "withdraw":
		if err := need(a, 2, cmd); err != nil {
			return err
		}
		owner, amt := mustAddr(a[0]), mustUint(a[1])
		if owner == nil {
			return fmt.Errorf("owner must be 40 hex characters")
		}
		return submit(a[0], "withdraw", "type.googleapis.com/types.MessageWithdraw",
			&contract.MessageWithdraw{OwnerAddress: owner, Amount: amt},
			map[string]any{"ownerAddress": a[0], "amount": float64(amt)})
	case "vaults":
		url := pluginURL + "/v1/query/vaults"
		if len(a) == 1 {
			url += "?owner=" + a[0]
		}
		return show(url)
	case "allowances":
		url := pluginURL + "/v1/query/allowances"
		if len(a) == 1 {
			url += "?owner=" + a[0]
		} else if len(a) == 2 {
			url += "?owner=" + a[0] + "&agent=" + a[1]
		}
		return show(url)
	}
	return fmt.Errorf("unknown command '%s' (run with no command for usage)", cmd)
}

// ---------------------------------------------------------------------------------------------

func mustAddr(s string) []byte {
	b, err := hex.DecodeString(s)
	if err != nil || len(b) != 20 {
		return nil
	}
	return b
}

func mustUint(s string) uint64 {
	v, err := strconv.ParseUint(s, 10, 64)
	if err != nil {
		fmt.Println("ERROR: not a valid number:", s)
		os.Exit(1)
	}
	return v
}

func post(url, body string) ([]byte, error) {
	resp, err := http.Post(url, "application/json", bytes.NewBufferString(body))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(b))
	}
	return b, nil
}

func get(url string) ([]byte, error) {
	resp, err := http.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(b))
	}
	return b, nil
}

func show(url string) error {
	b, err := get(url)
	if err != nil {
		return err
	}
	fmt.Println(string(b))
	return nil
}

func height() (uint64, error) {
	b, err := post(rpcURL+"/v1/query/height", "{}")
	if err != nil {
		return 0, err
	}
	var r struct {
		Height uint64 `json:"height"`
	}
	if err = json.Unmarshal(b, &r); err != nil {
		return 0, fmt.Errorf("bad height response: %s", string(b))
	}
	return r.Height, nil
}

func balance(addr string) error {
	b, err := post(rpcURL+"/v1/query/account", fmt.Sprintf(`{"address":"%s"}`, addr))
	if err != nil {
		return err
	}
	var r map[string]any
	if err = json.Unmarshal(b, &r); err != nil {
		return fmt.Errorf("bad account response: %s", string(b))
	}
	amt, _ := r["amount"].(float64)
	fmt.Printf("balance of %s: %.0f uCNPY\n", addr, amt)
	return nil
}

func newKey(nick string) error {
	if password == "" {
		return fmt.Errorf("pass the keystore password with -pw")
	}
	b, err := post(adminURL+"/v1/admin/keystore-new-key", fmt.Sprintf(`{"nickname":"%s","password":"%s"}`, nick, password))
	if err != nil {
		return err
	}
	var addr string
	if err = json.Unmarshal(b, &addr); err != nil {
		return fmt.Errorf("bad response: %s", string(b))
	}
	fmt.Println("new key:", nick, addr)
	return nil
}

func keystoreGet(addr string) (*keyGroup, error) {
	if password == "" {
		return nil, fmt.Errorf("pass the keystore password with -pw")
	}
	b, err := post(adminURL+"/v1/admin/keystore-get", fmt.Sprintf(`{"address":"%s","password":"%s"}`, addr, password))
	if err != nil {
		return nil, err
	}
	kg := new(keyGroup)
	if err = json.Unmarshal(b, kg); err != nil {
		return nil, fmt.Errorf("bad keystore response: %s", string(b))
	}
	return kg, nil
}

// submit() signs a transaction with the signer's keystore key and sends it to /v1/tx
func submit(signer, msgType, typeURL string, msg proto.Message, msgJSON map[string]any) error {
	key, err := keystoreGet(signer)
	if err != nil {
		return err
	}
	h, err := height()
	if err != nil {
		return err
	}
	msgBytes, err := proto.Marshal(msg)
	if err != nil {
		return err
	}
	msgAny := &anypb.Any{TypeUrl: typeURL, Value: msgBytes}
	txTime := uint64(time.Now().UnixMicro())
	signBytes, err := crypto.GetSignBytes(msgType, msgAny, txTime, h, fee, "", networkID, chainID)
	if err != nil {
		return err
	}
	priv, err := crypto.StringToBLS12381PrivateKey(key.PrivateKey)
	if err != nil {
		return err
	}
	sig := priv.Sign(signBytes)
	tx := map[string]any{
		"type":          msgType,
		"msg":           msgJSON,
		"signature":     map[string]string{"publicKey": key.PublicKey, "signature": hex.EncodeToString(sig)},
		"time":          txTime,
		"createdHeight": h,
		"fee":           fee,
		"memo":          "",
		"networkID":     networkID,
		"chainID":       chainID,
	}
	body, err := json.Marshal(tx)
	if err != nil {
		return err
	}
	resp, err := post(rpcURL+"/v1/tx", string(body))
	if err != nil {
		return err
	}
	var hash string
	if err = json.Unmarshal(resp, &hash); err != nil {
		return fmt.Errorf("bad tx response: %s", string(resp))
	}
	fmt.Printf("sent %s tx %s (at height %d)\n", msgType, hash, h)
	return waitFor(h, waitBlocks)
}

func waitFor(start uint64, n int) error {
	if n <= 0 {
		return nil
	}
	deadline := time.Now().Add(3 * time.Minute)
	for time.Now().Before(deadline) {
		cur, err := height()
		if err == nil && cur >= start+uint64(n) {
			fmt.Printf("height is now %d\n", cur)
			return nil
		}
		time.Sleep(2 * time.Second)
	}
	return fmt.Errorf("timed out waiting for %d new blocks", n)
}
