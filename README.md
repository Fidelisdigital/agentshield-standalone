# AgentShield

**Give an AI agent a budget, not your wallet.**

AgentShield is an on-chain spending-permission layer designed to restrict how autonomous software agents spend funds.

An owner deposits funds into an AgentShield vault and grants an agent a defined spending allowance. When the agent requests a payment, the AgentShield contract checks the request against the owner's rules before changing the vault or paying the recipient.

The blockchain contract is the enforcement layer. The application, CLI and SDK provide interfaces for interacting with it.

> **Project status:** Local test-chain proof of concept. This is not an audited or production-ready financial system.

## 1. The problem

An autonomous agent may need to purchase API access, computing resources, datasets or other services. Giving that agent unrestricted access to an owner's wallet creates unnecessary financial risk.

AgentShield separates an agent's ability to request payments from the owner's authority over funds.

The owner controls the vault and spending permissions. The agent can request payments only within the rules enforced by the contract.

## 2. How it works

1. The owner deposits funds into an AgentShield vault.
2. The owner creates an allowance for an agent.
3. The agent signs a spending transaction using its own account.
4. The AgentShield contract validates the request.
5. If every applicable rule passes, the contract updates the vault and pays the recipient.
6. If a rule fails, the protected spending state remains unchanged.

## 3. Contract spending controls

The contract currently enforces:

- Maximum amount per transaction.
- Spending cap over a block-based window.
- Allowance expiry height.
- Allowance revocation.
- Available vault balance.
- Agent transaction-fee balance.

A rejected spend must not change the protected vault balance or allowance spending counters.

## 4. Four-layer architecture

### Layer 1: AgentShield protocol

The Go contract runs as a Canopy blockchain plugin. It enforces deposits, allowances, spending rules, payments, revocation and withdrawals.

The blockchain contract is the security enforcement layer.

### Layer 2: Standalone application

The React and TypeScript user application is included in `app/`. It provides the AgentShield application interface and wallet interaction code. Full browser-to-chain transaction verification remains outstanding.

Owner transactions must be signed through the owner's wallet. The application must not expose or transfer private keys to a backend.

### Layer 3: Developer SDK

The independent TypeScript SDK is included in `sdk/typescript/`. It provides reusable developer functionality for AgentShield integrations. Its automated tests and signing-parity checks have passed locally.

An agent must not receive the owner's private key.

### Layer 4: API and backend

The Go API is included in `api/`. It provides backend services for application and agent interactions. The blockchain contract remains responsible for enforcing spending rules.

### Canopy Builder Desk

Canopy Builder Desk is a separate development workstation and read-only monitoring interface. It is not the AgentShield security layer or the planned standalone user application.

## 5. Repository structure

Important project locations:

- `api/` contains the Go API and its tests.
- `app/` contains the React and TypeScript application.
- `plugin/go/contract/` contains the AgentShield contract implementation and tests.
- `plugin/go/cmd/agentctl/` contains the local command-line client.
- `sdk/typescript/` contains the independent TypeScript SDK.
- `docs/` contains project documentation and demonstration material.
- `examples/` contains sample integration material.
- `project/` contains the fourteen-phase build plan and project progress.

## 6. Local development requirements

The current local development environment uses:

- Linux or WSL Ubuntu.
- Go 1.26.0.
- A local Canopy node.
- The Go plugin running alongside the node.
- The AgentShield CLI.

The local development endpoints currently use:

| Service | Default endpoint |
|---|---|
| Canopy RPC | `http://127.0.0.1:50002` |
| Canopy admin RPC | `http://127.0.0.1:50003` |
| Go plugin query RPC | `http://127.0.0.1:50010` |

These are local development defaults, not public production endpoints.

## 7. CLI commands

The local `agentctl` utility supports:

- `height`: show the current chain height.
- `balance <address>`: query an account balance.
- `send <from> <to> <amount>`: submit a normal transfer.
- `deposit <owner> <amount>`: deposit funds into a vault.
- `allow <owner> <agent> <maxPerTx> <windowCap> <windowBlocks> <expiryHeight|0>`: set an allowance.
- `spend <agent> <owner> <recipient> <amount>`: request an agent payment.
- `revoke <owner> <agent>`: revoke an allowance.
- `withdraw <owner> <amount>`: withdraw vault funds.
- `vaults [owner]`: query vaults.
- `allowances [owner] [agent]`: query allowances.

