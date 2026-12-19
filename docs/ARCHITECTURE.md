# AgentShield System Architecture

Last updated: 2026-12-18

## 1. Purpose

AgentShield is a spending-permission layer for AI agents.

Its purpose is to let an owner fund a controlled vault and authorize an AI agent to spend within explicit limits, without giving that agent access to the owner's wallet or unrestricted funds.

**Core principle: Give an AI agent a budget, not your wallet.**

The Canopy blockchain is the security enforcement layer. Applications, SDKs and backend services provide interfaces and orchestration. They must never replace on-chain validation.

## 2. Four-layer architecture

AgentShield is designed around four connected layers.

### Layer 1: AgentShield protocol on Canopy

**Status: Implemented locally and tested on a Canopy development chain.**

This is the foundation and security enforcement layer.

Responsibilities:
- Maintain owner vault balances.
- Store agent spending allowances.
- Validate deposits, allowance configuration, spending, revocation and withdrawals.
- Enforce per-transaction limits.
- Enforce rolling spending-window limits.
- Enforce allowance expiry.
- Reject spending when the vault or required agent fee balance is insufficient.
- Update vault and allowance state only when a spend passes validation.
- Expose read-only vault and allowance queries through the plugin query service.

The contract implementation is in `plugin/go/contract/agentshield.go`.

The protocol currently includes:
- Owner vault state.
- Agent allowance state.
- Deposit and withdrawal messages.
- Set-allowance and revoke-allowance messages.
- Agent-spend messages.
- Contract validation and delivery handlers.

The contract checks spending rules during transaction delivery. A submitted transaction is not proof of successful execution. Its committed result and resulting chain state must be checked.

### Layer 2: Standalone AgentShield application

**Status: Planned. Not yet implemented.**

This will be the owner-facing application, hosted under its own product URL.

Responsibilities:
- Connect an owner's supported Canopy wallet.
- Display vault balances and agent allowances.
- Create or select agents.
- Prepare deposits and allowance transactions.
- Let the owner review and sign transactions through the wallet.
- Display spending activity and transaction outcomes.
- Allow owners to revoke permissions and manage their vaults.

Security boundary:
- The application must not request or store the owner's raw private key.
- Owner transactions must be signed locally by an appropriate wallet.
- The application must not be able to override contract spending rules.
- Wallet connection and signing interfaces must be verified against the supported Canopy wallet before implementation claims are made.

### Layer 3: AgentShield developer SDK

**Status: Planned. Not yet implemented as an independent SDK.**

The SDK will provide a developer interface for connecting AI agents to AgentShield.

Expected responsibilities:
- Configure an agent's AgentShield connection.
- Identify the agent's own signing account.
- Read available allowance and vault information.
- Construct and submit authorized spending transactions.
- Retrieve transaction results and report failures.
- Make it easier for developers to integrate AgentShield into agent frameworks and applications.

Security boundary:
- The agent uses its own signing identity.
- The agent must never receive the owner's private key.
- The SDK must not be trusted to enforce spending limits.
- The Canopy contract remains authoritative for every spending decision.

The existing `agentctl` CLI is a local development utility. It is not the planned independent SDK.

### Layer 4: AgentShield API and backend

**Status: Planned as a dedicated product service.**

This layer will support the standalone application and agent integrations.

Expected responsibilities:
- Provide application-facing and agent-facing API interfaces.
- Proxy permitted blockchain and plugin queries.
- Retrieve vault, allowance and transaction information.
- Prepare transaction data where appropriate.
- Coordinate application and SDK workflows.
- Apply service-level authentication, authorization, rate limits and operational controls.
- Return clear transaction status and error information.

Security boundary:
- Never collect, store or transmit the owner's private key.
- Never sign owner transactions on the owner's behalf.
- Never treat a request from an agent as authorization to spend.
- Never report a transaction as successful merely because it was submitted.
- Never replace contract validation with backend-only checks.

The existing plugin query endpoints are not a complete AgentShield product API. The Canopy Builder Desk backend is also not the planned AgentShield backend.

## 3. Main transaction flows

### 3.1 Owner funding and authorization

1. The owner connects a supported Canopy wallet to the standalone application.
2. The application prepares a deposit transaction.
3. The owner reviews and signs the transaction locally.
4. The transaction is submitted to Canopy.
5. The contract processes the deposit and updates the owner's vault.
6. The owner prepares an allowance for a selected agent.
7. The owner signs the allowance transaction locally.
8. The contract validates and stores the allowance.

The owner controls funding and permission changes.

### 3.2 Agent spending

