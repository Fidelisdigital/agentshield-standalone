package contract

import (
	"bytes"
	"encoding/binary"
	"io"
	"math"
	"net"
	"testing"
)

func testEncode(t *testing.T, value any) []byte {
	t.Helper()
	data, err := Marshal(value)
	if err != nil {
		t.Fatalf("marshal failed: %v", err)
	}
	return data
}

func testDecode(t *testing.T, data []byte, value any) {
	t.Helper()
	if err := Unmarshal(data, value); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
}

func testWriteMessage(conn net.Conn, value any) error {
	data, err := Marshal(value)
	if err != nil {
		return err
	}

	prefix := make([]byte, 4)
	binary.BigEndian.PutUint32(prefix, uint32(len(data)))

	if _, err := conn.Write(append(prefix, data...)); err != nil {
		return err
	}
	return nil
}

func testReadMessage(conn net.Conn, value any) error {
	prefix := make([]byte, 4)
	if _, err := io.ReadFull(conn, prefix); err != nil {
		return err
	}

	size := binary.BigEndian.Uint32(prefix)
	data := make([]byte, size)

	if _, err := io.ReadFull(conn, data); err != nil {
		return err
	}

	if err := Unmarshal(data, value); err != nil {
		return err
	}
	return nil
}

func newAgentShieldTestContract(t *testing.T) (*Contract, map[string][]byte) {
	t.Helper()

	client, server := net.Pipe()
	state := make(map[string][]byte)

	plugin := &Plugin{
		conn:            client,
		pending:         make(map[uint64]chan isFSMToPlugin_Payload),
		requestContract: make(map[uint64]*Contract),
	}

	// Receive FSM responses and route them to the waiting contract requests.
	go func() {
		for {
			response := new(FSMToPlugin)
			if err := plugin.receiveProtoMsg(response); err != nil {
				return
			}
			if err := plugin.handleFSMResponse(response); err != nil {
				return
			}
		}
	}()

	go func() {
		defer server.Close()

		for {
			request := new(PluginToFSM)
			if err := testReadMessage(server, request); err != nil {
				return
			}

			switch payload := request.Payload.(type) {
			case *PluginToFSM_StateRead:
				response := &PluginStateReadResponse{}

				for _, key := range payload.StateRead.Keys {
					value, exists := state[string(key.Key)]
					result := &PluginReadResult{
						QueryId: key.QueryId,
					}

					if exists {
						result.Entries = []*PluginStateEntry{{
							Key:   key.Key,
							Value: append([]byte(nil), value...),
						}}
					}

					response.Results = append(response.Results, result)
				}

				if err := testWriteMessage(server, &FSMToPlugin{
					Id: request.Id,
					Payload: &FSMToPlugin_StateRead{
						StateRead: response,
					},
				}); err != nil {
					return
				}

			case *PluginToFSM_StateWrite:
				for _, operation := range payload.StateWrite.Sets {
					state[string(operation.Key)] = append([]byte(nil), operation.Value...)
				}

				for _, operation := range payload.StateWrite.Deletes {
					delete(state, string(operation.Key))
				}

				if err := testWriteMessage(server, &FSMToPlugin{
					Id: request.Id,
					Payload: &FSMToPlugin_StateWrite{
						StateWrite: &PluginStateWriteResponse{},
					},
				}); err != nil {
					return
				}

			default:
				return
			}
		}
	}()

	t.Cleanup(func() {
		client.Close()
	})

	return &Contract{
		Config: Config{ChainId: 1},
		plugin: plugin,
		fsmId:  1,
	}, state
}

func seedTestRecord(t *testing.T, state map[string][]byte, key []byte, value any) {
	t.Helper()
	state[string(key)] = testEncode(t, value)
}

func readTestRecord(t *testing.T, state map[string][]byte, key []byte, value any) {
	t.Helper()

	data, exists := state[string(key)]
	if !exists {
		t.Fatalf("expected state record not found: %x", key)
	}

	testDecode(t, data, value)
}

func TestDeliverMessageDeposit(t *testing.T) {
	contract, state := newAgentShieldTestContract(t)

	owner := make([]byte, 20)
	owner[0] = 1

	seedTestRecord(t, state, KeyForAccount(owner), &Account{
		Address: owner,
		Amount:  500000,
	})

	seedTestRecord(t, state, KeyForFeePool(1), &Pool{
		Id:     1,
		Amount: 1000,
	})

	response := contract.DeliverMessageDeposit(
		&MessageDeposit{
			OwnerAddress: owner,
			Amount:       200000,
		},
		10000,
		"",
	)

	if response.Error != nil {
		t.Fatalf("deposit unexpectedly failed: %v", response.Error)
	}

	var account Account
	readTestRecord(t, state, KeyForAccount(owner), &account)

	if account.Amount != 290000 {
		t.Fatalf("owner balance: expected 290000, got %d", account.Amount)
	}

	var vault Vault
	readTestRecord(t, state, KeyForVault(owner), &vault)

	if vault.Balance != 200000 {
		t.Fatalf("vault balance: expected 200000, got %d", vault.Balance)
	}

	if vault.TotalDeposited != 200000 {
		t.Fatalf("total deposited: expected 200000, got %d", vault.TotalDeposited)
	}

	var feePool Pool
	readTestRecord(t, state, KeyForFeePool(1), &feePool)

	if feePool.Amount != 11000 {
		t.Fatalf("fee pool: expected 11000, got %d", feePool.Amount)
	}
}

func TestDeliverMessageDepositInsufficientFunds(t *testing.T) {
	contract, state := newAgentShieldTestContract(t)

	owner := make([]byte, 20)
	owner[0] = 2

	seedTestRecord(t, state, KeyForAccount(owner), &Account{
		Address: owner,
		Amount:  15000,
	})

	seedTestRecord(t, state, KeyForFeePool(1), &Pool{
		Id:     1,
		Amount: 1000,
	})

	response := contract.DeliverMessageDeposit(
		&MessageDeposit{
			OwnerAddress: owner,
			Amount:       10000,
		},
		10000,
		"",
	)

	if response.Error == nil {
		t.Fatal("expected insufficient-funds rejection")
	}

	var account Account
	readTestRecord(t, state, KeyForAccount(owner), &account)

	if account.Amount != 15000 {
		t.Fatalf("rejected deposit changed owner balance: %d", account.Amount)
	}

	if _, exists := state[string(KeyForVault(owner))]; exists {
		t.Fatal("rejected deposit unexpectedly created a vault")
	}

	var feePool Pool
	readTestRecord(t, state, KeyForFeePool(1), &feePool)

	if feePool.Amount != 1000 {
		t.Fatalf("rejected deposit changed fee pool: %d", feePool.Amount)
	}
}

func TestDeliverMessageSetAllowance(t *testing.T) {
	contract, state := newAgentShieldTestContract(t)

	owner := make([]byte, 20)
	owner[0] = 1

	agent := make([]byte, 20)
	agent[0] = 2

	seedTestRecord(t, state, KeyForAccount(owner), &Account{
		Address: owner,
		Amount:  100000,
	})

	seedTestRecord(t, state, KeyForFeePool(1), &Pool{
		Id:     1,
		Amount: 1000,
	})

	response := contract.DeliverMessageSetAllowance(
		&MessageSetAllowance{
			OwnerAddress: owner,
			AgentAddress: agent,
			MaxPerTx:     20000,
			WindowCap:    50000,
			WindowBlocks: 10,
			ExpiryHeight: 200,
		},
		10000,
		"",
		120,
	)

	if response.Error != nil {
		t.Fatalf("allowance creation unexpectedly failed: %v", response.Error)
	}

	var allowance Allowance
	readTestRecord(t, state, KeyForAllowance(owner, agent), &allowance)

	if allowance.MaxPerTx != 20000 ||
		allowance.WindowCap != 50000 ||
		allowance.WindowBlocks != 10 ||
		allowance.ExpiryHeight != 200 {
		t.Fatal("allowance limits were not saved correctly")
	}

	if allowance.WindowStart != 120 {
		t.Fatalf("window start: expected 120, got %d", allowance.WindowStart)
	}

	if allowance.WindowSpent != 0 || allowance.TotalSpent != 0 || allowance.SpendCount != 0 {
		t.Fatal("new allowance should have zero spending counters")
	}

	var account Account
	readTestRecord(t, state, KeyForAccount(owner), &account)

	if account.Amount != 90000 {
		t.Fatalf("owner balance: expected 90000, got %d", account.Amount)
	}
}

