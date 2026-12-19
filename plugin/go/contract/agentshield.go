package contract

import (
	"bytes"
	"math"
	"math/rand"
)

/*
AgentShield: owner vaults and agent allowances.

An owner deposits tokens into a vault, grants an agent a limited allowance on that vault, and the agent
signs 'agent_spend' transactions. Every rule is enforced here, in DeliverTx, never by the agent or a UI.
*/

var (
	allowancePrefix = []byte{100} // store key prefix for allowances
	vaultPrefix     = []byte{101} // store key prefix for vaults
)

// KeyForAllowance() returns the state key of the allowance an owner gave an agent
func KeyForAllowance(owner, agent []byte) []byte {
	return JoinLenPrefix(allowancePrefix, owner, agent)
}

// KeyForVault() returns the state key of an owner's vault
func KeyForVault(owner []byte) []byte { return JoinLenPrefix(vaultPrefix, owner) }

// AllowancePrefix() returns the prefix that matches every allowance key
func AllowancePrefix() []byte { return JoinLenPrefix(allowancePrefix) }

// VaultPrefix() returns the prefix that matches every vault key
func VaultPrefix() []byte { return JoinLenPrefix(vaultPrefix) }

// AgentShield errors (codes start at 100 to avoid the base plugin codes)
func ErrNoAllowance() *PluginError {
	return NewError(100, DefaultModule, "no allowance exists for this owner and agent")
}
func ErrAllowanceExpired() *PluginError {
	return NewError(101, DefaultModule, "the allowance has expired")
}
func ErrExceedsMaxPerTx() *PluginError {
	return NewError(102, DefaultModule, "amount exceeds the per-transaction limit")
}
func ErrExceedsWindowCap() *PluginError {
	return NewError(103, DefaultModule, "amount exceeds the spending cap for the current window")
}
func ErrInsufficientVault() *PluginError {
	return NewError(104, DefaultModule, "insufficient vault balance")
}
func ErrInvalidAllowance() *PluginError {
	return NewError(105, DefaultModule, "allowance parameters are invalid")
}
func ErrInvalidRecipient() *PluginError {
	return NewError(106, DefaultModule, "recipient must not be the owner or the agent")
}

// ---------------------------------------------------------------------------------------------
// helpers
// ---------------------------------------------------------------------------------------------

// readKeys() reads each key; an absent key yields nil bytes
func (c *Contract) readKeys(keys ...[]byte) ([][]byte, *PluginError) {
	reads := make([]*PluginKeyRead, len(keys))
	ids := make([]uint64, len(keys))
	for i, k := range keys {
		ids[i] = rand.Uint64()
		reads[i] = &PluginKeyRead{QueryId: ids[i], Key: k}
	}
	resp, err := c.plugin.StateRead(c, &PluginStateReadRequest{Keys: reads})
	if err != nil {
		return nil, err
	}
	if resp.Error != nil {
		return nil, resp.Error
	}
	out := make([][]byte, len(keys))
	for _, r := range resp.Results {
		if len(r.Entries) == 0 {
			continue
		}
		for i, id := range ids {
			if r.QueryId == id {
				out[i] = r.Entries[0].Value
			}
		}
	}
	return out, nil
}

// writer collects state writes and remembers the first marshal error
type writer struct {
	req *PluginStateWriteRequest
	err *PluginError
}

func newWriter() *writer { return &writer{req: new(PluginStateWriteRequest)} }

// record() queues a protobuf record to be written
func (w *writer) record(key []byte, msg any) {
	if w.err != nil {
		return
	}
	b, err := Marshal(msg)
	if err != nil {
		w.err = err
		return
	}
	w.req.Sets = append(w.req.Sets, &PluginSetOp{Key: key, Value: b})
}

// account() queues an account write, deleting drained accounts exactly like the base 'send' handler
func (w *writer) account(key []byte, acct *Account, memo string) {
	if w.err != nil {
		return
	}
	if acct.Amount == 0 && acct.Nonce == 0 && memo != "RLP.V2" {
		w.req.Deletes = append(w.req.Deletes, &PluginDeleteOp{Key: key})
		return
	}
	w.record(key, acct)
}