1. An AI agent requests a payment through an AgentShield integration.
2. The SDK or agent integration constructs a spending transaction.
3. The agent signs with its own account.
4. The transaction is submitted to Canopy.
5. The contract checks the allowance, expiry, per-transaction limit, spending-window limit, vault balance and required fee balance.
6. If every required check passes, the contract applies the payment and updates the relevant state.
7. If a required check fails, the spending operation is rejected and the payment state must remain unchanged.
8. The integration checks the committed transaction result and updated state before reporting the outcome.

An agent's ability to request a payment does not mean the payment is authorized.

### 3.3 Revocation

1. The owner prepares a revoke-allowance transaction.
2. The owner signs it through the supported wallet.
3. Canopy processes the transaction.
4. The contract removes the allowance.
5. Subsequent spending requests without a valid allowance must be rejected.

## 4. Trust boundaries and key management

| Component | Trust responsibility |
|---|---|
| Canopy blockchain and AgentShield contract | Authoritative spending-rule enforcement |
| Owner's wallet | Local signing of owner-authorized transactions |
| Standalone application | Owner interface and transaction review |
| Developer SDK | Agent-side transaction construction and integration |
| AgentShield backend | API orchestration and permitted data access |
| AI agent | Untrusted requester operating within granted permissions |

Private-key rules:

- The owner's private key stays under the owner's control in the wallet.
- The owner key must never be sent to an agent, browser application backend or hosted API.
- An agent uses its own signing identity, not the owner's identity.
- The backend does not become a custodian of owner funds.
- Contract rules, not frontend or backend decisions, determine whether a payment is authorized.

The current local CLI retrieves signing material from the local Canopy development keystore and signs inside the CLI process. This is a development workflow, not the target hosted application or production key-management design.

## 5. Current repository mapping

| Architecture component | Current implementation |
|---|---|
| Protocol and contract | `plugin/go/contract/agentshield.go` and related contract files |
| Plugin query service | `plugin/go/contract/rpc.go` |
| Plugin startup | `plugin/go/main.go` |
| Local development CLI | `plugin/go/cmd/agentctl/main.go` |
| Sample spending client | `examples/sample-agent/` |
| Product and setup overview | `AGENTSHIELD_README.md` |
| Demonstration procedure | `docs/DEMO_SCRIPT.md` |
| Verification record | `docs/VERIFICATION_STATUS.md` |

The plugin currently exposes:
- `GET /v1/query/vaults`
- `GET /v1/query/allowances`

These are read-only query endpoints. They do not constitute the complete future AgentShield API.

## 6. Canopy Builder Desk boundary

Canopy Builder Desk is a separate development workstation.

Its AgentShield Monitor reads vault and allowance information through backend-proxied plugin queries. It is useful for development visibility and diagnostics.

It is not:
- The standalone AgentShield application.
- The AgentShield protocol or contract.
- The developer SDK.
- The dedicated AgentShield product backend.
- The authority that approves or rejects spending.

The blockchain contract remains the enforcement layer.

## 7. Planned end-to-end system

The intended relationship is:

Owner wallet -> AgentShield application -> Canopy transaction
                                      -> AgentShield API -> Canopy queries

AI agent -> AgentShield SDK -> agent signing identity -> Canopy transaction

Canopy blockchain -> contract validation and state updates
                 -> plugin query service -> AgentShield API
                                        -> application and SDK clients

The diagram describes the intended architecture, not a claim that every component is already built.

## 8. Failure and security expectations

- Missing or revoked allowances must not authorize spending.
- Expired allowances must not authorize spending.
- Requests above the per-transaction limit must be rejected.
- Requests exceeding the spending-window cap must be rejected.
- Insufficient vault balance must prevent payment.
- Required agent transaction fees must be available.
- Failed spending operations must not partially update vault, allowance or recipient payment state.
- Client interfaces must distinguish transaction submission from confirmed execution.
- API outages must not weaken on-chain spending restrictions.
- Compromise of an agent must not grant access to the owner's wallet or funds outside its authorized vault allowance.

These are protocol and integration requirements. Production security still requires broader adversarial testing, operational controls and independent review.

## 9. Implementation status

| Layer | Status |
|---|---|
| Layer 1: Canopy protocol | Implemented locally; documented contract and test-chain evidence |
| Layer 2: Standalone application | Planned |
| Layer 3: Independent developer SDK | Planned |
| Layer 4: Dedicated AgentShield API/backend | Planned |
| Canopy Builder Desk monitor | Existing separate read-only development tool |

This document defines the intended architecture and records the boundary between implemented components and planned product layers. It does not claim production deployment, independent security audit or complete end-to-end integration.
