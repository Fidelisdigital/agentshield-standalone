# AgentShield: Two-Minute Demonstration

**Tagline:** Give an AI agent a budget, not your wallet.

**Demo environment:** Local Canopy test chain.

**Audience:** Developers, technical reviewers and potential users.

**Duration:** Approximately two minutes.

**Important:** This demonstration uses local test accounts and test-chain funds. It does not use real funds.

## 1. Opening: The problem (0:00–0:20)

**Say:**

"AI agents are becoming capable of performing tasks that require payments. But giving an autonomous agent unrestricted access to a wallet creates financial risk.

AgentShield solves a specific part of this problem. Instead of giving an agent unrestricted access to an owner's wallet, we give it a funded vault and enforceable spending permissions."

## 2. Explain the mechanism (0:20–0:45)

**Say:**

"The owner deposits funds into an AgentShield vault and defines an allowance for an agent.

That allowance can limit the amount spent per transaction, restrict spending over a block-based window and expire at a specified block height.

The agent signs a payment request with its own account. The blockchain contract checks the rules before updating the vault or paying the recipient."

## 3. Show an authorized payment (0:45–1:15)

**Show:** The AgentShield vault and allowance query results.

**Say:**

"In our local demonstration, the owner deposited 100,000 uCNPY into the vault and configured the agent with a maximum transaction amount of 30,000 uCNPY and a window spending cap of 50,000 uCNPY.

The agent requested a payment of 20,000 uCNPY. The payment succeeded.

The vault balance decreased from 100,000 to 80,000 uCNPY, and the recipient's balance increased by 20,000 uCNPY."

## 4. Show a rejected payment (1:15–1:45)

**Show:** The allowance and vault query results after the second request.

**Say:**

"Next, the agent requested 40,000 uCNPY. That exceeded its maximum transaction allowance of 30,000 uCNPY.

The request did not change the protected spending state. The vault remained at 80,000 uCNPY. The allowance spending counter remained at 20,000 uCNPY, and the recipient's balance remained unchanged."

**Technical note:** The CLI reported that the transaction was submitted. The rejection was established by comparing the resulting contract state, not by interpreting the CLI submission message as proof of acceptance.

## 5. Closing (1:45–2:00)

**Say:**

"That is the core idea behind AgentShield. The owner defines the spending authority, the agent makes payment requests, and the blockchain contract enforces the limits.

AgentShield is currently a local test-chain proof of concept. The next stages are the standalone application, developer SDK, API integration and further security validation.

The goal is simple: give AI agents the ability to pay for approved tasks without giving them unrestricted control over the owner's funds."

## 6. Presenter checklist

Before presenting:

- Confirm the local Canopy node is running.
- Confirm the Go plugin is responding.
- Confirm the AgentShield vault query works.
- Confirm the allowance query works.
- Open Canopy Builder Desk and navigate to AgentShield Monitor.
- Refresh the monitor and verify the displayed data.
- Have the successful and rejected payment results available.
- Explain that the demonstration uses local test-chain funds.
- Do not submit new transactions during the presentation unless intentionally running a fresh test.

## 7. Evidence and limitations

The successful payment was verified through resulting account and vault state.

The rejected overspend was verified by checking that the vault balance, allowance counters and recipient balance did not change.

The current CLI reports transaction submission and waits for blocks. It does not independently report the final contract execution result.

This demonstration does not establish production readiness, an independent security audit or compatibility with an external live network.