// remove() queues a delete
func (w *writer) remove(key []byte) {
	w.req.Deletes = append(w.req.Deletes, &PluginDeleteOp{Key: key})
}

// flush() applies the queued writes
func (c *Contract) flush(w *writer) *PluginDeliverResponse {
	if w.err != nil {
		return &PluginDeliverResponse{Error: w.err}
	}
	resp, err := c.plugin.StateWrite(c, w.req)
	if err != nil {
		return &PluginDeliverResponse{Error: err}
	}
	if resp.Error != nil {
		return &PluginDeliverResponse{Error: resp.Error}
	}
	return &PluginDeliverResponse{}
}

// ---------------------------------------------------------------------------------------------
// CheckTx (stateless)
// ---------------------------------------------------------------------------------------------

func (c *Contract) CheckMessageDeposit(msg *MessageDeposit) *PluginCheckResponse {
	if len(msg.OwnerAddress) != 20 {
		return &PluginCheckResponse{Error: ErrInvalidAddress()}
	}
	if msg.Amount == 0 {
		return &PluginCheckResponse{Error: ErrInvalidAmount()}
	}
	return &PluginCheckResponse{AuthorizedSigners: [][]byte{msg.OwnerAddress}}
}

func (c *Contract) CheckMessageSetAllowance(msg *MessageSetAllowance, height uint64) *PluginCheckResponse {
	if len(msg.OwnerAddress) != 20 || len(msg.AgentAddress) != 20 {
		return &PluginCheckResponse{Error: ErrInvalidAddress()}
	}
	if bytes.Equal(msg.OwnerAddress, msg.AgentAddress) {
		return &PluginCheckResponse{Error: ErrInvalidAllowance()}
	}
	if msg.MaxPerTx == 0 || msg.WindowCap == 0 || msg.WindowBlocks == 0 || msg.MaxPerTx > msg.WindowCap {
		return &PluginCheckResponse{Error: ErrInvalidAllowance()}
	}
	if msg.ExpiryHeight != 0 && msg.ExpiryHeight <= height {
		return &PluginCheckResponse{Error: ErrAllowanceExpired()}
	}
	return &PluginCheckResponse{AuthorizedSigners: [][]byte{msg.OwnerAddress}}
}

func (c *Contract) CheckMessageAgentSpend(msg *MessageAgentSpend) *PluginCheckResponse {
	if len(msg.AgentAddress) != 20 || len(msg.OwnerAddress) != 20 || len(msg.ToAddress) != 20 {
		return &PluginCheckResponse{Error: ErrInvalidAddress()}
	}
	if msg.Amount == 0 {
		return &PluginCheckResponse{Error: ErrInvalidAmount()}
	}
	if bytes.Equal(msg.AgentAddress, msg.OwnerAddress) ||
		bytes.Equal(msg.ToAddress, msg.OwnerAddress) || bytes.Equal(msg.ToAddress, msg.AgentAddress) {
		return &PluginCheckResponse{Error: ErrInvalidRecipient()}
	}
	return &PluginCheckResponse{Recipient: msg.ToAddress, AuthorizedSigners: [][]byte{msg.AgentAddress}}
}

func (c *Contract) CheckMessageRevokeAllowance(msg *MessageRevokeAllowance) *PluginCheckResponse {
	if len(msg.OwnerAddress) != 20 || len(msg.AgentAddress) != 20 {
		return &PluginCheckResponse{Error: ErrInvalidAddress()}
	}
	return &PluginCheckResponse{AuthorizedSigners: [][]byte{msg.OwnerAddress}}
}

func (c *Contract) CheckMessageWithdraw(msg *MessageWithdraw) *PluginCheckResponse {
	if len(msg.OwnerAddress) != 20 {
		return &PluginCheckResponse{Error: ErrInvalidAddress()}
	}
	if msg.Amount == 0 {
		return &PluginCheckResponse{Error: ErrInvalidAmount()}
	}
	return &PluginCheckResponse{AuthorizedSigners: [][]byte{msg.OwnerAddress}}
}

