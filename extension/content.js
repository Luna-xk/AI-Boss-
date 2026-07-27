// Boss zhipin.com scrape + greet selectors — last reviewed: 2026-07-27
// Assumptions (cannot load real Boss DOM in CI): detail page uses classic
// job_detail layout and/or geek job-detail SPA markers documented below.
// GREET assumes「立即沟通」CTA + chat textarea/send on the same or overlay UI.
// If Boss redesigns classes, bump the date comment and update SELECTORS / GREET_SELECTORS.
const SELECTORS = {
  // Detail page — prefer first match among candidates
  detailTitle: [
    ".job-detail-box .job-name",
    "h1.job-name",
    ".job-banner .name h1",
    ".job-banner .name",
    "[class*='JobName']",
  ],
  detailCompany: [
    ".sider-company .company-info .name a",
    ".sider-company .company-name a",
    ".company-info .name a",
    ".company-info .name",
    "a[ka='job-detail-company_custompage']",
    "[class*='CompanyName']",
  ],
  detailSalary: [
    ".job-detail-box .salary",
    ".job-banner .salary",
    ".info-primary .salary",
    "span.salary",
    "[class*='salary']",
  ],
  detailCity: [
    ".job-location",
    ".job-area",
    ".info-primary .job-location",
    ".text-desc span.job-area",
    "[class*='JobArea']",
  ],
  detailJD: [
    ".job-sec-text",
    ".job-detail-section .job-sec-text",
    ".detail-content .job-sec-text",
    ".job-detail .text",
    "[class*='JobDesc']",
    ".desc-text",
  ],
  // List page cards (optional first-phase; JD left empty)
  listCard: [
    ".job-card-wrapper",
    ".job-list-box .job-card-box",
    "li.job-card-box",
    "[class*='JobCard']",
  ],
  listTitle: [".job-name", "a.job-name", "[class*='JobName']"],
  listCompany: [
    ".company-name",
    "h3.company-name a",
    "h3.company-name",
    ".boss-info .boss-name",
    "a.boss-info .boss-name",
    ".company-info .company-name",
  ],
  listSalary: [".salary", "span.salary"],
  listCity: [".job-area", ".job-area-wrapper", "[class*='JobArea']"],
  listLink: ["a.job-name", "a[href*='job_detail']", "a[href*='encryptJobId']"],
};

const SALARY_RE = /(\d+)\s*[-–—~～]\s*(\d+)\s*[Kk千](?!\s*元)/;

function textOf(el) {
  return (el?.textContent || "").replace(/\s+/g, " ").trim();
}

function firstEl(selectors, root = document) {
  for (const sel of selectors) {
    try {
      const el = root.querySelector(sel);
      if (el) return el;
    } catch {
      /* invalid selector — skip */
    }
  }
  return null;
}

function firstText(selectors, root = document) {
  return textOf(firstEl(selectors, root));
}

function parseSalary(salaryText) {
  const m = String(salaryText || "").match(SALARY_RE);
  if (!m) return { salary_min: 0, salary_max: 0 };
  return { salary_min: Number(m[1]), salary_max: Number(m[2]) };
}

