const API_BASE = "http://127.0.0.1:8787";

async function api(path, opts = {}) {
  const url = path.startsWith("http") ? path : `${API_BASE}${path}`;
  const headers = Object.assign({}, opts.headers || {});
  let body = opts.body;

  if (body && !(body instanceof FormData) && typeof body === "object") {
    headers["Content-Type"] = "application/json";
    body = JSON.stringify(body);
  }

  const res = await fetch(url, Object.assign({}, opts, { headers, body }));
  const text = await res.text();
  let data = null;
  if (text) {
    try {
      data = JSON.parse(text);
    } catch {
      data = text;
    }
  }
  if (!res.ok) {
    const msg =
      (data && typeof data === "object" && (data.error || data.code)) ||
      text ||
      res.statusText;
    const err = new Error(String(msg));
    err.status = res.status;
    err.data = data;
    throw err;
  }
  return data;
}

function splitCSV(value) {
  return String(value || "")
    .split(/[,，\n]/)
    .map((s) => s.trim())
    .filter(Boolean);
}

function joinCSV(arr) {
  return Array.isArray(arr) ? arr.join(", ") : "";
}

function setStatus(el, msg, isError) {
  if (!el) return;
  el.textContent = msg || "";
  el.className = "status" + (isError ? " error" : msg ? " ok" : "");
}

function escapeHtml(s) {
  return String(s ?? "")
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/"/g, "&quot;");
}

function formatList(items) {
  if (!items || !items.length) return "—";
  return items.map((x) => escapeHtml(x)).join("；");
}
