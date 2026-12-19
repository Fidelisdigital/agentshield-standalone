import test from "node:test";
import assert from "node:assert/strict";

import {
  AgentShieldClient,
  AgentShieldApiError,
  normalizeAddress,
  normalizeApiUrl,
  validateTimeout,
} from "../dist/index.js";

const address = "a".repeat(40);

test("normalizes a valid address", () => {
  assert.equal(normalizeAddress(`0x${address.toUpperCase()}`), address);
});

test("rejects malformed addresses", () => {
  assert.throws(() => normalizeAddress("0x1234"), /40 hexadecimal/);
});

test("normalizes API URLs", () => {
  assert.equal(
    normalizeApiUrl(" http://127.0.0.1:8083/// "),
    "http://127.0.0.1:8083",
  );
});

test("rejects unsupported API URL protocols", () => {
  assert.throws(() => normalizeApiUrl("file:///tmp/api"), /HTTP or HTTPS/);
});

test("validates request timeout", () => {
  assert.equal(validateTimeout(undefined), 10_000);
  assert.throws(() => validateTimeout(0), /timeout/);
});

test("constructs a client without contacting the API", () => {
  const client = new AgentShieldClient({
    apiUrl: "http://127.0.0.1:8083",
  });

  assert.equal(client.apiUrl, "http://127.0.0.1:8083");
});

test("exposes structured API errors", () => {
  const error = new AgentShieldApiError("Rejected", 400, "invalid request");

  assert.equal(error.status, 400);
  assert.equal(error.responseBody, "invalid request");
  assert.equal(error.name, "AgentShieldApiError");
});

const originalFetch = globalThis.fetch;

function mockFetch(handler) {
  globalThis.fetch = handler;
}

function restoreFetch() {
  globalThis.fetch = originalFetch;
}

test("fetches context from the API", async () => {
  mockFetch(async (url) => {
    assert.equal(String(url), "http://127.0.0.1:8083/api/v1/context");
    return new Response(
      JSON.stringify({
        height: 100,
        time: 1700000000,
        fee: 10000,
        networkID: 1,
        chainID: 1,
      }),
      { status: 200 },
    );
  });

  try {
    const client = new AgentShieldClient({
      apiUrl: "http://127.0.0.1:8083",
    });

    const result = await client.getContext();
    assert.equal(result.height, 100);
    assert.equal(result.networkID, 1);
  } finally {
    restoreFetch();
  }
});

test("fetches vaults and normalizes the owner query", async () => {
  mockFetch(async (url) => {
    assert.match(String(url), /\/api\/v1\/vaults\?owner=/);
    assert.match(String(url), new RegExp(address));

    return Response.json({
      vaults: [{
        owner: address,
        balance: 5000,
        totalDeposited: 6000,
        totalWithdrawn: 1000,
      }],
      count: 1,
    });
  });

  try {
    const client = new AgentShieldClient({
      apiUrl: "http://127.0.0.1:8083",
    });

    const result = await client.getVaults(`0x${address.toUpperCase()}`);
    assert.equal(result.count, 1);
    assert.equal(result.vaults[0].balance, 5000);
  } finally {
    restoreFetch();
  }
});

test("fetches allowances with owner and agent filters", async () => {
  mockFetch(async (url) => {
    const parsed = new URL(String(url));
    assert.equal(parsed.pathname, "/api/v1/allowances");
    assert.equal(parsed.searchParams.get("owner"), address);
    assert.equal(parsed.searchParams.get("agent"), "b".repeat(40));

    return Response.json({
      allowances: [],
      count: 0,
    });
  });

  try {
    const client = new AgentShieldClient({
      apiUrl: "http://127.0.0.1:8083",
    });

    const result = await client.getAllowances(address, "b".repeat(40));
    assert.deepEqual(result, { allowances: [], count: 0 });
  } finally {
    restoreFetch();
  }
});

test("submits a signed transaction as JSON", async () => {
  const transaction = {
    type: "deposit",
    msg: { ownerAddress: address, amount: 500 },
    signature: {
      publicKey: "a".repeat(96),
      signature: "b".repeat(192),
    },
    time: 1700000000,
    createdHeight: 100,
    fee: 10000,
    memo: "",
    networkID: 1,
    chainID: 1,
  };

  mockFetch(async (url, options) => {
    assert.equal(
      String(url),
      "http://127.0.0.1:8083/api/v1/transactions",
    );
    assert.equal(options.method, "POST");
    assert.match(options.headers["Content-Type"], /application\/json/);
    assert.deepEqual(JSON.parse(options.body), transaction);

    return Response.json({ accepted: true });
  });

  try {
    const client = new AgentShieldClient({
      apiUrl: "http://127.0.0.1:8083",
    });

    const result = await client.submitTransaction(transaction);
    assert.deepEqual(result, { accepted: true });
  } finally {
    restoreFetch();
  }
});

test("rejects API errors with structured status and body", async () => {
  mockFetch(async () =>
    new Response("allowance rejected", { status: 400 }),
  );

  try {
    const client = new AgentShieldClient({
      apiUrl: "http://127.0.0.1:8083",
    });

    await assert.rejects(
      client.getContext(),
      (error) =>
        error instanceof AgentShieldApiError &&
        error.status === 400 &&
        error.responseBody === "allowance rejected",
    );
  } finally {
    restoreFetch();
  }
});

test("rejects unsafe integer values in API responses", async () => {
  mockFetch(async () =>
    new Response(
      '{"vaults":[{"owner":"' + address +
      '","balance":9007199254740993,"totalDeposited":0,"totalWithdrawn":0}],"count":1}',
      { status: 200 },
    ),
  );

  try {
    const client = new AgentShieldClient({
      apiUrl: "http://127.0.0.1:8083",
    });

    await assert.rejects(
      client.getVaults(),
      /unsafe integer.*JavaScript's safe integer range/i,
    );
  } finally {
    restoreFetch();
  }
});

test("rejects malformed JSON from the API", async () => {
  mockFetch(async () =>
    new Response("{invalid-json", { status: 200 }),
  );

  try {
    const client = new AgentShieldClient({
      apiUrl: "http://127.0.0.1:8083",
    });

    await assert.rejects(
      client.getContext(),
      /invalid JSON/i,
    );
  } finally {
    restoreFetch();
  }
});

test("enforces API request timeout", async () => {
  mockFetch((_url, options) =>
    new Promise((_resolve, reject) => {
      options.signal.addEventListener(
        "abort",
        () => reject(new Error("aborted")),
        { once: true },
      );
    }),
  );

  try {
    const client = new AgentShieldClient({
      apiUrl: "http://127.0.0.1:8083",
      requestTimeoutMs: 20,
    });

    await assert.rejects(
      client.getContext(),
      /request timed out/i,
    );
  } finally {
    restoreFetch();
  }
});
