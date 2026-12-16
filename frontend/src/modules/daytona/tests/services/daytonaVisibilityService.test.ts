import assert from "node:assert/strict";
import { test } from "vitest";
import { daytonaVisibilityService } from "@/modules/daytona/services/daytonaVisibilityService.ts";
import type {
  DaytonaCan,
  DaytonaStatus,
} from "@/modules/daytona/models/daytona.ts";

const status = (
  overrides: Partial<Omit<DaytonaStatus, "can">> & {
    can?: Partial<DaytonaCan>;
  } = {},
): DaytonaStatus => {
  const { can, ...rest } = overrides;
  return {
    configured: true,
    enabled: true,
    reachable: true,
    ...rest,
    can: {
      manageConnection: false,
      viewAll: false,
      manageAll: false,
      create: false,
      manageImages: false,
      viewUsage: false,
      ...can,
    },
  };
};

const cases: [
  string,
  Parameters<typeof status>[0] | null,
  boolean,
  { showEntry: boolean; redirect: boolean },
][] = [
  [
    "unknown status, tab closed",
    null,
    false,
    { showEntry: false, redirect: false },
  ],
  [
    "unknown status, tab open",
    null,
    true,
    { showEntry: true, redirect: false },
  ],
  [
    "manager, not configured",
    { configured: false, can: { manageConnection: true } },
    false,
    { showEntry: true, redirect: false },
  ],
  [
    "other right, configured",
    { can: { create: true } },
    false,
    { showEntry: true, redirect: false },
  ],
  [
    "other right, not configured",
    { configured: false, can: { create: true } },
    false,
    { showEntry: false, redirect: false },
  ],
  [
    "no rights, configured, tab closed",
    {},
    false,
    { showEntry: false, redirect: false },
  ],
  [
    "no rights, configured, opened by link",
    {},
    true,
    { showEntry: true, redirect: false },
  ],
  [
    "no rights, not configured, opened by link",
    { configured: false },
    true,
    { showEntry: false, redirect: true },
  ],
];

for (const [name, input, tabOpen, expected] of cases) {
  test(`availability: ${name}`, () => {
    assert.deepEqual(
      daytonaVisibilityService.availability(
        input ? status(input) : null,
        tabOpen,
      ),
      expected,
    );
  });
}

test("frame: tabs follow rights and a single section shows no strip", () => {
  const only = daytonaVisibilityService.frame(status(), "sandboxes");
  assert.deepEqual(only.tabs, []);
  const many = daytonaVisibilityService.frame(
    status({ can: { manageImages: true, viewUsage: true } }),
    "images",
  );
  assert.deepEqual(
    many.tabs.map((tab) => tab.label),
    ["Sandboxes", "Images", "Usage"],
  );
});

test("frame: access, off notice and reachability", () => {
  const denied = daytonaVisibilityService.frame(status(), "usage");
  assert.equal(denied.access, "denied");
  assert.match(denied.denied, /permission/);
  assert.equal(
    daytonaVisibilityService.frame(
      status({ configured: false, can: { manageConnection: true } }),
      "sandboxes",
    ).access,
    "connect",
  );
  assert.equal(
    daytonaVisibilityService.frame(status({ configured: false }), "sandboxes")
      .access,
    "unavailable",
  );
  assert.equal(
    daytonaVisibilityService.frame(
      status({ configured: false, can: { manageConnection: true } }),
      "connection",
    ).access,
    "allowed",
  );
  const off = daytonaVisibilityService.frame(
    status({ enabled: false, can: { manageConnection: true } }),
    "sandboxes",
  );
  assert.equal(off.offNotice, true);
  assert.equal(off.canTurnOn, true);
  assert.equal(
    daytonaVisibilityService.frame(
      status({ enabled: false, can: { manageConnection: true } }),
      "connection",
    ).offNotice,
    false,
  );
  assert.equal(
    daytonaVisibilityService.frame(
      status({ reachable: false, reason: "timeout" }),
      "sandboxes",
    ).unreachable,
    "timeout",
  );
});
