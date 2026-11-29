// ==UserScript==
// @name         迅雷凭证导出（LitePan 影视入库）
// @namespace    litepan-buei
// @version      1.0.0
// @description  打开迅雷分享页后自动捕获 x-captcha-token / x-device-id，一键复制成 LitePan「迅雷分享」需要的 JSON 凭证
// @author       buei
// @match        https://pan.xunlei.com/*
// @match        https://*.xunlei.com/*
// @run-at       document-start
// @grant        GM_setClipboard
// @grant        unsafeWindow
// ==/UserScript==

(function () {
  "use strict";

  // 有效期参考：LitePan 侧缓存 20 分钟，超时后需要重新复制一次。
  const TTL_MS = 20 * 60 * 1000;
  const PANEL_ID = "__buei_xl_cred_panel";

  const state = {
    captchaToken: "",
    deviceId: "",
    capturedAt: 0,
  };

  const win = typeof unsafeWindow !== "undefined" ? unsafeWindow : window;

  function pickHeader(headers, name) {
    if (!headers) return "";
    const key = name.toLowerCase();
    try {
      if (typeof headers.get === "function") {
        return headers.get(key) || headers.get(name) || "";
      }
      for (const headerName of Object.keys(headers)) {
        if (headerName.toLowerCase() === key) return headers[headerName] || "";
      }
    } catch {
      /* ignore */
    }
    return "";
  }

  function record(headers) {
    const token = String(pickHeader(headers, "x-captcha-token") || "").trim();
    const device = String(pickHeader(headers, "x-device-id") || pickHeader(headers, "x-guid") || "").trim();
    if (!token) return;
    const changed = token !== state.captchaToken || device !== state.deviceId;
    state.captchaToken = token;
    if (device) state.deviceId = device;
    state.capturedAt = Date.now();
    if (changed) render();
  }

  // ---- 拦截 fetch ----
  const originalFetch = win.fetch;
  if (typeof originalFetch === "function") {
    win.fetch = function (input, init) {
      try {
        if (init && init.headers) record(init.headers);
      } catch {
        /* ignore */
      }
      return originalFetch.apply(this, arguments);
    };
  }

  // ---- 拦截 XHR setRequestHeader ----
  const originalSetHeader = win.XMLHttpRequest && win.XMLHttpRequest.prototype.setRequestHeader;
  if (originalSetHeader) {
    win.XMLHttpRequest.prototype.setRequestHeader = function (name, value) {
      try {
        const key = String(name || "").toLowerCase();
        if (key === "x-captcha-token") {
          record({ "x-captcha-token": value });
        } else if (key === "x-device-id" || key === "x-guid") {
          const device = String(value || "").trim();
          if (device) state.deviceId = device;
          render();
        }
      } catch {
        /* ignore */
      }
      return originalSetHeader.apply(this, arguments);
    };
  }

  function credentialJSON() {
    return JSON.stringify({
      captcha_token: state.captchaToken,
      device_id: state.deviceId,
    });
  }

  function ageText() {
    if (!state.capturedAt) return "尚未捕获";
    const seconds = Math.max(0, Math.round((Date.now() - state.capturedAt) / 1000));
    const expired = Date.now() - state.capturedAt > TTL_MS;
    const text = seconds < 60 ? `${seconds} 秒前` : `${Math.round(seconds / 60)} 分钟前`;
    return expired ? `${text}（可能已过期，点开任意文件夹重新捕获）` : text;
  }

  function copyText(text, onDone) {
    const fallback = () => {
      try {
        const area = document.createElement("textarea");
        area.value = text;
        area.style.position = "fixed";
        area.style.opacity = "0";
        document.body.appendChild(area);
        area.select();
        document.execCommand("copy");
        document.body.removeChild(area);
        onDone && onDone(true);
      } catch {
        onDone && onDone(false);
      }
    };
    if (typeof GM_setClipboard === "function") {
      try {
        GM_setClipboard(text, "text");
        onDone && onDone(true);
        return;
      } catch {
        /* 落到兜底方案 */
      }
    }
    if (navigator.clipboard && navigator.clipboard.writeText) {
      navigator.clipboard.writeText(text).then(
        () => onDone && onDone(true),
        fallback,
      );
      return;
    }
    fallback();
  }

  function ensurePanel() {
    let host = document.getElementById(PANEL_ID);
    if (host) return host.shadowRoot;
    host = document.createElement("div");
    host.id = PANEL_ID;
    host.style.cssText = "position:fixed;right:16px;bottom:16px;z-index:2147483647;";
    const shadow = host.attachShadow({ mode: "open" });
    shadow.innerHTML = `
      <style>
        .box {
          box-sizing: border-box;
          width: 300px;
          padding: 12px 14px;
          border-radius: 12px;
          background: #1f2937;
          color: #f9fafb;
          font: 12px/1.5 -apple-system, BlinkMacSystemFont, "Segoe UI", "PingFang SC", "Microsoft YaHei", sans-serif;
          box-shadow: 0 10px 30px rgba(0, 0, 0, 0.35);
        }
        .title { display: flex; align-items: center; gap: 6px; font-weight: 600; font-size: 13px; margin-bottom: 8px; }
        .dot { width: 8px; height: 8px; border-radius: 50%; background: #6b7280; }
        .dot.on { background: #22c55e; }
        .row { display: flex; gap: 6px; margin-bottom: 4px; color: #d1d5db; }
        .row b { color: #f9fafb; font-weight: 500; flex: 0 0 66px; }
        .val { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-family: ui-monospace, Menlo, monospace; }
        .status { margin: 6px 0 10px; color: #9ca3af; }
        .status.warn { color: #fbbf24; }
        .actions { display: flex; gap: 8px; }
        button {
          flex: 1;
          padding: 6px 10px;
          border: none;
          border-radius: 8px;
          background: #2563eb;
          color: #fff;
          font-size: 12px;
          cursor: pointer;
        }
        button:hover { background: #1d4ed8; }
        button.ghost { background: rgba(255, 255, 255, 0.12); }
        button.ghost:hover { background: rgba(255, 255, 255, 0.2); }
        button:disabled { opacity: 0.5; cursor: not-allowed; }
        .tip { margin-top: 8px; color: #9ca3af; font-size: 11px; }
      </style>
      <div class="box">
        <div class="title"><span class="dot"></span><span>LitePan 迅雷凭证</span></div>
        <div class="row"><b>captcha</b><span class="val" data-role="token">尚未捕获</span></div>
        <div class="row"><b>device_id</b><span class="val" data-role="device">尚未捕获</span></div>
        <div class="status" data-role="status">打开分享页后会自动捕获，请稍等…</div>
        <div class="actions">
          <button data-role="copy">复制 JSON</button>
          <button class="ghost" data-role="hide">隐藏</button>
        </div>
        <div class="tip">粘贴到 LitePan「影视入库 → 新建收藏 → 凭证」，20 分钟内有效。</div>
      </div>
    `;
    (document.body || document.documentElement).appendChild(host);

    const $ = (role) => shadow.querySelector(`[data-role="${role}"]`);
    $("copy").addEventListener("click", () => {
      if (!state.captchaToken) {
        $("status").textContent = "还没有捕获到凭证，请刷新页面或点开任意文件夹";
        $("status").className = "status warn";
        return;
      }
      copyText(credentialJSON(), (ok) => {
        $("status").textContent = ok ? "已复制到剪贴板，去 LitePan 粘贴即可" : "复制失败，请手动复制（见控制台）";
        $("status").className = ok ? "status" : "status warn";
        if (!ok) console.log("[LitePan 迅雷凭证]", credentialJSON());
      });
    });
    $("hide").addEventListener("click", () => {
      host.style.display = "none";
      setTimeout(() => {
        host.style.display = "";
      }, 1500);
    });
    return shadow;
  }

  function render() {
    if (!document.body) return;
    const shadow = ensurePanel();
    if (!shadow) return;
    const $ = (role) => shadow.querySelector(`[data-role="${role}"]`);
    const token = $("token");
    const device = $("device");
    const status = $("status");
    if (!token) return;
    token.textContent = state.captchaToken ? `${state.captchaToken.slice(0, 18)}…（${state.captchaToken.length} 字符）` : "尚未捕获";
    token.title = state.captchaToken;
    device.textContent = state.deviceId || "未捕获（可用内置值）";
    device.title = state.deviceId;
    const expired = state.capturedAt && Date.now() - state.capturedAt > TTL_MS;
    status.textContent = state.captchaToken ? `捕获时间：${ageText()}` : "打开分享页后会自动捕获，请稍等…";
    status.className = expired || !state.captchaToken ? "status warn" : "status";
    const dot = shadow.querySelector(".dot");
    if (dot) dot.className = state.captchaToken && !expired ? "dot on" : "dot";
    const copy = $("copy");
    if (copy) copy.disabled = !state.captchaToken;
  }

  // 页面初次加载可能还没有请求，先渲染面板，随后由拦截器更新。
  if (document.body) {
    render();
  } else {
    document.addEventListener("DOMContentLoaded", render, { once: true });
  }
  // 状态文案里的时间提示需要跟着走。
  setInterval(render, 10000);
})();
