# AgentShield Development and Test Report

**Project:** AgentShield
**Product slogan:** Give an AI agent a budget, not your wallet.
**Report date:** December 25, 2026
**Repository:** https://github.com/Fidelisdigital/agentshield-standalone
**Test branch:** `demo/crypto-trading-agent`

---

## 1. Executive Summary

AgentShield is a spending-control application designed to let users fund and manage AI agents without giving those agents unrestricted access to their wallets.

The system is built around controlled vault funding, spending allowances, agent transactions, monitoring, and revocation.

During the December 2026 development and testing sessions, two major areas were demonstrated:

1. AgentShield on-chain spending-control functionality.
2. The AgentShield Trading paper-trading environment.

The Trading interface was also improved and verified through a successful production build, ESLint, and browser testing.

This report records the work demonstrated, the verification results, known limitations, and the proposed next development phase involving Canopy Builder Desk.

## 2. Product Overview

AgentShield is designed around the following workflow:

1. Connect an owner wallet.
2. Register or identify an agent.
3. Fund an AgentShield vault.
4. Configure the agent's spending allowance.
5. Allow the agent to make permitted transactions.
6. Monitor activity and spending.
7. Revoke allowances or withdraw funds when necessary.

The central principle is that an AI agent should operate within an assigned budget rather than receive unrestricted access to the owner's wallet.

### Main application capabilities

The AgentShield application includes the following areas:

- Overview
- Agents
- Vaults
- Activity
- Security
- Trading

The project also includes supporting API, plugin, and SDK components.

## 3. On-Chain Spending-Control Demonstration

A local isolated Canopy environment was used to demonstrate AgentShield's vault and allowance functionality.

### Test configuration

| Parameter | Demonstrated value |
|---|---:|
| Initial vault deposit | 200,000 uCNPY |
| Maximum per transaction | 30,000 uCNPY |
| Spending window cap | 50,000 uCNPY |
| Spending window | 100 blocks |
| Successful agent payments | 2 |
| Amount per successful payment | 20,000 uCNPY |
| Total successful spending | 40,000 uCNPY |
| Remaining vault balance | 160,000 uCNPY |

### Demonstrated operations

**Vault funding**

The owner deposited 200,000 uCNPY into the vault.

**Allowance configuration**

A spending allowance was configured with a maximum transaction amount of 30,000 uCNPY and a cumulative window cap of 50,000 uCNPY.

**Agent spending**

Two successful agent payments of 20,000 uCNPY each were demonstrated.

The resulting vault balance was 160,000 uCNPY, with 40,000 uCNPY spent.

**Spending-limit testing**

An additional spending attempt was made after cumulative spending reached 40,000 uCNPY. The observed application state did not change.

This is consistent with the configured spending cap, but the exact rejection reason was not conclusively established through transaction-status evidence. It should therefore be treated as an observed unsuccessful attempt rather than definitive proof of a particular rejection code.

**Allowance revocation**

The allowance was revoked, and the application subsequently displayed no active allowance for the agent.

A further spending attempt was made after revocation. The application state remained unchanged, but the transaction-status endpoint returned "transaction not found." This does not independently establish the exact on-chain rejection reason.

**State persistence**

The vault state was checked after a node restart. The demonstrated state remained available, including the 160,000 uCNPY vault balance and 200,000 uCNPY total deposited.

### Result

The demonstration established successful vault funding, allowance configuration, permitted agent spending, revocation, and state persistence.

Further negative-path transaction testing is still required before claiming comprehensive enforcement verification.

## 4. AgentShield Trading Paper Test

The Trading workspace was tested separately from the on-chain spending-control demonstration.

It is a local paper-trading environment that uses illustrative market prices and browser localStorage to maintain its simulated account state.

No real cryptocurrency was purchased or sold, and no live exchange was connected.

### Initial paper account

| Asset or metric | Initial value |
|---|---:|
| Portfolio equity | $45,481.00 |
| Available USDT | $25,000.00 |
| BTC holding | 0.180000 BTC |
| ETH holding | 2.400000 ETH |
| Demonstration BTC price | $67,250 |
| Demonstration ETH price | $3,490 |

### Four completed paper trades

| Test | Market | Action | Quantity or amount | Result |
|---|---|---|---:|---|
| 1 | BTC/USDT | Buy | $500 | Successful |
| 2 | BTC/USDT | Sell | $200 | Successful |
| 3 | ETH/USDT | Buy | $519 | Successful |
| 4 | ETH/USDT | Sell | 0.023440 ETH | Successful |

### Observed results

- BTC buy: approximately 0.007435 BTC acquired.
- BTC sell: approximately 0.00297398 BTC sold.
- ETH buy: approximately 0.148711 ETH acquired.
- ETH sell: 0.023440 ETH sold.
- Final displayed portfolio equity: $45,481.00.

