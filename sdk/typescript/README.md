# AgentShield TypeScript SDK

An independent TypeScript client and signing library for integrating applications and AI agents with AgentShield.

## Features

- Query AgentShield context, vaults, and allowances.
- Submit signed AgentShield transactions.
- Encode and sign all five AgentShield transaction types.
- Decrypt Canopy Go keystores locally.

## Requirements

- Node.js 20 or newer.
- A running AgentShield API.
- The corresponding Canopy network and AgentShield plugin.

## Build and test

Run from sdk/typescript:

- npm install
- npm run build
- npm test

## Client usage

Import AgentShieldClient from @agentshield/sdk.
Configure apiUrl and requestTimeoutMs when creating the client.
Use getContext(), getVaults(), and getAllowances() to query AgentShield.
Owner and agent filters are supported.

## Transaction signing

Supported transaction types:
- deposit
- set_allowance
- agent_spend
- revoke_allowance
- withdraw

Use signAgentShieldTransaction() to encode and sign transactions, then submit them through submitTransaction().

## Wallet and key security

The SDK provides unlockGoKeystore() for local Canopy Go keystore decryption.
Owner private keys must remain under owner control and must never be sent to an AI agent or the AgentShield API.
Agents should use their own private keys. Never log private keys or store them in browser storage.

## Numeric precision

The current API represents integer values as JSON numbers. JavaScript cannot exactly represent every uint64 value.
The SDK rejects unsafe integer values in API responses and validates transaction integer inputs as safe integers.
Full uint64 support requires a lossless API representation and corresponding SDK type changes.

## Verification status

TypeScript signing bytes have been compared byte-for-byte with the Go implementation for all five AgentShield transaction types using test fixtures.
This does not establish production readiness or complete browser-to-chain integration.
End-to-end integration, live invalid-signature rejection, independent security review, and deployment validation remain outstanding.

## Package status

This package is currently private and is not configured for public npm publication.