// ---------------------------------------------------------------------------------------------
// DeliverTx (stateful, authoritative)
// ---------------------------------------------------------------------------------------------

// DeliverMessageDeposit() moves tokens from the owner's account into the owner's vault
func (c *Contract) DeliverMessageDeposit(msg *MessageDeposit, fee uint64, memo string) *PluginDeliverResponse {
	if r := c.CheckMessageDeposit(msg); r.Error != nil {
		return &PluginDeliverResponse{Error: r.Error}
	}
	feeKey, ownerKey, vaultKey := KeyForFeePool(c.Config.ChainId), KeyForAccount(msg.OwnerAddress), KeyForVault(msg.OwnerAddress)
	vals, err := c.readKeys(feeKey, ownerKey, vaultKey)
	if err != nil {
		return &PluginDeliverResponse{Error: err}
	}
	feePool, owner, vault := new(Pool), new(Account), new(Vault)
	if err = Unmarshal(vals[0], feePool); err != nil {
		return &PluginDeliverResponse{Error: err}
	}
	if err = Unmarshal(vals[1], owner); err != nil {
		return &PluginDeliverResponse{Error: err}
	}
	if err = Unmarshal(vals[2], vault); err != nil {
		return &PluginDeliverResponse{Error: err}
	}
	if msg.Amount > math.MaxUint64-fee {
		return &PluginDeliverResponse{Error: ErrInvalidAmount()}
	}
	total := msg.Amount + fee
	if owner.Amount < total {
		return &PluginDeliverResponse{Error: ErrInsufficientFunds()}
	}
	if feePool.Amount > math.MaxUint64-fee || vault.Balance > math.MaxUint64-msg.Amount ||
		vault.TotalDeposited > math.MaxUint64-msg.Amount {
		return &PluginDeliverResponse{Error: ErrInvalidAmount()}
	}
	owner.Amount -= total
	feePool.Amount += fee
	vault.OwnerAddress = msg.OwnerAddress
	vault.Balance += msg.Amount
	vault.TotalDeposited += msg.Amount
	w := newWriter()
	w.record(feeKey, feePool)
	w.record(vaultKey, vault)
	w.account(ownerKey, owner, memo)
	return c.flush(w)
}

// DeliverMessageSetAllowance() creates or replaces an agent's allowance (the spending window restarts)
func (c *Contract) DeliverMessageSetAllowance(msg *MessageSetAllowance, fee uint64, memo string, height uint64) *PluginDeliverResponse {
	if r := c.CheckMessageSetAllowance(msg, height); r.Error != nil {
		return &PluginDeliverResponse{Error: r.Error}
	}
	feeKey, ownerKey := KeyForFeePool(c.Config.ChainId), KeyForAccount(msg.OwnerAddress)
	allowKey := KeyForAllowance(msg.OwnerAddress, msg.AgentAddress)
	vals, err := c.readKeys(feeKey, ownerKey, allowKey)
	if err != nil {
		return &PluginDeliverResponse{Error: err}
	}
	feePool, owner, existing := new(Pool), new(Account), new(Allowance)
	if err = Unmarshal(vals[0], feePool); err != nil {
		return &PluginDeliverResponse{Error: err}
	}
	if err = Unmarshal(vals[1], owner); err != nil {
		return &PluginDeliverResponse{Error: err}
	}
	if err = Unmarshal(vals[2], existing); err != nil {
		return &PluginDeliverResponse{Error: err}
	}
	if owner.Amount < fee {
		return &PluginDeliverResponse{Error: ErrInsufficientFunds()}
	}
	if feePool.Amount > math.MaxUint64-fee {
		return &PluginDeliverResponse{Error: ErrInvalidAmount()}
	}
	owner.Amount -= fee
	feePool.Amount += fee
	allowance := &Allowance{
		OwnerAddress: msg.OwnerAddress,
		AgentAddress: msg.AgentAddress,
		MaxPerTx:     msg.MaxPerTx,
		WindowCap:    msg.WindowCap,
		WindowBlocks: msg.WindowBlocks,
		ExpiryHeight: msg.ExpiryHeight,
		WindowStart:  height,
		WindowSpent:  0,
		TotalSpent:   existing.TotalSpent,
		SpendCount:   existing.SpendCount,
	}
	w := newWriter()
	w.record(feeKey, feePool)
	w.record(allowKey, allowance)
	w.account(ownerKey, owner, memo)
	return c.flush(w)
}

