// iOS の Safari は、タッチのリスナーが 1 つも無いページでは :active を当てない。
document.addEventListener("touchstart", () => {}, { passive: true });
