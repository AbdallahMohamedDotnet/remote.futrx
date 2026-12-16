import assert from "node:assert/strict";
import { test } from "vitest";
import { imageListService } from "@/modules/daytona/services/imageListService.ts";

const images = [
  { id: "1", name: "a", status: "ready", platform: true },
  { id: "2", name: "b", status: "ready", default: true },
];

test("allowed follows the list by name, and an empty list allows all", () => {
  assert.deepEqual(
    imageListService.rows(images, ["a"]).map((row) => row.allowed),
    [true, false],
  );
  assert.deepEqual(
    imageListService.rows(images, []).map((row) => row.allowed),
    [true, true],
  );
});

test("allowed is unknown when the limits could not be read", () => {
  const rows = imageListService.rows(images, null);
  assert.deepEqual(
    rows.map((row) => row.allowed),
    [null, null],
  );
  assert.equal(rows[1].isDefault, true);
});

test("the status starts with a capital letter", () => {
  assert.equal(imageListService.rows(images, null)[0].status, "Ready");
});
