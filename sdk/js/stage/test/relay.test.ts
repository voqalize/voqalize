/**
 * When the holder's relay says hello on the avatar's sync channel
 * (`relayCall`, `src/extension/relay.ts`): only once a `sync` has come the
 * ordered way, then once a second until the server answers on the channel.
 * No browser: the peer connection and the client are fakes.
 */

import { afterEach, beforeEach, describe, expect, it as test, vi } from "vitest";

import { relayCall } from "../src/extension/relay";

type Handler = (...args: unknown[]) => void;

class FakeChannel {
  readyState = "open";
  sent: string[] = [];
  onmessage: ((e: { data: string }) => void) | null = null;
  send(text: string) {
    this.sent.push(text);
  }
  close() {
    this.readyState = "closed";
  }
}

class FakePc {
  channels: FakeChannel[] = [];
  createDataChannel() {
    const ch = new FakeChannel();
    this.channels.push(ch);
    return ch;
  }
  getReceivers() {
    return [];
  }
  async getStats() {
    return new Map();
  }
}

function fakeClient(pc: FakePc) {
  const handlers = new Map<string, Handler[]>();
  const transport = { pc };
  return {
    transport,
    on(event: string, fn: Handler) {
      handlers.set(event, [...(handlers.get(event) ?? []), fn]);
    },
    off(event: string, fn: Handler) {
      handlers.set(event, (handlers.get(event) ?? []).filter((h) => h !== fn));
    },
    emit(event: string, data: unknown) {
      for (const fn of handlers.get(event) ?? []) fn(data);
    },
  };
}

const HELLO = JSON.stringify({ type: "avatar", cmd: "hello" });
const orderedSync = { type: "avatar", cmd: "sync", ctx: "a", at_ms: 0, rtp: 4800, rate: 48000 };

beforeEach(() => {
  vi.useFakeTimers();
});
afterEach(() => {
  vi.useRealTimers();
});

describe("the relay's hello on the sync channel", () => {
  test("is not said while the channel is open but no sync has come the ordered way", () => {
    const pc = new FakePc();
    const client = fakeClient(pc);
    const relay = relayCall(client, () => {});
    client.emit("connected", {});
    vi.advanceTimersByTime(3000);
    expect(pc.channels).toHaveLength(1);
    expect(pc.channels[0]!.sent).toEqual([]);
    relay.stop();
  });

  test("follows the first ordered sync, repeats once a second, and stops when the server answers", () => {
    const pc = new FakePc();
    const client = fakeClient(pc);
    const relay = relayCall(client, () => {});
    client.emit("serverMessage", orderedSync);
    const ch = pc.channels[0]!;
    expect(ch.sent).toEqual([HELLO]);
    vi.advanceTimersByTime(500);
    expect(ch.sent).toHaveLength(1);
    vi.advanceTimersByTime(600);
    expect(ch.sent).toHaveLength(2);
    ch.onmessage!({ data: JSON.stringify({ type: "avatar", cmd: "sync", ctx: "a", at_ms: 1000, rtp: 52800, rate: 48000 }) });
    vi.advanceTimersByTime(3000);
    expect(ch.sent).toHaveLength(2);
    relay.stop();
  });

  test("a message that is not a sync does not start it", () => {
    const pc = new FakePc();
    const client = fakeClient(pc);
    const relay = relayCall(client, () => {});
    client.emit("serverMessage", { type: "avatar", cmd: "state", state: "LISTENING" });
    client.emit("serverMessage", { type: "avatar", cmd: "cues", ctx: "a", from_ms: 0, cues: [] });
    vi.advanceTimersByTime(3000);
    expect(pc.channels[0]!.sent).toEqual([]);
    relay.stop();
  });

  test("a reconnect starts again: the new connection waits for its own first sync", () => {
    const first = new FakePc();
    const client = fakeClient(first);
    const relay = relayCall(client, () => {});
    client.emit("serverMessage", orderedSync);
    expect(first.channels[0]!.sent).toEqual([HELLO]);

    const second = new FakePc();
    client.transport.pc = second;
    vi.advanceTimersByTime(3000);
    expect(second.channels).toHaveLength(1);
    expect(second.channels[0]!.sent).toEqual([]);
    client.emit("serverMessage", orderedSync);
    expect(second.channels[0]!.sent).toEqual([HELLO]);
    relay.stop();
  });
});
