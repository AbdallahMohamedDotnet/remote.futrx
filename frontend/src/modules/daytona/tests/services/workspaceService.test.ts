import assert from "node:assert/strict";
import { afterEach, test, vi } from "vitest";
import { workspaceService } from "@/modules/daytona/services/workspaceService.ts";

afterEach(() => {
  vi.unstubAllGlobals();
});

test("workspace writes preserve empty files and encode paths", async () => {
  const request = vi.fn(async (url: string, init: RequestInit) => {
    assert.equal(url, "/api/daytona/sandboxes/a%23b/file?path=%2Fa%20%26%3F");
    assert.equal(init.method, "PUT");
    assert.equal(init.body, JSON.stringify({ content: "" }));
    return new Response(null, { status: 204 });
  });
  vi.stubGlobal("fetch", request);
  await workspaceService.write("a#b", "/a &?", "");
  await assert.rejects(workspaceService.write("a", "/b", "\0"));
  await assert.rejects(workspaceService.write("a", "/b", "é".repeat(524289)));
  assert.equal(request.mock.calls.length, 1);
});

test("private preview rejects expired or non-HTTPS links", async () => {
  for (const link of [
    { url: "https://example.test/", expiresAt: 1 },
    { url: "javascript:alert(1)", expiresAt: Date.now() + 60000 },
  ]) {
    vi.stubGlobal("fetch", async () => Response.json(link));
    await assert.rejects(workspaceService.preview("a", 3000));
  }
});

test("terminal strips shell colors and handles backspace", () => {
  assert.equal(
    workspaceService.transcript("\x1b[32m$\x1b[0m pwx\bd\r\n"),
    "$ pwd\n",
  );
});