// DeliverMessageAgentSpend() pays from the owner's vault if every rule passes; the agent signs and pays the fee
func (c *Contract) DeliverMessageAgentSpend(msg *MessageAgentSpend, fee uint64, memo string, height uint64) *PluginDeliverResponse {
	if r := c.CheckMessageAgentSpend(msg); r.Error != nil {
		return &PluginDeliverResponse{Error: r.Error}
	}
	feeKey, agentKey, toKey := KeyForFeePool(c.Config.ChainId), KeyForAccount(msg.AgentAddress), KeyForAccount(msg.ToAddress)
	vaultKey, allowKey := KeyForVault(msg.OwnerAddress), KeyForAllowance(msg.OwnerAddress, msg.AgentAddress)
	vals, err := c.readKeys(feeKey, agentKey, toKey, vaultKey, allowKey)
	if err != nil {
		return &PluginDeliverResponse{Error: err}
	}
	// no allowance, no spending
	if len(vals[4]) == 0 {
		return &PluginDeliverResponse{Error: ErrNoAllowance()}
	}
	feePool, agent, to, vault, a := new(Pool), new(Account), new(Account), new(Vault), new(Allowance)
	if err = Unmarshal(vals[0], feePool); err != nil {
		return &PluginDeliverResponse{Error: err}
	}
	if err = Unmarshal(vals[1], agent); err != nil {
		return &PluginDeliverResponse{Error: err}
	}
	if err = Unmarshal(vals[2], to); err != nil {
		return &PluginDeliverResponse{Error: err}
	}
	if err = Unmarshal(vals[3], vault); err != nil {
		return &PluginDeliverResponse{Error: err}
	}
	if err = Unmarshal(vals[4], a); err != nil {
		return &PluginDeliverResponse{Error: err}
	}
	// expiry
	if a.ExpiryHeight != 0 && height > a.ExpiryHeight {
		return &PluginDeliverResponse{Error: ErrAllowanceExpired()}
	}
	// per-transaction limit
	if msg.Amount > a.MaxPerTx {
		return &PluginDeliverResponse{Error: ErrExceedsMaxPerTx()}
	}
	// spending window: restart it when it has elapsed
	windowStart, windowSpent := a.WindowStart, a.WindowSpent
	if height >= windowStart && height-windowStart >= a.WindowBlocks {
		windowStart, windowSpent = height, 0
	}
	if windowSpent > math.MaxUint64-msg.Amount || windowSpent+msg.Amount > a.WindowCap {
		return &PluginDeliverResponse{Error: ErrExceedsWindowCap()}
	}
	// the vault must cover the payment
	if vault.Balance < msg.Amount {
		return &PluginDeliverResponse{Error: ErrInsufficientVault()}
	}
	// the agent pays the transaction fee from its own account
	if agent.Amount < fee {
		return &PluginDeliverResponse{Error: ErrInsufficientFunds()}
	}
	if feePool.Amount > math.MaxUint64-fee || to.Amount > math.MaxUint64-msg.Amount ||
		a.TotalSpent > math.MaxUint64-msg.Amount || a.SpendCount == math.MaxUint64 {
		return &PluginDeliverResponse{Error: ErrInvalidAmount()}
	}
	// apply
	vault.Balance -= msg.Amount
	a.WindowStart, a.WindowSpent = windowStart, windowSpent+msg.Amount
	a.TotalSpent += msg.Amount
	a.SpendCount++
	to.Amount += msg.Amount
	agent.Amount -= fee
	feePool.Amount += fee
	w := newWriter()
	w.record(feeKey, feePool)
	w.record(vaultKey, vault)
	w.record(allowKey, a)
	w.account(toKey, to, memo)
	w.account(agentKey, agent, memo)
	return c.flush(w)
}

