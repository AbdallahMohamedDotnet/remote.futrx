import assert from "node:assert/strict";
import { test } from "vitest";
import {
  DAYTONA_ATTACH_REASON,
  DAYTONA_DELETE_NOTE,
  DAYTONA_FORK_REASON,
  runLocationService as service,
} from "@/modules/chat/services/runLocationService.ts";

test("an ordinary chat keeps every ability and has no sandbox", () => {
  const rules = service.rules({});
  assert.equal(rules.daytona, false);
  assert.equal(rules.applicationSurfaces, true);
  assert.equal(rules.composerExtensions, true);
  assert.equal(rules.skills, true);
  assert.equal(rules.attachReason, null);
  assert.equal(rules.agentSwitching, true);
  assert.equal(rules.rememberChoices, true);
  assert.equal(rules.workspaceFiles, true);
  assert.equal(rules.projectFolderEvents, true);
  assert.equal(rules.forkReason, null);
  assert.equal(rules.sandboxPath, null);
});

test("a chat in Daytona turns off what needs this server's copy of the project", () => {
  const rules = service.rules({ runLocation: "daytona", sandboxId: "sb/1" });
  assert.equal(rules.daytona, true);
  assert.equal(rules.applicationSurfaces, false);
  assert.equal(rules.composerExtensions, false);
  assert.equal(rules.skills, false);
  assert.equal(rules.attachReason, DAYTONA_ATTACH_REASON);
  assert.equal(rules.agentSwitching, false);
  assert.equal(rules.rememberChoices, false);
  assert.equal(rules.workspaceFiles, false);
  assert.equal(rules.projectFolderEvents, false);
  assert.equal(rules.forkReason, DAYTONA_FORK_REASON);
  assert.equal(rules.sandboxPath, "/settings/daytona/sandboxes/sb%2F1");
});

test("the sandbox page is offered only once the chat has a sandbox", () => {
  assert.equal(service.rules({ runLocation: "daytona" }).sandboxPath, null);
});

test("deleting says the sandbox stays only for a Daytona chat that has one", () => {
  assert.equal(
    service.deleteNote({ runLocation: "daytona", sandboxId: "sb" }),
    DAYTONA_DELETE_NOTE,
  );
  assert.equal(service.deleteNote({ runLocation: "daytona" }), null);
  assert.equal(service.deleteNote({ sandboxId: "sb" }), null);
  assert.match(DAYTONA_DELETE_NOTE, /not deleted and may keep costing money/);
});
