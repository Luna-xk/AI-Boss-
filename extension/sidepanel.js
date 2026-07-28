const pillBackend = document.getElementById("pill-backend");
const pillCircuit = document.getElementById("pill-circuit");
const jobListEl = document.getElementById("job-list");
const jobEmptyEl = document.getElementById("job-empty");
const jobsMsgEl = document.getElementById("jobs-msg");
const selectionCountEl = document.getElementById("selection-count");
const checkAllEl = document.getElementById("check-all");
const settingsForm = document.getElementById("settings-form");
const settingsMsgEl = document.getElementById("settings-msg");
const statsGridEl = document.getElementById("stats-grid");

let matches = [];
let status = { backendOnline: false, executing: false, circuit: { open: false, reason: "" } };

function send(type, extra = {}) {
  return chrome.runtime.sendMessage({ type, ...extra });
}

function showToast(el, text, kind) {
  if (!text) {
    el.hidden = true;
    el.textContent = "";
    el.className = "toast";
    return;
  }
  el.hidden = false;
  el.textContent = text;
  el.className = kind ? `toast ${kind}` : "toast";
}

function escapeHtml(s) {
  return String(s ?? "")
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/"/g, "&quot;");
}

function selectedIds() {
  return Array.from(jobListEl.querySelectorAll("input.job-check:checked")).map((el) =>
    Number(el.value)
  );
}

function updateSelectionCount() {
  const n = selectedIds().length;
  selectionCountEl.textContent = `已选 ${n}`;
  const boxes = jobListEl.querySelectorAll("input.job-check");
  checkAllEl.checked = boxes.length > 0 && n === boxes.length;
}

function renderStatus() {
  pillBackend.textContent = status.backendOnline ? "后端在线" : "后端离线";
  pillBackend.className = `pill ${status.backendOnline ? "on" : "off"}`;

  const c = status.circuit || {};
  if (c.open) {
    pillCircuit.textContent = `熔断·${c.reason || "开"}`;
    pillCircuit.className = "pill warn";
  } else {
    pillCircuit.textContent = "熔断正常";
    pillCircuit.className = "pill on";
  }

  document.getElementById("btn-stop").disabled = !status.executing;
  document.getElementById("btn-close-circuit").disabled = !status.backendOnline || !c.open;
  document.getElementById("btn-greet").disabled = !status.backendOnline || c.open || status.executing;
  document.getElementById("btn-scrape-list").disabled = !status.backendOnline;
  document.getElementById("btn-scrape-detail").disabled = !status.backendOnline;
}

function renderJobs() {
  jobListEl.innerHTML = "";
  if (!matches.length) {
    jobEmptyEl.hidden = false;
    updateSelectionCount();
    return;
  }
  jobEmptyEl.hidden = true;
  for (const m of matches) {
    const job = m.job || {};
    const pros = (m.pros || []).map((p) => `<li>${escapeHtml(p)}</li>`).join("");
    const risks = (m.risks || []).map((r) => `<li>${escapeHtml(r)}</li>`).join("");
    const card = document.createElement("article");
    card.className = "job-card";
    card.innerHTML = `
      <div>
        <input type="checkbox" class="job-check" value="${m.id}" />
        <div class="score">${escapeHtml(m.score ?? "—")}</div>
      </div>
      <div>
        <h3>${escapeHtml(job.title || "未命名岗位")}</h3>
        <div class="meta">${escapeHtml(job.company || "")} · ${escapeHtml(job.salary_text || "薪资未知")} · ${escapeHtml(job.city || "")}</div>
        ${pros ? `<ul class="pros">${pros}</ul>` : ""}
        ${risks ? `<ul class="risks">${risks}</ul>` : ""}
        ${job.url ? `<a href="${escapeHtml(job.url)}" target="_blank" rel="noreferrer">在 Boss 打开</a>` : ""}
      </div>
    `;
    jobListEl.appendChild(card);
  }
  jobListEl.querySelectorAll("input.job-check").forEach((el) => {
    el.addEventListener("change", updateSelectionCount);
  });
  updateSelectionCount();
}

async function refreshStatus() {
  try {
    status = await send("GET_STATUS");
  } catch {
    status = { backendOnline: false, executing: false, circuit: { open: false } };
  }
  renderStatus();
}

