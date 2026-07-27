const backendEl = document.getElementById("backend-status");
const circuitEl = document.getElementById("circuit-status");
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

function send(type) {
  return chrome.runtime.sendMessage({ type });
}

function circuitLabel(reason) {
  if (!reason) return "未知";
  return REASON_LABELS[reason] || reason;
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
  btnStartScrape.disabled = disabled || status.scraping;
  btnStopScrape.disabled = !status.scraping;
  btnStartExecute.disabled = disabled || status.executing;
  btnStopExecute.disabled = !status.executing;
}

async function refresh() {
  try {
    render(await send("GET_STATUS"));
  } catch {
    backendEl.textContent = "后端：离线";
    backendEl.className = "status offline";
  }
}

btnStartScrape.addEventListener("click", async () => render(await send("START_SCRAPE")));
btnStopScrape.addEventListener("click", async () => render(await send("STOP_SCRAPE")));
btnStartExecute.addEventListener("click", async () => render(await send("START_EXECUTE")));
btnStopExecute.addEventListener("click", async () => render(await send("STOP_EXECUTE")));

refresh();