func TestDeliverMessageAgentSpend(t *testing.T) {
	contract, state := newAgentShieldTestContract(t)

	owner := make([]byte, 20)
	owner[0] = 1
	agent := make([]byte, 20)
	agent[0] = 2
	recipient := make([]byte, 20)
	recipient[0] = 3

	seedTestRecord(t, state, KeyForFeePool(1), &Pool{
		Id:     1,
		Amount: 1000,
	})
	seedTestRecord(t, state, KeyForAccount(agent), &Account{
		Address: agent,
		Amount:  50000,
	})
	seedTestRecord(t, state, KeyForAccount(recipient), &Account{
		Address: recipient,
		Amount:  1000,
	})
	seedTestRecord(t, state, KeyForVault(owner), &Vault{
		OwnerAddress:   owner,
		Balance:        100000,
		TotalDeposited: 100000,
	})
	seedTestRecord(t, state, KeyForAllowance(owner, agent), &Allowance{
		OwnerAddress: owner,
		AgentAddress: agent,
		MaxPerTx:     30000,
		WindowCap:    50000,
		WindowBlocks: 10,
		WindowStart:  100,
	})

	response := contract.DeliverMessageAgentSpend(
		&MessageAgentSpend{
			AgentAddress: agent,
			OwnerAddress: owner,
			ToAddress:    recipient,
			Amount:       20000,
		},
		10000,
		"",
		105,
	)

	if response.Error != nil {
		t.Fatalf("valid agent spend unexpectedly failed: %v", response.Error)
	}

	var vault Vault
	readTestRecord(t, state, KeyForVault(owner), &vault)
	if vault.Balance != 80000 {
		t.Fatalf("vault balance: expected 80000, got %d", vault.Balance)
	}

	var allowance Allowance
	readTestRecord(t, state, KeyForAllowance(owner, agent), &allowance)
	if allowance.WindowSpent != 20000 ||
		allowance.TotalSpent != 20000 ||
		allowance.SpendCount != 1 {
		t.Fatalf("unexpected allowance counters: window=%d total=%d count=%d",
			allowance.WindowSpent, allowance.TotalSpent, allowance.SpendCount)
	}

	var agentAccount Account
	readTestRecord(t, state, KeyForAccount(agent), &agentAccount)
	if agentAccount.Amount != 40000 {
		t.Fatalf("agent balance: expected 40000, got %d", agentAccount.Amount)
	}

	var recipientAccount Account
	readTestRecord(t, state, KeyForAccount(recipient), &recipientAccount)
	if recipientAccount.Amount != 21000 {
		t.Fatalf("recipient balance: expected 21000, got %d", recipientAccount.Amount)
	}

	var feePool Pool
	readTestRecord(t, state, KeyForFeePool(1), &feePool)
	if feePool.Amount != 11000 {
		t.Fatalf("fee pool: expected 11000, got %d", feePool.Amount)
	}
}

func TestDeliverMessageAgentSpendExceedsMaxPerTx(t *testing.T) {
	contract, state := newAgentShieldTestContract(t)

	owner := make([]byte, 20)
	owner[0] = 1
	agent := make([]byte, 20)
	agent[0] = 2
	recipient := make([]byte, 20)
	recipient[0] = 3

	seedTestRecord(t, state, KeyForFeePool(1), &Pool{
		Id:     1,
		Amount: 1000,
	})
	seedTestRecord(t, state, KeyForAccount(agent), &Account{
		Address: agent,
		Amount:  50000,
	})
	seedTestRecord(t, state, KeyForAccount(recipient), &Account{
		Address: recipient,
		Amount:  1000,
	})
	seedTestRecord(t, state, KeyForVault(owner), &Vault{
		OwnerAddress:   owner,
		Balance:        100000,
		TotalDeposited: 100000,
	})
	seedTestRecord(t, state, KeyForAllowance(owner, agent), &Allowance{
		OwnerAddress: owner,
		AgentAddress: agent,
		MaxPerTx:     30000,
		WindowCap:    50000,
		WindowBlocks: 10,
		WindowStart:  100,
	})

	response := contract.DeliverMessageAgentSpend(
		&MessageAgentSpend{
			AgentAddress: agent,
			OwnerAddress: owner,
			ToAddress:    recipient,
			Amount:       30001,
		},
		10000,
		"",
		105,
	)

	if response.Error == nil {
		t.Fatal("expected spend above MaxPerTx to be rejected")
	}

	var vault Vault
	readTestRecord(t, state, KeyForVault(owner), &vault)
	if vault.Balance != 100000 {
		t.Fatalf("rejected spend changed vault balance: %d", vault.Balance)
	}

	var allowance Allowance
	readTestRecord(t, state, KeyForAllowance(owner, agent), &allowance)
	if allowance.WindowSpent != 0 ||
		allowance.TotalSpent != 0 ||
		allowance.SpendCount != 0 {
		t.Fatal("rejected spend changed allowance counters")
	}

	var agentAccount Account
	readTestRecord(t, state, KeyForAccount(agent), &agentAccount)
	if agentAccount.Amount != 50000 {
		t.Fatalf("rejected spend changed agent balance: %d", agentAccount.Amount)
	}

	var recipientAccount Account
	readTestRecord(t, state, KeyForAccount(recipient), &recipientAccount)
	if recipientAccount.Amount != 1000 {
		t.Fatalf("rejected spend changed recipient balance: %d", recipientAccount.Amount)
	}

	var feePool Pool
	readTestRecord(t, state, KeyForFeePool(1), &feePool)
	if feePool.Amount != 1000 {
		t.Fatalf("rejected spend changed fee pool: %d", feePool.Amount)
	}
}

func TestDeliverMessageAgentSpendExceedsWindowCap(t *testing.T) {
	contract, state := newAgentShieldTestContract(t)

	owner := make([]byte, 20)
	owner[0] = 1
	agent := make([]byte, 20)
	agent[0] = 2
	recipient := make([]byte, 20)
	recipient[0] = 3

	seedTestRecord(t, state, KeyForFeePool(1), &Pool{Id: 1, Amount: 1000})
	seedTestRecord(t, state, KeyForAccount(agent), &Account{Address: agent, Amount: 50000})
	seedTestRecord(t, state, KeyForAccount(recipient), &Account{Address: recipient, Amount: 1000})
	seedTestRecord(t, state, KeyForVault(owner), &Vault{OwnerAddress: owner, Balance: 100000})
	seedTestRecord(t, state, KeyForAllowance(owner, agent), &Allowance{
		OwnerAddress: owner,
		AgentAddress: agent,
		MaxPerTx:     30000,
		WindowCap:    50000,
		WindowBlocks: 10,
		WindowStart:  100,
		WindowSpent:  40000,
		TotalSpent:   40000,
		SpendCount:   1,
	})

	response := contract.DeliverMessageAgentSpend(&MessageAgentSpend{
		AgentAddress: agent,
		OwnerAddress: owner,
		ToAddress:    recipient,
		Amount:       10001,
	}, 10000, "", 105)

	if response.Error == nil {
		t.Fatal("expected window-cap rejection")
	}

	var vault Vault
	readTestRecord(t, state, KeyForVault(owner), &vault)
	if vault.Balance != 100000 {
		t.Fatalf("rejected spend changed vault: %d", vault.Balance)
	}

	var allowance Allowance
	readTestRecord(t, state, KeyForAllowance(owner, agent), &allowance)
	if allowance.WindowSpent != 40000 || allowance.TotalSpent != 40000 || allowance.SpendCount != 1 {
		t.Fatal("rejected spend changed allowance counters")
	}

	var agentAccount, recipientAccount Account
	readTestRecord(t, state, KeyForAccount(agent), &agentAccount)
	readTestRecord(t, state, KeyForAccount(recipient), &recipientAccount)

	if agentAccount.Amount != 50000 || recipientAccount.Amount != 1000 {
		t.Fatal("rejected spend changed account balances")
	}

	var feePool Pool
	readTestRecord(t, state, KeyForFeePool(1), &feePool)
	if feePool.Amount != 1000 {
		t.Fatal("rejected spend changed fee pool")
	}
}