async function refreshMatches() {
  if (!status.backendOnline) {
    matches = [];
    renderJobs();
    return;
  }
  const r = await listMatches("pending_confirm");
  matches = r.ok && Array.isArray(r.body) ? r.body : [];
  renderJobs();
}

const SCRAPE_ERR_ZH = {
  collect_limit: "今日采集已达上限，请到「设置」提高日采集上限后重试",
  not_zhipin_tab: "请先打开 Boss 直聘职位页，再点采集",
  no_active_tab: "找不到浏览器标签页，请刷新 Boss 页后重试",
  inject_failed: "无法注入页面脚本，请刷新 Boss 页面后再点采集",
  selector_missing: "页面结构未识别到岗位卡片，请确认在搜索列表页并滚动加载",
  empty: "未解析到岗位，请滚动列表加载更多后再采集",
  not_job_page: "当前不是职位页，请打开搜索列表后再采集",
  ingest_failed: "上报本机后端失败，请确认服务已启动",
  no_response: "页面脚本无响应，请刷新 Boss 页后重试",
};

function scrapeFailText(scrape) {
  const code = scrape.error_code || "";
  if (scrape.message && !/^[a-z_]+$/i.test(scrape.message)) return scrape.message;
  return SCRAPE_ERR_ZH[code] || scrape.message || code || "采集失败";
}

async function runScrape(mode) {
  showToast(jobsMsgEl, mode === "detail" ? "采集当前详情…" : "批量采集列表…");
  try {
    const res = await send("SCRAPE_CURRENT_PAGE", { mode });
    status = res;
    renderStatus();
    const scrape = res.scrape || {};
    const hasStats = scrape.total != null || scrape.ingested != null;
    if (!scrape.ok && !hasStats) {
      showToast(jobsMsgEl, scrapeFailText(scrape), "err");
    } else if (!scrape.ok && scrape.error_code === "collect_limit") {
      showToast(jobsMsgEl, scrapeFailText(scrape), "err");
    } else {
      const pending = scrape.pending ?? 0;
      const skipped = scrape.skipped ?? 0;
      const ingested = scrape.ingested ?? 0;
      const total = scrape.total ?? 0;
      let tip = `采集 ${ingested}/${total}：待确认 ${pending}`;
      if (skipped) tip += `，跳过 ${skipped}（规则未过或已处理过）`;
      if (pending === 0 && ingested > 0) {
        tip += "。列表只显示「待确认」；请检查城市/薪资/关键词";
      }
      if (!scrape.ok && !ingested) {
        tip = scrapeFailText(scrape);
      }
      showToast(jobsMsgEl, tip, pending > 0 ? "ok" : "err");
    }
    await refreshMatches();
  } catch (e) {
    showToast(jobsMsgEl, String(e.message || e), "err");
  }
}

document.querySelectorAll(".tab").forEach((tab) => {
  tab.addEventListener("click", () => {
    document.querySelectorAll(".tab").forEach((t) => t.classList.remove("active"));
    document.querySelectorAll(".panel").forEach((p) => p.classList.remove("active"));
    tab.classList.add("active");
    document.getElementById(`panel-${tab.dataset.tab}`).classList.add("active");
    if (tab.dataset.tab === "stats") loadStats();
    if (tab.dataset.tab === "settings") loadSettings();
  });
});

checkAllEl.addEventListener("change", () => {
  jobListEl.querySelectorAll("input.job-check").forEach((el) => {
    el.checked = checkAllEl.checked;
  });
  updateSelectionCount();
});

document.getElementById("btn-scrape-list").addEventListener("click", () => runScrape("list"));
document.getElementById("btn-scrape-detail").addEventListener("click", () => runScrape("detail"));
document.getElementById("btn-refresh").addEventListener("click", async () => {
  await refreshStatus();
  await refreshMatches();
  showToast(jobsMsgEl, "已刷新", "ok");
});

document.getElementById("btn-skip").addEventListener("click", async () => {
  const ids = selectedIds();
  if (!ids.length) {
    showToast(jobsMsgEl, "请先勾选岗位", "err");
    return;
  }
  const r = await skipMatches(ids);
  if (!r.ok) {
    showToast(jobsMsgEl, (r.body && r.body.error) || "忽略失败", "err");
    return;
  }
  showToast(jobsMsgEl, `已忽略 ${r.body?.updated ?? ids.length} 条`, "ok");
  await refreshMatches();
});

