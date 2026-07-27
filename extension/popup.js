const backendEl = document.getElementById("backend-status");
const circuitEl = document.getElementById("circuit-status");
const scrapeMsgEl = document.getElementById("scrape-msg");
const btnScrapePage = document.getElementById("btn-scrape-page");
const btnStartScrape = document.getElementById("btn-start-scrape");
const btnStopScrape = document.getElementById("btn-stop-scrape");
const btnStartExecute = document.getElementById("btn-start-execute");
const btnStopExecute = document.getElementById("btn-stop-execute");

const REASON_LABELS = {
  captcha: "验证码",
  rate_limit: "频率限制",
  login_required: "需登录",
  selector_missing: "选择器失效",
  consecutive_failures: "连续失败",
  manual: "手动",
};

function send(type, extra = {}) {
  return chrome.runtime.sendMessage({ type, ...extra });
}

function circuitLabel(reason) {
  if (!reason) return "未知";
  return REASON_LABELS[reason] || reason;
}

function setScrapeMsg(text, kind) {
  scrapeMsgEl.textContent = text || "";
  scrapeMsgEl.className = kind ? `msg ${kind}` : "msg";
}

function render(status) {
  const online = status.backendOnline;
  backendEl.textContent = online ? "后端：在线" : "后端：离线";
  backendEl.className = `status ${online ? "online" : "offline"}`;

  const c = status.circuit || {};
  if (c.open) {
    circuitEl.textContent = `熔断：已触发（${circuitLabel(c.reason)}）`;
    circuitEl.className = "circuit open";
  } else {
    circuitEl.textContent = "熔断：正常";
    circuitEl.className = "circuit";
  }

  const disabled = !online || c.open;
  btnScrapePage.disabled = disabled;
  btnStartScrape.disabled = disabled || status.scraping;
  btnStopScrape.disabled = !status.scraping;
  btnStartExecute.disabled = disabled || status.executing;
  btnStopExecute.disabled = !status.executing;
}

function formatScrapeResult(scrape) {
  if (!scrape) return;
  if (scrape.error_code === "selector_missing") {
    setScrapeMsg("选择器失效，已触发熔断", "err");
    return;
  }
  if (scrape.error_code === "not_zhipin_tab") {
    setScrapeMsg("请在 Boss 职位页使用", "err");
    return;
  }
  if (scrape.error_code === "no_active_tab") {
    setScrapeMsg("无活动标签页", "err");
    return;
  }
  if (!scrape.ok) {
    setScrapeMsg(scrape.message || scrape.error_code || "采集失败", "err");
    return;
  }
  setScrapeMsg(`已上报 ${scrape.ingested}/${scrape.total} 条`, "ok");
}

async function refresh() {
  try {
    render(await send("GET_STATUS"));
  } catch {
    backendEl.textContent = "后端：离线";
    backendEl.className = "status offline";
  }
}

btnScrapePage.addEventListener("click", async () => {
  setScrapeMsg("采集中…");
  btnScrapePage.disabled = true;
  try {
    const status = await send("SCRAPE_CURRENT_PAGE");
    render(status);
    formatScrapeResult(status.scrape);
  } catch (e) {
    setScrapeMsg(String(e.message || e), "err");
  } finally {
    // Restore button enabled state even when catch skipped render
    try {
      await refresh();
    } catch {
      btnScrapePage.disabled = false;
    }
  }
});

btnStartScrape.addEventListener("click", async () => render(await send("START_SCRAPE")));
btnStopScrape.addEventListener("click", async () => render(await send("STOP_SCRAPE")));
btnStartExecute.addEventListener("click", async () => {
  setScrapeMsg("执行中…");
  const status = await send("START_EXECUTE");
  render(status);
});
btnStopExecute.addEventListener("click", async () => {
  const status = await send("STOP_EXECUTE");
  render(status);
  setScrapeMsg("已暂停执行");
});

refresh();
