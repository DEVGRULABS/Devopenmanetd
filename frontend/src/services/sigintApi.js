async function request(path, options = {}) {
  const resp = await fetch(path, {
    credentials: 'include',
    headers: { 'Content-Type': 'application/json', ...(options.headers || {}) },
    ...options,
  });
  if (options.raw) return resp;
  const body = await resp.json().catch(() => ({}));
  if (!resp.ok) {
    throw new Error(body.error || `SIGINT request failed (${resp.status})`);
  }
  return body;
}

export function fetchIfaces() {
  return request('/api/sigint/ifaces');
}

export function fetchDrones() {
  return request('/api/sigint/drones');
}

export function fetchCapture() {
  return request('/api/sigint/capture');
}

export function startDrones(body) {
  return request('/api/sigint/drones/start', { method: 'POST', body: JSON.stringify(body) });
}

export function stopDrones() {
  return request('/api/sigint/drones/stop', { method: 'POST' });
}

export function fetchWardrive() {
  return request('/api/sigint/wardrive');
}

export function startWardrive(body) {
  return request('/api/sigint/wardrive/start', { method: 'POST', body: JSON.stringify(body) });
}

export function stopWardrive() {
  return request('/api/sigint/wardrive/stop', { method: 'POST' });
}

export function exportWardrive(format) {
  return request(`/api/sigint/wardrive/export?format=${format}`, { raw: true });
}
