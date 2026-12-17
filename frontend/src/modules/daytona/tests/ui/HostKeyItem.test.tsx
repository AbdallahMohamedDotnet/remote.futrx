import assert from "node:assert/strict";
import { test } from "vitest";
import type { ComponentChildren, VNode } from "preact";
import type { HostKeyEntry } from "@/modules/daytona/models/daytonaViews.ts";
import { HostKeyItem } from "@/modules/daytona/ui/HostKeyItem.tsx";

interface Node {
  type: string;
  props: Record<string, unknown>;
  text: string;
}

/** Runs function components so the whole tree is plain elements and text. */
function expand(child: ComponentChildren): Node[] {
  if (Array.isArray(child)) return child.flatMap(expand);
  if (child === null || child === undefined || typeof child === "boolean")
    return [];
  if (typeof child !== "object")
    return [{ type: "#text", props: {}, text: String(child) }];
  const vnode = child as VNode<Record<string, unknown>>;
  if (typeof vnode.type === "function")
    return expand(
      (vnode.type as (props: unknown) => ComponentChildren)(vnode.props),
    );
  const children = expand(vnode.props.children as ComponentChildren);
  return [
    {
      type: String(vnode.type),
      props: vnode.props,
      text: children.map((node) => node.text).join(""),
      children,
    } as Node,
  ];
}

function all(nodes: Node[]): Node[] {
  return nodes.flatMap((node) => [
    node,
    ...all(((node as { children?: Node[] }).children ?? []) as Node[]),
  ]);
}

const entry = (overrides: Partial<HostKeyEntry>): HostKeyEntry => ({
  id: "ssh.example:2222",
  host: "ssh.example",
  port: 2222,
  address: "ssh.example:2222",
  fingerprint: "SHA256:newnewnew",
  status: "confirmed",
  statusLabel: "Confirmed",
  ...overrides,
});

function render(item: HostKeyEntry, error?: string) {
  const [root] = expand(
    HostKeyItem({
      entry: item,
      disabled: false,
      busy: false,
      error,
      onConfirm: () => {},
    }),
  );
  const nodes = all([root]);
  return {
    root,
    nodes,
    text: root.text,
    buttons: nodes.filter((node) => node.type === "button"),
  };
}

test("a confirmed key is quiet and has no button", () => {
  const view = render(entry({}));
  assert.equal(view.buttons.length, 0);
  assert.equal(view.root.props.role, undefined);
  assert.match(view.text, /ssh\.example:2222/);
  assert.match(view.text, /Confirmed/);
  assert.match(view.text, /SHA256:newnewnew/);
});

test("a pending key says chats cannot run and offers to confirm", () => {
  const view = render(
    entry({ status: "pending", statusLabel: "Not confirmed" }),
  );
  assert.match(view.text, /Chats cannot run in Daytona until you confirm it\./);
  assert.equal(view.root.props.role, undefined);
  assert.deepEqual(
    view.buttons.map((button) => button.text),
    ["Confirm this key…"],
  );
  assert.match(String(view.buttons[0].props.class), /btn-secondary/);
});

test("a changed key is an alert with both fingerprints and a danger button", () => {
  const view = render(
    entry({
      status: "changed",
      statusLabel: "Changed",
      previousFingerprint: "SHA256:oldoldold",
    }),
  );
  assert.equal(view.root.type, "li");
  assert.equal(view.root.props.role, undefined);
  const alert = view.nodes.find((node) => node.props.role === "alert");
  assert.ok(alert);
  assert.match(alert.text, /This host key has changed/);
  assert.match(alert.text, /Chats in Daytona are blocked\./);
  assert.match(view.text, /This host key has changed/);
  assert.match(view.text, /Chats in Daytona are blocked\./);
  assert.match(view.text, /New fingerprint.*SHA256:newnewnew/);
  assert.match(view.text, /Previous fingerprint.*SHA256:oldoldold/);
  assert.deepEqual(
    view.buttons.map((button) => button.text),
    ["Confirm the new key…"],
  );
  assert.match(String(view.buttons[0].props.class), /btn-danger/);
  assert.doesNotMatch(String(view.buttons[0].props.class), /btn-primary/);
});

test("a refused confirmation shows the server text in the entry", () => {
  const view = render(
    entry({ status: "pending", statusLabel: "Not confirmed" }),
    "The host key changed meanwhile.",
  );
  assert.match(view.text, /The host key changed meanwhile\./);
});
