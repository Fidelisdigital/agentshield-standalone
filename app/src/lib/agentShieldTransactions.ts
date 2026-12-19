import {
  CurveType,
  derivePublicKey,
  getSignBytesProtobuf,
  registerMessageType,
  signMessage,
} from '@canopynetwork/canopy-ts/crypto'

export type AgentShieldTransactionType =
  | 'deposit'
  | 'set_allowance'
  | 'agent_spend'
  | 'revoke_allowance'
  | 'withdraw'

export type DepositMessage = {
  ownerAddress: string
  amount: number
}

export type SetAllowanceMessage = {
  ownerAddress: string
  agentAddress: string
  maxPerTx: number
  windowCap: number
  windowBlocks: number
  expiryHeight: number
}

export type AgentSpendMessage = {
  agentAddress: string
  ownerAddress: string
  toAddress: string
  amount: number
}

export type RevokeAllowanceMessage = {
  ownerAddress: string
  agentAddress: string
}

export type WithdrawMessage = {
  ownerAddress: string
  amount: number
}

type Message = Record<string, string | number>

type Field =
  | { id: number; kind: 'bytes'; key: string }
  | { id: number; kind: 'uint64'; key: string }

function addressBytes(value: string): Uint8Array {
  const normalized = value.replace(/^0x/, '').toLowerCase()

  if (!/^[0-9a-f]{40}$/.test(normalized)) {
    throw new Error('Address must contain exactly 40 hexadecimal characters.')
  }

  const bytes = new Uint8Array(20)
  for (let i = 0; i < 20; i++) {
    bytes[i] = Number.parseInt(normalized.slice(i * 2, i * 2 + 2), 16)
  }
  return bytes
}

function uint64Bytes(value: number): Uint8Array {
  if (!Number.isSafeInteger(value) || value < 0) {
    throw new Error('Transaction amounts and limits must be non-negative safe integers.')
  }

  let remaining = BigInt(value)
  const bytes: number[] = []

  while (remaining > 127n) {
    bytes.push(Number(remaining & 127n) | 128)
    remaining >>= 7n
  }

  bytes.push(Number(remaining))
  return new Uint8Array(bytes)
}

function encodeMessage(message: Message, fields: Field[]): Uint8Array {
  const output: number[] = []

  for (const field of fields) {
    const value = message[field.key]

    if (value === undefined || value === null) {
      throw new Error(`Missing transaction field: ${field.key}`)
    }

    if (field.kind === 'bytes') {
      const bytes = addressBytes(String(value))
      output.push((field.id << 3) | 2, ...uint64Bytes(bytes.length), ...bytes)
    } else {
      const encoded = uint64Bytes(Number(value))
      if (Number(value) !== 0) {
        output.push((field.id << 3), ...encoded)
      }
    }
  }

  return new Uint8Array(output)
}

function register(
  txType: AgentShieldTransactionType,
  typeName: string,
  fields: Field[],
) {
  registerMessageType(
    txType,
    typeName,
    (message: Message) => encodeMessage(message, fields),
    (message: Message) => message,
  )
}

let registered = false

export function registerAgentShieldMessages(): void {
  if (registered) return

  register('deposit', 'types.MessageDeposit', [
    { id: 1, kind: 'bytes', key: 'ownerAddress' },
    { id: 2, kind: 'uint64', key: 'amount' },
  ])

  register('set_allowance', 'types.MessageSetAllowance', [
    { id: 1, kind: 'bytes', key: 'ownerAddress' },
    { id: 2, kind: 'bytes', key: 'agentAddress' },
    { id: 3, kind: 'uint64', key: 'maxPerTx' },
    { id: 4, kind: 'uint64', key: 'windowCap' },
    { id: 5, kind: 'uint64', key: 'windowBlocks' },
    { id: 6, kind: 'uint64', key: 'expiryHeight' },
  ])

  register('agent_spend', 'types.MessageAgentSpend', [
    { id: 1, kind: 'bytes', key: 'agentAddress' },
    { id: 2, kind: 'bytes', key: 'ownerAddress' },
    { id: 3, kind: 'bytes', key: 'toAddress' },
    { id: 4, kind: 'uint64', key: 'amount' },
  ])

  register('revoke_allowance', 'types.MessageRevokeAllowance', [
    { id: 1, kind: 'bytes', key: 'ownerAddress' },
    { id: 2, kind: 'bytes', key: 'agentAddress' },
  ])

  register('withdraw', 'types.MessageWithdraw', [
    { id: 1, kind: 'bytes', key: 'ownerAddress' },
    { id: 2, kind: 'uint64', key: 'amount' },
  ])

  registered = true
}

export type SigningContext = {
  createdHeight: number
  time: number
  fee: number
  memo: string
  networkID: number
  chainID: number
}

export type SignedAgentShieldTransaction = {
  type: AgentShieldTransactionType
  msg: Message
  signature: {
    publicKey: string
    signature: string
  }
  time: number
  createdHeight: number
  fee: number
  memo: string
  networkID: number
  chainID: number
}

export function signAgentShieldTransaction(
  type: AgentShieldTransactionType,
  msg: Message,
  privateKeyHex: string,
  context: SigningContext,
): SignedAgentShieldTransaction {
  registerAgentShieldMessages()

  if (!/^[0-9a-fA-F]{64}$/.test(privateKeyHex)) {
    throw new Error('Invalid BLS12-381 private key format.')
  }

  for (const value of [
    context.createdHeight,
    context.time,
    context.fee,
    context.networkID,
    context.chainID,
  ]) {
    if (!Number.isSafeInteger(value) || value < 0) {
      throw new Error('Invalid transaction signing context.')
    }
  }

  const signBytes = getSignBytesProtobuf({
    type,
    msg,
    createdHeight: context.createdHeight,
    time: context.time,
    fee: context.fee,
    memo: context.memo,
    networkID: context.networkID,
    chainID: context.chainID,
  })

  return {
    type,
    msg,
    signature: {
      publicKey: derivePublicKey(privateKeyHex, CurveType.BLS12381),
      signature: signMessage(signBytes, privateKeyHex, CurveType.BLS12381),
    },
    time: context.time,
    createdHeight: context.createdHeight,
    fee: context.fee,
    memo: context.memo,
    networkID: context.networkID,
    chainID: context.chainID,
  }
}
