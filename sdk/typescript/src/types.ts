export type AgentShieldTransactionType =
  | "deposit"
  | "set_allowance"
  | "agent_spend"
  | "revoke_allowance"
  | "withdraw";

export interface DepositMessage {
  ownerAddress: string;
  amount: number;
}

export interface WithdrawMessage {
  ownerAddress: string;
  amount: number;
}

export interface SetAllowanceMessage {
  ownerAddress: string;
  agentAddress: string;
  maxPerTx: number;
  windowCap: number;
  windowBlocks: number;
  expiryHeight: number;
}

export interface AgentSpendMessage {
  agentAddress: string;
  ownerAddress: string;
  toAddress: string;
  amount: number;
}

export interface RevokeAllowanceMessage {
  ownerAddress: string;
  agentAddress: string;
}

export type AgentShieldMessage =
  | DepositMessage
  | WithdrawMessage
  | SetAllowanceMessage
  | AgentSpendMessage
  | RevokeAllowanceMessage;

export interface SigningContext {
  createdHeight: number;
  time: number;
  fee: number;
  memo: string;
  networkID: number;
  chainID: number;
}

export interface TransactionSignature {
  publicKey: string;
  signature: string;
}

export interface SignedAgentShieldTransaction {
  type: AgentShieldTransactionType;
  msg: Record<string, string | number>;
  signature: TransactionSignature;
  time: number;
  createdHeight: number;
  fee: number;
  memo: string;
  networkID: number;
  chainID: number;
}

export interface AgentShieldContext {
  height: number;
  time: number;
  fee: number;
  networkID: number;
  chainID: number;
}

export interface VaultRecord {
  owner: string;
  balance: number;
  totalDeposited: number;
  totalWithdrawn: number;
}

export interface AllowanceRecord {
  owner: string;
  agent: string;
  maxPerTx: number;
  windowCap: number;
  windowBlocks: number;
  expiryHeight: number;
  windowStart: number;
  windowSpent: number;
  totalSpent: number;
  spendCount: number;
}

export interface VaultQueryResult {
  vaults: VaultRecord[];
  count: number;
}

export interface AllowanceQueryResult {
  allowances: AllowanceRecord[];
  count: number;
}