func TestDeliverMessageAgentSpendResetsWindow(t *testing.T) {
	contract, state := newAgentShieldTestContract(t)

	owner := make([]byte, 20)
	owner[0] = 1
	agent := make([]byte, 20)
	agent[0] = 2
	recipient := make([]byte, 20)
	recipient[0] = 3

	seedTestRecord(t, state, KeyForFeePool(1), &Pool{Id: 1, Amount: 1000})
	seedTestRecord(t, state, KeyForAccount(agent), &Account{Address: agent, Amount: 50000})
	seedTestRecord(t, state, KeyForAccount(recipient), &Account{Address: recipient, Amount: 1000})
	seedTestRecord(t, state, KeyForVault(owner), &Vault{OwnerAddress: owner, Balance: 100000})
	seedTestRecord(t, state, KeyForAllowance(owner, agent), &Allowance{
		OwnerAddress: owner,
		AgentAddress: agent,
		MaxPerTx:     30000,
		WindowCap:    50000,
		WindowBlocks: 10,
		WindowStart:  100,
		WindowSpent:  50000,
		TotalSpent:   50000,
		SpendCount:   2,
	})

	response := contract.DeliverMessageAgentSpend(&MessageAgentSpend{
		AgentAddress: agent,
		OwnerAddress: owner,
		ToAddress:    recipient,
		Amount:       20000,
	}, 10000, "", 110)

	if response.Error != nil {
		t.Fatalf("spend after window reset failed: %v", response.Error)
	}

	var allowance Allowance
	readTestRecord(t, state, KeyForAllowance(owner, agent), &allowance)

	if allowance.WindowStart != 110 || allowance.WindowSpent != 20000 {
		t.Fatalf("window did not reset correctly: start=%d spent=%d",
			allowance.WindowStart, allowance.WindowSpent)
	}
	if allowance.TotalSpent != 70000 || allowance.SpendCount != 3 {
		t.Fatalf("unexpected lifetime counters: total=%d count=%d",
			allowance.TotalSpent, allowance.SpendCount)
	}
}

func TestDeliverMessageAgentSpendAtExpiryHeight(t *testing.T) {
	contract, state := newAgentShieldTestContract(t)

	owner := make([]byte, 20)
	owner[0] = 1
	agent := make([]byte, 20)
	agent[0] = 2
	recipient := make([]byte, 20)
	recipient[0] = 3

	seedTestRecord(t, state, KeyForFeePool(1), &Pool{Id: 1, Amount: 1000})
	seedTestRecord(t, state, KeyForAccount(agent), &Account{Address: agent, Amount: 50000})
	seedTestRecord(t, state, KeyForAccount(recipient), &Account{Address: recipient, Amount: 1000})
	seedTestRecord(t, state, KeyForVault(owner), &Vault{OwnerAddress: owner, Balance: 100000})
	seedTestRecord(t, state, KeyForAllowance(owner, agent), &Allowance{
		OwnerAddress: owner,
		AgentAddress: agent,
		MaxPerTx:     30000,
		WindowCap:    50000,
		WindowBlocks: 10,
		ExpiryHeight: 200,
		WindowStart:  195,
	})

	response := contract.DeliverMessageAgentSpend(&MessageAgentSpend{
		AgentAddress: agent,
		OwnerAddress: owner,
		ToAddress:    recipient,
		Amount:       10000,
	}, 10000, "", 200)

	if response.Error != nil {
		t.Fatalf("spend at exact expiry height should succeed: %v", response.Error)
	}

	var vault Vault
	readTestRecord(t, state, KeyForVault(owner), &vault)
	if vault.Balance != 90000 {
		t.Fatalf("vault balance: expected 90000, got %d", vault.Balance)
	}
}

func TestDeliverMessageAgentSpendAfterExpiryHeight(t *testing.T) {
	contract, state := newAgentShieldTestContract(t)

	owner := make([]byte, 20)
	owner[0] = 1
	agent := make([]byte, 20)
	agent[0] = 2
	recipient := make([]byte, 20)
	recipient[0] = 3

	seedTestRecord(t, state, KeyForFeePool(1), &Pool{Id: 1, Amount: 1000})
	seedTestRecord(t, state, KeyForAccount(agent), &Account{Address: agent, Amount: 50000})
	seedTestRecord(t, state, KeyForAccount(recipient), &Account{Address: recipient, Amount: 1000})
	seedTestRecord(t, state, KeyForVault(owner), &Vault{OwnerAddress: owner, Balance: 100000})
	seedTestRecord(t, state, KeyForAllowance(owner, agent), &Allowance{
		OwnerAddress: owner,
		AgentAddress: agent,
		MaxPerTx:     30000,
		WindowCap:    50000,
		WindowBlocks: 10,
		ExpiryHeight: 200,
		WindowStart:  195,
	})

	response := contract.DeliverMessageAgentSpend(&MessageAgentSpend{
		AgentAddress: agent,
		OwnerAddress: owner,
		ToAddress:    recipient,
		Amount:       10000,
	}, 10000, "", 201)

	if response.Error == nil {
		t.Fatal("expected expired allowance rejection")
	}

	var vault Vault
	readTestRecord(t, state, KeyForVault(owner), &vault)
	if vault.Balance != 100000 {
		t.Fatalf("expired spend changed vault: %d", vault.Balance)
	}

	var allowance Allowance
	readTestRecord(t, state, KeyForAllowance(owner, agent), &allowance)
	if allowance.WindowSpent != 0 || allowance.TotalSpent != 0 || allowance.SpendCount != 0 {
		t.Fatal("expired spend changed allowance counters")
	}

	var agentAccount, recipientAccount Account
	readTestRecord(t, state, KeyForAccount(agent), &agentAccount)
	readTestRecord(t, state, KeyForAccount(recipient), &recipientAccount)

	if agentAccount.Amount != 50000 || recipientAccount.Amount != 1000 {
		t.Fatal("expired spend changed account balances")
	}

	var feePool Pool
	readTestRecord(t, state, KeyForFeePool(1), &feePool)
	if feePool.Amount != 1000 {
		t.Fatal("expired spend changed fee pool")
	}
}

func TestDeliverMessageAgentSpendInsufficientVault(t *testing.T) {
	contract, state := newAgentShieldTestContract(t)

	owner := make([]byte, 20)
	owner[0] = 1
	agent := make([]byte, 20)
	agent[0] = 2
	recipient := make([]byte, 20)
	recipient[0] = 3

	seedTestRecord(t, state, KeyForFeePool(1), &Pool{Id: 1, Amount: 1000})
	seedTestRecord(t, state, KeyForAccount(agent), &Account{Address: agent, Amount: 50000})
	seedTestRecord(t, state, KeyForAccount(recipient), &Account{Address: recipient, Amount: 1000})
	seedTestRecord(t, state, KeyForVault(owner), &Vault{OwnerAddress: owner, Balance: 10000})
	seedTestRecord(t, state, KeyForAllowance(owner, agent), &Allowance{
		OwnerAddress: owner,
		AgentAddress: agent,
		MaxPerTx:     30000,
		WindowCap:    50000,
		WindowBlocks: 10,
		WindowStart:  100,
	})

	response := contract.DeliverMessageAgentSpend(&MessageAgentSpend{
		AgentAddress: agent,
		OwnerAddress: owner,
		ToAddress:    recipient,
		Amount:       20000,
	}, 10000, "", 105)

	if response.Error == nil {
		t.Fatal("expected insufficient-vault rejection")
	}

	var vault Vault
	readTestRecord(t, state, KeyForVault(owner), &vault)
	if vault.Balance != 10000 {
		t.Fatalf("rejected spend changed vault: %d", vault.Balance)
	}

	var allowance Allowance
	readTestRecord(t, state, KeyForAllowance(owner, agent), &allowance)
	if allowance.WindowSpent != 0 || allowance.TotalSpent != 0 || allowance.SpendCount != 0 {
		t.Fatal("rejected spend changed allowance counters")
	}

	var agentAccount, recipientAccount Account
	readTestRecord(t, state, KeyForAccount(agent), &agentAccount)
	readTestRecord(t, state, KeyForAccount(recipient), &recipientAccount)

	if agentAccount.Amount != 50000 || recipientAccount.Amount != 1000 {
		t.Fatal("rejected spend changed account balances")
	}

	var feePool Pool
	readTestRecord(t, state, KeyForFeePool(1), &feePool)
	if feePool.Amount != 1000 {
		t.Fatal("rejected spend changed fee pool")
	}
}

