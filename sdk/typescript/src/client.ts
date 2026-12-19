import { normalizeApiUrl, validateTimeout } from "./config.js";
import type { AgentShieldConfig } from "./config.js";
import type {
  AgentShieldContext,
  AllowanceQueryResult,
  SignedAgentShieldTransaction,
  VaultQueryResult,
} from "./types.js";


function assertSafeJsonIntegers(value: unknown, path = "response"): void {
  if (typeof value === "number") {
    if (Number.isInteger(value) && !Number.isSafeInteger(value)) {
      throw new Error(
        `AgentShield API returned an unsafe integer at ${path}. ` +
        "The value exceeds JavaScript's safe integer range.",
      );
    }
    return;
  }

  if (Array.isArray(value)) {
    value.forEach((item, index) =>
      assertSafeJsonIntegers(item, `${path}[${index}]`),
    );
    return;
  }

  if (value !== null && typeof value === "object") {
    for (const [key, item] of Object.entries(value)) {
      assertSafeJsonIntegers(item, `${path}.${key}`);
    }
  }
}

export class AgentShieldApiError extends Error {
  readonly status: number;
  readonly responseBody: string;

  constructor(message: string, status: number, responseBody: string) {
    super(message);
    this.name = "AgentShieldApiError";
    this.status = status;
    this.responseBody = responseBody;
  }
}

export class AgentShieldClient {
  readonly apiUrl: string;
  private readonly timeoutMs: number;

  constructor(config: AgentShieldConfig) {
    this.apiUrl = normalizeApiUrl(config.apiUrl);
    this.timeoutMs = validateTimeout(config.requestTimeoutMs);
  }

  private async request<T>(
    path: string,
    init: RequestInit = {},
  ): Promise<T> {
    const controller = new AbortController();
    const timeout = setTimeout(() => controller.abort(), this.timeoutMs);

    try {
      const response = await fetch(`${this.apiUrl}${path}`, {
        ...init,
        signal: controller.signal,
        headers: {
          Accept: "application/json",
          ...(init.body ? { "Content-Type": "application/json" } : {}),
          ...init.headers,
        },
      });

      const body = await response.text();

      if (!response.ok) {
        throw new AgentShieldApiError(
          `AgentShield API request failed with HTTP ${response.status}.`,
          response.status,
          body.slice(0, 4096),
        );
      }

      let parsed: unknown;

      try {
        parsed = JSON.parse(body);
      } catch {
        throw new Error("AgentShield API returned invalid JSON.");
      }

      assertSafeJsonIntegers(parsed);
      return parsed as T;
    } catch (error) {
      if (error instanceof AgentShieldApiError) {
        throw error;
      }

      if (controller.signal.aborted) {
        throw new Error("AgentShield API request timed out.");
      }

      throw error;
    } finally {
      clearTimeout(timeout);
    }
  }

  async getContext(): Promise<AgentShieldContext> {
    return this.request<AgentShieldContext>("/api/v1/context");
  }

  async getVaults(owner?: string): Promise<VaultQueryResult> {
    const query = new URLSearchParams();

    if (owner) {
      query.set("owner", normalizeAddress(owner));
    }

    const suffix = query.size ? `?${query.toString()}` : "";
    return this.request<VaultQueryResult>(`/api/v1/vaults${suffix}`);
  }

  async getAllowances(
    owner?: string,
    agent?: string,
  ): Promise<AllowanceQueryResult> {
    const query = new URLSearchParams();

    if (owner) {
      query.set("owner", normalizeAddress(owner));
    }

    if (agent) {
      query.set("agent", normalizeAddress(agent));
    }

    const suffix = query.size ? `?${query.toString()}` : "";
    return this.request<AllowanceQueryResult>(`/api/v1/allowances${suffix}`);
  }

  async submitTransaction(
    transaction: SignedAgentShieldTransaction,
  ): Promise<unknown> {
    return this.request<unknown>("/api/v1/transactions", {
      method: "POST",
      body: JSON.stringify(transaction),
    });
  }
}

export function normalizeAddress(value: string): string {
  const normalized = value.trim().replace(/^0x/i, "").toLowerCase();

  if (!/^[0-9a-f]{40}$/.test(normalized)) {
    throw new Error("Address must contain exactly 40 hexadecimal characters.");
  }

  return normalized;
}