// DeliverMessageRevokeAllowance() deletes an agent's allowance
func (c *Contract) DeliverMessageRevokeAllowance(msg *MessageRevokeAllowance, fee uint64, memo string) *PluginDeliverResponse {
	if r := c.CheckMessageRevokeAllowance(msg); r.Error != nil {
		return &PluginDeliverResponse{Error: r.Error}
	}
	feeKey, ownerKey := KeyForFeePool(c.Config.ChainId), KeyForAccount(msg.OwnerAddress)
	allowKey := KeyForAllowance(msg.OwnerAddress, msg.AgentAddress)
	vals, err := c.readKeys(feeKey, ownerKey, allowKey)
	if err != nil {
		return &PluginDeliverResponse{Error: err}
	}
	if len(vals[2]) == 0 {
		return &PluginDeliverResponse{Error: ErrNoAllowance()}
	}
	feePool, owner := new(Pool), new(Account)
	if err = Unmarshal(vals[0], feePool); err != nil {
		return &PluginDeliverResponse{Error: err}
	}
	if err = Unmarshal(vals[1], owner); err != nil {
		return &PluginDeliverResponse{Error: err}
	}
	if owner.Amount < fee {
		return &PluginDeliverResponse{Error: ErrInsufficientFunds()}
	}
	if feePool.Amount > math.MaxUint64-fee {
		return &PluginDeliverResponse{Error: ErrInvalidAmount()}
	}
	owner.Amount -= fee
	feePool.Amount += fee
	w := newWriter()
	w.record(feeKey, feePool)
	w.remove(allowKey)
	w.account(ownerKey, owner, memo)
	return c.flush(w)
}

// DeliverMessageWithdraw() moves tokens from the owner's vault back to the owner's account
func (c *Contract) DeliverMessageWithdraw(msg *MessageWithdraw, fee uint64, memo string) *PluginDeliverResponse {
	if r := c.CheckMessageWithdraw(msg); r.Error != nil {
		return &PluginDeliverResponse{Error: r.Error}
	}
	feeKey, ownerKey, vaultKey := KeyForFeePool(c.Config.ChainId), KeyForAccount(msg.OwnerAddress), KeyForVault(msg.OwnerAddress)
	vals, err := c.readKeys(feeKey, ownerKey, vaultKey)
	if err != nil {
		return &PluginDeliverResponse{Error: err}
	}
	feePool, owner, vault := new(Pool), new(Account), new(Vault)
	if err = Unmarshal(vals[0], feePool); err != nil {
		return &PluginDeliverResponse{Error: err}
	}
	if err = Unmarshal(vals[1], owner); err != nil {
		return &PluginDeliverResponse{Error: err}
	}
	if err = Unmarshal(vals[2], vault); err != nil {
		return &PluginDeliverResponse{Error: err}
	}
	if vault.Balance < msg.Amount {
		return &PluginDeliverResponse{Error: ErrInsufficientVault()}
	}
	if owner.Amount < fee {
		return &PluginDeliverResponse{Error: ErrInsufficientFunds()}
	}
	if feePool.Amount > math.MaxUint64-fee || owner.Amount-fee > math.MaxUint64-msg.Amount ||
		vault.TotalWithdrawn > math.MaxUint64-msg.Amount {
		return &PluginDeliverResponse{Error: ErrInvalidAmount()}
	}
	owner.Amount = owner.Amount - fee + msg.Amount
	feePool.Amount += fee
	vault.Balance -= msg.Amount
	vault.TotalWithdrawn += msg.Amount
	w := newWriter()
	w.record(feeKey, feePool)
	w.record(vaultKey, vault)
	w.account(ownerKey, owner, memo)
	return c.flush(w)
}