func TestDeliverMessageAgentSpendInsufficientAgentFeeBalance(t *testing.T) {
	contract, state := newAgentShieldTestContract(t)

	owner := make([]byte, 20)
	owner[0] = 1
	agent := make([]byte, 20)
	agent[0] = 2
	recipient := make([]byte, 20)
	recipient[0] = 3

	seedTestRecord(t, state, KeyForFeePool(1), &Pool{Id: 1, Amount: 1000})
	seedTestRecord(t, state, KeyForAccount(agent), &Account{Address: agent, Amount: 9999})
	seedTestRecord(t, state, KeyForAccount(recipient), &Account{Address: recipient, Amount: 1000})
	seedTestRecord(t, state, KeyForVault(owner), &Vault{OwnerAddress: owner, Balance: 100000})
	seedTestRecord(t, state, KeyForAllowance(owner, agent), &Allowance{
		OwnerAddress: owner,
		AgentAddress: agent,
		MaxPerTx:     30000,
		WindowCap:    50000,
		WindowBlocks: 10,
		WindowStart:  100,
	})

	response := contract.DeliverMessageAgentSpend(&MessageAgentSpend{
		AgentAddress: agent,
		OwnerAddress: owner,
		ToAddress:    recipient,
		Amount:       20000,
	}, 10000, "", 105)

	if response.Error == nil {
		t.Fatal("expected insufficient-agent-fee-balance rejection")
	}

	var vault Vault
	readTestRecord(t, state, KeyForVault(owner), &vault)
	if vault.Balance != 100000 {
		t.Fatalf("rejected spend changed vault: %d", vault.Balance)
	}

	var allowance Allowance
	readTestRecord(t, state, KeyForAllowance(owner, agent), &allowance)
	if allowance.WindowSpent != 0 || allowance.TotalSpent != 0 || allowance.SpendCount != 0 {
		t.Fatal("rejected spend changed allowance counters")
	}

	var agentAccount, recipientAccount Account
	readTestRecord(t, state, KeyForAccount(agent), &agentAccount)
	readTestRecord(t, state, KeyForAccount(recipient), &recipientAccount)

	if agentAccount.Amount != 9999 || recipientAccount.Amount != 1000 {
		t.Fatal("rejected spend changed account balances")
	}

	var feePool Pool
	readTestRecord(t, state, KeyForFeePool(1), &feePool)
	if feePool.Amount != 1000 {
		t.Fatal("rejected spend changed fee pool")
	}
}

func TestDeliverMessageAgentSpendWithoutAllowance(t *testing.T) {
	contract, state := newAgentShieldTestContract(t)

	owner := make([]byte, 20)
	owner[0] = 1
	agent := make([]byte, 20)
	agent[0] = 2
	recipient := make([]byte, 20)
	recipient[0] = 3

	seedTestRecord(t, state, KeyForFeePool(1), &Pool{Id: 1, Amount: 1000})
	seedTestRecord(t, state, KeyForAccount(agent), &Account{Address: agent, Amount: 50000})
	seedTestRecord(t, state, KeyForAccount(recipient), &Account{Address: recipient, Amount: 1000})
	seedTestRecord(t, state, KeyForVault(owner), &Vault{OwnerAddress: owner, Balance: 100000})

	response := contract.DeliverMessageAgentSpend(&MessageAgentSpend{
		AgentAddress: agent,
		OwnerAddress: owner,
		ToAddress:    recipient,
		Amount:       10000,
	}, 10000, "", 105)

	if response.Error == nil {
		t.Fatal("expected rejection when no allowance exists")
	}

	var vault Vault
	readTestRecord(t, state, KeyForVault(owner), &vault)
	if vault.Balance != 100000 {
		t.Fatalf("vault changed after rejected spend: %d", vault.Balance)
	}

	var agentAccount, recipientAccount Account
	readTestRecord(t, state, KeyForAccount(agent), &agentAccount)
	readTestRecord(t, state, KeyForAccount(recipient), &recipientAccount)

	if agentAccount.Amount != 50000 || recipientAccount.Amount != 1000 {
		t.Fatal("account balances changed after rejected spend")
	}

	var feePool Pool
	readTestRecord(t, state, KeyForFeePool(1), &feePool)
	if feePool.Amount != 1000 {
		t.Fatal("fee pool changed after rejected spend")
	}
}

func TestCheckMessageAgentSpendInvalidAddressLength(t *testing.T) {
	contract, _ := newAgentShieldTestContract(t)

	valid := make([]byte, 20)
	short := make([]byte, 19)

	tests := []struct {
		name string
		msg  *MessageAgentSpend
	}{
		{"invalid agent address", &MessageAgentSpend{AgentAddress: short, OwnerAddress: valid, ToAddress: valid, Amount: 1}},
		{"invalid owner address", &MessageAgentSpend{AgentAddress: valid, OwnerAddress: short, ToAddress: valid, Amount: 1}},
		{"invalid recipient address", &MessageAgentSpend{AgentAddress: valid, OwnerAddress: valid, ToAddress: short, Amount: 1}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			response := contract.CheckMessageAgentSpend(tt.msg)
			if response.Error == nil {
				t.Fatal("expected invalid-address rejection")
			}
		})
	}
}

func TestCheckMessageAgentSpendZeroAmount(t *testing.T) {
	contract, _ := newAgentShieldTestContract(t)

	owner := make([]byte, 20)
	agent := make([]byte, 20)
	agent[0] = 1
	recipient := make([]byte, 20)
	recipient[0] = 2

	response := contract.CheckMessageAgentSpend(&MessageAgentSpend{
		AgentAddress: agent,
		OwnerAddress: owner,
		ToAddress:    recipient,
		Amount:       0,
	})

	if response.Error == nil {
		t.Fatal("expected zero-amount rejection")
	}
}

func TestCheckMessageAgentSpendRejectsDuplicateAddresses(t *testing.T) {
	contract, _ := newAgentShieldTestContract(t)

	owner := make([]byte, 20)
	owner[0] = 1
	agent := make([]byte, 20)
	agent[0] = 2
	recipient := make([]byte, 20)
	recipient[0] = 3

	tests := []struct {
		name string
		msg  *MessageAgentSpend
	}{
		{"agent equals owner", &MessageAgentSpend{AgentAddress: owner, OwnerAddress: owner, ToAddress: recipient, Amount: 1}},
		{"recipient equals owner", &MessageAgentSpend{AgentAddress: agent, OwnerAddress: owner, ToAddress: owner, Amount: 1}},
		{"recipient equals agent", &MessageAgentSpend{AgentAddress: agent, OwnerAddress: owner, ToAddress: agent, Amount: 1}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			response := contract.CheckMessageAgentSpend(tt.msg)
			if response.Error == nil {
				t.Fatal("expected duplicate-address rejection")
			}
		})
	}
}

func TestCheckMessageAgentSpendValidMessage(t *testing.T) {
	contract, _ := newAgentShieldTestContract(t)

	owner := make([]byte, 20)
	owner[0] = 1
	agent := make([]byte, 20)
	agent[0] = 2
	recipient := make([]byte, 20)
	recipient[0] = 3

	response := contract.CheckMessageAgentSpend(&MessageAgentSpend{
		AgentAddress: agent,
		OwnerAddress: owner,
		ToAddress:    recipient,
		Amount:       1000,
	})

	if response.Error != nil {
		t.Fatalf("valid message was rejected: %v", response.Error)
	}
	if len(response.AuthorizedSigners) != 1 ||
		!bytes.Equal(response.AuthorizedSigners[0], agent) {
		t.Fatal("agent must be the sole authorized signer")
	}
	if !bytes.Equal(response.Recipient, recipient) {
		t.Fatal("recipient was not preserved in validation response")
	}
}

