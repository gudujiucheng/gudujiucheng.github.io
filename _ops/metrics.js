(() => {
  "use strict";
  const page = document.body.dataset.entry;
  const dnt =
    navigator.doNotTrack === "1" || navigator.globalPrivacyControl === true;
  const get = (key) => {
    try {
      return localStorage.getItem("hl:" + key);
    } catch {
      return null;
    }
  };
  const set = (key, value) => {
    try {
      localStorage.setItem("hl:" + key, value);
      return true;
    } catch {
      return false;
    }
  };
  let disabled = dnt || get("off") === "1";
  const device = document.body.classList.contains("mobileChat")
    ? "mobile"
    : "desktop";
  const channels = () => {
    let origin = "";
    try {
      origin = new URL(document.referrer).hostname;
    } catch {}
    if (origin === location.hostname) return "internal";
    if (/MicroMessenger/i.test(navigator.userAgent)) return "wechat";
    if (
      /(^|\.)(baidu\.com|bing\.com|google\.com|sogou\.com|so\.com|sm\.cn)$/.test(
        origin,
      )
    )
      return "search";
    return origin ? "other" : "direct";
  };
  const channel = channels();
  const kinds = ["buy", "exchange", "recycle", "repair"];
  const intent = (k) =>
    kinds.includes(k)
      ? k
      : kinds.includes(page)
        ? page
        : ["custom", "craft"].includes(page)
          ? "buy"
          : "general";
  function send(name, kind) {
    if (
      disabled ||
      navigator.webdriver ||
      location.hostname !== "honglang.online" ||
      location.protocol !== "https:"
    )
      return;
    // Only the pre-defined buckets below go to the server.
    fetch("/_measure", {
      method: "POST",
      headers: { "X-HL-Event": "1" },
      credentials: "omit",
      mode: "same-origin",
      referrerPolicy: "no-referrer",
      keepalive: true,
      body: [name, page, device, channel, intent(kind)].join("|"),
    }).catch(() => {});
  }
  const notice = document.createElement("button");
  notice.type = "button";
  notice.id = "privacyStats";
  notice.textContent = "隐私设置";
  notice.style.cssText = "font-size:13px;min-height:44px;margin-top:12px";
  const links = document.querySelector("#links");
  const find = document.querySelector("#find");
  if (links && find) {
    links.after(notice);
    const sync = () => { notice.hidden = links.hidden || !find.hidden; };
    const observer = new MutationObserver(sync);
    for (const el of [links, find]) observer.observe(el, { attributeFilter: ["hidden"] });
    sync();
  }
  notice.addEventListener("click", () => {
    const modal = document.createElement("dialog");
    modal.setAttribute("aria-label", "隐私设置");
    modal.className = "right";
    modal.innerHTML =
      '<div class="drawer"><div class="top"><h2>隐私设置</h2><button aria-label="关闭说明" style="font-size:26px">×</button></div><p>为了解哪些内容更有用，本站按天统计页面浏览、设备和来源类别，以及试算、咨询、扫码入口展示等次数。</p><p style="margin:18px 0">仅汇总分类计数，保留约一年。统计不会上传咨询草稿、试算数值、搜索词、完整来源网址或访客编号。每日去重只在本机记录最近访问日期。咨询跳转后的服务由微信提供。</p><p role="status" style="margin-bottom:18px"></p><button class="primary full"></button></div>';
    document.body.append(modal);
    const update = () => {
      modal.querySelector("[role=status]").textContent = disabled
        ? "本浏览器已停用统计。"
        : "本浏览器当前参与匿名统计。";
      modal.querySelector(".primary").textContent = dnt
        ? "遵循浏览器隐私设置"
        : disabled
          ? "允许匿名统计"
          : "停用本机访问统计";
      modal.querySelector(".primary").disabled = dnt;
    };
    modal.querySelector("button").onclick = () => modal.close();
    modal.querySelector(".primary").onclick = () => {
      disabled = !disabled;
      const ok = set("off", disabled ? "1" : "0");
      if (disabled) {
        try {
          localStorage.removeItem("hl:day");
        } catch {}
      }
      update();
      if (!ok)
        modal.querySelector("[role=status]").textContent +=
          " 浏览器禁用了本地存储，此选择仅本页有效。";
    };
    modal.onclose = () => modal.remove();
    update();
    modal.showModal();
  });
  let counted = false;
  function viewed() {
    if (document.visibilityState !== "visible" || counted || disabled) return;
    counted = true;
    send("view");
    const today = new Date(Date.now() + 8 * 3600000).toISOString().slice(0, 10);
    if (get("day") !== today && set("day", today)) send("daily");
  }
  viewed();
  document.addEventListener("visibilitychange", viewed);
  window.addEventListener("pageshow", (e) => {
    if (e.persisted) {
      counted = false;
      viewed();
    }
  });
  document.addEventListener(
    "click",
    (e) => {
      const tag = e.target.closest("a,button,summary");
      if (!tag) return;
      if (tag.matches('a[data-open="contact"],#openWeChat')) {
        const kind =
          tag.id === "openWeChat"
            ? document.querySelector("#intent [aria-pressed=true]")?.dataset
                .kind
            : tag.dataset.kind;
        send("wechat", kind);
      } else if (tag.matches('a[href^="tel:"]')) send("phone");
      else if (tag.matches("#copy")) send("copy");
      else if (tag.matches("article summary") && !tag.parentElement.open)
        send("faq");
      else if (tag.matches('[data-open="search"]')) send("search");
    },
    true,
  );
  document.addEventListener("hl:qr", () => {
    const shown = () => {
      if (document.querySelector("dialog[open] #consult:not([hidden]) #wechat"))
        send("qr");
    };
    if (document.hidden)
      document.addEventListener("visibilitychange", shown, { once: true });
    else shown();
  });
  for (const [selector, event] of [
    ["#swapcalc", "swap"],
    ["#recycle .ticket", "sell"],
  ]) {
    const area = document.querySelector(selector);
    if (!area) continue;
    let used = false;
    const mark = () => {
      if (!used && !area.querySelector(":invalid")) {
        used = true;
        send(event);
      }
    };
    area.addEventListener("input", mark);
    if (event === "swap")
      document
        .querySelectorAll("[data-weight]")
        .forEach((b) => b.addEventListener("click", mark));
  }
})();
