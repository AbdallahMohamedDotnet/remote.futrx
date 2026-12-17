import assert from "node:assert/strict";
import { afterEach, test, vi } from "vitest";
import { ApiError } from "@/core/errors/apiError.ts";
import { daytonaApi } from "@/modules/daytona/transport/http/daytonaApi.ts";

function respond(status: number, body?: unknown) {
  const fetchMock = vi.fn(async () =>
    status === 204
      ? new Response(null, { status })
      : new Response(JSON.stringify(body ?? {}), {
          status,
          headers: { "Content-Type": "application/json" },
        }),
  );
  vi.stubGlobal("fetch", fetchMock);
  return fetchMock;
}

function lastCall(fetchMock: ReturnType<typeof respond>) {
  const [url, init] = fetchMock.mock.calls[0] as unknown as [
    string,
    RequestInit,
  ];
  return { url, init, headers: new Headers(init.headers) };
}

afterEach(() => {
  vi.unstubAllGlobals();
});

test("the list sends scope, limit and cursor", async () => {
  const fetchMock = respond(200, { sandboxes: [] });
  await daytonaApi.list("all", { limit: 25, cursor: "a b" });
  const { url, init } = lastCall(fetchMock);
  assert.equal(url, "/api/daytona/sandboxes?scope=all&limit=25&cursor=a+b");
  assert.equal(init.method, "GET");
});

test("ids are encoded in the path", async () => {
  const fetchMock = respond(200, {});
  await daytonaApi.get("a/b c");
  assert.equal(lastCall(fetchMock).url, "/api/daytona/sandboxes/a%2Fb%20c");
});

test("create sends the body with an Idempotency-Key header", async () => {
  const fetchMock = respond(201, {});
  await daytonaApi.create(
    { name: "box", cpu: 1, memoryGiB: 2, diskGiB: 10 },
    "key-1",
  );
  const { url, init, headers } = lastCall(fetchMock);
  assert.equal(url, "/api/daytona/sandboxes");
  assert.equal(init.method, "POST");
  assert.equal(headers.get("Idempotency-Key"), "key-1");
  assert.equal(headers.get("Content-Type"), "application/json");
  assert.deepEqual(JSON.parse(init.body as string), {
    name: "box",
    cpu: 1,
    memoryGiB: 2,
    diskGiB: 10,
  });
});

test("actions post to their own path and delete accepts 204", async () => {
  const fetchMock = respond(200, {});
  await daytonaApi.act("sb", "resume");
  assert.equal(lastCall(fetchMock).url, "/api/daytona/sandboxes/sb/resume");
  const removal = respond(204);
  assert.equal(await daytonaApi.remove("sb"), undefined);
  assert.equal(lastCall(removal).init.method, "DELETE");
});

test("a server error keeps its message and status", async () => {
  respond(409, { error: "limit reached" });
  await assert.rejects(
    daytonaApi.get("sb"),
    (cause: unknown) =>
      cause instanceof ApiError &&
      cause.status === 409 &&
      cause.message === "limit reached",
  );
});

test("connection routes", async () => {
  const fetchMock = respond(200, {});
  await daytonaApi.saveConnection({ apiKey: "k" });
  const { url, init } = lastCall(fetchMock);
  assert.equal(url, "/api/daytona/connection");
  assert.equal(init.method, "PUT");
  const test = respond(200, {});
  await daytonaApi.testConnection();
  assert.equal(lastCall(test).url, "/api/daytona/connection/test");
});

test("a server without model keys, host keys or the secrets flag reads as empty and off", async () => {
  respond(200, { apiUrl: "u", keySet: true, instanceId: "i" });
  const connection = await daytonaApi.connection();
  assert.deepEqual(connection.modelKeys, []);
  assert.deepEqual(connection.sshHostKeys, []);
  respond(200, { enabled: true, network: {} });
  assert.equal((await daytonaApi.limits()).sendProjectSecrets, false);
  respond(200, { enabled: true, network: {}, sendProjectSecrets: true });
  assert.equal(
    (await daytonaApi.saveLimits({} as never)).sendProjectSecrets,
    true,
  );
});

test("model key and host key routes carry only what the contract names", async () => {
  const save = respond(200, {});
  await daytonaApi.saveModelKey("openai", "sk-1");
  assert.equal(lastCall(save).url, "/api/daytona/model-keys/openai");
  assert.equal(lastCall(save).init.method, "PUT");
  assert.deepEqual(JSON.parse(String(lastCall(save).init.body)), {
    apiKey: "sk-1",
  });

  const remove = respond(204);
  await daytonaApi.deleteModelKey("anthropic");
  assert.equal(lastCall(remove).url, "/api/daytona/model-keys/anthropic");
  assert.equal(lastCall(remove).init.method, "DELETE");

  const confirm = respond(200, {});
  const key = { host: "h", port: 2222, fingerprint: "SHA256:x" };
  await daytonaApi.confirmSshHostKey(key);
  assert.equal(lastCall(confirm).url, "/api/daytona/ssh-host-keys/confirm");
  assert.deepEqual(JSON.parse(String(lastCall(confirm).init.body)), key);
});

test("an empty 200 answer is a success and a refusal is still an error", async () => {
  vi.stubGlobal(
    "fetch",
    vi.fn(async () => new Response("", { status: 200 })),
  );
  await daytonaApi.confirmSshHostKey({ host: "h", port: 1, fingerprint: "f" });
  respond(409, { error: "changed" });
  await assert.rejects(
    daytonaApi.confirmSshHostKey({ host: "h", port: 1, fingerprint: "f" }),
    (cause) => cause instanceof ApiError && cause.status === 409,
  );
});

test("disconnecting returns the secrets Daytona kept, and none when the answer is empty", async () => {
  respond(200, { remainingSecrets: ["futrx-anthropic"] });
  assert.deepEqual(await daytonaApi.deleteConnection(), ["futrx-anthropic"]);
  respond(200, {});
  assert.deepEqual(await daytonaApi.deleteConnection(), []);
  respond(204);
  assert.deepEqual(await daytonaApi.deleteConnection(), []);
});

test("chat options ask for the project and fill in what an answer leaves out", async () => {
  const fetchMock = respond(200, { available: true });
  const options = await daytonaApi.chatOptions("a b");
  assert.equal(
    lastCall(fetchMock).url,
    "/api/daytona/chat-options?projectId=a%20b",
  );
  assert.equal(options.available, true);
  assert.deepEqual(options.providers, []);
  assert.equal(options.repository.dirty, false);
  assert.equal(options.sendsProjectSecrets, false);
});