func TestDeliverMessageRevokeAllowance(t *testing.T) {
	contract, state := newAgentShieldTestContract(t)

	owner := make([]byte, 20)
	owner[0] = 1
	agent := make([]byte, 20)
	agent[0] = 2

	seedTestRecord(t, state, KeyForFeePool(1), &Pool{Id: 1, Amount: 1000})
	seedTestRecord(t, state, KeyForAccount(owner), &Account{Address: owner, Amount: 50000})
	seedTestRecord(t, state, KeyForAllowance(owner, agent), &Allowance{
		OwnerAddress: owner,
		AgentAddress: agent,
		MaxPerTx:     10000,
		WindowCap:    20000,
		WindowBlocks: 10,
		TotalSpent:   5000,
		SpendCount:   1,
	})

	response := contract.DeliverMessageRevokeAllowance(&MessageRevokeAllowance{
		OwnerAddress: owner,
		AgentAddress: agent,
	}, 10000, "")

	if response.Error != nil {
		t.Fatalf("revoke failed: %v", response.Error)
	}

	if _, exists := state[string(KeyForAllowance(owner, agent))]; exists {
		t.Fatal("allowance still exists after revocation")
	}

	var account Account
	readTestRecord(t, state, KeyForAccount(owner), &account)
	if account.Amount != 40000 {
		t.Fatalf("expected owner balance 40000, got %d", account.Amount)
	}

	var feePool Pool
	readTestRecord(t, state, KeyForFeePool(1), &feePool)
	if feePool.Amount != 11000 {
		t.Fatalf("expected fee pool 11000, got %d", feePool.Amount)
	}
}

func TestDeliverMessageRevokeAllowanceWithoutAllowance(t *testing.T) {
	contract, state := newAgentShieldTestContract(t)

	owner := make([]byte, 20)
	owner[0] = 1
	agent := make([]byte, 20)
	agent[0] = 2

	seedTestRecord(t, state, KeyForFeePool(1), &Pool{Id: 1, Amount: 1000})
	seedTestRecord(t, state, KeyForAccount(owner), &Account{Address: owner, Amount: 50000})

	response := contract.DeliverMessageRevokeAllowance(&MessageRevokeAllowance{
		OwnerAddress: owner,
		AgentAddress: agent,
	}, 10000, "")

	if response.Error == nil {
		t.Fatal("expected rejection when allowance does not exist")
	}

	var account Account
	readTestRecord(t, state, KeyForAccount(owner), &account)
	if account.Amount != 50000 {
		t.Fatal("owner was charged despite failed revocation")
	}

	var feePool Pool
	readTestRecord(t, state, KeyForFeePool(1), &feePool)
	if feePool.Amount != 1000 {
		t.Fatal("fee pool changed after failed revocation")
	}
}

func TestDeliverMessageWithdraw(t *testing.T) {
	contract, state := newAgentShieldTestContract(t)

	owner := make([]byte, 20)
	owner[0] = 1

	seedTestRecord(t, state, KeyForFeePool(1), &Pool{Id: 1, Amount: 1000})
	seedTestRecord(t, state, KeyForAccount(owner), &Account{Address: owner, Amount: 50000})
	seedTestRecord(t, state, KeyForVault(owner), &Vault{
		OwnerAddress:   owner,
		Balance:        100000,
		TotalDeposited: 150000,
		TotalWithdrawn: 50000,
	})

	response := contract.DeliverMessageWithdraw(&MessageWithdraw{
		OwnerAddress: owner,
		Amount:       30000,
	}, 10000, "")

	if response.Error != nil {
		t.Fatalf("withdrawal failed: %v", response.Error)
	}

	var account Account
	readTestRecord(t, state, KeyForAccount(owner), &account)
	if account.Amount != 70000 {
		t.Fatalf("expected owner balance 70000, got %d", account.Amount)
	}

	var vault Vault
	readTestRecord(t, state, KeyForVault(owner), &vault)
	if vault.Balance != 70000 || vault.TotalWithdrawn != 80000 {
		t.Fatalf("unexpected vault state: balance=%d withdrawn=%d", vault.Balance, vault.TotalWithdrawn)
	}

	var feePool Pool
	readTestRecord(t, state, KeyForFeePool(1), &feePool)
	if feePool.Amount != 11000 {
		t.Fatalf("expected fee pool 11000, got %d", feePool.Amount)
	}
}

func TestDeliverMessageWithdrawInsufficientVault(t *testing.T) {
	contract, state := newAgentShieldTestContract(t)

	owner := make([]byte, 20)
	owner[0] = 1

	seedTestRecord(t, state, KeyForFeePool(1), &Pool{Id: 1, Amount: 1000})
	seedTestRecord(t, state, KeyForAccount(owner), &Account{Address: owner, Amount: 50000})
	seedTestRecord(t, state, KeyForVault(owner), &Vault{
		OwnerAddress: owner,
		Balance:      10000,
	})

	response := contract.DeliverMessageWithdraw(&MessageWithdraw{
		OwnerAddress: owner,
		Amount:       20000,
	}, 10000, "")

	if response.Error == nil {
		t.Fatal("expected insufficient-vault rejection")
	}

	var account Account
	readTestRecord(t, state, KeyForAccount(owner), &account)
	if account.Amount != 50000 {
		t.Fatal("owner balance changed after rejected withdrawal")
	}

	var vault Vault
	readTestRecord(t, state, KeyForVault(owner), &vault)
	if vault.Balance != 10000 || vault.TotalWithdrawn != 0 {
		t.Fatal("vault changed after rejected withdrawal")
	}

	var feePool Pool
	readTestRecord(t, state, KeyForFeePool(1), &feePool)
	if feePool.Amount != 1000 {
		t.Fatal("fee pool changed after rejected withdrawal")
	}
}

func TestDeliverMessageWithdrawInsufficientOwnerFeeBalance(t *testing.T) {
	contract, state := newAgentShieldTestContract(t)

	owner := make([]byte, 20)
	owner[0] = 1

	seedTestRecord(t, state, KeyForFeePool(1), &Pool{Id: 1, Amount: 1000})
	seedTestRecord(t, state, KeyForAccount(owner), &Account{Address: owner, Amount: 9999})
	seedTestRecord(t, state, KeyForVault(owner), &Vault{
		OwnerAddress: owner,
		Balance:      100000,
	})

	response := contract.DeliverMessageWithdraw(&MessageWithdraw{
		OwnerAddress: owner,
		Amount:       20000,
	}, 10000, "")

	if response.Error == nil {
		t.Fatal("expected insufficient-owner-fee-balance rejection")
	}

	var account Account
	readTestRecord(t, state, KeyForAccount(owner), &account)
	if account.Amount != 9999 {
		t.Fatal("owner balance changed after rejected withdrawal")
	}

	var vault Vault
	readTestRecord(t, state, KeyForVault(owner), &vault)
	if vault.Balance != 100000 || vault.TotalWithdrawn != 0 {
		t.Fatal("vault changed after rejected withdrawal")
	}

	var feePool Pool
	readTestRecord(t, state, KeyForFeePool(1), &feePool)
	if feePool.Amount != 1000 {
		t.Fatal("fee pool changed after rejected withdrawal")
	}
}

func TestDeliverMessageDepositVaultBalanceOverflow(t *testing.T) {
	contract, state := newAgentShieldTestContract(t)

	owner := make([]byte, 20)
	owner[0] = 1

	seedTestRecord(t, state, KeyForFeePool(1), &Pool{Id: 1, Amount: 1000})
	seedTestRecord(t, state, KeyForAccount(owner), &Account{Address: owner, Amount: 100000})
	seedTestRecord(t, state, KeyForVault(owner), &Vault{
		OwnerAddress: owner,
		Balance:      math.MaxUint64 - 500,
	})

	response := contract.DeliverMessageDeposit(&MessageDeposit{
		OwnerAddress: owner,
		Amount:       1000,
	}, 10000, "")

	if response.Error == nil {
		t.Fatal("expected vault balance overflow rejection")
	}

	var vault Vault
	readTestRecord(t, state, KeyForVault(owner), &vault)
	if vault.Balance != math.MaxUint64-500 {
		t.Fatal("vault balance changed after overflow rejection")
	}
}

