# AgentShield Authoritative Build Plan

Version: 1.0
Date: 2026-12-18

This is the authoritative AgentShield roadmap. It supersedes the earlier Phase 0–10 MVP plan. The older plan and all backups must be preserved.

## Product objective

Give an AI agent a budget, not your wallet.

AgentShield places owner-controlled funds in a chain-enforced vault and gives an agent a limited spending allowance. The Canopy blockchain enforces the spending rules. The agent does not receive the owner's private key.

## Architecture

1. Protocol: on-chain vaults, allowances and spending enforcement on Canopy.
2. Standalone application: owner-facing interface for wallets, agents, vaults, permissions and activity.
3. Developer SDK: tools for developers to connect agents to AgentShield.
4. API and backend: application and agent-facing services. It must not custody owner private keys.

Canopy Builder Desk remains a separate development workstation and read-only monitoring tool. It is not the AgentShield security layer or standalone application.

## Roadmap

| Phase | Scope | Status |
|---|---|---|
| 1 | Development environment and foundation | Complete |
| 2 | Protocol design and transaction model | Complete |
| 3 | Vault and allowance contract implementation | Complete |
| 4 | Spending validation and enforcement | Complete |
| 5 | Query endpoints and state inspection | Complete |
| 6 | CLI and transaction workflows | Complete |
| 7 | Local Canopy chain and plugin integration | Complete |
| 8 | Security-rule and contract testing | Complete |
| 9 | Canopy Builder Desk read-only AgentShield monitor | Complete |
| 10 | Packaging and presentation: README, two-minute demo, sample spending client, verified/unverified status | Complete with documented limitation: packaged sample live execution not separately verified |
| 11 | Four-layer architecture documentation | Complete |
| 12 | Standalone AgentShield application | Complete with documented validation limitations |
| 13 | Independent developer SDK | Complete: SDK build, 16 tests, five transaction parity checks and clean consumer installation passed |
| 14 | End-to-end integration and security readiness | Implementation and live API checks complete; full transaction and security validation remain |

## Phase 10 exit criteria

- A clear main README explains the product and local setup.
- A two-minute demonstration script explains the authorized and rejected payment.
- A sample spending client demonstrates a payment within allowance and a request rejected by contract rules.
- A verification document separates implemented and verified capabilities from unimplemented or unverified capabilities.
- An unfamiliar developer can follow the documentation and understand the demonstration.

Phase 10 is closed. The packaged sample's live execution was not separately verified; this limitation is documented in PROJECT_PROGRESS.md and docs/VERIFICATION_STATUS.md.

## Security principles

- Spending rules are enforced on-chain.
- Never expose or transmit the owner's private key to an agent, browser or backend.
- Owner transactions must be signed locally through an appropriate wallet.
- Agents use their own signing identity.
- Backend and frontend components must not replace contract enforcement.
- Local test-chain results must not be represented as production readiness.
- Do not claim an independent security audit unless one has actually occurred.

## Working rules

- Preserve all existing backups.
- Do not overwrite the superseded plan.
- Verify changes before marking milestones complete.
- Keep Canopy Builder Desk separate from the standalone AgentShield product.
- Do not claim production readiness, external network compatibility or real merchant payment capability without evidence.

## Phase 13 exit criteria

Phase 13 is closed. The independent TypeScript SDK builds, its 16 tests pass, Go/TypeScript sign-byte parity passes for all five transaction types, and a clean consumer installation verified its public exports.

## Phase 14 closure checkpoint

The API transaction-status handler is implemented and tested. The fresh API binary is deployed locally, and live health, context, hash-validation, node-lookup forwarding and frontend-proxy checks passed.

Phase 14 is closed for the implemented and verified local integration scope. This does not mean that the full browser-to-chain transaction journey, live invalid-signature rejection, independent security audit or production deployment is complete. Those remain explicitly unverified or outstanding.
