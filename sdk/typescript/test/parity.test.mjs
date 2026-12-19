import test from "node:test";
import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";

import { getSignBytesProtobuf } from "@canopynetwork/canopy-ts/crypto";
import { registerAgentShieldMessages } from "../dist/index.js";

const owner = "11".repeat(20);
const agent = "22".repeat(20);
const recipient = "33".repeat(20);

const context = {
  createdHeight: 1234,
  time: 1700000000,
  fee: 10000,
  memo: "phase13-parity",
  networkID: 1,
  chainID: 7,
};

const fixtures = {
  deposit: {
    ownerAddress: owner,
    amount: 123456,
  },
  set_allowance: {
    ownerAddress: owner,
    agentAddress: agent,
    maxPerTx: 500,
    windowCap: 5000,
    windowBlocks: 100,
    expiryHeight: 9000,
  },
  agent_spend: {
    agentAddress: agent,
    ownerAddress: owner,
    toAddress: recipient,
    amount: 250,
  },
  revoke_allowance: {
    ownerAddress: owner,
    agentAddress: agent,
  },
  withdraw: {
    ownerAddress: owner,
    amount: 750,
  },
};

test("TypeScript signing bytes exactly match Go for all AgentShield messages", () => {
  registerAgentShieldMessages();

  const go = spawnSync(
    "go",
    ["run", "./crypto/testdata/signbytes.go"],
    {
      cwd: "../../plugin/go",
      encoding: "utf8",
      timeout: 120000,
    },
  );

  assert.equal(
    go.status,
    0,
    `Go fixture failed:\n${go.stderr || go.stdout}`,
  );

  const goBytes = JSON.parse(go.stdout);

  for (const [type, msg] of Object.entries(fixtures)) {
    const tsBytes = getSignBytesProtobuf({
      type,
      msg,
      ...context,
    });

    const tsHex = Buffer.from(tsBytes).toString("hex");

    assert.equal(
      tsHex,
      goBytes[type],
      `${type}: TypeScript signing bytes differ from Go`,
    );
  }
});
