import { getApiBaseUrl } from "./client";

const TOKEN_KEY = "meme-game-admin-token";

export function getAdminToken(): string {
  return typeof window === "undefined" ? "" : (localStorage.getItem(TOKEN_KEY) ?? "");
}

export function setAdminToken(token: string): void {
  if (typeof window === "undefined") return;
  if (token) {
    localStorage.setItem(TOKEN_KEY, token);
  } else {
    localStorage.removeItem(TOKEN_KEY);
  }
}

function authHeaders(): Record<string, string> {
  const t = getAdminToken();
  return t ? { Authorization: `Bearer ${t}` } : {};
}

async function handle<T>(res: Response): Promise<T> {
  if (!res.ok) {
    const body = await res.json().catch(() => ({}));
    throw new Error(body?.error ?? `HTTP ${res.status}`);
  }
  return res.json();
}

const adminFetchOptions: RequestInit = { credentials: "include" };

export async function loginAdmin(input: { username: string; password: string }): Promise<void> {
  const res = await fetch(`${getApiBaseUrl()}/api/v1/admin/login`, {
    ...adminFetchOptions,
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(input),
  });
  await handle<unknown>(res);
}

export async function logoutAdmin(): Promise<void> {
  const res = await fetch(`${getApiBaseUrl()}/api/v1/admin/logout`, {
    ...adminFetchOptions,
    method: "POST",
    headers: authHeaders(),
  });
  await handle<unknown>(res);
  setAdminToken("");
}

export async function getAdminSession(): Promise<boolean> {
  const res = await fetch(`${getApiBaseUrl()}/api/v1/admin/session`, {
    ...adminFetchOptions,
    headers: authHeaders(),
  });
  return res.ok;
}

export interface AdminSummary {
  memesTotal: number;
  memesActive: number;
  memesHidden: number;
  situationsTotal: number;
  situationsActive: number;
  situationsHidden: number;
  tagsTotal: number;
  suggestionsTotal: number;
  suggestionsPending: number;
  matchesTotal: number;
  matchesActive: number;
}

export async function getAdminSummary(): Promise<AdminSummary> {
  const res = await fetch(`${getApiBaseUrl()}/api/v1/admin/summary`, { ...adminFetchOptions, headers: authHeaders() });
  const body = await handle<{ summary: AdminSummary }>(res);
  return body.summary;
}

// ─── Memes ─────────────────────────────────────────────────────────────────

export interface AdminMeme {
  id: string;
  title: string | null;
  imageUrl: string;
  language: string | null;
  tagIds: string[];
  tagSlugs: string[];
  isActive: boolean;
}

export async function listMemes(opts: { tagId?: string; q?: string; limit?: number; offset?: number } = {}): Promise<AdminMeme[]> {
  const params = new URLSearchParams();
  if (opts.tagId) params.set("tagId", opts.tagId);
  if (opts.q) params.set("q", opts.q);
  if (opts.limit) params.set("limit", String(opts.limit));
  if (opts.offset) params.set("offset", String(opts.offset));
  const res = await fetch(`${getApiBaseUrl()}/api/v1/admin/memes?${params}`, { ...adminFetchOptions, headers: authHeaders() });
  const body = await handle<{ memes: AdminMeme[] | null }>(res);
  return body.memes ?? [];
}

export async function createMemeFromFile(input: {
  file: File;
  title?: string;
  language?: string;
  tagIds?: string[];
}): Promise<AdminMeme> {
  const form = new FormData();
  form.append("file", input.file);
  if (input.title) form.append("title", input.title);
  if (input.language) form.append("language", input.language);
  if (input.tagIds && input.tagIds.length > 0) form.append("tagIds", input.tagIds.join(","));
  const res = await fetch(`${getApiBaseUrl()}/api/v1/admin/memes`, {
    ...adminFetchOptions,
    method: "POST",
    headers: authHeaders(),
    body: form,
  });
  const body = await handle<{ meme: AdminMeme }>(res);
  return body.meme;
}

export async function createMemeFromURL(input: {
  imageUrl: string;
  title?: string;
  language?: string;
  tagIds?: string[];
  keepExternal?: boolean;
}): Promise<AdminMeme> {
  const res = await fetch(`${getApiBaseUrl()}/api/v1/admin/memes`, {
    ...adminFetchOptions,
    method: "POST",
    headers: { ...authHeaders(), "Content-Type": "application/json" },
    body: JSON.stringify(input),
  });
  const body = await handle<{ meme: AdminMeme }>(res);
  return body.meme;
}

export async function replaceMemeImageFromFile(id: string, input: { file: File }): Promise<AdminMeme> {
  const form = new FormData();
  form.append("file", input.file);
  const res = await fetch(`${getApiBaseUrl()}/api/v1/admin/memes/${id}/image`, {
    ...adminFetchOptions,
    method: "PATCH",
    headers: authHeaders(),
    body: form,
  });
  const body = await handle<{ meme: AdminMeme }>(res);
  return body.meme;
}

