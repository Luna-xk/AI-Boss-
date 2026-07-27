importScripts("lib/api.js");

const state = {
  backendOnline: false,
  scraping: false,
  executing: false,
  circuit: { open: false, reason: "" },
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
