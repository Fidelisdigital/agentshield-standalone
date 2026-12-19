export interface AgentShieldConfig {
  apiUrl: string;
  requestTimeoutMs?: number;
}

export function normalizeApiUrl(value: string): string {
  const trimmed = value.trim();

  if (!trimmed) {
    throw new Error("AgentShield API URL is required.");
  }

  let parsed: URL;

  try {
    parsed = new URL(trimmed);
  } catch {
    throw new Error("AgentShield API URL must be a valid absolute URL.");
  }

  if (parsed.protocol !== "http:" && parsed.protocol !== "https:") {
    throw new Error("AgentShield API URL must use HTTP or HTTPS.");
  }

  return parsed.toString().replace(/\/+$/, "");
}

export function validateTimeout(value: number | undefined): number {
  const timeout = value ?? 10_000;

  if (!Number.isSafeInteger(timeout) || timeout < 1 || timeout > 120_000) {
    throw new Error("Request timeout must be between 1 and 120000 milliseconds.");
  }

  return timeout;
}
