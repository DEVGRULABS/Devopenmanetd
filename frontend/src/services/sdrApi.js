async function request(path, options = {}) {
  const resp = await fetch(path, {
    credentials: 'include',
    headers: { 'Content-Type': 'application/json', ...(options.headers || {}) },
    ...options,
  });
  const body = await resp.json().catch(() => ({}));
  if (!resp.ok) {
    throw new Error(body.error || `SDR request failed (${resp.status})`);
  }
  return body;
}

export function fetchSdrStatus() {
  return request('/api/sdr/status');
}

export function startSdr(body) {
  return request('/api/sdr/start', { method: 'POST', body: JSON.stringify(body) });
}

export function stopSdr() {
  return request('/api/sdr/stop', { method: 'POST' });
}