### CLI configuration flags

- `-pw`: local Canopy keystore password.
- `-fee`: transaction fee in uCNPY.
- `-rpc`: Canopy RPC endpoint.
- `-admin`: Canopy admin RPC endpoint.
- `-plugin`: plugin query endpoint.
- `-wait`: number of blocks to wait after transaction submission.

Run `./bin/agentctl -h` to see the current command help.

**Local testing security note:** The current CLI retrieves signing material from the local Canopy keystore and signs transactions inside the CLI process. This is a local development mechanism, not the intended architecture for a hosted application or production SDK.

Never place an owner's private key in a browser or send it to an AgentShield backend.

## 8. Query endpoints

The Go plugin exposes read-only HTTP query endpoints.

### Vault queries

`GET /v1/query/vaults`

Optional query parameters:

- `owner`: filter by owner address.
- `height`: query a specific block height.

Examples:

- `/v1/query/vaults`
- `/v1/query/vaults?owner=<hex-address>`
- `/v1/query/vaults?owner=<hex-address>&height=<block-height>`

### Allowance queries

`GET /v1/query/allowances`

Optional query parameters:

- `owner`: filter by owner address.
- `agent`: filter by agent address when an owner is also supplied.
- `height`: query a specific block height.

Examples:

- `/v1/query/allowances`
- `/v1/query/allowances?owner=<hex-address>`
- `/v1/query/allowances?owner=<hex-address>&agent=<hex-address>`
- `/v1/query/allowances?owner=<hex-address>&height=<block-height>`

An omitted height, or height `0`, queries the latest committed state. Responses contain the returned records and a count.

## 9. Testing

Run the following commands from the nested Go module:

- `cd plugin/go`
- `go test ./contract -count=1`
- `go test -race ./contract -count=1`
- `go vet ./...`
- `go build ./...`

The contract test suite covers successful operations and rejected cases, including:

- Missing allowances.
- Per-transaction spending limits.
- Block-window spending caps.
- Expired allowances.
- Insufficient vault funds.
- Insufficient agent fee balance.
- State preservation after rejected operations.

These are local development tests. Passing tests do not constitute an independent security audit.

## 10. Local demonstration

A local test-chain demonstration exercised this sequence:

1. Deposit funds into a vault.
2. Set an agent spending allowance.
3. Submit an authorized payment within the allowance.
4. Submit a payment above the maximum per-transaction limit.
5. Query the chain state to verify that the rejected request did not change the vault balance, allowance spending counters or recipient balance.

The demonstration used local test accounts and test-chain funds, not real funds.

**Important:** The CLI reports transaction submission and waits for blocks. Its submission message alone does not prove that the contract accepted a spend. Verify the resulting on-chain state when evaluating a transaction.

See the supporting documents:

- `docs/DEMO_SCRIPT.md`
- `docs/VERIFICATION_STATUS.md`

These documents are part of the Phase 10 packaging work.

## 11. Project roadmap

The current AgentShield build plan has fourteen phases:

- Phases 1–8: Environment, protocol, contract, query endpoints, binaries, local chain, CLI and security-rule tests.
- Phase 9: Canopy Builder Desk read-only monitoring.
- Phase 10: Packaging, README, demonstration script, sample agent and verification status.
- Phase 11: Four-layer architecture documentation (complete).
- Phase 12: Standalone AgentShield application.
- Phase 13: Independent TypeScript SDK (complete; 16 tests and five Go/TypeScript transaction parity checks passed).
- Phase 14: Transaction tracking and live API integration checks completed. Full end-to-end transaction and security validation remain outstanding.

The standalone application and SDK are implemented locally. Full end-to-end transaction verification and independent production security review remain outstanding.

## 12. Security and project status

AgentShield is an experimental local test-chain proof of concept.

The contract is intended to enforce spending restrictions on-chain. The frontend, backend, CLI and SDK must not be treated as substitutes for contract enforcement.

Before any production deployment, the system needs further work, including independent security review, robust transaction-result handling, integration testing, operational safeguards and a clearly documented deployment model.

