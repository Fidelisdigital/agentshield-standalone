import {
  CurveType,
  derivePublicKey,
  getSignBytesProtobuf,
  registerMessageType,
  signMessage,
} from "@canopynetwork/canopy-ts/crypto";

import type {
  AgentShieldMessage,
  AgentShieldTransactionType,
  SignedAgentShieldTransaction,
  SigningContext,
} from "./types.js";

type Message = Record<string, string | number>;

type Field =
  | { id: number; kind: "bytes"; key: string }
  | { id: number; kind: "uint64"; key: string };

function validateUint64(value: unknown, field: string): number {
  if (
    typeof value !== "number" ||
    !Number.isSafeInteger(value) ||
    value < 0
  ) {
    throw new Error(
      `${field} must be a non-negative JavaScript safe integer.`,
    );
  }

  return value;
}

function encodeVarint(value: number): number[] {
  let remaining = BigInt(validateUint64(value, "Protocol integer"));
  const output: number[] = [];

  while (remaining > 127n) {
    output.push(Number(remaining & 127n) | 128);
    remaining >>= 7n;
  }

  output.push(Number(remaining));
  return output;
}

function addressBytes(value: string): Uint8Array {
  const normalized = value.trim().replace(/^0x/i, "").toLowerCase();

  if (!/^[0-9a-f]{40}$/.test(normalized)) {
    throw new Error("Address must contain exactly 40 hexadecimal characters.");
  }

  const output = new Uint8Array(20);

  for (let index = 0; index < 20; index += 1) {
    output[index] = Number.parseInt(
      normalized.slice(index * 2, index * 2 + 2),
      16,
    );
  }

  return output;
}

function encodeMessage(message: Message, fields: Field[]): Uint8Array {
  const output: number[] = [];

  for (const field of fields) {
    const value = message[field.key];

    if (value === undefined || value === null) {
      throw new Error(`Missing transaction field: ${field.key}`);
    }

    if (field.kind === "bytes") {
      if (typeof value !== "string") {
        throw new Error(`${field.key} must be a hexadecimal address.`);
      }

      const bytes = addressBytes(value);
      output.push(
        (field.id << 3) | 2,
        ...encodeVarint(bytes.length),
        ...bytes,
      );
      continue;
    }

    const integer = validateUint64(value, field.key);

    if (integer !== 0) {
      output.push(field.id << 3, ...encodeVarint(integer));
    }
  }

  return new Uint8Array(output);
}

const definitions: Array<{
  txType: AgentShieldTransactionType;
  protoName: string;
  fields: Field[];
}> = [
  {
    txType: "deposit",
    protoName: "types.MessageDeposit",
    fields: [
      { id: 1, kind: "bytes", key: "ownerAddress" },
      { id: 2, kind: "uint64", key: "amount" },
    ],
  },
  {
    txType: "set_allowance",
    protoName: "types.MessageSetAllowance",
    fields: [
      { id: 1, kind: "bytes", key: "ownerAddress" },
      { id: 2, kind: "bytes", key: "agentAddress" },
      { id: 3, kind: "uint64", key: "maxPerTx" },
      { id: 4, kind: "uint64", key: "windowCap" },
      { id: 5, kind: "uint64", key: "windowBlocks" },
      { id: 6, kind: "uint64", key: "expiryHeight" },
    ],
  },
  {
    txType: "agent_spend",
    protoName: "types.MessageAgentSpend",
    fields: [
      { id: 1, kind: "bytes", key: "agentAddress" },
      { id: 2, kind: "bytes", key: "ownerAddress" },
      { id: 3, kind: "bytes", key: "toAddress" },
      { id: 4, kind: "uint64", key: "amount" },
    ],
  },
  {
    txType: "revoke_allowance",
    protoName: "types.MessageRevokeAllowance",
    fields: [
      { id: 1, kind: "bytes", key: "ownerAddress" },
      { id: 2, kind: "bytes", key: "agentAddress" },
    ],
  },
  {
    txType: "withdraw",
    protoName: "types.MessageWithdraw",
    fields: [
      { id: 1, kind: "bytes", key: "ownerAddress" },
      { id: 2, kind: "uint64", key: "amount" },
    ],
  },
];