func TestDeliverMessageDepositTotalDepositedOverflow(t *testing.T) {
	contract, state := newAgentShieldTestContract(t)

	owner := make([]byte, 20)
	owner[0] = 1

	seedTestRecord(t, state, KeyForFeePool(1), &Pool{Id: 1, Amount: 1000})
	seedTestRecord(t, state, KeyForAccount(owner), &Account{Address: owner, Amount: 100000})
	seedTestRecord(t, state, KeyForVault(owner), &Vault{
		OwnerAddress:   owner,
		Balance:        10000,
		TotalDeposited: math.MaxUint64 - 500,
	})

	response := contract.DeliverMessageDeposit(&MessageDeposit{
		OwnerAddress: owner,
		Amount:       1000,
	}, 10000, "")

	if response.Error == nil {
		t.Fatal("expected total-deposited overflow rejection")
	}

	var vault Vault
	readTestRecord(t, state, KeyForVault(owner), &vault)
	if vault.Balance != 10000 || vault.TotalDeposited != math.MaxUint64-500 {
		t.Fatal("vault accounting changed after overflow rejection")
	}
}

func TestDeliverMessageDepositFeePoolOverflow(t *testing.T) {
	contract, state := newAgentShieldTestContract(t)

	owner := make([]byte, 20)
	owner[0] = 1

	seedTestRecord(t, state, KeyForFeePool(1), &Pool{Id: 1, Amount: math.MaxUint64 - 500})
	seedTestRecord(t, state, KeyForAccount(owner), &Account{Address: owner, Amount: 100000})
	seedTestRecord(t, state, KeyForVault(owner), &Vault{OwnerAddress: owner})

	response := contract.DeliverMessageDeposit(&MessageDeposit{
		OwnerAddress: owner,
		Amount:       1000,
	}, 10000, "")

	if response.Error == nil {
		t.Fatal("expected fee-pool overflow rejection")
	}

	var account Account
	readTestRecord(t, state, KeyForAccount(owner), &account)
	if account.Amount != 100000 {
		t.Fatal("owner was charged after fee-pool overflow")
	}

	var vault Vault
	readTestRecord(t, state, KeyForVault(owner), &vault)
	if vault.Balance != 0 || vault.TotalDeposited != 0 {
		t.Fatal("vault changed after fee-pool overflow")
	}
}

func TestDeliverMessageSetAllowancePreservesSpendingHistory(t *testing.T) {
	contract, state := newAgentShieldTestContract(t)

	owner := make([]byte, 20)
	owner[0] = 1
	agent := make([]byte, 20)
	agent[0] = 2

	seedTestRecord(t, state, KeyForFeePool(1), &Pool{Id: 1, Amount: 1000})
	seedTestRecord(t, state, KeyForAccount(owner), &Account{Address: owner, Amount: 50000})
	seedTestRecord(t, state, KeyForAllowance(owner, agent), &Allowance{
		OwnerAddress: owner,
		AgentAddress: agent,
		MaxPerTx:     10000,
		WindowCap:    20000,
		WindowBlocks: 10,
		WindowStart:  100,
		WindowSpent:  15000,
		TotalSpent:   50000,
		SpendCount:   5,
	})

	response := contract.DeliverMessageSetAllowance(&MessageSetAllowance{
		OwnerAddress: owner,
		AgentAddress: agent,
		MaxPerTx:     30000,
		WindowCap:    60000,
		WindowBlocks: 20,
		ExpiryHeight: 300,
	}, 10000, "", 150)

	if response.Error != nil {
		t.Fatalf("allowance update failed: %v", response.Error)
	}

	var allowance Allowance
	readTestRecord(t, state, KeyForAllowance(owner, agent), &allowance)

	if allowance.WindowStart != 150 || allowance.WindowSpent != 0 {
		t.Fatal("spending window was not reset")
	}
	if allowance.TotalSpent != 50000 || allowance.SpendCount != 5 {
		t.Fatal("historical spending records were not preserved")
	}
	if allowance.MaxPerTx != 30000 || allowance.WindowCap != 60000 ||
		allowance.WindowBlocks != 20 || allowance.ExpiryHeight != 300 {
		t.Fatal("new allowance settings were not saved correctly")
	}
}

func TestCheckMessageSetAllowanceRejectsInvalidParameters(t *testing.T) {
	owner := make([]byte, 20)
	owner[0] = 1
	agent := make([]byte, 20)
	agent[0] = 2

	tests := []struct {
		name string
		msg  *MessageSetAllowance
	}{
		{"zero max per transaction", &MessageSetAllowance{OwnerAddress: owner, AgentAddress: agent, MaxPerTx: 0, WindowCap: 100, WindowBlocks: 10}},
		{"zero window cap", &MessageSetAllowance{OwnerAddress: owner, AgentAddress: agent, MaxPerTx: 50, WindowCap: 0, WindowBlocks: 10}},
		{"zero window blocks", &MessageSetAllowance{OwnerAddress: owner, AgentAddress: agent, MaxPerTx: 50, WindowCap: 100, WindowBlocks: 0}},
		{"max per transaction exceeds window cap", &MessageSetAllowance{OwnerAddress: owner, AgentAddress: agent, MaxPerTx: 101, WindowCap: 100, WindowBlocks: 10}},
	}

	contract := &Contract{}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			response := contract.CheckMessageSetAllowance(test.msg, 100)
			if response.Error == nil {
				t.Fatal("expected invalid allowance rejection")
			}
		})
	}
}

func TestCheckMessageSetAllowanceRejectsIdenticalAddresses(t *testing.T) {
	owner := make([]byte, 20)
	owner[0] = 1

	contract := &Contract{}
	response := contract.CheckMessageSetAllowance(&MessageSetAllowance{
		OwnerAddress: owner,
		AgentAddress: owner,
		MaxPerTx:     100,
		WindowCap:    200,
		WindowBlocks: 10,
	}, 100)

	if response.Error == nil {
		t.Fatal("expected identical owner and agent rejection")
	}
}

func TestCheckMessageSetAllowanceRejectsExpiredHeight(t *testing.T) {
	owner := make([]byte, 20)
	owner[0] = 1
	agent := make([]byte, 20)
	agent[0] = 2

	contract := &Contract{}

	for _, expiry := range []uint64{99, 100} {
		response := contract.CheckMessageSetAllowance(&MessageSetAllowance{
			OwnerAddress: owner,
			AgentAddress: agent,
			MaxPerTx:     100,
			WindowCap:    200,
			WindowBlocks: 10,
			ExpiryHeight: expiry,
		}, 100)

		if response.Error == nil {
			t.Fatalf("expected expiry height %d to be rejected at current height 100", expiry)
		}
	}
}

func TestCheckMessageSetAllowanceAcceptsValidParameters(t *testing.T) {
	owner := make([]byte, 20)
	owner[0] = 1
	agent := make([]byte, 20)
	agent[0] = 2

	contract := &Contract{}
	response := contract.CheckMessageSetAllowance(&MessageSetAllowance{
		OwnerAddress: owner,
		AgentAddress: agent,
		MaxPerTx:     100,
		WindowCap:    200,
		WindowBlocks: 10,
		ExpiryHeight: 200,
	}, 100)

	if response.Error != nil {
		t.Fatalf("valid allowance was rejected: %v", response.Error)
	}

	if len(response.AuthorizedSigners) != 1 || !bytes.Equal(response.AuthorizedSigners[0], owner) {
		t.Fatal("owner must be the authorized signer")
	}
}

