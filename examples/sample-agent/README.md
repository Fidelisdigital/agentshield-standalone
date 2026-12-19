# AgentShield Sample Spending Client

This example demonstrates how a client can submit spending requests through the existing AgentShield CLI.

It is a deterministic CLI-based demonstration. It is not an AI model, production agent runtime or the future AgentShield SDK.

## What it demonstrates

The sample submits two requests:

| Request | Amount | Expected contract outcome |
|---|---:|---|
| Authorized payment | 20,000 uCNPY | Accepted when the allowance and vault permit it |
| Over-limit payment | 40,000 uCNPY | Rejected when maxPerTx is 30,000 uCNPY |

The example assumes an active allowance with:

- Maximum per transaction: 30,000 uCNPY
- Window spending cap: at least 20,000 uCNPY remaining
- A funded vault with enough balance
- An agent account with enough funds to pay transaction fees

## Requirements

- A running local Canopy node.
- The AgentShield Go plugin running.
- The repository's `bin/agentctl` executable.
- Existing owner, agent and recipient accounts in the local node keystore.
- An already funded vault and configured allowance.

The script does not create accounts, deposit funds or configure permissions.

## Configure the accounts

From the repository root, set the addresses:

```bash
export AGENTSHIELD_OWNER="OWNER_ADDRESS"
export AGENTSHIELD_AGENT="AGENT_ADDRESS"
export AGENTSHIELD_RECIPIENT="RECIPIENT_ADDRESS"
```

Replace the placeholder values with actual local test-chain addresses.

## Dry run

Run the sample without submitting transactions:

    ./examples/sample-agent/sample-agent.sh

## Execute the demonstration

To submit both spending requests:

    ./examples/sample-agent/sample-agent.sh --execute

The script requires you to type EXECUTE before submitting. It prompts for the local keystore password if AGENTSHIELD_KEYSTORE_PASSWORD is not set.

## Verify the outcome

After execution, inspect the contract state:

    ./bin/agentctl vaults "$AGENTSHIELD_OWNER"
    ./bin/agentctl allowances "$AGENTSHIELD_OWNER" "$AGENTSHIELD_AGENT"
    ./bin/agentctl balance "$AGENTSHIELD_RECIPIENT"

Do not treat a CLI submission message as proof that a payment succeeded. Compare the resulting vault, allowance and recipient state.

## Important limitations

- Use local test-chain funds only.
- The script submits real transactions when execution is confirmed.
- The successful request consumes allowance window budget. Repeated runs may fail when the remaining allowance is insufficient.
- The rejected request must be checked against resulting contract state.
- This example uses the local CLI and its keystore workflow. It is not a production SDK integration.
- Never place an owner's private key in an agent or expose it to a browser or backend.
