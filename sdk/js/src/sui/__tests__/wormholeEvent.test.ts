import { expect, test } from "@jest/globals";
import { SuiTransactionBlockResponse } from "@mysten/sui.js";
import { getEmitterAddressAndSequenceFromResponseSui } from "../utils";

const corePackageId = "0x" + "ab".repeat(32);
const messageType = `${corePackageId}::publish_message::WormholeMessage`;

function response(events: { type: string; sender: string; sequence: string }[]) {
  return {
    events: events.map((e) => ({
      type: e.type,
      parsedJson: { sender: e.sender, sequence: e.sequence },
    })),
  } as unknown as SuiTransactionBlockResponse;
}

const senderA = "0x" + "11".repeat(32);
const senderB = "0x" + "22".repeat(32);

test("returns emitter and sequence for a single Wormhole message event", () => {
  const result = getEmitterAddressAndSequenceFromResponseSui(
    corePackageId,
    response([{ type: messageType, sender: senderA, sequence: "7" }])
  );
  expect(result).toEqual({ emitterAddress: "11".repeat(32), sequence: "7" });
});

test("rejects a transaction that publishes more than one Wormhole message", () => {
  expect(() =>
    getEmitterAddressAndSequenceFromResponseSui(
      corePackageId,
      response([
        { type: messageType, sender: senderA, sequence: "7" },
        { type: messageType, sender: senderB, sequence: "8" },
      ])
    )
  ).toThrow("expected one");
});

test("rejects a transaction with no Wormhole message event", () => {
  expect(() =>
    getEmitterAddressAndSequenceFromResponseSui(corePackageId, response([]))
  ).toThrow("event type not found");
});