func TestDeliverMessageSetAllowanceInsufficientOwnerFunds(t *testing.T) {
	contract, state := newAgentShieldTestContract(t)

	owner := make([]byte, 20)
	owner[0] = 1
	agent := make([]byte, 20)
	agent[0] = 2

	seedTestRecord(t, state, KeyForFeePool(1), &Pool{Id: 1, Amount: 1000})
	seedTestRecord(t, state, KeyForAccount(owner), &Account{Address: owner, Amount: 5000})

	response := contract.DeliverMessageSetAllowance(&MessageSetAllowance{
		OwnerAddress: owner,
		AgentAddress: agent,
		MaxPerTx:     100,
		WindowCap:    200,
		WindowBlocks: 10,
	}, 10000, "", 100)

	if response.Error == nil {
		t.Fatal("expected insufficient owner funds rejection")
	}

	var account Account
	readTestRecord(t, state, KeyForAccount(owner), &account)
	if account.Amount != 5000 {
		t.Fatal("owner balance changed after rejected allowance creation")
	}

	if _, exists := state[string(KeyForAllowance(owner, agent))]; exists {
		t.Fatal("allowance was created despite insufficient owner funds")
	}
}

func TestDeliverMessageSetAllowanceFeePoolOverflow(t *testing.T) {
	contract, state := newAgentShieldTestContract(t)

	owner := make([]byte, 20)
	owner[0] = 1
	agent := make([]byte, 20)
	agent[0] = 2

	seedTestRecord(t, state, KeyForFeePool(1), &Pool{
		Id:     1,
		Amount: math.MaxUint64 - 500,
	})
	seedTestRecord(t, state, KeyForAccount(owner), &Account{Address: owner, Amount: 50000})

	response := contract.DeliverMessageSetAllowance(&MessageSetAllowance{
		OwnerAddress: owner,
		AgentAddress: agent,
		MaxPerTx:     100,
		WindowCap:    200,
		WindowBlocks: 10,
	}, 10000, "", 100)

	if response.Error == nil {
		t.Fatal("expected fee-pool overflow rejection")
	}

	var account Account
	readTestRecord(t, state, KeyForAccount(owner), &account)
	if account.Amount != 50000 {
		t.Fatal("owner was charged after fee-pool overflow")
	}

	if _, exists := state[string(KeyForAllowance(owner, agent))]; exists {
		t.Fatal("allowance was created after fee-pool overflow")
	}
}

func TestDeliverMessageRevokeAllowanceInsufficientOwnerFunds(t *testing.T) {
	contract, state := newAgentShieldTestContract(t)

	owner := make([]byte, 20)
	owner[0] = 1
	agent := make([]byte, 20)
	agent[0] = 2

	seedTestRecord(t, state, KeyForFeePool(1), &Pool{Id: 1, Amount: 1000})
	seedTestRecord(t, state, KeyForAccount(owner), &Account{Address: owner, Amount: 5000})
	seedTestRecord(t, state, KeyForAllowance(owner, agent), &Allowance{
		OwnerAddress: owner,
		AgentAddress: agent,
		MaxPerTx:     100,
		WindowCap:    200,
		WindowBlocks: 10,
	})

	response := contract.DeliverMessageRevokeAllowance(
		&MessageRevokeAllowance{OwnerAddress: owner, AgentAddress: agent},
		10000, "",
	)

	if response.Error == nil {
		t.Fatal("expected insufficient owner funds rejection")
	}

	var account Account
	readTestRecord(t, state, KeyForAccount(owner), &account)
	if account.Amount != 5000 {
		t.Fatal("owner was charged after rejected revocation")
	}

	var allowance Allowance
	readTestRecord(t, state, KeyForAllowance(owner, agent), &allowance)
	if allowance.MaxPerTx != 100 {
		t.Fatal("allowance was removed after rejected revocation")
	}
}

func TestDeliverMessageRevokeAllowanceFeePoolOverflow(t *testing.T) {
	contract, state := newAgentShieldTestContract(t)

	owner := make([]byte, 20)
	owner[0] = 1
	agent := make([]byte, 20)
	agent[0] = 2

	seedTestRecord(t, state, KeyForFeePool(1), &Pool{
		Id:     1,
		Amount: math.MaxUint64 - 500,
	})
	seedTestRecord(t, state, KeyForAccount(owner), &Account{Address: owner, Amount: 50000})
	seedTestRecord(t, state, KeyForAllowance(owner, agent), &Allowance{
		OwnerAddress: owner,
		AgentAddress: agent,
		MaxPerTx:     100,
		WindowCap:    200,
		WindowBlocks: 10,
	})

	response := contract.DeliverMessageRevokeAllowance(
		&MessageRevokeAllowance{OwnerAddress: owner, AgentAddress: agent},
		10000, "",
	)

	if response.Error == nil {
		t.Fatal("expected fee-pool overflow rejection")
	}

	var account Account
	readTestRecord(t, state, KeyForAccount(owner), &account)
	if account.Amount != 50000 {
		t.Fatal("owner was charged after fee-pool overflow")
	}

	var allowance Allowance
	readTestRecord(t, state, KeyForAllowance(owner, agent), &allowance)
	if allowance.MaxPerTx != 100 {
		t.Fatal("allowance was removed after fee-pool overflow")
	}
}

func TestDeliverMessageWithdrawFeePoolOverflow(t *testing.T) {
	contract, state := newAgentShieldTestContract(t)

	owner := make([]byte, 20)
	owner[0] = 1

	seedTestRecord(t, state, KeyForFeePool(1), &Pool{
		Id: 1, Amount: math.MaxUint64 - 500,
	})
	seedTestRecord(t, state, KeyForAccount(owner), &Account{
		Address: owner, Amount: 50000,
	})
	seedTestRecord(t, state, KeyForVault(owner), &Vault{
		OwnerAddress: owner, Balance: 100,
	})

	response := contract.DeliverMessageWithdraw(
		&MessageWithdraw{OwnerAddress: owner, Amount: 50}, 10000, "",
	)
	if response.Error == nil {
		t.Fatal("expected fee-pool overflow rejection")
	}

	var account Account
	readTestRecord(t, state, KeyForAccount(owner), &account)
	if account.Amount != 50000 {
		t.Fatal("owner balance changed after rejected withdrawal")
	}

	var vault Vault
	readTestRecord(t, state, KeyForVault(owner), &vault)
	if vault.Balance != 100 {
		t.Fatal("vault balance changed after rejected withdrawal")
	}
}

func TestDeliverMessageWithdrawOwnerBalanceOverflow(t *testing.T) {
	contract, state := newAgentShieldTestContract(t)

	owner := make([]byte, 20)
	owner[0] = 1

	seedTestRecord(t, state, KeyForFeePool(1), &Pool{Id: 1, Amount: 0})
	seedTestRecord(t, state, KeyForAccount(owner), &Account{
		Address: owner, Amount: math.MaxUint64 - 5000,
	})
	seedTestRecord(t, state, KeyForVault(owner), &Vault{
		OwnerAddress: owner, Balance: 20000,
	})

	response := contract.DeliverMessageWithdraw(
		&MessageWithdraw{OwnerAddress: owner, Amount: 10000}, 1000, "",
	)
	if response.Error == nil {
		t.Fatal("expected owner balance overflow rejection")
	}

	var account Account
	readTestRecord(t, state, KeyForAccount(owner), &account)
	if account.Amount != math.MaxUint64-5000 {
		t.Fatal("owner balance changed after rejected withdrawal")
	}

	var vault Vault
	readTestRecord(t, state, KeyForVault(owner), &vault)
	if vault.Balance != 20000 {
		t.Fatal("vault balance changed after rejected withdrawal")
	}
}

func TestDeliverMessageWithdrawTotalWithdrawnOverflow(t *testing.T) {
	contract, state := newAgentShieldTestContract(t)

	owner := make([]byte, 20)
	owner[0] = 1

	seedTestRecord(t, state, KeyForFeePool(1), &Pool{Id: 1, Amount: 0})
	seedTestRecord(t, state, KeyForAccount(owner), &Account{
		Address: owner, Amount: 50000,
	})
	seedTestRecord(t, state, KeyForVault(owner), &Vault{
		OwnerAddress:   owner,
		Balance:        100,
		TotalWithdrawn: math.MaxUint64 - 5,
	})

	response := contract.DeliverMessageWithdraw(
		&MessageWithdraw{OwnerAddress: owner, Amount: 10}, 1000, "",
	)
	if response.Error == nil {
		t.Fatal("expected total withdrawn overflow rejection")
	}

	var account Account
	readTestRecord(t, state, KeyForAccount(owner), &account)
	if account.Amount != 50000 {
		t.Fatal("owner balance changed after rejected withdrawal")
	}

	var vault Vault
	readTestRecord(t, state, KeyForVault(owner), &vault)
	if vault.Balance != 100 || vault.TotalWithdrawn != math.MaxUint64-5 {
		t.Fatal("vault state changed after rejected withdrawal")
	}
}

