const API_BASE = "http://127.0.0.1:8787";

async function request(path, options = {}) {
  const res = await fetch(`${API_BASE}${path}`, {
    headers: { "Content-Type": "application/json", ...(options.headers || {}) },
    ...options,
  });
  const text = await res.text();
  let body = null;
  if (text) {
    try {
      body = JSON.parse(text);
    } catch {
      body = text;
    }
  }
  return { ok: res.ok, status: res.status, body };
}

async function healthz() {
  const r = await fetch(`${API_BASE}/healthz`);
  return r.ok;
}

async function ingest(job) {
  return request("/api/jobs/ingest", { method: "POST", body: JSON.stringify(job) });
}

async function queueNext() {
  return request("/api/queue/next");
}

async function queueResult(payload) {
  return request("/api/queue/result", { method: "POST", body: JSON.stringify(payload) });
}

async function getCircuit() {
  return request("/api/circuit");
}

async function openCircuit(reason) {
  return request("/api/circuit/open", {
    method: "POST",
    body: JSON.stringify({ reason: reason || "manual" }),
  });
}

async function closeCircuit() {
  return request("/api/circuit/close", { method: "POST", body: "{}" });
}