let registered = false;

export function registerAgentShieldMessages(): void {
  if (registered) return;

  for (const definition of definitions) {
    registerMessageType(
      definition.txType,
      definition.protoName,
      (message: Message) => encodeMessage(message, definition.fields),
      (message: Message) => message,
    );
  }

  registered = true;
}

function validateMessage(
  type: AgentShieldTransactionType,
  message: AgentShieldMessage,
): Message {
  const msg = { ...message } as Message;

  const addressFields: Record<AgentShieldTransactionType, string[]> = {
    deposit: ["ownerAddress"],
    withdraw: ["ownerAddress"],
    set_allowance: ["ownerAddress", "agentAddress"],
    agent_spend: ["agentAddress", "ownerAddress", "toAddress"],
    revoke_allowance: ["ownerAddress", "agentAddress"],
  };

  for (const field of addressFields[type]) {
    if (typeof msg[field] !== "string") {
      throw new Error(`Missing transaction address: ${field}`);
    }
    addressBytes(msg[field] as string);
  }

  for (const [field, value] of Object.entries(msg)) {
    if (typeof value === "number") {
      validateUint64(value, field);
    }
  }

  const amountFields: Record<AgentShieldTransactionType, string[]> = {
    deposit: ["amount"],
    withdraw: ["amount"],
    set_allowance: ["maxPerTx", "windowCap", "windowBlocks", "expiryHeight"],
    agent_spend: ["amount"],
    revoke_allowance: [],
  };

  for (const field of amountFields[type]) {
    if (!(field in msg)) {
      throw new Error(`Missing transaction field: ${field}`);
    }

    validateUint64(msg[field], field);
  }

  if (type === "set_allowance") {
    if (
      (msg.maxPerTx as number) === 0 ||
      (msg.windowCap as number) === 0 ||
      (msg.windowBlocks as number) === 0 ||
      (msg.maxPerTx as number) > (msg.windowCap as number)
    ) {
      throw new Error("Allowance limits are invalid.");
    }
  }

  if (
    (type === "deposit" ||
      type === "withdraw" ||
      type === "agent_spend") &&
    (msg.amount as number) === 0
  ) {
    throw new Error("Transaction amount must be greater than zero.");
  }

  return msg;
}

export function signAgentShieldTransaction(
  type: AgentShieldTransactionType,
  message: AgentShieldMessage,
  privateKeyHex: string,
  context: SigningContext,
): SignedAgentShieldTransaction {
  if (!/^[0-9a-fA-F]{64}$/.test(privateKeyHex)) {
    throw new Error("Invalid BLS12-381 private key format.");
  }

  for (const [field, value] of Object.entries(context)) {
    if (field === "memo") continue;
    validateUint64(value, field);
  }

  if (typeof context.memo !== "string") {
    throw new Error("Transaction memo must be a string.");
  }

  const msg = validateMessage(type, message);
  registerAgentShieldMessages();

  const signBytes = getSignBytesProtobuf({
    type,
    msg,
    createdHeight: context.createdHeight,
    time: context.time,
    fee: context.fee,
    memo: context.memo,
    networkID: context.networkID,
    chainID: context.chainID,
  });

  return {
    type,
    msg,
    signature: {
      publicKey: derivePublicKey(privateKeyHex, CurveType.BLS12381),
      signature: signMessage(
        signBytes,
        privateKeyHex,
        CurveType.BLS12381,
      ),
    },
    time: context.time,
    createdHeight: context.createdHeight,
    fee: context.fee,
    memo: context.memo,
    networkID: context.networkID,
    chainID: context.chainID,
  };
}
