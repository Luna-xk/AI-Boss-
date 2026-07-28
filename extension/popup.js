const backendEl = document.getElementById("backend-status");
const circuitEl = document.getElementById("circuit-status");
const scrapeMsgEl = document.getElementById("scrape-msg");
const btnScrapeList = document.getElementById("btn-scrape-list");
const btnScrapeDetail = document.getElementById("btn-scrape-detail");
const btnStartExecute = document.getElementById("btn-start-execute");
const btnStopExecute = document.getElementById("btn-stop-execute");
const btnCloseCircuit = document.getElementById("btn-close-circuit");

const REASON_LABELS = {
  captcha: "验证码",
  rate_limit: "频率限制",
  login_required: "需登录",
  selector_missing: "选择器失效",
  consecutive_failures: "连续失败",
  manual: "手动",
  apply_limit: "日投递上限",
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

  const scrapeDisabled = !online;
  btnScrapeList.disabled = scrapeDisabled;
  btnScrapeDetail.disabled = scrapeDisabled;
  btnStartExecute.disabled = !online || c.open || status.executing;
  btnStopExecute.disabled = !status.executing;
  btnCloseCircuit.disabled = !online || !c.open;
}

function formatScrapeResult(scrape) {
  if (!scrape) return;
  if (scrape.error_code === "selector_missing") {
    setScrapeMsg(scrape.message || "选择器失效：请确认在职位搜索页且列表已加载", "err");
    return;
  }
  if (scrape.error_code === "not_job_page" || scrape.error_code === "not_zhipin_tab") {
    setScrapeMsg(scrape.message || "请在 Boss 职位页使用", "err");
    return;
  }
  if (scrape.error_code === "inject_failed") {
    setScrapeMsg(scrape.message || "请刷新 Boss 页面后再采集", "err");
    return;
  }
  if (scrape.error_code === "no_active_tab") {
    setScrapeMsg("无活动标签页", "err");
    return;
  }
  if (scrape.error_code === "collect_limit") {
    setScrapeMsg(scrape.message || "今日采集已达上限，请提高日采集上限后重试", "err");
    return;
  }
  if (!scrape.ok) {
    setScrapeMsg(scrape.message || scrape.error_code || "采集失败", "err");
    return;
  }
  const pending = scrape.pending ?? 0;
  const skipped = scrape.skipped ?? 0;
  let tip = `已上报 ${scrape.ingested}/${scrape.total}（待确认 ${pending}`;
  if (skipped) tip += `，跳过 ${skipped}`;
  tip += "）";
  setScrapeMsg(tip, pending > 0 ? "ok" : "err");
}

async function refresh() {
  try {
    render(await send("GET_STATUS"));
  } catch {
    backendEl.textContent = "后端：离线";
    backendEl.className = "status offline";
  }
}

async function runScrape(mode) {
  setScrapeMsg(mode === "detail" ? "采集当前详情…" : "批量采集列表…");
  btnScrapeList.disabled = true;
  btnScrapeDetail.disabled = true;
  try {
    const status = await send("SCRAPE_CURRENT_PAGE", { mode });
    render(status);
    formatScrapeResult(status.scrape);
  } catch (e) {
    setScrapeMsg(String(e.message || e), "err");
  } finally {
    try {
      await refresh();
    } catch {
      btnScrapeList.disabled = false;
      btnScrapeDetail.disabled = false;
    }
  }
}

btnScrapeList.addEventListener("click", () => runScrape("list"));
btnScrapeDetail.addEventListener("click", () => runScrape("detail"));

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
btnCloseCircuit.addEventListener("click", async () => {
  const status = await send("CLOSE_CIRCUIT");
  render(status);
  setScrapeMsg("已解除熔断", "ok");
});

refresh();
