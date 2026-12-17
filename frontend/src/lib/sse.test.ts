import { describe, expect, it } from 'vitest';
import { parseSSEJson, readSSEStream, type SSEEvent } from './sse';

function streamFromChunks(chunks: string[]): Response {
  const encoder = new TextEncoder();
  const stream = new ReadableStream<Uint8Array>({
    start(controller) {
      for (const c of chunks) {
        controller.enqueue(encoder.encode(c));
      }
      controller.close();
    },
  });
  return new Response(stream, {
    status: 200,
    headers: { 'Content-Type': 'text/event-stream' },
  });
}

describe('readSSEStream', () => {
  it('parses named SSE events split across arbitrary chunk boundaries', async () => {
    const res = streamFromChunks([
      'event: me',
      'ta\ndata: {"provider":"mock"}\n\nevent: del',
      'ta\ndata: {"text":"hello "}\n\n',
      'event: delta\r\ndata: {"text":"world"}\r\n\r\n',
      ': heartbeat comment\n\n',
      'event: done\ndata: {"reply":"hello world"}\n\n',
    ]);

    const events: SSEEvent[] = [];
    await readSSEStream(res, (ev) => events.push(ev));

    expect(events).toEqual([
      { event: 'meta', data: '{"provider":"mock"}' },
      { event: 'delta', data: '{"text":"hello "}' },
      { event: 'delta', data: '{"text":"world"}' },
      { event: 'done', data: '{"reply":"hello world"}' },
    ]);
  });

  it('joins multi-line data fields and safely parses JSON', async () => {
    const res = streamFromChunks(['data: line1\ndata: line2\n\n']);
    const events: SSEEvent[] = [];
    await readSSEStream(res, (ev) => events.push(ev));

    expect(events).toEqual([{ event: 'message', data: 'line1\nline2' }]);
    expect(parseSSEJson<{ ok: boolean }>('{"ok":true}')).toEqual({ ok: true });
    expect(parseSSEJson('invalid-json')).toBeNull();
  });
});
