// The game is a few megabytes, many seconds on a slow connection, so the page shows how much of it
// has arrived.

// withProgress returns response with onProgress told of the bytes read so far, decompressed.
export function withProgress(response, onProgress) {
  if (!response.ok) {
    throw new Error(`HTTP ${response.status} for ${response.url}`);
  }
  let received = 0;
  const count = new TransformStream({
    transform(chunk, controller) {
      received += chunk.byteLength;
      onProgress(received);
      controller.enqueue(chunk);
    },
  });
  return new Response(response.body.pipeThrough(count), {
    headers: { 'Content-Type': response.headers.get('Content-Type') },
  });
}

// progressText is a percentage, or the megabytes received if total is not known.
export function progressText(received, total) {
  return total > 0
    ? `${Math.min(100, Math.floor((received * 100) / total))}%`
    : `${(received / 1e6).toFixed(1)} MB`;
}