function extractPlatformIdFromUrl(url) {
  try {
    const u = new URL(url, location.origin);
    const path = u.pathname;
    let m = path.match(/\/job_detail\/([^./?#]+)/i);
    if (m) return m[1];
    m = path.match(/\/job\/([^./?#]+)/i);
    if (m) return m[1];
    const enc =
      u.searchParams.get("encryptJobId") ||
      u.searchParams.get("jobId") ||
      u.searchParams.get("lid") ||
      u.searchParams.get("securityId");
    if (enc) return enc;
  } catch {
    /* ignore */
  }
  return "";
}

function findClickableByText(texts) {
  const nodes = Array.from(document.querySelectorAll("a, button, span, div"));
  for (const el of nodes) {
    const t = textOf(el);
    if (!t || t.length > 20) continue;
    if (texts.some((x) => t === x || t.includes(x))) return el;
  }
  return null;
}

function findSalaryNear(root) {
  const text = textOf(root) || "";
  const m = text.match(SALARY_RE);
  return m ? m[0] : "";
}

/** Prefer the right-hand detail panel on /web/geek/job split view. */
function findDetailPanel() {
  const chatBtn = findClickableByText(["立即沟通", "继续沟通"]);
  if (chatBtn) {
    let el = chatBtn;
    for (let i = 0; i < 12 && el; i++) {
      const sal = findSalaryNear(el);
      if (sal && textOf(el).length > 40 && textOf(el).length < 20000) {
        return el;
      }
      el = el.parentElement;
    }
  }
  return (
    firstEl([
      ".job-detail-box",
      ".job-detail",
      ".job-body",
      "#job-detail",
      "[class*='job-detail']",
      ".detail-content",
    ]) || null
  );
}

function findSelectedCard() {
  const cards = collectCards();
  for (const card of cards) {
    const cls = card.className || "";
    if (/active|selected|checked|current/i.test(String(cls))) return card;
    if (card.getAttribute("aria-selected") === "true") return card;
  }
  // Fallback: card that contains a job_detail link matching location.hash / history
  return cards[0] || null;
}

function collectCards() {
  const selectors = [
    ".job-card-wrapper",
    ".job-list-box .job-card-box",
    "li.job-card-box",
    "li.job-card-wrapper",
    ".job-card-box",
    ".search-job-result .job-card-wrapper",
    ".rec-job-list li",
    "[class*='job-card-wrapper']",
    "[class*='JobCardWrapper']",
  ];
  for (const sel of selectors) {
    try {
      const cards = Array.from(document.querySelectorAll(sel)).filter(isPlausibleCard);
      if (cards.length >= 2) return cards;
      if (cards.length === 1) {
        // keep looking for a richer list; remember as weak fallback
      }
    } catch {
      /* skip */
    }
  }

  const out = [];
  const seen = new Set();
  const add = (el) => {
    if (!el || seen.has(el) || !isPlausibleCard(el)) return;
    seen.add(el);
    out.push(el);
  };

  document.querySelectorAll("a[href*='job_detail'], a[href*='encryptJobId']").forEach((a) => {
    add(
      a.closest("li.job-card-wrapper, li.job-card-box, li") ||
        a.closest("[class*='job-card']") ||
        a.parentElement
    );
  });
  document.querySelectorAll("[data-jobid], [data-job-id], [data-lid]").forEach((el) => {
    add(el.closest("li") || el);
  });

  // Geek left rail: rows that contain a salary-like token
  const roots = document.querySelectorAll(
    ".job-list-container, .job-recommend-main, .search-job-result, #job-list, .job-list-box, [class*='job-list']"
  );
  roots.forEach((root) => {
    Array.from(root.querySelectorAll("li, [role='listitem'], [class*='card']")).forEach(add);
  });

  if (out.length) return out;

  // Last resort: single known selectors even if only 1
  for (const sel of selectors) {
    try {
      const cards = Array.from(document.querySelectorAll(sel)).filter(isPlausibleCard);
      if (cards.length) return cards;
    } catch {
      /* skip */
    }
  }
  return out;
}

function isPlausibleCard(el) {
  if (!el || el === document.body || el === document.documentElement) return false;
  const t = textOf(el);
  if (t.length < 6 || t.length > 1200) return false;
  // Prefer cards that look like a job row (salary or 沟通/经验)
  if (SALARY_RE.test(t)) return true;
  if (/经验|学历|沟通/.test(t) && t.length < 400) return true;
  if (el.querySelector?.("a[href*='job_detail'], [data-jobid]")) return true;
  return false;
}

function titleFromPanel(panel) {
  const fromSel = firstText(SELECTORS.detailTitle, panel);
  if (fromSel && fromSel.length < 80) return fromSel;
  // Heuristic: first reasonably short line that isn't salary/button
  const lines = textOf(panel)
    .split(/\n|(?<=\s{2,})/)
    .map((s) => s.trim())
    .filter(Boolean);
  for (const line of lines.slice(0, 12)) {
    if (SALARY_RE.test(line)) continue;
    if (/立即沟通|继续沟通|收藏|不感兴趣/.test(line)) continue;
    if (line.length >= 4 && line.length <= 60) return line;
  }
  return "";
}

function companyFromCardOrPanel(card, panel) {
  let company = "";
  if (card) company = firstText(SELECTORS.listCompany, card) || firstText(SELECTORS.detailCompany, card);
  if (!company && panel) company = firstText(SELECTORS.detailCompany, panel);
  if (company) return company;
  // Heuristic near 立即沟通: company often appears as short non-salary line
  const sample = textOf(panel || document.body).slice(0, 1500);
  const m = sample.match(/(?:公司|企业)?\s*([^\n]{2,40}(?:科技|网络|信息|有限|集团|银行|证券))/);
  return m ? m[1].trim() : "未知公司";
}

function cityFromCardOrPanel(card, panel) {
  let city = "";
  if (card) city = firstText(SELECTORS.listCity, card);
  if (!city && panel) city = firstText(SELECTORS.detailCity, panel);
  if (city) return city;
  const sample = textOf(panel || card || document.body);
  const m = sample.match(/(北京|上海|广州|深圳|杭州|成都|武汉|南京|苏州|西安|长沙|重庆|天津|青岛|大连|厦门|合肥|郑州|远程|全国)/);
  return m ? m[1] : "";
}

function scrapeSplitViewActiveJob() {
  const panel = findDetailPanel();
  const card = findSelectedCard();
  if (!panel && !card) {
    return {
      error_code: "not_job_page",
      message: "未识别到职位详情，请先在左侧点开一个岗位，再点「采集本页」",
    };
  }

  const root = panel || card;
  let url = location.href.split("#")[0];
  let platform_id = extractPlatformIdFromUrl(url);

  if (card) {
    const linkEl =
      firstEl(SELECTORS.listLink, card) ||
      card.querySelector("a[href*='job_detail'], a[href*='encryptJobId']");
    if (linkEl?.href) {
      url = linkEl.href;
      platform_id = extractPlatformIdFromUrl(url) || platform_id;
    }
    platform_id =
      platform_id ||
      card.getAttribute("data-jobid") ||
      card.getAttribute("data-lid") ||
      "";
  }

  const title = (panel ? titleFromPanel(panel) : "") || (card ? firstText(SELECTORS.listTitle, card) : "");
  const company = companyFromCardOrPanel(card, panel);
  const salary_text =
    (panel ? firstText(SELECTORS.detailSalary, panel) : "") ||
    findSalaryNear(root) ||
    (card ? firstText(SELECTORS.listSalary, card) : "");
  const city = cityFromCardOrPanel(card, panel);
  const jd =
    (panel ? firstText(SELECTORS.detailJD, panel) : "") ||
    textOf(panel).slice(0, 4000);
  const { salary_min, salary_max } = parseSalary(salary_text);

  if (!platform_id) {
    // Stable-enough fallback so ingest can still dedup by URL+title
    platform_id = `geek-${btoa(unescape(encodeURIComponent(title + "|" + company))).slice(0, 24)}`;
  }
  if (!title) {
    return {
      error_code: "selector_missing",
      hard: false,
      message: "读不到岗位标题：请先点击左侧列表中的某个职位，等右侧详情出现后再采集",
    };
  }

  return {
    job: {
      platform_id,
      title,
      company: company || "未知公司",
      salary_text,
      salary_min,
      salary_max,
      city,
      jd,
      url,
    },
  };
}

function isGeekJobSearchPage() {
  return /\/web\/geek\/job/i.test(location.pathname) || /\/web\/geek\/job-recommend/i.test(location.pathname);
}

function isHomeOrUselessPage() {
  const p = location.pathname;
  return p === "/" || p === "/web/geek/index" || /\/web\/geek\/?(index)?$/i.test(p);
}

function isDetailPage() {
  const href = location.href;
  return (
    /\/job_detail\//i.test(href) ||
    /encryptJobId=/i.test(href) ||
    /\/web\/geek\/job-detail/i.test(href) ||
    !!firstEl(SELECTORS.detailJD) ||
    (!!firstEl(SELECTORS.detailTitle) && !!firstEl(SELECTORS.detailSalary))
  );
}

function emptyJob() {
  return {
    platform_id: "",
    title: "",
    company: "",
    salary_text: "",
    salary_min: 0,
    salary_max: 0,
    city: "",
    jd: "",
    url: "",
  };
}

function scrapeDetailPage() {
  const url = location.href.split("#")[0];
  let platform_id = extractPlatformIdFromUrl(url);
  const title = firstText(SELECTORS.detailTitle) || titleFromPanel(document.body);
  const company = firstText(SELECTORS.detailCompany) || companyFromCardOrPanel(null, document.body);
  const salary_text = firstText(SELECTORS.detailSalary) || findSalaryNear(document.body);
  const city = firstText(SELECTORS.detailCity) || cityFromCardOrPanel(null, document.body);
  const jd = firstText(SELECTORS.detailJD) || "";
  const { salary_min, salary_max } = parseSalary(salary_text);

  if (!platform_id && title) {
    platform_id = `detail-${btoa(unescape(encodeURIComponent(title + "|" + company))).slice(0, 24)}`;
  }

  if (!platform_id || !title) {
    return {
      error_code: "selector_missing",
      hard: true,
      message: "detail required fields missing",
    };
  }

  return {
    job: {
      platform_id,
      title,
      company: company || "未知公司",
      salary_text,
      salary_min,
      salary_max,
      city,
      jd,
      url,
    },
  };
}

function scrapeListPage() {
  const cards = collectCards();
  if (!cards.length) {
    return {
      error_code: "selector_missing",
      hard: false,
      message: "列表卡片未找到：请打开职位搜索页并滚动加载后再采集",
    };
  }

  const jobs = [];
  const seen = new Set();
  for (const card of cards.slice(0, 40)) {
    const linkEl =
      firstEl(SELECTORS.listLink, card) ||
      card.querySelector("a[href*='job_detail'], a[href*='encryptJobId']");
    const href = linkEl?.href || "";
    let platform_id =
      extractPlatformIdFromUrl(href) ||
      card.getAttribute("data-jobid") ||
      card.getAttribute("data-job-id") ||
      card.getAttribute("data-lid") ||
      "";
    let title = firstText(SELECTORS.listTitle, card) || textOf(linkEl);
    if (!title) {
      // First non-salary short line as title
      const lines = textOf(card)
        .split(/\n/)
        .map((s) => s.trim())
        .filter(Boolean);
      for (const line of lines.slice(0, 6)) {
        if (SALARY_RE.test(line)) continue;
        if (line.length >= 2 && line.length <= 40) {
          title = line;
          break;
        }
      }
    }
    let company = firstText(SELECTORS.listCompany, card);
    // Avoid mistaking industry tag soup for company
    if (company && (company.match(/\//g) || []).length >= 2) company = "";
    if (!company) {
      const lines = textOf(card).split(/\n/).map((s) => s.trim()).filter(Boolean);
      for (const line of lines) {
        if (line === title) continue;
        if (SALARY_RE.test(line)) continue;
        if (/工业互联网|电子商务|移动互联网|纯属/.test(line)) continue;
        if (line.length >= 2 && line.length <= 30 && !/经验|学历|人$/.test(line)) {
          company = line;
          break;
        }
      }
    }
    const salary_text = firstText(SELECTORS.listSalary, card) || findSalaryNear(card);
    const city = firstText(SELECTORS.listCity, card) || cityFromCardOrPanel(card, null);
    if (!title) continue;
    if (!platform_id) {
      platform_id = `list-${btoa(unescape(encodeURIComponent(title + "|" + company + "|" + salary_text))).slice(0, 24)}`;
    }
    if (seen.has(platform_id)) continue;
    seen.add(platform_id);
    const { salary_min, salary_max } = parseSalary(salary_text);
    jobs.push({
      ...emptyJob(),
      platform_id,
      title,
      company: company || "未知公司",
      salary_text,
      salary_min,
      salary_max,
      city,
      jd: textOf(card).slice(0, 500),
      url: href || location.href,
    });
  }

  if (!jobs.length) {
    return {
      error_code: "selector_missing",
      hard: false,
      message: "列表岗位解析失败",
    };
  }
  return { jobs };
}

function scrapePage(mode) {
  if (isHomeOrUselessPage()) {
    return {
      error_code: "not_job_page",
      message: "当前是首页。请先打开职位搜索页，再点「采集列表」",
    };
  }
  // mode=detail → only the selected/right panel job (richer JD)
  if (mode === "detail") {
    if (isGeekJobSearchPage()) return scrapeSplitViewActiveJob();
    if (isDetailPage()) return scrapeDetailPage();
    return scrapeSplitViewActiveJob();
  }
  // default / mode=list → batch all visible cards (fast path)
  if (isGeekJobSearchPage() || !isDetailPage()) {
    const list = scrapeListPage();
    if (list.jobs && list.jobs.length) return list;
    // fallback to active detail if list parse failed but panel open
    const active = scrapeSplitViewActiveJob();
    if (active.job) return active;
    return list;
  }
  return scrapeDetailPage();
}

// --- GREET (only when background supplies a confirmed queue task) ---
// Assumptions last reviewed: 2026-07-27. Boss may redesign; bump date + SELECTORS.

const GREET_SELECTORS = {
  captcha: [
    ".geetest_panel",
    ".geetest_holder",
    "#captcha",
    ".verify-wrap",
    ".slider-verify",
    ".captcha-wrap",
    "[class*='Captcha']",
    "[class*='geetest']",
  ],
  loginWall: [
    ".sign-form",
    ".login-dialog",
    ".login-box",
    ".passport-login",
    "[class*='LoginDialog']",
    "a[ka='header-login']",
  ],
  // Primary CTA on job detail
  startChat: [
    "a.btn-startchat",
    "a.btn-start-chat",
    ".btn-startchat",
    ".job-detail .btn-container a.btn",
    "a[ka*='job_detail_chat']",
    "a[ka*='start_chat']",
    "button.btn-startchat",
    "[class*='StartChat']",
  ],
  chatInput: [
    ".chat-input textarea",
    ".chat-dialog textarea",
    ".boss-chat-editor textarea",
    "#chat-input",
    "textarea.input",
    ".input-area textarea",
    "div.chat-input [contenteditable='true']",
    "[class*='ChatInput'] textarea",
    "[contenteditable='true'][role='textbox']",
  ],
  sendBtn: [
    ".btn-send",
    "button.btn-send",
    ".chat-op .btn-send",
    ".submit-btn",
    "button[class*='Send']",
    "div.btn-send",
  ],
};

const START_CHAT_TEXTS = ["立即沟通", "打招呼", "继续沟通"];
const ALREADY_CHAT_TEXTS = ["继续沟通", "已沟通", "沟通中"];
const RATE_LIMIT_TEXTS = ["操作过于频繁", "访问过于频繁", "请稍后再试", "频率过快"];

function sleep(ms) {
  return new Promise((r) => setTimeout(r, ms));
}

function pageTextSample() {
  return (document.body?.innerText || "").slice(0, 4000);
}

function detectCaptcha() {
  if (firstEl(GREET_SELECTORS.captcha)) return true;
  const t = pageTextSample();
  return /请完成验证|滑动验证|安全验证|人机验证/.test(t);
}

function detectLoginWall() {
  if (firstEl(GREET_SELECTORS.loginWall)) {
    const t = pageTextSample();
    if (/登录|扫码|验证码登录|手机号登录/.test(t)) return true;
  }
  const t = pageTextSample();
  return /请先登录|登录后查看|扫码登录后/.test(t);
}

function detectRateLimit() {
  return RATE_LIMIT_TEXTS.some((s) => pageTextSample().includes(s));
}

function findByText(candidates, texts) {
  for (const sel of candidates) {
    let nodes = [];
    try {
      nodes = Array.from(document.querySelectorAll(sel));
    } catch {
      continue;
    }
    for (const el of nodes) {
      const t = textOf(el);
      if (texts.some((x) => t.includes(x))) return el;
    }
  }
  // Fallback: scan buttons/links by visible text
  const clickables = Array.from(
    document.querySelectorAll("a, button, span.btn, div.btn")
  );
  for (const el of clickables) {
    const t = textOf(el);
    if (texts.some((x) => t === x || t.includes(x))) return el;
  }
  return null;
}

function isAlreadyChat() {
  const btn = findByText(GREET_SELECTORS.startChat, ALREADY_CHAT_TEXTS);
  if (btn) {
    const t = textOf(btn);
    // 「继续沟通」means already chatting; 「立即沟通」does not
    if (t.includes("立即沟通")) return false;
    return ALREADY_CHAT_TEXTS.some((x) => t.includes(x));
  }
  const sample = pageTextSample();
  return /已向BOSS发过打招呼|已经沟通过|你们已经是好友/.test(sample);
}

function setNativeValue(el, value) {
  if (!el) return;
  if (el.isContentEditable || el.getAttribute("contenteditable") === "true") {
    el.focus();
    el.textContent = value;
    el.dispatchEvent(new InputEvent("input", { bubbles: true, data: value }));
    return;
  }
  const proto = Object.getPrototypeOf(el);
  const desc = Object.getOwnPropertyDescriptor(proto, "value");
  if (desc?.set) desc.set.call(el, value);
  else el.value = value;
  el.dispatchEvent(new Event("input", { bubbles: true }));
  el.dispatchEvent(new Event("change", { bubbles: true }));
}

async function waitFor(fn, timeoutMs = 8000, stepMs = 200) {
  const end = Date.now() + timeoutMs;
  while (Date.now() < end) {
    const v = fn();
    if (v) return v;
    await sleep(stepMs);
  }
  return null;
}

async function greetWithTemplate(template) {
  if (!template || !String(template).trim()) {
    return { ok: false, error_code: "exception", message: "empty greeting template" };
  }

  // Guardrails only — never decide “whether to apply” locally
  if (detectCaptcha()) {
    return { ok: false, error_code: "captcha", message: "captcha detected" };
  }
  if (detectLoginWall()) {
    return { ok: false, error_code: "login_required", message: "login wall detected" };
  }
  if (detectRateLimit()) {
    return { ok: false, error_code: "rate_limit", message: "rate limit text detected" };
  }

  if (isAlreadyChat()) {
    return { ok: true, error_code: "already_chat", message: "already chatting" };
  }

  const startBtn = findByText(GREET_SELECTORS.startChat, START_CHAT_TEXTS);
  if (!startBtn) {
    return {
      ok: false,
      error_code: "selector_missing",
      message: "start-chat button not found",
    };
  }

  const startText = textOf(startBtn);
  if (ALREADY_CHAT_TEXTS.some((x) => startText.includes(x)) && !startText.includes("立即沟通")) {
    return { ok: true, error_code: "already_chat", message: startText };
  }

  startBtn.click();
  await sleep(600);

  if (detectCaptcha()) {
    return { ok: false, error_code: "captcha", message: "captcha after start-chat" };
  }
  if (detectLoginWall()) {
    return { ok: false, error_code: "login_required", message: "login after start-chat" };
  }
  if (detectRateLimit()) {
    return { ok: false, error_code: "rate_limit", message: "rate limit after start-chat" };
  }

  // Some flows only open chat without needing a message (already_chat toast)
  if (isAlreadyChat() && !firstEl(GREET_SELECTORS.chatInput)) {
    return { ok: true, error_code: "already_chat", message: "already chatting after click" };
  }

  const input = await waitFor(() => firstEl(GREET_SELECTORS.chatInput), 10000);
  if (!input) {
    return {
      ok: false,
      error_code: "selector_missing",
      message: "chat input not found",
    };
  }

  setNativeValue(input, String(template));
  await sleep(200);

  let sendBtn = firstEl(GREET_SELECTORS.sendBtn);
  if (!sendBtn) {
    sendBtn = findByText(GREET_SELECTORS.sendBtn, ["发送"]);
  }
  if (!sendBtn) {
    // Try Enter key as fallback
    input.dispatchEvent(
      new KeyboardEvent("keydown", { key: "Enter", code: "Enter", bubbles: true })
    );
    await sleep(400);
    return { ok: true, message: "sent via enter" };
  }

  sendBtn.click();
  await sleep(400);

  if (detectCaptcha()) {
    return { ok: false, error_code: "captcha", message: "captcha after send" };
  }
  if (detectRateLimit()) {
    return { ok: false, error_code: "rate_limit", message: "rate limit after send" };
  }

  return { ok: true };
}

chrome.runtime.onMessage.addListener((msg, _sender, sendResponse) => {
  if (msg?.type === "PING") {
    sendResponse({ ok: true });
    return true;
  }
  if (msg?.type === "SCRAPE_PAGE") {
    try {
      sendResponse(scrapePage(msg.mode || "list"));
    } catch (e) {
      sendResponse({ error_code: "selector_missing", hard: false, message: String(e) });
    }
    return true;
  }
  if (msg?.type === "GREET") {
    // Driven only by background after GET /api/queue/next — no local queue
    (async () => {
      try {
        sendResponse(await greetWithTemplate(msg.template));
      } catch (e) {
        sendResponse({ ok: false, error_code: "exception", message: String(e) });
      }
    })();
    return true;
  }
  return false;
});
