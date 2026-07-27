// Task 10 implements scrape logic on zhipin.com pages.
chrome.runtime.onMessage.addListener((msg, _sender, sendResponse) => {
  if (msg?.type === "SCRAPE_PAGE") {
    sendResponse({ error_code: "not_implemented", message: "Task 10" });
    return true;
  }
  return false;
});