export async function replaceMemeImageFromURL(id: string, input: { imageUrl: string; keepExternal?: boolean }): Promise<AdminMeme> {
  const res = await fetch(`${getApiBaseUrl()}/api/v1/admin/memes/${id}/image`, {
    ...adminFetchOptions,
    method: "PATCH",
    headers: { ...authHeaders(), "Content-Type": "application/json" },
    body: JSON.stringify(input),
  });
  const body = await handle<{ meme: AdminMeme }>(res);
  return body.meme;
}

export async function updateMeme(id: string, patch: Partial<Pick<AdminMeme, "title" | "language" | "tagIds" | "isActive">>): Promise<AdminMeme> {
  const res = await fetch(`${getApiBaseUrl()}/api/v1/admin/memes/${id}`, {
    ...adminFetchOptions,
    method: "PATCH",
    headers: { ...authHeaders(), "Content-Type": "application/json" },
    body: JSON.stringify(patch),
  });
  const body = await handle<{ meme: AdminMeme }>(res);
  return body.meme;
}

export async function bulkUpdateMemeTags(input: { ids: string[]; addTagIds?: string[]; removeTagIds?: string[] }): Promise<void> {
  const res = await fetch(`${getApiBaseUrl()}/api/v1/admin/memes/bulk-tags`, {
    ...adminFetchOptions,
    method: "PATCH",
    headers: { ...authHeaders(), "Content-Type": "application/json" },
    body: JSON.stringify(input),
  });
  await handle<unknown>(res);
}

export async function deleteMeme(id: string): Promise<void> {
  const res = await fetch(`${getApiBaseUrl()}/api/v1/admin/memes/${id}`, {
    ...adminFetchOptions,
    method: "DELETE",
    headers: authHeaders(),
  });
  await handle<unknown>(res);
}

// ─── Situations ────────────────────────────────────────────────────────────

export interface AdminSituation {
  id: string;
  text: string;
  language: string | null;
  tagIds: string[];
  tagSlugs: string[];
  isActive: boolean;
}

export async function listSituations(opts: { tagId?: string; q?: string; limit?: number; offset?: number } = {}): Promise<AdminSituation[]> {
  const params = new URLSearchParams();
  if (opts.tagId) params.set("tagId", opts.tagId);
  if (opts.q) params.set("q", opts.q);
  if (opts.limit) params.set("limit", String(opts.limit));
  if (opts.offset) params.set("offset", String(opts.offset));
  const res = await fetch(`${getApiBaseUrl()}/api/v1/admin/situations?${params}`, { ...adminFetchOptions, headers: authHeaders() });
  const body = await handle<{ situations: AdminSituation[] | null }>(res);
  return body.situations ?? [];
}

export async function createSituation(input: { text: string; language?: string; tagIds?: string[] }): Promise<AdminSituation> {
  const res = await fetch(`${getApiBaseUrl()}/api/v1/admin/situations`, {
    ...adminFetchOptions,
    method: "POST",
    headers: { ...authHeaders(), "Content-Type": "application/json" },
    body: JSON.stringify(input),
  });
  const body = await handle<{ situation: AdminSituation }>(res);
  return body.situation;
}

export async function updateSituation(id: string, patch: Partial<Pick<AdminSituation, "text" | "language" | "tagIds" | "isActive">>): Promise<AdminSituation> {
  const res = await fetch(`${getApiBaseUrl()}/api/v1/admin/situations/${id}`, {
    ...adminFetchOptions,
    method: "PATCH",
    headers: { ...authHeaders(), "Content-Type": "application/json" },
    body: JSON.stringify(patch),
  });
  const body = await handle<{ situation: AdminSituation }>(res);
  return body.situation;
}

export async function deleteSituation(id: string): Promise<void> {
  const res = await fetch(`${getApiBaseUrl()}/api/v1/admin/situations/${id}`, {
    ...adminFetchOptions,
    method: "DELETE",
    headers: authHeaders(),
  });
  await handle<unknown>(res);
}

// ─── Tags ──────────────────────────────────────────────────────────────────

export type TagAppliesTo = "meme" | "situation" | "both";

export interface Tag {
  id: string;
  slug: string;
  label: string;
  appliesTo: TagAppliesTo;
  isFilterable: boolean;
  isSafeDefault: boolean;
  requiresExplicitSelection: boolean;
  isActive: boolean;
}

export interface ListTagsOpts {
  /** "meme" / "situation" filters in tags applicable to that entity (incl. 'both'). */
  appliesTo?: TagAppliesTo;
  /** When true, only filterable tags are returned. Public endpoint defaults to true. */
  filterable?: boolean | "all";
}

