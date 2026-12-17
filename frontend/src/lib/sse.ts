// @relation(SPEC-018)
export interface SSEEvent {
  event: string;
  data: string;
}

/**
 * Parses a Server-Sent Events (SSE) chunk stream from a Fetch Response and invokes
 * onEvent for each completed frame. Supports LF and CRLF delimiters, multi-line data,
 * and arbitrary network chunk boundaries.
 */
export async function readSSEStream(
  response: Response,
  onEvent: (ev: SSEEvent) => void,
): Promise<void> {
  if (!response.body) {
    throw new Error('SSE response body is empty');
  }

  const reader = response.body.getReader();
  const decoder = new TextDecoder();
  let buffer = '';
  let currentEvent = 'message';
  let dataLines: string[] = [];

  const flushEvent = () => {
    if (dataLines.length === 0) {
      currentEvent = 'message';
      return;
    }
    onEvent({
      event: currentEvent || 'message',
      data: dataLines.join('\n'),
    });
    currentEvent = 'message';
    dataLines = [];
  };

  const processLine = (rawLine: string) => {
    const line = rawLine.endsWith('\r') ? rawLine.slice(0, -1) : rawLine;
    if (line === '') {
      flushEvent();
      return;
    }
    if (line.startsWith(':')) {
      return;
    }
    const colonIdx = line.indexOf(':');
    const field = colonIdx === -1 ? line : line.slice(0, colonIdx);
    let value = colonIdx === -1 ? '' : line.slice(colonIdx + 1);
    if (value.startsWith(' ')) {
      value = value.slice(1);
    }
    if (field === 'event') {
      currentEvent = value;
    } else if (field === 'data') {
      dataLines.push(value);
    }
  };

  try {
    while (true) {
      const { value, done } = await reader.read();
      if (done) {
        break;
      }
      buffer += decoder.decode(value, { stream: true });
      let newlineIdx = buffer.indexOf('\n');
      while (newlineIdx !== -1) {
        const line = buffer.slice(0, newlineIdx);
        buffer = buffer.slice(newlineIdx + 1);
        processLine(line);
        newlineIdx = buffer.indexOf('\n');
      }
    }
    buffer += decoder.decode();
    if (buffer.length > 0) {
      for (const line of buffer.split('\n')) {
        processLine(line);
      }
    }
    flushEvent();
  } finally {
    reader.releaseLock();
  }
}

/**
 * Helper for JSON-encoded SSE payloads. Returns null if payload cannot be parsed.
 */
export function parseSSEJson<T>(data: string): T | null {
  try {
    return JSON.parse(data) as T;
  } catch {
    return null;
  }
}
