importScripts("lib/api.js");

const state = {
  backendOnline: false,
  executing: false,
  circuit: { open: false, reason: "" },
  lastScrape: null,
  lastExecute: null,
  executeTabId: null,
};

const HEALTH_INTERVAL_MS = 5000;
const RISK_STOP_CODES = ["captcha", "rate_limit", "login_required", "selector_missing"];

async function refreshBackendStatus() {
  try {
    state.backendOnline = await healthz();
  } catch {
    state.backendOnline = false;
  }

  if (state.backendOnline) {
    try {
      const { ok, body } = await getCircuit();
      if (ok && body) {
        state.circuit = { open: !!body.open, reason: body.reason || "" };
      }
    } catch {
      /* keep last circuit state */
    }
  }

  return getPublicStatus();
}

function getPublicStatus() {
  return {
    backendOnline: state.backendOnline,
    executing: state.executing,
    circuit: { ...state.circuit },
    lastScrape: state.lastScrape,
    lastExecute: state.lastExecute,
  };
}

function sleep(ms) {
  return new Promise((r) => setTimeout(r, ms));
}

function randomBetween(minSec, maxSec) {
  const min = Math.max(0, Number(minSec) || 0);
  const max = Math.max(min, Number(maxSec) || min);
  return min + Math.random() * (max - min);
}

function isZhipinTab(tab) {
  return !!(tab?.id && tab.url && /zhipin\.com/i.test(tab.url));
}

/** Prefer the active Boss tab; Side Panel focus can make currentWindow flaky. */
function activeZhipinTab() {
  return new Promise((resolve, reject) => {
    chrome.tabs.query({ active: true, lastFocusedWindow: true }, (focused) => {
      if (isZhipinTab(focused && focused[0])) {
        resolve(focused[0]);
        return;
      }
      chrome.tabs.query({ active: true, currentWindow: true }, (curr) => {
        if (isZhipinTab(curr && curr[0])) {
          resolve(curr[0]);
          return;
        }
        chrome.tabs.query({ url: ["*://*.zhipin.com/*", "*://zhipin.com/*"] }, (all) => {
          const tab = (all || []).find((t) => t.active) || (all || [])[0];
          if (!isZhipinTab(tab)) {
            reject(new Error("not_zhipin_tab"));
            return;
          }
          resolve(tab);
        });
      });
    });
  });
}

function sendToContentRaw(tabId, message) {
  return new Promise((resolve, reject) => {
    chrome.tabs.sendMessage(tabId, message, (resp) => {
      if (chrome.runtime.lastError) {
        reject(new Error(chrome.runtime.lastError.message));
        return;
      }
      resolve(resp);
    });
  });
}

/** Inject content.js when auto-inject missed (SPA / already-open tab). */
async function ensureContentScript(tabId) {
  try {
    await sendToContentRaw(tabId, { type: "PING" });
    return;
  } catch {
    /* not injected yet */
  }
  await chrome.scripting.executeScript({
    target: { tabId },
    files: ["content.js"],
  });
  await sleep(50);
  await sendToContentRaw(tabId, { type: "PING" });
}

async function sendToContent(tabId, message) {
  await ensureContentScript(tabId);
  try {
    return await sendToContentRaw(tabId, message);
  } catch (e) {
    await chrome.scripting.executeScript({
      target: { tabId },
      files: ["content.js"],
    });
    await sleep(80);
    return sendToContentRaw(tabId, message);
  }
}

function waitTabComplete(tabId, timeoutMs = 25000) {
  return new Promise((resolve) => {
    let done = false;
    const finish = () => {
      if (done) return;
      done = true;
      chrome.tabs.onUpdated.removeListener(listener);
      resolve(tabId);
    };
    const listener = (id, info) => {
      if (id === tabId && info.status === "complete") finish();
    };
    chrome.tabs.onUpdated.addListener(listener);
    chrome.tabs.get(tabId, (tab) => {
      if (chrome.runtime.lastError) {
        finish();
        return;
      }
      if (tab?.status === "complete") finish();
    });
    setTimeout(finish, timeoutMs);
  });
}

