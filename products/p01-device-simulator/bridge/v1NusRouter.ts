// Protocol v1 GATT NUS / CBOR Router forwarding fragments and session frames to native C core
// (real nu54_frame.c + nu54_cbor.c + nu54_links.c + nu54_session.c inside nu54_fw_sim).

import { V1NusRequestSchema, type Result, type SimBridgeError } from "./protocolCodec.ts";
import type { CProcessClient, CV1NusReply } from "./cProcessClient.ts";

export interface V1NusHttpResponse {
  readonly status: number;
  readonly body: Record<string, unknown>;
}

export async function handleV1NusPayload(
  client: CProcessClient,
  rawObj: unknown,
): Promise<V1NusHttpResponse> {
  const parsed = V1NusRequestSchema.safeParse(rawObj);
  if (!parsed.success) {
    return {
      status: 400,
      body: { ok: false, error: "INVALID_V1_NUS_REQUEST", details: parsed.error.issues[0]?.message ?? "invalid" },
    };
  }

  const res: Result<CV1NusReply, SimBridgeError> = await client.v1Nus(parsed.data);
  if (!res.ok) {
    return {
      status: res.error.httpStatus,
      body: { ok: false, error: res.error.message },
    };
  }

  return {
    status: 200,
    body: {
      ...res.value,
    },
  };
}
