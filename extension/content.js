// Boss zhipin.com scrape selectors — last reviewed: 2026-07-27
// Assumptions (cannot load real Boss DOM in CI): detail page uses classic
// job_detail layout and/or geek job-detail SPA markers documented below.
// If Boss redesigns classes, bump the date comment and update SELECTORS.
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
  listCompany: [".company-name", "h3.company-name a", "[class*='CompanyName']"],
  listSalary: [".salary", "span.salary"],
  listCity: [".job-area", ".job-area-wrapper", "[class*='JobArea']"],
  listLink: ["a.job-name", "a[href*='job_detail']", "a[href*='encryptJobId']"],
};

const SALARY_RE = /(\d+)\s*-\s*(\d+)\s*K/i;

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
      u.searchParams.get("securityId");
    if (enc) return enc;
  } catch {
    /* ignore */
  }
  return "";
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
  const platform_id = extractPlatformIdFromUrl(url);
  const title = firstText(SELECTORS.detailTitle);
  const company = firstText(SELECTORS.detailCompany);
  const salary_text = firstText(SELECTORS.detailSalary);
  const city = firstText(SELECTORS.detailCity);
  const jd = firstText(SELECTORS.detailJD);
  const { salary_min, salary_max } = parseSalary(salary_text);

  // Required fields for a usable detail scrape; missing → selector_missing
  if (!platform_id || !title || !company) {
    return { error_code: "selector_missing", message: "detail required fields missing" };
  }

  return {
    job: {
      platform_id,
      title,
      company,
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
  let cards = [];
  for (const sel of SELECTORS.listCard) {
    try {
      cards = Array.from(document.querySelectorAll(sel));
      if (cards.length) break;
    } catch {
      /* skip */
    }
  }
  if (!cards.length) {
    return { error_code: "selector_missing", message: "list cards not found" };
  }

  const jobs = [];
  for (const card of cards) {
    const linkEl = firstEl(SELECTORS.listLink, card);
    const href = linkEl?.href || "";
    const platform_id = extractPlatformIdFromUrl(href) || extractPlatformIdFromUrl(card.getAttribute("data-jobid") || "");
    const title = firstText(SELECTORS.listTitle, card);
    const company = firstText(SELECTORS.listCompany, card);
    const salary_text = firstText(SELECTORS.listSalary, card);
    const city = firstText(SELECTORS.listCity, card);
    if (!platform_id || !title) continue;
    const { salary_min, salary_max } = parseSalary(salary_text);
    jobs.push({
      ...emptyJob(),
      platform_id,
      title,
      company,
      salary_text,
      salary_min,
      salary_max,
      city,
      jd: "",
      url: href || location.href,
    });
  }

  if (!jobs.length) {
    return { error_code: "selector_missing", message: "list jobs unparseable" };
  }
  return { jobs };
}

function scrapePage() {
  if (isDetailPage()) {
    return scrapeDetailPage();
  }
  return scrapeListPage();
}

chrome.runtime.onMessage.addListener((msg, _sender, sendResponse) => {
  if (msg?.type === "SCRAPE_PAGE") {
    try {
      sendResponse(scrapePage());
    } catch (e) {
      sendResponse({ error_code: "selector_missing", message: String(e) });
    }
    return true;
  }
  return false;
});