async function openJobTab(url) {
  if (!url) throw new Error("missing job url");

  if (state.executeTabId != null) {
    try {
      await new Promise((resolve, reject) => {
        chrome.tabs.get(state.executeTabId, (tab) => {
          if (chrome.runtime.lastError || !tab) {
            reject(new Error("tab gone"));
            return;
          }
          resolve(tab);
        });
      });
      await new Promise((resolve, reject) => {
        chrome.tabs.update(state.executeTabId, { url, active: true }, (tab) => {
          if (chrome.runtime.lastError) {
            reject(new Error(chrome.runtime.lastError.message));
            return;
          }
          resolve(tab);
        });
      });
      await waitTabComplete(state.executeTabId);
      await sleep(900);
      return state.executeTabId;
    } catch {
      state.executeTabId = null;
    }
  }

  const tabId = await new Promise((resolve, reject) => {
    chrome.tabs.create({ url, active: true }, (tab) => {
      if (chrome.runtime.lastError || !tab?.id) {
        reject(new Error(chrome.runtime.lastError?.message || "tabs.create failed"));
        return;
      }
      resolve(tab.id);
    });
  });
  state.executeTabId = tabId;
  await waitTabComplete(tabId);
  await sleep(900);
  return tabId;
}

async function ingestOne(job) {
  const r = await ingest(job);
  return r;
}

async function scrapeCurrentPage(mode = "list") {
  const tab = await activeZhipinTab();
  let scraped;
  try {
    scraped = await sendToContent(tab.id, { type: "SCRAPE_PAGE", mode });
  } catch (e) {
    const msg = String(e.message || e);
    state.lastScrape = { ok: false, error_code: "inject_failed", message: msg };
    return {
      ok: false,
      error_code: "inject_failed",
      message: "无法注入页面脚本，请刷新 Boss 页面后再点采集",
    };
  }

  if (!scraped) {
    return { ok: false, error_code: "no_response", message: "content script no response" };
  }

  // Soft fail: do not trip circuit on empty/home pages — only when DOM looks like a job UI but parse failed.
  if (scraped.error_code === "selector_missing") {
    const hard = !!scraped.hard;
    if (hard) {
      const r = await openCircuit("selector_missing");
      state.circuit = { open: true, reason: (r.body && r.body.reason) || "selector_missing" };
    }
    state.lastScrape = {
      ok: false,
      error_code: "selector_missing",
      message: scraped.message || "",
    };
    return {
      ok: false,
      error_code: "selector_missing",
      message: scraped.message || "selector_missing",
      circuit: { ...state.circuit },
    };
  }

  if (scraped.error_code) {
    state.lastScrape = { ok: false, error_code: scraped.error_code, message: scraped.message || "" };
    return { ok: false, error_code: scraped.error_code, message: scraped.message || "" };
  }

  const jobs = scraped.jobs ? scraped.jobs : scraped.job ? [scraped.job] : [];
  if (!jobs.length) {
    state.lastScrape = { ok: false, error_code: "empty", message: "no jobs parsed" };
    return { ok: false, error_code: "empty", message: "no jobs parsed" };
  }

  // One HTTP round-trip for the whole list (was N sequential ingest calls)
  try {
    const r = await ingestBatch(jobs);
    if (!r.ok) {
      const message = (r.body && (r.body.error || r.body.code)) || `ingest-batch ${r.status}`;
      state.lastScrape = { ok: false, error_code: "ingest_failed", message };
      return { ok: false, error_code: "ingest_failed", message };
    }
    const body = r.body || {};
    const ingested = Number(body.ingested) || 0;
    const pending = Number(body.pending) || 0;
    const skipped = Number(body.skipped) || 0;
    const total = Number(body.total) || jobs.length;
    const results = body.results || [];
    const limitHit = results.some(
      (x) => x && (x.code === "collect_limit" || /collect_limit/i.test(String(x.error || "")))
    );

    // Hit daily collect cap with nothing new saved — explain clearly (was blank →「采集失败」)
    if (limitHit && ingested === 0) {
      const msg =
        "今日采集已达上限，请到「设置」提高日采集上限后重试（或等明天）";
      state.lastScrape = {
        ok: false,
        error_code: "collect_limit",
        message: msg,
        ingested,
        pending,
        skipped,
        total,
        results,
      };
      return {
        ok: false,
        error_code: "collect_limit",
        message: msg,
        ingested,
        pending,
        skipped,
        total,
        results,
        circuit: { ...state.circuit },
      };
    }

    // HTTP + parse succeeded (pending may still be 0 if all skipped by rules)
    const payload = {
      ok: true,
      ingested,
      pending,
      skipped,
      total,
      results,
      circuit: { ...state.circuit },
    };
    state.lastScrape = { ...payload };
    return payload;
  } catch (e) {
    state.lastScrape = { ok: false, error_code: "ingest_failed", message: String(e) };
    return { ok: false, error_code: "ingest_failed", message: String(e) };
  }
}

