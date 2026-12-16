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
