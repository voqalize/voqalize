/**
 * How this demo's page wires to its backend: the agent id and the publishable
 * key, from Vite env vars, and the one request that starts a call. The same two
 * functions as every demo (see `docs/client/handshake`); the demo's own facts are
 * the `init` it sends.
 */

import type { APIRequest } from '@pipecat-ai/client-js';
import { connectApiBase } from '@voqalize/demo-kit';

export const demo = {
  apiBase: connectApiBase(),
  // Empty when unprovisioned: the control plane answers 401 and the gate shows it.
  agentId: (import.meta.env.VITE_AGENT_ID as string | undefined) ?? '',
  publishableKey: import.meta.env.VITE_PUBLISHABLE_KEY as string | undefined,
};

/**
 * The request that starts a call. `init` reaches the brain as `session.init`;
 * voice and language are the brain's, so no `config` is sent.
 */
export function connectRequest(init: Record<string, unknown>): APIRequest {
  return {
    endpoint: `${demo.apiBase}/sessions.connect`,
    // `Authorization` only: the client sets `Content-Type` itself, and a second
    // one arrives as `application/json, application/json`, which is not JSON.
    headers: new Headers({ Authorization: `Bearer ${demo.publishableKey ?? ''}` }),
    requestData: { agent_id: demo.agentId, init } as APIRequest['requestData'],
  };
}

/**
 * `sessions.connect` answers with the transport's argument; the one thing JSON
 * cannot carry is a `Headers`, so the session token's headers become one again.
 */
export function withRealHeaders(response: unknown) {
  const body = response as {
    webrtc_request_params?: { endpoint?: string; headers?: Record<string, string> };
    session_id?: string;
  };
  return {
    ...body,
    webrtc_request_params: {
      ...body.webrtc_request_params,
      headers: new Headers(body.webrtc_request_params?.headers ?? {}),
    },
  };
}