async function refreshCircuitFromApi() {
  try {
    const { ok, body } = await getCircuit();
    if (ok && body) {
      state.circuit = { open: !!body.open, reason: body.reason || "" };
    }
  } catch {
    /* keep */
  }
  return state.circuit;
}

/** Confirmed tasks only — via GET /api/queue/next. Never invent local queue. */
async function fetchNext() {
  const r = await queueNext();
  if (r.status === 404) return null;
  if (r.status === 423) {
    const code = (r.body && (r.body.code || r.body.reason)) || "circuit";
    state.circuit = { open: true, reason: code };
    return null;
  }
  if (r.status === 429) {
    // DailyApplyMax hard stop — leave confirmed items in queue for tomorrow.
    state.lastExecute = {
      ...(state.lastExecute || {}),
      ok: true,
      error_code: "apply_limit",
      message: (r.body && r.body.error) || "daily apply max reached",
    };
    return null;
  }
  if (!r.ok) {
    throw new Error((r.body && (r.body.error || r.body.code)) || `queue/next ${r.status}`);
  }
  return r.body;
}

async function postResult(payload) {
  return queueResult(payload);
}

async function runExecuteLoop(shouldStop) {
  let greeted = 0;
  let skipped = 0;
  state.lastExecute = { ok: true, greeted, skipped, message: "running" };

  while (!shouldStop()) {
    const circuit = await refreshCircuitFromApi();
    if (circuit.open) {
      state.lastExecute = {
        ok: false,
        greeted,
        skipped,
        error_code: circuit.reason || "circuit",
        message: "circuit open",
      };
      break;
    }

    let task;
    try {
      task = await fetchNext();
    } catch (e) {
      state.lastExecute = { ok: false, greeted, skipped, error_code: "exception", message: String(e) };
      break;
    }
    if (!task) break;

    const matchId = task.id;
    const jobUrl = task.job && task.job.url;
    try {
      const tabId = await openJobTab(jobUrl);
      let res;
      try {
        res = await sendToContent(tabId, {
          type: "GREET",
          template: task.greeting_template,
        });
      } catch (e) {
        // Content may not be ready after navigation — brief retry
        await sleep(1200);
        res = await sendToContent(tabId, {
          type: "GREET",
          template: task.greeting_template,
        });
      }

      if (!res) {
        res = { ok: false, error_code: "exception", message: "no GREET response" };
      }

      await postResult({
        match_id: matchId,
        ok: !!res.ok,
        error_code: res.error_code || "",
        message: res.message || "",
      });

      if (res.ok && res.error_code === "already_chat") {
        skipped += 1;
      } else if (res.ok) {
        greeted += 1;
      }

      await refreshCircuitFromApi();

      if (RISK_STOP_CODES.includes(res.error_code)) {
        state.lastExecute = {
          ok: false,
          greeted,
          skipped,
          error_code: res.error_code,
          message: res.message || res.error_code,
        };
        break;
      }

      const waitMs = randomBetween(task.interval_min_sec, task.interval_max_sec) * 1000;
      const end = Date.now() + waitMs;
      while (Date.now() < end) {
        if (shouldStop()) break;
        await sleep(Math.min(500, end - Date.now()));
      }
    } catch (e) {
      try {
        await postResult({
          match_id: matchId,
          ok: false,
          error_code: "exception",
          message: String(e.message || e),
        });
      } catch {
        /* best effort */
      }
      state.lastExecute = {
        ok: false,
        greeted,
        skipped,
        error_code: "exception",
        message: String(e.message || e),
      };
    }
  }

  if (!state.lastExecute || state.lastExecute.message === "running") {
    state.lastExecute = { ok: true, greeted, skipped, message: "stopped" };
  } else {
    state.lastExecute = { ...state.lastExecute, greeted, skipped };
  }
}

