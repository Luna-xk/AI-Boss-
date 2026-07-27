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

async function ingestBatch(jobs) {
  return request("/api/jobs/ingest-batch", {
    method: "POST",
    body: JSON.stringify({ jobs }),
  });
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

async function listMatches(status) {
  const q = encodeURIComponent(status || "pending_confirm");
  return request(`/api/matches?status=${q}`);
}

async function confirmMatches(ids) {
  return request("/api/matches/confirm", {
    method: "POST",
    body: JSON.stringify({ ids }),
  });
}

async function skipMatches(ids) {
  return request("/api/matches/skip", {
    method: "POST",
    body: JSON.stringify({ ids }),
  });
}

async function refilterMatches() {
  return request("/api/matches/refilter", { method: "POST", body: "{}" });
}

async function getConfig() {
  return request("/api/config");
}

async function putConfig(cfg) {
  return request("/api/config", { method: "PUT", body: JSON.stringify(cfg) });
}

async function getReportToday() {
  return request("/api/report/today");
}
