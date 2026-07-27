importScripts("lib/api.js");

const state = {
  backendOnline: false,
  scraping: false,
  executing: false,
  circuit: { open: false, reason: "" },
  lastScrape: null,
};

const HEALTH_INTERVAL_MS = 5000;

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
    scraping: state.scraping,
    executing: state.executing,
    circuit: { ...state.circuit },
    lastScrape: state.lastScrape,
  };
}

function activeZhipinTab() {
  return new Promise((resolve, reject) => {
    chrome.tabs.query({ active: true, currentWindow: true }, (tabs) => {
      const tab = tabs && tabs[0];
      if (!tab?.id) {
        reject(new Error("no_active_tab"));
        return;
      }
      if (!tab.url || !/zhipin\.com/i.test(tab.url)) {
        reject(new Error("not_zhipin_tab"));
        return;
      }
      resolve(tab);
    });
  });
}

function sendToContent(tabId, message) {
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

async function ingestOne(job) {
  const r = await ingest(job);
  return r;
}

async function scrapeCurrentPage() {
  const tab = await activeZhipinTab();
  const scraped = await sendToContent(tab.id, { type: "SCRAPE_PAGE" });

  if (!scraped) {
    return { ok: false, error_code: "no_response", message: "content script no response" };
  }

  if (scraped.error_code === "selector_missing") {
    const r = await openCircuit("selector_missing");
    if (r.ok && r.body) {
      state.circuit = { open: true, reason: "selector_missing" };
    } else {
      state.circuit = { open: true, reason: "selector_missing" };
    }
    state.lastScrape = { ok: false, error_code: "selector_missing", message: scraped.message || "" };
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

  const results = [];
  for (const job of jobs) {
    try {
      const r = await ingestOne(job);
      results.push({
        platform_id: job.platform_id,
        ok: r.ok,
        status: r.status,
        body: r.body,
      });
    } catch (e) {
      results.push({ platform_id: job.platform_id, ok: false, error: String(e) });
    }
  }

  const ingested = results.filter((x) => x.ok).length;
  state.lastScrape = { ok: ingested > 0, ingested, total: jobs.length, results };
  return {
    ok: ingested > 0,
    ingested,
    total: jobs.length,
    results,
    circuit: { ...state.circuit },
  };
}

chrome.runtime.onMessage.addListener((msg, _sender, sendResponse) => {
  (async () => {
    switch (msg?.type) {
      case "GET_STATUS":
        sendResponse(await refreshBackendStatus());
        break;
      case "START_SCRAPE":
        state.scraping = true;
        sendResponse(getPublicStatus());
        break;
      case "STOP_SCRAPE":
        state.scraping = false;
        sendResponse(getPublicStatus());
        break;
      case "SCRAPE_CURRENT_PAGE": {
        try {
          const result = await scrapeCurrentPage();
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
        state.executing = true;
        sendResponse(getPublicStatus());
        break;
      case "STOP_EXECUTE":
        state.executing = false;
        sendResponse(getPublicStatus());
        break;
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
