export type ShareLinkProvider = "guangya" | "quark" | "xunlei";

// buei 定制：识别磁力链接（magnet:?xt=urn:btih:...）。磁力收藏走光鸭离线下载解析。
export function isMagnetLink(input: string): boolean {
  return input.trim().toLowerCase().startsWith("magnet:?xt=urn:btih:");
}

// 各云盘分享链接的域名（含子域）。
const GUANGYA_DOMAINS = ["guangyapan.com"];
const QUARK_DOMAINS = ["quark.cn"];
// 迅雷云盘分享：pan.xunlei.com/s/xxx?pwd=xxxx
const XUNLEI_DOMAINS = ["xunlei.com"];

const URL_IN_TEXT = /https?:\/\/[^\s<>"'，。；、）)】]+/i;

// 把用户输入里的链接解析成 URL：先找带协议的链接（允许夹在分享口令里），
// 再尝试把整段输入当成裸域名（www.guangyapan.com/s/xxx）。解析失败一律返回 null。
function parseShareURL(input: string): URL | null {
  const text = String(input ?? "").trim();
  if (!text) return null;

  let candidate = URL_IN_TEXT.exec(text)?.[0] ?? "";
  if (!candidate) {
    // 裸域名：不含空白、至少一个点，才补协议尝试解析。
    if (/\s/.test(text) || !text.includes(".")) return null;
    candidate = `https://${text}`;
  }

  try {
    const url = new URL(candidate);
    if (url.protocol !== "http:" && url.protocol !== "https:") return null;
    if (!url.hostname.includes(".")) return null;
    return url;
  } catch {
    return null;
  }
}

function hostMatchesDomain(hostname: string, domains: string[]): boolean {
  const host = hostname.toLowerCase();
  return domains.some((domain) => host === domain || host.endsWith(`.${domain}`));
}

// buei 定制：影视入库的 + 收藏弹窗只自动识别光鸭；其他链接按手动选择的云盘保存。
// 必须同时满足「合法的 http(s) 链接」和「已知云盘域名」，纯文字（如「光鸭」「夸克」）不参与识别。
export function detectShareLinkProvider(input: string): ShareLinkProvider | null {
  const url = parseShareURL(input);
  if (!url) return null;
  if (hostMatchesDomain(url.hostname, GUANGYA_DOMAINS)) return "guangya";
  if (hostMatchesDomain(url.hostname, QUARK_DOMAINS)) return "quark";
  if (hostMatchesDomain(url.hostname, XUNLEI_DOMAINS) && /\/s\//i.test(url.pathname)) return "xunlei";
  return null;
}