document.getElementById("btn-greet").addEventListener("click", async () => {
  const ids = selectedIds();
  if (!ids.length) {
    showToast(jobsMsgEl, "请先勾选要打招呼的岗位", "err");
    return;
  }
  showToast(jobsMsgEl, "确认并开始打招呼…");
  const res = await send("CONFIRM_AND_GREET", { ids });
  status = res;
  renderStatus();
  if (!res.ok) {
    showToast(jobsMsgEl, res.message || "执行失败", "err");
    return;
  }
  showToast(jobsMsgEl, `已确认 ${res.confirmed} 条，正在执行打招呼`, "ok");
  await refreshMatches();
});

document.getElementById("btn-stop").addEventListener("click", async () => {
  status = await send("STOP_EXECUTE");
  renderStatus();
  showToast(jobsMsgEl, "已暂停执行", "ok");
});

document.getElementById("btn-close-circuit").addEventListener("click", async () => {
  status = await send("CLOSE_CIRCUIT");
  renderStatus();
  showToast(jobsMsgEl, "已解除熔断", "ok");
});

function csvToArr(s) {
  return String(s || "")
    .split(/[,，]/)
    .map((x) => x.trim())
    .filter(Boolean);
}

async function loadSettings() {
  const r = await getConfig();
  if (!r.ok || !r.body) return;
  const c = r.body;
  const f = settingsForm;
  f.cities.value = (c.cities || []).join(",");
  f.salary_min.value = c.salary_min ?? 0;
  f.salary_max.value = c.salary_max ?? 0;
  f.keywords.value = (c.keywords || []).join(",");
  f.exclude_keywords.value = (c.exclude_keywords || []).join(",");
  f.exclude_companies.value = (c.exclude_companies || []).join(",");
  f.min_score.value = c.min_score ?? 70;
  f.daily_apply_max.value = c.daily_apply_max ?? 20;
  f.daily_collect_max.value = c.daily_collect_max ?? 50;
  f.allow_remote.checked = !!c.allow_remote;
  f.greeting_template.value = c.greeting_template || "";
}

settingsForm.addEventListener("submit", async (e) => {
  e.preventDefault();
  const cur = await getConfig();
  const base = cur.ok && cur.body ? cur.body : {};
  const f = settingsForm;
  const next = {
    ...base,
    cities: csvToArr(f.cities.value),
    salary_min: Number(f.salary_min.value) || 0,
    salary_max: Number(f.salary_max.value) || 0,
    keywords: csvToArr(f.keywords.value),
    exclude_keywords: csvToArr(f.exclude_keywords.value),
    exclude_companies: csvToArr(f.exclude_companies.value),
    min_score: Number(f.min_score.value) || 70,
    daily_apply_max: Number(f.daily_apply_max.value) || 20,
    daily_collect_max: Number(f.daily_collect_max.value) || 50,
    allow_remote: f.allow_remote.checked,
    greeting_template: f.greeting_template.value,
  };
  const r = await putConfig(next);
  if (!r.ok) {
    showToast(settingsMsgEl, (r.body && r.body.error) || "保存失败", "err");
    return;
  }
  const rf = await refilterMatches();
  const dropped = rf.ok ? rf.body?.dropped ?? 0 : 0;
  const kept = rf.ok ? rf.body?.kept ?? 0 : 0;
  showToast(
    settingsMsgEl,
    `设置已保存，并按新规则重筛（含已跳过）：保留/复活 ${kept}，剔除 ${dropped}`,
    "ok"
  );
});

async function loadStats() {
  const r = await getReportToday();
  const d = r.ok ? r.body || {} : {};
  const items = [
    ["采集", d.collected],
    ["待确认", d.pending_confirm],
    ["已确认", d.confirmed],
    ["已打招呼", d.greeted],
    ["失败", d.failed],
    ["跳过", d.skipped],
  ];
  statsGridEl.innerHTML = items
    .map(
      ([k, v]) => `<div><dt>${escapeHtml(k)}</dt><dd>${escapeHtml(v ?? 0)}</dd></div>`
    )
    .join("");
}

document.getElementById("btn-stats-refresh").addEventListener("click", loadStats);

(async function init() {
  await refreshStatus();
  await refreshMatches();
  setInterval(async () => {
    await refreshStatus();
    if (document.getElementById("panel-jobs").classList.contains("active")) {
      await refreshMatches();
    }
  }, 2500);
})();
