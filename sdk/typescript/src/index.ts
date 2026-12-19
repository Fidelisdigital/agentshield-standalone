export { AgentShieldClient, AgentShieldApiError, normalizeAddress } from "./client.js";
export { normalizeApiUrl, validateTimeout } from "./config.js";
export { signAgentShieldTransaction, registerAgentShieldMessages } from "./transactions.js";
export { unlockGoKeystore } from "./wallet.js";

export type { AgentShieldConfig } from "./config.js";
export type {
  AgentShieldTransactionType,
  AgentShieldMessage,
  AgentShieldContext,
  SigningContext,
  SignedAgentShieldTransaction,
  TransactionSignature,
  DepositMessage,
  WithdrawMessage,
  SetAllowanceMessage,
  AgentSpendMessage,
  RevokeAllowanceMessage,
  VaultRecord,
  AllowanceRecord,
  VaultQueryResult,
  AllowanceQueryResult,
} from "./types.js";

export type { UnlockedWallet } from "./wallet.js";