func TestDeliverMessageAgentSpendFeePoolOverflow(t *testing.T) {
	contract, state := newAgentShieldTestContract(t)

	owner := make([]byte, 20)
	owner[0] = 1
	agent := make([]byte, 20)
	agent[0] = 2
	recipient := make([]byte, 20)
	recipient[0] = 3

	seedTestRecord(t, state, KeyForFeePool(1), &Pool{
		Id: 1, Amount: math.MaxUint64 - 500,
	})
	seedTestRecord(t, state, KeyForAccount(agent), &Account{Address: agent, Amount: 50000})
	seedTestRecord(t, state, KeyForAccount(recipient), &Account{Address: recipient, Amount: 1000})
	seedTestRecord(t, state, KeyForVault(owner), &Vault{OwnerAddress: owner, Balance: 100000})
	seedTestRecord(t, state, KeyForAllowance(owner, agent), &Allowance{
		OwnerAddress: owner, AgentAddress: agent,
		MaxPerTx: 30000, WindowCap: 50000, WindowBlocks: 10, WindowStart: 100,
	})

	response := contract.DeliverMessageAgentSpend(
		&MessageAgentSpend{AgentAddress: agent, OwnerAddress: owner, ToAddress: recipient, Amount: 20000},
		10000, "", 105,
	)
	if response.Error == nil {
		t.Fatal("expected fee-pool overflow rejection")
	}

	assertSpendStateUnchanged(t, state, owner, agent, recipient, 100000, 50000, 1000, 0, 0, 0, math.MaxUint64-500)
}

func TestDeliverMessageAgentSpendRecipientBalanceOverflow(t *testing.T) {
	contract, state := newAgentShieldTestContract(t)

	owner := make([]byte, 20)
	owner[0] = 1
	agent := make([]byte, 20)
	agent[0] = 2
	recipient := make([]byte, 20)
	recipient[0] = 3

	seedTestRecord(t, state, KeyForFeePool(1), &Pool{Id: 1, Amount: 1000})
	seedTestRecord(t, state, KeyForAccount(agent), &Account{Address: agent, Amount: 50000})
	seedTestRecord(t, state, KeyForAccount(recipient), &Account{Address: recipient, Amount: math.MaxUint64 - 5})
	seedTestRecord(t, state, KeyForVault(owner), &Vault{OwnerAddress: owner, Balance: 100000})
	seedTestRecord(t, state, KeyForAllowance(owner, agent), &Allowance{
		OwnerAddress: owner, AgentAddress: agent,
		MaxPerTx: 30000, WindowCap: 50000, WindowBlocks: 10, WindowStart: 100,
	})

	response := contract.DeliverMessageAgentSpend(
		&MessageAgentSpend{AgentAddress: agent, OwnerAddress: owner, ToAddress: recipient, Amount: 20000},
		10000, "", 105,
	)
	if response.Error == nil {
		t.Fatal("expected recipient balance overflow rejection")
	}

	assertSpendStateUnchanged(t, state, owner, agent, recipient, 100000, 50000, math.MaxUint64-5, 0, 0, 0, 1000)
}

func TestDeliverMessageAgentSpendTotalSpentOverflow(t *testing.T) {
	contract, state := newAgentShieldTestContract(t)

	owner := make([]byte, 20)
	owner[0] = 1
	agent := make([]byte, 20)
	agent[0] = 2
	recipient := make([]byte, 20)
	recipient[0] = 3

	seedTestRecord(t, state, KeyForFeePool(1), &Pool{Id: 1, Amount: 1000})
	seedTestRecord(t, state, KeyForAccount(agent), &Account{Address: agent, Amount: 50000})
	seedTestRecord(t, state, KeyForAccount(recipient), &Account{Address: recipient, Amount: 1000})
	seedTestRecord(t, state, KeyForVault(owner), &Vault{OwnerAddress: owner, Balance: 100000})
	seedTestRecord(t, state, KeyForAllowance(owner, agent), &Allowance{
		OwnerAddress: owner, AgentAddress: agent,
		MaxPerTx: 30000, WindowCap: 50000, WindowBlocks: 10,
		WindowStart: 100, TotalSpent: math.MaxUint64 - 5,
	})

	response := contract.DeliverMessageAgentSpend(
		&MessageAgentSpend{AgentAddress: agent, OwnerAddress: owner, ToAddress: recipient, Amount: 20000},
		10000, "", 105,
	)
	if response.Error == nil {
		t.Fatal("expected total spent overflow rejection")
	}

	assertSpendStateUnchanged(t, state, owner, agent, recipient, 100000, 50000, 1000, 0, math.MaxUint64-5, 0, 1000)
}

func TestDeliverMessageAgentSpendSpendCountOverflow(t *testing.T) {
	contract, state := newAgentShieldTestContract(t)

	owner := make([]byte, 20)
	owner[0] = 1
	agent := make([]byte, 20)
	agent[0] = 2
	recipient := make([]byte, 20)
	recipient[0] = 3

	seedTestRecord(t, state, KeyForFeePool(1), &Pool{Id: 1, Amount: 1000})
	seedTestRecord(t, state, KeyForAccount(agent), &Account{Address: agent, Amount: 50000})
	seedTestRecord(t, state, KeyForAccount(recipient), &Account{Address: recipient, Amount: 1000})
	seedTestRecord(t, state, KeyForVault(owner), &Vault{OwnerAddress: owner, Balance: 100000})
	seedTestRecord(t, state, KeyForAllowance(owner, agent), &Allowance{
		OwnerAddress: owner, AgentAddress: agent,
		MaxPerTx: 30000, WindowCap: 50000, WindowBlocks: 10,
		WindowStart: 100, SpendCount: math.MaxUint64,
	})

	response := contract.DeliverMessageAgentSpend(
		&MessageAgentSpend{AgentAddress: agent, OwnerAddress: owner, ToAddress: recipient, Amount: 20000},
		10000, "", 105,
	)
	if response.Error == nil {
		t.Fatal("expected spend count overflow rejection")
	}

	assertSpendStateUnchanged(t, state, owner, agent, recipient, 100000, 50000, 1000, 0, 0, math.MaxUint64, 1000)
}

func assertSpendStateUnchanged(
	t *testing.T,
	state map[string][]byte,
	owner, agent, recipient []byte,
	vaultBalance, agentBalance, recipientBalance uint64,
	windowSpent, totalSpent, spendCount, feePoolBalance uint64,
) {
	t.Helper()

	var vault Vault
	readTestRecord(t, state, KeyForVault(owner), &vault)
	if vault.Balance != vaultBalance {
		t.Fatalf("vault changed: expected %d, got %d", vaultBalance, vault.Balance)
	}

	var agentAccount Account
	readTestRecord(t, state, KeyForAccount(agent), &agentAccount)
	if agentAccount.Amount != agentBalance {
		t.Fatalf("agent balance changed: expected %d, got %d", agentBalance, agentAccount.Amount)
	}

	var recipientAccount Account
	readTestRecord(t, state, KeyForAccount(recipient), &recipientAccount)
	if recipientAccount.Amount != recipientBalance {
		t.Fatalf("recipient balance changed: expected %d, got %d", recipientBalance, recipientAccount.Amount)
	}

	var allowance Allowance
	readTestRecord(t, state, KeyForAllowance(owner, agent), &allowance)
	if allowance.WindowSpent != windowSpent ||
		allowance.TotalSpent != totalSpent ||
		allowance.SpendCount != spendCount {
		t.Fatalf("allowance changed: window=%d total=%d count=%d",
			allowance.WindowSpent, allowance.TotalSpent, allowance.SpendCount)
	}

	var feePool Pool
	readTestRecord(t, state, KeyForFeePool(1), &feePool)
	if feePool.Amount != feePoolBalance {
		t.Fatalf("fee pool changed: expected %d, got %d", feePoolBalance, feePool.Amount)
	}
}