function startExecute() {
  if (state.executing) return getPublicStatus();
  state.executing = true;
  runExecuteLoop(() => !state.executing)
    .catch((e) => {
      state.lastExecute = { ok: false, error_code: "exception", message: String(e) };
    })
    .finally(() => {
      state.executing = false;
    });
  return getPublicStatus();
}

function stopExecute() {
  state.executing = false;
  return getPublicStatus();
}

chrome.runtime.onMessage.addListener((msg, _sender, sendResponse) => {
  (async () => {
    switch (msg?.type) {
      case "GET_STATUS":
        sendResponse(await refreshBackendStatus());
        break;
      case "SCRAPE_CURRENT_PAGE": {
        try {
          const mode = msg.mode === "detail" ? "detail" : "list";
          const result = await scrapeCurrentPage(mode);
          sendResponse({ ...getPublicStatus(), scrape: result });
        } catch (e) {
          const message = String(e.message || e);
          const known = ["not_zhipin_tab", "no_active_tab"];
          const error_code = known.includes(message) ? message : "exception";
          sendResponse({
            ...getPublicStatus(),
            scrape: { ok: false, error_code, message },
          });
        }
        break;
      }
      case "START_EXECUTE":
        sendResponse(startExecute());
        break;
      case "STOP_EXECUTE":
        sendResponse(stopExecute());
        break;
      case "CLOSE_CIRCUIT": {
        try {
          await closeCircuit();
          state.circuit = { open: false, reason: "" };
        } catch (e) {
          /* ignore */
        }
        sendResponse(await refreshBackendStatus());
        break;
      }
      case "CONFIRM_AND_GREET": {
        try {
          const ids = Array.isArray(msg.ids) ? msg.ids.map(Number).filter((n) => n > 0) : [];
          if (!ids.length) {
            sendResponse({ ...getPublicStatus(), ok: false, message: "未选择岗位" });
            break;
          }
          const conf = await confirmMatches(ids);
          if (!conf.ok) {
            sendResponse({
              ...getPublicStatus(),
              ok: false,
              message: (conf.body && conf.body.error) || "确认失败",
            });
            break;
          }
          const status = startExecute();
          sendResponse({ ...status, ok: true, confirmed: conf.body?.updated ?? ids.length });
        } catch (e) {
          sendResponse({ ...getPublicStatus(), ok: false, message: String(e.message || e) });
        }
        break;
      }
      case "HEALTHZ":
        sendResponse({ ok: await healthz() });
        break;
      default:
        sendResponse({ error: "unknown_message" });
    }
  })();
  return true;
});

refreshBackendStatus();
setInterval(refreshBackendStatus, HEALTH_INTERVAL_MS);

// Open side panel when clicking the extension icon
if (chrome.sidePanel?.setPanelBehavior) {
  chrome.sidePanel.setPanelBehavior({ openPanelOnActionClick: true }).catch(() => {});
}
