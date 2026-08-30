import { getApiBaseUrl } from "./client";

export function resolveMediaURL(url: string): string {
  if (!url) return "";
  if (/^(https?:|data:)/i.test(url)) return url;
  if (!url.startsWith("/")) return url;

  try {
    return new URL(url, getApiBaseUrl()).toString();
  } catch {
    return url;
  }
}