The four order updates reconciled with the displayed simulated balances and trade history.

The portfolio equity remained constant because the demonstration used fixed illustrative prices.

### Trading interface improvements

The following user-interface improvements were implemented:

1. Added dismissible success and error notifications with a close button.
2. Cleared stale notifications when switching markets or changing Buy/Sell sides.
3. Cleared the order amount when switching markets or order sides to prevent confusion between USDT and asset quantities.
4. Standardized displayed trade quantity precision to eight decimal places.
5. Added hover, active, and keyboard-focus feedback to buttons.
6. Improved the visual indication of selected markets and order sides.

The existing paper account data and four completed trades were preserved during these changes.

The paper account was not reset.

## 5. Build and Code Verification

After the Trading interface changes, the frontend production build and ESLint checks were executed.

### Production build

Command:

`npm run build`

Result: PASSED.

The TypeScript build and Vite production build completed successfully.

A bundle-size warning was reported because the main JavaScript chunk exceeded 500 kB after minification. This warning did not prevent the build from completing.

### ESLint

Command:

`npm run lint`

Result: PASSED.

No ESLint errors were reported.

### Browser verification

The updated Trading interface was opened in the local browser.

The user confirmed that the interface improvements worked as expected.

## 6. GitHub Commit Record

The Trading implementation was committed and successfully pushed to the public AgentShield Standalone repository.

**Repository:**

https://github.com/Fidelisdigital/agentshield-standalone

**Branch:**

`demo/crypto-trading-agent`

**Commit:**

`cfa506f`

**Commit message:**

`test: complete AgentShield Trading paper test`

### Files included in the commit

- `app/src/Trading.tsx`
- `app/src/Trading.css`

The commit contained two files and 1,152 insertions.

The push to GitHub completed successfully, and the branch was configured to track its remote counterpart.

[View the commit on GitHub](https://github.com/Fidelisdigital/agentshield-standalone/commit/cfa506f)

The Trading implementation is therefore available for public inspection on the published branch.

## 7. Canopy Builder Desk Relationship

Canopy Builder Desk is a separate developer workstation intended for appchain inspection, diagnostics, and development workflows.

Repository:

https://github.com/Fidelisdigital/canopy-builder-desk

AgentShield and Builder Desk have complementary responsibilities.

### AgentShield

- User-facing spending-control application.
- Vault and allowance management.
- Agent activity and spending.
- Trading paper simulation.

### Builder Desk

- Appchain monitoring.
- Plugin diagnostics.
- State inspection.
- API testing and developer tools.

### Proposed integration

A future read-only AgentShield integration in Builder Desk could expose:

- AgentShield appchain health and block height.
- Vault balances.
- Active allowances.
- Agent spending activity.
- Transaction status.
- Trading simulation metrics and paper-order history.
- API and plugin connectivity.

The Trading environment currently stores its paper account data in browser localStorage. Builder Desk cannot automatically inspect that browser-local data.

A proper integration would require an explicit read-only API or other shared data interface.

This integration is a proposed development direction. It is not represented as completed functionality.

Builder Desk should remain a monitoring and diagnostic environment rather than receive wallet private keys or spending authority.

## 8. Known Limitations and Outstanding Verification

The completed demonstrations do not establish that AgentShield is production-ready.

The following areas require additional work and verification:

- Comprehensive negative-path transaction testing.
- Definitive on-chain rejection evidence for spending-limit and revoked-allowance attempts.
- Independent verification of browser-to-chain transaction flows.
- Invalid-signature and authorization failure testing.
- Security review and independent audit.
- Production deployment and operational testing.
- Live exchange integration, if pursued in the future.
- Persistent backend storage and API integration for Trading data, if required.
- Builder Desk read-only integration.

Paper trading must continue to be clearly distinguished from real exchange activity.

## 9. Recommended Next Development Steps

1. Preserve the completed Trading milestone and its GitHub history.
2. Continue rigorous negative-path testing of AgentShield spending controls.
3. Verify transaction rejection outcomes directly from authoritative chain state.
4. Complete browser-to-chain and signature verification.
5. Review the existing Builder Desk appchain architecture.
6. Design a read-only AgentShield monitoring integration.
7. Expand automated tests and security verification.
8. Update project documentation as additional capabilities are verified.

## 10. Conclusion

The December 2026 development session produced a demonstrated AgentShield spending-control workflow, four successful Trading paper trades, several Trading interface improvements, and successful frontend build and lint verification.

The Trading implementation was committed and published to the public AgentShield Standalone GitHub repository.

The work represents a meaningful development milestone. It should be understood as functional development and local testing evidence, not as a completed security audit or production-readiness certification.

**AgentShield: Give an AI agent a budget, not your wallet.**