function tagQuery(opts: ListTagsOpts): string {
  const params = new URLSearchParams();
  if (opts.appliesTo) params.set("appliesTo", opts.appliesTo);
  if (opts.filterable === "all") params.set("filterable", "all");
  else if (opts.filterable === false) params.set("filterable", "all"); // server default is filtered
  return params.toString();
}

/** Admin tag list: includes is_filterable=false rows so the admin can manage internal tags too. */
export async function listAdminTags(opts: ListTagsOpts = {}): Promise<Tag[]> {
  // Admin always wants to see the full taxonomy.
  const params = new URLSearchParams();
  if (opts.appliesTo) params.set("appliesTo", opts.appliesTo);
  // Admin endpoint defaults to "all" — explicit filter only if caller asks.
  if (opts.filterable === true) params.set("filterable", "true");
  const res = await fetch(`${getApiBaseUrl()}/api/v1/admin/tags?${params}`, { ...adminFetchOptions, headers: authHeaders() });
  const body = await handle<{ tags: Tag[] | null }>(res);
  return body.tags ?? [];
}

/** Public tag list: defaults to filterable-only so the lobby UI doesn't see internal tags. */
export async function listPublicTags(opts: ListTagsOpts = {}): Promise<Tag[]> {
  const res = await fetch(`${getApiBaseUrl()}/api/v1/tags?${tagQuery(opts)}`);
  const body = await handle<{ tags: Tag[] | null }>(res);
  return body.tags ?? [];
}

export async function createTag(input: {
  slug: string;
  label: string;
  appliesTo?: TagAppliesTo;
  isFilterable?: boolean;
  isSafeDefault?: boolean;
  requiresExplicitSelection?: boolean;
}): Promise<Tag> {
  const res = await fetch(`${getApiBaseUrl()}/api/v1/admin/tags`, {
    ...adminFetchOptions,
    method: "POST",
    headers: { ...authHeaders(), "Content-Type": "application/json" },
    body: JSON.stringify(input),
  });
  const body = await handle<{ tag: Tag }>(res);
  return body.tag;
}

export async function updateTag(id: string, patch: Partial<Pick<Tag, "label" | "appliesTo" | "isFilterable" | "isSafeDefault" | "requiresExplicitSelection" | "isActive">>): Promise<Tag> {
  const res = await fetch(`${getApiBaseUrl()}/api/v1/admin/tags/${id}`, {
    ...adminFetchOptions,
    method: "PATCH",
    headers: { ...authHeaders(), "Content-Type": "application/json" },
    body: JSON.stringify(patch),
  });
  const body = await handle<{ tag: Tag }>(res);
  return body.tag;
}

export async function deleteTag(id: string): Promise<void> {
  const res = await fetch(`${getApiBaseUrl()}/api/v1/admin/tags/${id}`, {
    ...adminFetchOptions,
    method: "DELETE",
    headers: authHeaders(),
  });
  await handle<unknown>(res);
}

// ─── Suggestions ──────────────────────────────────────────────────────────

export interface Suggestion {
  id: string;
  kind: "meme" | "situation";
  title: string | null;
  imageUrl: string | null;
  text: string | null;
  language: string | null;
  notes: string | null;
  tagIds: string[];
  status: string;
  moderationNote: string | null;
  createdAt: string;
  updatedAt: string;
  reviewedAt: string | null;
  memeId: string | null;
  situationId: string | null;
}

export async function listSuggestions(status?: string): Promise<Suggestion[]> {
  const params = new URLSearchParams();
  if (status) params.set("status", status);
  const res = await fetch(`${getApiBaseUrl()}/api/v1/admin/suggestions?${params}`, { ...adminFetchOptions, headers: authHeaders() });
  const body = await handle<{ suggestions: Suggestion[] | null }>(res);
  return body.suggestions ?? [];
}

export async function approveSuggestion(id: string): Promise<{ suggestion: Suggestion }> {
  const res = await fetch(`${getApiBaseUrl()}/api/v1/admin/suggestions/${id}/approve`, {
    ...adminFetchOptions,
    method: "POST",
    headers: authHeaders(),
  });
  return handle<{ suggestion: Suggestion }>(res);
}

export async function rejectSuggestion(id: string, moderationNote?: string): Promise<{ suggestion: Suggestion }> {
  const res = await fetch(`${getApiBaseUrl()}/api/v1/admin/suggestions/${id}/reject`, {
    ...adminFetchOptions,
    method: "POST",
    headers: { ...authHeaders(), "Content-Type": "application/json" },
    body: JSON.stringify({ moderationNote }),
  });
  return handle<{ suggestion: Suggestion }>(res);
}
