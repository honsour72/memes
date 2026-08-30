import React, { useEffect, useMemo, useState } from "react";
import { Link } from "react-router-dom";
import * as admin from "../../api/admin";
import type { AdminMeme, AdminSituation, AdminSummary, Tag, TagAppliesTo } from "../../api/admin";
import { getApiBaseUrl } from "../../api/client";

type TabId = "overview" | "memes" | "situations" | "tags" | "suggestions";
type StatusFilter = "all" | "active" | "hidden";
type TagVisibilityFilter = "all" | "visible" | "hidden" | "safe" | "explicit";
type MemeModalMode = "create" | "edit" | "replace";
type TagDefaultMode = "normal" | "safe" | "explicit";

function resolveUrl(url: string): string {
  if (!url) return "";
  if (/^(https?:|data:)/.test(url)) return url;
  if (url.startsWith("/")) {
    try {
      return new URL(url, getApiBaseUrl()).toString();
    } catch {
      return url;
    }
  }
  return url;
}

function sameStringSet(a: string[], b: string[]): boolean {
  if (a.length !== b.length) return false;
  const left = [...a].sort();
  const right = [...b].sort();
  return left.every((v, i) => v === right[i]);
}

function usePersistentState<T>(key: string, initial: T): [T, React.Dispatch<React.SetStateAction<T>>] {
  const [value, setValue] = useState<T>(() => {
    if (typeof window === "undefined") return initial;
    const raw = window.localStorage.getItem(key);
    if (!raw) return initial;
    try {
      return JSON.parse(raw) as T;
    } catch {
      return initial;
    }
  });
  useEffect(() => {
    if (typeof window === "undefined") return;
    window.localStorage.setItem(key, JSON.stringify(value));
  }, [key, value]);
  return [value, setValue];
}

const appliesToLabel: Record<TagAppliesTo, string> = {
  both: "мемы и ситуации",
  meme: "только мемы",
  situation: "только ситуации",
};

const tagDefaultModeLabels: Record<TagDefaultMode, string> = {
  normal: "Обычный",
  safe: "По умолчанию включен в игру",
  explicit: "Включать только при явном выборе",
};

function tagDefaultModeFromFlags(isSafeDefault: boolean, requiresExplicitSelection: boolean): TagDefaultMode {
  if (isSafeDefault) return "safe";
  if (requiresExplicitSelection) return "explicit";
  return "normal";
}

function tagDefaultModePatch(mode: TagDefaultMode): Pick<Tag, "isSafeDefault" | "requiresExplicitSelection"> {
  return {
    isSafeDefault: mode === "safe",
    requiresExplicitSelection: mode === "explicit",
  };
}

export const AdminPage: React.FC = () => {
  const [authenticated, setAuthenticated] = useState<boolean | null>(null);
  const [tab, setTab] = useState<TabId>("overview");
  const [summary, setSummary] = useState<AdminSummary | null>(null);

  useEffect(() => {
    admin.getAdminSession().then(setAuthenticated).catch(() => setAuthenticated(false));
  }, []);

  const refreshSummary = async () => {
    const next = await admin.getAdminSummary().catch(() => null);
    setSummary(next);
  };

  useEffect(() => {
    if (authenticated) {
      refreshSummary();
    }
  }, [authenticated]);

  const logout = async () => {
    await admin.logoutAdmin().catch(() => undefined);
    setAuthenticated(false);
  };

  if (authenticated === null) {
    return (
      <div className="app-shell">
        <main className="app-main">
          <section className="card">Загрузка...</section>
        </main>
      </div>
    );
  }

  if (!authenticated) {
    return (
      <div className="app-shell">
        <main className="app-main">
          <section className="card admin-login-card">
            <h2 className="card-title">Админка</h2>
            <p className="card-subtitle">Вход для управления мемами, ситуациями и тегами.</p>
            <LoginForm onLogin={() => setAuthenticated(true)} />
            <Link to="/" className="btn-ghost admin-home-link">
              На главную
            </Link>
          </section>
        </main>
      </div>
    );
  }

  return (
    <div className="app-shell">
      <main className="app-main admin-main">
        <section className="admin-card">
          <header className="card-header admin-header">
            <div>
              <h2 className="card-title">Админка</h2>
              <p className="card-subtitle">Мемы, ситуации и теги для игры.</p>
            </div>
            <div className="card-actions">
              <Link to="/" className="btn-ghost">На главную</Link>
              <button type="button" className="btn-outline" onClick={logout}>Выйти</button>
            </div>
          </header>

          <div className="admin-tabs" role="tablist" aria-label="Разделы админки">
            {[
              ["overview", "Обзор", null],
              ["memes", "Мемы", summary?.memesTotal],
              ["situations", "Ситуации", summary?.situationsTotal],
              ["tags", "Теги", summary?.tagsTotal],
              ["suggestions", "Предложенное", summary?.suggestionsPending],
            ].map(([id, label, count]) => (
              <button
                key={id}
                type="button"
                role="tab"
                aria-selected={tab === id}
                className={`pill ${tab === id ? "pill-active" : ""}`}
                onClick={() => setTab(id as TabId)}
              >
                {label}{typeof count === "number" ? ` ${count}` : ""}
              </button>
            ))}
          </div>

          {tab === "overview" && <OverviewTab summary={summary} onRefresh={refreshSummary} onNavigate={setTab} />}
          {tab === "memes" && <MemesTab onChanged={refreshSummary} />}
          {tab === "situations" && <SituationsTab onChanged={refreshSummary} />}
          {tab === "tags" && <TagsTab onChanged={refreshSummary} />}
          {tab === "suggestions" && <SuggestionsTab onChanged={refreshSummary} />}
        </section>
      </main>
    </div>
  );
};

const LoginForm: React.FC<{ onLogin: () => void }> = ({ onLogin }) => {
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<string | null>(null);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setErr(null);
    setBusy(true);
    try {
      await admin.loginAdmin({ username: username.trim(), password });
      onLogin();
    } catch (error: any) {
      setErr(error?.message ?? "Не удалось войти");
    } finally {
      setBusy(false);
    }
  };

  return (
    <form onSubmit={submit} className="admin-login-form">
      <div className="field">
        <label className="field-label" htmlFor="admin-username">Логин</label>
        <input id="admin-username" className="field-input" value={username} autoFocus onChange={(e) => setUsername(e.target.value)} />
      </div>
      <div className="field">
        <label className="field-label" htmlFor="admin-password">Пароль</label>
        <input id="admin-password" className="field-input" type="password" value={password} onChange={(e) => setPassword(e.target.value)} />
      </div>
      {err && <p className="admin-error">{err}</p>}
      <button type="submit" className="btn" disabled={busy || !username.trim() || !password}>
        {busy ? "Входим..." : "Войти"}
      </button>
    </form>
  );
};

const OverviewTab: React.FC<{ summary: AdminSummary | null; onRefresh: () => void; onNavigate: (tab: TabId) => void }> = ({ summary, onRefresh, onNavigate }) => (
  <div className="admin-section">
    <div className="admin-topbar">
      <button type="button" className="btn-outline" onClick={onRefresh}>Обновить</button>
    </div>
    <div className="admin-summary-grid">
      <SummaryCard title="Мемы" total={summary?.memesTotal} meta={`активных ${summary?.memesActive ?? 0}, скрытых ${summary?.memesHidden ?? 0}`} onClick={() => onNavigate("memes")} />
      <SummaryCard title="Ситуации" total={summary?.situationsTotal} meta={`активных ${summary?.situationsActive ?? 0}, скрытых ${summary?.situationsHidden ?? 0}`} onClick={() => onNavigate("situations")} />
      <SummaryCard title="Теги" total={summary?.tagsTotal} meta="ручная таксономия" onClick={() => onNavigate("tags")} />
      <SummaryCard title="Предложения" total={summary?.suggestionsTotal} meta={`ожидают ${summary?.suggestionsPending ?? 0}`} onClick={() => onNavigate("suggestions")} />
    </div>
  </div>
);

const SummaryCard: React.FC<{ title: string; total?: number; meta: string; onClick: () => void }> = ({ title, total, meta, onClick }) => (
  <button type="button" className="admin-summary-card admin-summary-link" onClick={onClick}>
    <span className="muted">{title}</span>
    <strong>{typeof total === "number" ? total : "..."}</strong>
    <span>{meta}</span>
  </button>
);

const TagPicker: React.FC<{
  tags: Tag[];
  selected: string[];
  onChange: (next: string[]) => void;
}> = ({ tags, selected, onChange }) => {
  const toggle = (id: string) =>
    onChange(selected.includes(id) ? selected.filter((x) => x !== id) : [...selected, id]);
  return (
    <div className="admin-tag-picker">
      {tags.map((t) => (
        <button
          key={t.id}
          type="button"
          className={`pill ${selected.includes(t.id) ? "pill-active" : ""}`}
          onClick={() => toggle(t.id)}
          title={t.slug}
        >
          {t.label}
        </button>
      ))}
      {tags.length === 0 && <span className="muted">Тегов пока нет</span>}
    </div>
  );
};

const TagPickerWithAdd: React.FC<{
  tags: Tag[];
  selected: string[];
  onChange: (next: string[]) => void;
}> = ({ tags, selected, onChange }) => {
  const [open, setOpen] = useState(false);
  const selectedTags = tags.filter((tag) => selected.includes(tag.id));
  const availableTags = tags.filter((tag) => !selected.includes(tag.id));

  return (
    <div className="tag-picker">
      <div className="selected-tags">
        {selectedTags.length > 0
          ? selectedTags.map((tag) => (
              <button
                key={tag.id}
                type="button"
                className="pill pill-active tag-pill"
                onClick={() => onChange(selected.filter((id) => id !== tag.id))}
                title={`Убрать тег ${tag.label}`}
              >
                <span>{tag.label}</span>
                <span className="tag-pill-remove" aria-hidden="true">×</span>
              </button>
            ))
          : <span className="muted">Теги не выбраны</span>}
      </div>
      <button type="button" className="btn-icon" aria-label="Добавить тег" onClick={() => setOpen((value) => !value)}>
        +
      </button>
      {open && (
        <select
          className="field-select tag-select tag-picker-select"
          value=""
          onChange={(event) => {
            if (!event.target.value) return;
            onChange([...selected, event.target.value]);
            setOpen(false);
          }}
        >
          <option value="">Выберите тег</option>
          {availableTags.map((tag) => (
            <option key={tag.id} value={tag.id}>{tag.label}</option>
          ))}
        </select>
      )}
    </div>
  );
};

const Modal: React.FC<{
  title: string;
  onClose: () => void;
  children: React.ReactNode;
}> = ({ title, onClose, children }) => {
  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === "Escape") onClose();
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [onClose]);

  return (
    <div className="admin-modal-backdrop" role="presentation" onMouseDown={onClose}>
      <section className="admin-modal" role="dialog" aria-modal="true" aria-label={title} onMouseDown={(e) => e.stopPropagation()}>
        <header className="admin-modal-header">
          <h3>{title}</h3>
          <button type="button" className="btn-outline" onClick={onClose}>Закрыть</button>
        </header>
        {children}
      </section>
    </div>
  );
};

const MemesTab: React.FC<{ onChanged: () => void }> = ({ onChanged }) => {
  const [memes, setMemes] = useState<AdminMeme[]>([]);
  const [tags, setTags] = useState<Tag[]>([]);
  const [selectedIDs, setSelectedIDs] = useState<string[]>([]);
  const [query, setQuery] = useState("");
  const [tagFilter, setTagFilter] = useState("");
  const [statusFilter, setStatusFilter] = useState<StatusFilter>("all");
  const [memeModal, setMemeModal] = useState<{ mode: MemeModalMode; meme?: AdminMeme } | null>(null);
  const [bulkTagModal, setBulkTagModal] = useState(false);
  const [err, setErr] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const memeTags = useMemo(() => tags.filter((t) => t.appliesTo === "meme" || t.appliesTo === "both"), [tags]);
  const filteredMemes = useMemo(() => {
    const q = query.trim().toLowerCase();
    return memes.filter((m) => {
      if (statusFilter === "active" && !m.isActive) return false;
      if (statusFilter === "hidden" && m.isActive) return false;
      if (tagFilter && !m.tagIds.includes(tagFilter)) return false;
      if (!q) return true;
      return [m.title ?? "", m.language ?? "", ...m.tagSlugs].join(" ").toLowerCase().includes(q);
    });
  }, [memes, query, statusFilter, tagFilter]);

  const refresh = async () => {
    try {
      const [m, t] = await Promise.all([
        admin.listMemes({ limit: 500 }),
        admin.listAdminTags({ appliesTo: "meme" }),
      ]);
      setMemes(m);
      setTags(t);
      setErr(null);
    } catch (e: any) {
      setErr(e?.message ?? "Не удалось загрузить мемы");
    }
  };

  useEffect(() => {
    refresh();
  }, []);

  const updateMeme = (updated: AdminMeme) => {
    setMemes((prev) => prev.map((m) => (m.id === updated.id ? updated : m)));
  };

  const toggleSelected = (id: string) => {
    setSelectedIDs((prev) => (prev.includes(id) ? prev.filter((x) => x !== id) : [...prev, id]));
  };

  const setMemeActive = async (ids: string[], isActive: boolean) => {
    setBusy(true);
    try {
      await Promise.all(ids.map((id) => admin.updateMeme(id, { isActive })));
      setSelectedIDs((prev) => prev.filter((id) => !ids.includes(id)));
      await refresh();
      onChanged();
    } catch (e: any) {
      setErr(e?.message ?? "Не удалось изменить видимость мемов");
    } finally {
      setBusy(false);
    }
  };

  const removeMemes = async (ids: string[]) => {
    if (!confirm(`Перенести выбранные мемы в архив: ${ids.length}? Их можно будет восстановить.`)) return;
    setBusy(true);
    try {
      await Promise.all(ids.map((id) => admin.deleteMeme(id)));
      setSelectedIDs([]);
      await refresh();
      onChanged();
    } catch (e: any) {
      setErr(e?.message ?? "Не удалось архивировать мемы");
    } finally {
      setBusy(false);
    }
  };

  const addTagsToSelected = async (tagIds: string[]) => {
    if (selectedIDs.length === 0 || tagIds.length === 0) return;
    setBusy(true);
    try {
      await admin.bulkUpdateMemeTags({ ids: selectedIDs, addTagIds: tagIds });
      setBulkTagModal(false);
      setSelectedIDs([]);
      await refresh();
      onChanged();
    } catch (e: any) {
      setErr(e?.message ?? "Не удалось добавить теги");
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="admin-section">
      <div className="admin-topbar">
        <button type="button" className="btn" onClick={() => setMemeModal({ mode: "create" })}>Добавить мем</button>
        <div className="admin-filter-row">
          <input className="field-input" value={query} onChange={(e) => setQuery(e.target.value)} placeholder="Поиск по названию или тегу" />
          <select className="field-input" value={tagFilter} onChange={(e) => setTagFilter(e.target.value)}>
            <option value="">все теги</option>
            {memeTags.map((t) => <option key={t.id} value={t.id}>{t.label}</option>)}
          </select>
          <select className="field-input" value={statusFilter} onChange={(e) => setStatusFilter(e.target.value as StatusFilter)}>
            <option value="all">все</option>
            <option value="active">активные</option>
            <option value="hidden">скрытые</option>
          </select>
        </div>
      </div>

      {err && <p className="admin-error">{err}</p>}

      <div className="admin-meme-grid">
        {filteredMemes.map((m) => (
          <MemeCard
            key={m.id}
            meme={m}
            selected={selectedIDs.includes(m.id)}
            busy={busy}
            onSelect={() => toggleSelected(m.id)}
            onOpen={() => setMemeModal({ mode: "edit", meme: m })}
            onToggleVisible={() => setMemeActive([m.id], !m.isActive)}
            onDelete={() => removeMemes([m.id])}
          />
        ))}
        {filteredMemes.length === 0 && <p className="muted">Мемов по текущим фильтрам нет.</p>}
      </div>

      {selectedIDs.length > 0 && (
        <div className="admin-bulk-bar">
          <strong>Выбрано: {selectedIDs.length}</strong>
          <button type="button" className="btn-outline" disabled={busy} onClick={() => removeMemes(selectedIDs)}>В архив</button>
          <button type="button" className="btn-outline" disabled={busy} onClick={() => setMemeActive(selectedIDs, false)}>Скрыть</button>
          <button type="button" className="btn" disabled={busy} onClick={() => setBulkTagModal(true)}>Добавить тег</button>
          <button type="button" className="btn-ghost" disabled={busy} onClick={() => setSelectedIDs([])}>Снять выбор</button>
        </div>
      )}

      {memeModal && (
        <MemeModal
          mode={memeModal.mode}
          meme={memeModal.meme}
          tags={memeTags}
          onClose={() => setMemeModal(null)}
          onCreated={(m) => {
            setMemes((prev) => [m, ...prev]);
            onChanged();
          }}
          onUpdated={(m) => {
            updateMeme(m);
            onChanged();
          }}
          onReplace={() => {
            if (memeModal.meme) setMemeModal({ mode: "replace", meme: memeModal.meme });
          }}
        />
      )}

      {bulkTagModal && (
        <BulkTagModal tags={memeTags} onClose={() => setBulkTagModal(false)} onApply={addTagsToSelected} />
      )}
    </div>
  );
};

const MemeCard: React.FC<{
  meme: AdminMeme;
  selected: boolean;
  busy: boolean;
  onSelect: () => void;
  onOpen: () => void;
  onToggleVisible: () => void;
  onDelete: () => void;
}> = ({ meme, selected, busy, onSelect, onOpen, onToggleVisible, onDelete }) => (
  <article className={`admin-meme-card ${meme.isActive ? "" : "admin-inactive"}`}>
    <label className="admin-card-check" onClick={(e) => e.stopPropagation()}>
      <input type="checkbox" checked={selected} onChange={onSelect} />
    </label>
    <button type="button" className="admin-meme-open" onClick={onOpen}>
      <img src={resolveUrl(meme.imageUrl)} alt={meme.title ?? "Мем"} loading="lazy" />
    </button>
    <div className="admin-row-actions admin-meme-actions">
      {meme.isActive && <button type="button" className="btn-outline" disabled={busy} onClick={onDelete}>В архив</button>}
      <button type="button" className="btn-outline" disabled={busy} onClick={onToggleVisible}>{meme.isActive ? "Скрыть" : "Восстановить"}</button>
    </div>
  </article>
);

const MemeModal: React.FC<{
  mode: MemeModalMode;
  meme?: AdminMeme;
  tags: Tag[];
  onClose: () => void;
  onCreated: (m: AdminMeme) => void;
  onUpdated: (m: AdminMeme) => void;
  onReplace: () => void;
}> = ({ mode, meme, tags, onClose, onCreated, onUpdated, onReplace }) => {
  const [source, setSource] = useState<"file" | "url">("file");
  const [file, setFile] = useState<File | null>(null);
  const [files, setFiles] = useState<File[]>([]);
  const [filePreviewUrl, setFilePreviewUrl] = useState("");
  const [imageUrl, setImageUrl] = useState(mode === "replace" ? "" : meme?.imageUrl ?? "");
  const [title, setTitle] = useState(meme?.title ?? "");
  const [tagIds, setTagIds] = useState<string[]>(meme?.tagIds ?? []);
  const [isActive, setIsActive] = useState(meme?.isActive ?? false);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<string | null>(null);
  const [uploadResults, setUploadResults] = useState<Array<{ name: string; status: "ready" | "pending" | "success" | "error"; previewUrl?: string; message?: string }>>([]);

  useEffect(() => {
    const previewFile = files[0] ?? file;
    if (!previewFile) {
      setFilePreviewUrl("");
      return;
    }
    const url = URL.createObjectURL(previewFile);
    setFilePreviewUrl(url);
    return () => URL.revokeObjectURL(url);
  }, [file, files]);

  useEffect(() => {
    if (mode !== "create" || files.length <= 1) {
      setUploadResults([]);
      return;
    }
    const rows = files.map((item) => ({
      name: item.name,
      status: "ready" as const,
      previewUrl: URL.createObjectURL(item),
      message: "Готов к загрузке",
    }));
    setUploadResults(rows);
    return () => rows.forEach((row) => {
      if (row.previewUrl) URL.revokeObjectURL(row.previewUrl);
    });
  }, [files, mode]);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setErr(null);
    try {
      if (mode === "create") {
        if (source === "file") {
          const uploadFiles = files.length > 0 ? files : [requireFile(file)];
          if (uploadFiles.length > 1) {
            setUploadResults((prev) => prev.map((row) => ({ ...row, status: "pending", message: "Ждёт очереди" })));
          }
          let failed = false;
          for (let i = 0; i < uploadFiles.length; i++) {
            const item = uploadFiles[i];
            if (uploadFiles.length > 1) {
              setUploadResults((prev) => prev.map((row, index) => index === i ? { ...row, status: "pending", message: "Загружается..." } : row));
            }
            try {
              const created = await admin.createMemeFromFile({ file: item, title: uploadFiles.length === 1 ? title.trim() : "", language: "ru", tagIds: uploadFiles.length === 1 ? tagIds : [] });
              onCreated(created);
              if (uploadFiles.length > 1) {
                setUploadResults((prev) => prev.map((row, index) => index === i ? { ...row, status: "success", message: "Загружен" } : row));
              }
            } catch (e: any) {
              failed = true;
              if (uploadFiles.length > 1) {
                setUploadResults((prev) => prev.map((row, index) => index === i ? { ...row, status: "error", message: e?.message ?? "Ошибка загрузки" } : row));
              }
            }
          }
          if (!failed) onClose();
          return;
        }
        const created = await admin.createMemeFromURL({ imageUrl: imageUrl.trim(), title: title.trim(), language: "ru", tagIds });
        onCreated(created);
        onClose();
      } else if (mode === "replace" && meme) {
        const updated =
          source === "file"
            ? await admin.replaceMemeImageFromFile(meme.id, { file: requireFile(file) })
            : await admin.replaceMemeImageFromURL(meme.id, { imageUrl: imageUrl.trim() });
        onUpdated(updated);
        onClose();
      } else if (meme) {
        const updated = await admin.updateMeme(meme.id, { title: title.trim(), tagIds, isActive });
        onUpdated(updated);
        onClose();
      }
    } catch (e: any) {
      setErr(e?.message ?? "Не удалось сохранить мем");
    } finally {
      setBusy(false);
    }
  };

  const toggleMemeVisibility = async (next: boolean) => {
    if (!meme) return;
    setIsActive(next);
    setErr(null);
    try {
      const updated = await admin.updateMeme(meme.id, { isActive: next });
      onUpdated(updated);
    } catch (e: any) {
      setIsActive(!next);
      setErr(e?.message ?? "Не удалось изменить видимость");
    }
  };

  const preview = source === "file" ? filePreviewUrl : imageUrl;
  const needsImage = mode === "create" || mode === "replace";
  const hasFileInput = mode === "create" ? files.length > 0 || !!file : !!file;
  const canSubmit = !needsImage || (source === "file" ? hasFileInput : !!imageUrl.trim());
  const titleText = mode === "create" ? "Добавить мем" : mode === "replace" ? "Заменить мем" : "Редактировать мем";
  const multiUpload = mode === "create" && source === "file" && files.length > 1;

  return (
    <Modal title={titleText} onClose={onClose}>
      <form onSubmit={submit} className="admin-modal-form">
        {needsImage && (
          <div className="admin-tabs">
            <button type="button" className={`pill ${source === "file" ? "pill-active" : ""}`} onClick={() => setSource("file")}>Файл</button>
            <button type="button" className={`pill ${source === "url" ? "pill-active" : ""}`} onClick={() => setSource("url")}>Ссылка</button>
          </div>
        )}
        <div className={needsImage && !multiUpload ? "admin-upload-layout" : "admin-modal-form"}>
          <div className="admin-upload-fields">
            {needsImage && source === "file" && (
              <div className="field">
                <label className="field-label">Файл</label>
                <input
                  type="file"
                  accept="image/jpeg,image/png,image/gif,image/webp"
                  multiple={mode === "create"}
                  onChange={(e) => {
                    const nextFiles = Array.from(e.target.files ?? []);
                    setFiles(mode === "create" ? nextFiles : []);
                    setFile(nextFiles[0] ?? null);
                  }}
                />
                <p className="field-help">JPEG / PNG / GIF / WebP, до 5 МБ, минимум 100x100.</p>
              </div>
            )}
            {needsImage && source === "url" && (
              <>
                <div className="field">
                  <label className="field-label">Ссылка на картинку</label>
                  <input className="field-input" type="url" value={imageUrl} onChange={(e) => setImageUrl(e.target.value)} />
                </div>
                <p className="field-help">HTTPS-изображение будет проверено и сохранено в локальном хранилище.</p>
              </>
            )}
            {mode !== "replace" && (
              <>
                <div className="field">
                  <label className="field-label">Название</label>
                  <input className="field-input" value={title} onChange={(e) => setTitle(e.target.value)} placeholder="Без названия" />
                </div>
                {mode === "edit" && (
                  <label className="admin-inline-check">
                    <input type="checkbox" checked={isActive} onChange={(e) => toggleMemeVisibility(e.target.checked)} />
                    активен
                  </label>
                )}
                <div className="field">
                  <label className="field-label">Теги</label>
                  <TagPicker tags={tags} selected={tagIds} onChange={setTagIds} />
                </div>
              </>
            )}
            {mode === "edit" && (
              <div>
                <button type="button" className="btn-outline" onClick={onReplace}>Заменить мем</button>
              </div>
            )}
          </div>
          {needsImage && !multiUpload && (
            <div className="admin-upload-preview">
              {preview ? <img src={resolveUrl(preview)} alt="Предпросмотр мема" /> : <span className="muted">Предпросмотр появится после выбора картинки.</span>}
            </div>
          )}
        </div>
        {uploadResults.length > 0 && (
          <div className="admin-upload-results">
            {uploadResults.map((result) => (
              <div key={result.name} className={`admin-upload-result admin-upload-result-${result.status}`}>
                {result.previewUrl && <img src={result.previewUrl} alt={result.name} />}
                <strong>{result.name}</strong>
                <span>{result.message ?? (result.status === "pending" ? "Загружается..." : "")}</span>
              </div>
            ))}
          </div>
        )}
        {err && <p className="admin-error">{err}</p>}
        <div className="admin-modal-actions">
          <button type="button" className="btn-ghost" onClick={onClose}>Отмена</button>
          <button type="submit" className="btn" disabled={busy || !canSubmit}>{busy ? "Сохраняем..." : "Сохранить"}</button>
        </div>
      </form>
    </Modal>
  );
};

const BulkTagModal: React.FC<{
  tags: Tag[];
  onClose: () => void;
  onApply: (tagIds: string[]) => void;
}> = ({ tags, onClose, onApply }) => {
  const [selected, setSelected] = useState<string[]>([]);
  return (
    <Modal title="Добавить теги к выбранным мемам" onClose={onClose}>
      <div className="admin-modal-form">
        <TagPicker tags={tags} selected={selected} onChange={setSelected} />
        <div className="admin-modal-actions">
          <button type="button" className="btn-ghost" onClick={onClose}>Отмена</button>
          <button type="button" className="btn" disabled={selected.length === 0} onClick={() => onApply(selected)}>Применить</button>
        </div>
      </div>
    </Modal>
  );
};

function requireFile(file: File | null): File {
  if (!file) throw new Error("Выбери файл");
  return file;
}

async function readSituationLines(file: File): Promise<string[]> {
  const raw = await file.text();
  return raw
    .split(/\r?\n/)
    .map((line) => line.trim())
    .filter(Boolean);
}

type SituationColumnKey = "select" | "text" | "tags" | "status" | "actions";
type TagColumnKey = "select" | "slug" | "label" | "appliesTo" | "visibility" | "defaultMode" | "actions";

const situationColumnKeys: SituationColumnKey[] = ["select", "text", "tags", "status", "actions"];
const tagColumnKeys: TagColumnKey[] = ["select", "slug", "label", "appliesTo", "visibility", "defaultMode", "actions"];

function moveItem<T>(items: T[], from: number, to: number): T[] {
  const next = [...items];
  const [item] = next.splice(from, 1);
  next.splice(to, 0, item);
  return next;
}

function sanitizeColumnOrder<T extends string>(value: T[], allowed: T[]): T[] {
  const allowedSet = new Set(allowed);
  const filtered = value.filter((key) => allowedSet.has(key));
  for (const key of allowed) {
    if (!filtered.includes(key)) filtered.push(key);
  }
  return filtered;
}

function sanitizeVisibleColumns<T extends string>(value: T[], allowed: T[]): T[] {
  const allowedSet = new Set(allowed);
  return value.filter((key) => allowedSet.has(key));
}

function pinSelectFirst<T extends string>(value: T[], allowed: T[]): T[] {
  const sanitized = sanitizeColumnOrder(value, allowed);
  if (!allowed.includes("select" as T)) return sanitized;
  return ["select" as T, ...sanitized.filter((key) => key !== "select")];
}

const ColumnSettings = <T extends string,>({
  columns,
  visible,
  labels,
  onVisibleChange,
}: {
  columns: T[];
  visible: T[];
  labels: Record<T, string>;
  onVisibleChange: (next: T[]) => void;
}) => (
  <div className="admin-column-settings">
    {columns.filter((key) => labels[key]).map((key) => (
      <label key={key} className="admin-inline-check">
        <input
          type="checkbox"
          checked={visible.includes(key)}
          onChange={(e) => {
            if (e.target.checked) onVisibleChange([...visible, key]);
            else onVisibleChange(visible.filter((x) => x !== key));
          }}
        />
        {labels[key]}
      </label>
    ))}
  </div>
);

const SituationsTab: React.FC<{ onChanged: () => void }> = ({ onChanged }) => {
  const [items, setItems] = useState<AdminSituation[]>([]);
  const [tags, setTags] = useState<Tag[]>([]);
  const [drafts, setDrafts] = useState<Record<string, AdminSituation>>({});
  const [selectedIDs, setSelectedIDs] = useState<string[]>([]);
  const [newText, setNewText] = useState("");
  const [newTextFile, setNewTextFile] = useState<File | null>(null);
  const [newTextFileKey, setNewTextFileKey] = useState(0);
  const [newTagIds, setNewTagIds] = useState<string[]>([]);
  const [filters, setFilters] = useState({ text: "", tag: "", status: "all" as StatusFilter });
  const [columns, setColumns] = usePersistentState<SituationColumnKey[]>("admin.situations.columns", situationColumnKeys);
  const [visibleColumns, setVisibleColumns] = usePersistentState<SituationColumnKey[]>("admin.situations.visibleColumns", situationColumnKeys);
  const [err, setErr] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const situationTags = useMemo(() => tags.filter((t) => t.appliesTo === "situation" || t.appliesTo === "both"), [tags]);
  const rows = useMemo(() => {
    const q = filters.text.trim().toLowerCase();
    return items.filter((s) => {
      if (q && !s.text.toLowerCase().includes(q)) return false;
      if (filters.tag && !s.tagIds.includes(filters.tag)) return false;
      if (filters.status === "active" && !s.isActive) return false;
      if (filters.status === "hidden" && s.isActive) return false;
      return true;
    });
  }, [filters, items]);
  const visibleRowsSelected = rows.length > 0 && rows.every((item) => selectedIDs.includes(item.id));
  const orderedColumns = pinSelectFirst(columns, situationColumnKeys);
  const renderedColumns = orderedColumns.filter((c) => c === "select" || visibleColumns.includes(c));

  const refresh = async () => {
    try {
      const [s, t] = await Promise.all([
        admin.listSituations({ limit: 500 }),
        admin.listAdminTags({ appliesTo: "situation" }),
      ]);
      setItems(s);
      setTags(t);
      setDrafts(Object.fromEntries(s.map((item) => [item.id, item])));
      setErr(null);
    } catch (e: any) {
      setErr(e?.message ?? "Не удалось загрузить ситуации");
    }
  };

  useEffect(() => {
    refresh();
  }, []);

  useEffect(() => {
    setColumns((prev) => pinSelectFirst(prev, situationColumnKeys));
    setVisibleColumns((prev) => sanitizeVisibleColumns(prev.includes("select") ? prev : ["select", ...prev], situationColumnKeys));
  }, []);

  const updateDraft = (id: string, patch: Partial<AdminSituation>) => {
    setDrafts((prev) => {
      const current = prev[id];
      if (!current) return prev;
      return { ...prev, [id]: { ...current, ...patch } };
    });
  };

  const moveColumn = (fromKey: SituationColumnKey, toKey: SituationColumnKey) => {
    const from = columns.indexOf(fromKey);
    const to = columns.indexOf(toKey);
    if (from < 0 || to < 0) return;
    setColumns(moveItem(columns, from, to));
  };

  const toggleSelected = (id: string) => {
    setSelectedIDs((prev) => (prev.includes(id) ? prev.filter((x) => x !== id) : [...prev, id]));
  };

  const toggleVisibleRows = () => {
    const rowIDs = rows.map((item) => item.id);
    if (visibleRowsSelected) {
      setSelectedIDs((prev) => prev.filter((id) => !rowIDs.includes(id)));
    } else {
      setSelectedIDs((prev) => Array.from(new Set([...prev, ...rowIDs])));
    }
  };

  const setSituationsActive = async (ids: string[], isActive: boolean) => {
    setBusy(true);
    try {
      await Promise.all(ids.map((id) => admin.updateSituation(id, { isActive })));
      setSelectedIDs((prev) => prev.filter((id) => !ids.includes(id)));
      await refresh();
      onChanged();
    } catch (e: any) {
      setErr(e?.message ?? "Не удалось изменить видимость ситуаций");
    } finally {
      setBusy(false);
    }
  };

  const removeSituations = async (ids: string[]) => {
    if (!confirm(`Перенести выбранные ситуации в архив: ${ids.length}? Их можно будет восстановить.`)) return;
    setBusy(true);
    try {
      await Promise.all(ids.map((id) => admin.deleteSituation(id)));
      setSelectedIDs([]);
      await refresh();
      onChanged();
    } catch (e: any) {
      setErr(e?.message ?? "Не удалось архивировать ситуации");
    } finally {
      setBusy(false);
    }
  };

  const addTagToSelected = async (tagID: string) => {
    if (!tagID || selectedIDs.length === 0) return;
    setBusy(true);
    try {
      await Promise.all(selectedIDs.map((id) => {
        const current = drafts[id] ?? items.find((item) => item.id === id);
        const tagIds = current?.tagIds.includes(tagID) ? current.tagIds : [...(current?.tagIds ?? []), tagID];
        return admin.updateSituation(id, { tagIds });
      }));
      setSelectedIDs([]);
      await refresh();
      onChanged();
    } catch (e: any) {
      setErr(e?.message ?? "Не удалось добавить тег ситуациям");
    } finally {
      setBusy(false);
    }
  };

  const save = async (item: AdminSituation) => {
    const draft = drafts[item.id] ?? item;
    setBusy(true);
    try {
      const updated = await admin.updateSituation(item.id, {
        text: draft.text.trim(),
        language: "ru",
        tagIds: draft.tagIds,
        isActive: draft.isActive,
      });
      setItems((prev) => prev.map((s) => (s.id === item.id ? updated : s)));
      setDrafts((prev) => ({ ...prev, [item.id]: updated }));
      onChanged();
    } catch (e: any) {
      setErr(e?.message ?? "Не удалось сохранить ситуацию");
    } finally {
      setBusy(false);
    }
  };

  const saveVisibility = async (item: AdminSituation, isActive: boolean) => {
    updateDraft(item.id, { isActive });
    setBusy(true);
    try {
      const updated = await admin.updateSituation(item.id, { isActive });
      setItems((prev) => prev.map((s) => (s.id === item.id ? updated : s)));
      setDrafts((prev) => ({ ...prev, [item.id]: updated }));
      onChanged();
    } catch (e: any) {
      updateDraft(item.id, { isActive: item.isActive });
      setErr(e?.message ?? "Не удалось изменить видимость ситуации");
    } finally {
      setBusy(false);
    }
  };

  const remove = async (item: AdminSituation) => {
    if (!confirm("Перенести ситуацию в архив? Её можно будет восстановить.")) return;
    setBusy(true);
    try {
      await admin.deleteSituation(item.id);
      await refresh();
      onChanged();
    } catch (e: any) {
      setErr(e?.message ?? "Не удалось архивировать ситуацию");
    } finally {
      setBusy(false);
    }
  };

  const create = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    try {
      const texts = newTextFile ? await readSituationLines(newTextFile) : [newText.trim()].filter(Boolean);
      if (texts.length === 0) {
        setErr("В файле нет непустых строк");
        return;
      }
      const createdItems = await Promise.all(
        texts.map((text) => admin.createSituation({ text, language: "ru", tagIds: newTagIds })),
      );
      setItems((prev) => [...createdItems, ...prev]);
      setDrafts((prev) => ({ ...prev, ...Object.fromEntries(createdItems.map((item) => [item.id, item])) }));
      setNewText("");
      setNewTextFile(null);
      setNewTextFileKey((key) => key + 1);
      setNewTagIds([]);
      setErr(null);
      onChanged();
    } catch (e: any) {
      setErr(e?.message ?? "Не удалось добавить ситуацию");
    } finally {
      setBusy(false);
    }
  };

  const labels: Record<SituationColumnKey, string> = {
    select: "",
    text: "Текст",
    tags: "Теги",
    status: "Статус",
    actions: "Действия",
  };

  return (
    <div className="admin-section">
      <form onSubmit={create} className="admin-form-card admin-situation-create">
        <textarea className="field-input admin-situation-textarea" rows={2} value={newText} onChange={(e) => setNewText(e.target.value)} placeholder="Новая ситуация" />
        <div className="field">
          <label className="field-label">Загрузить .txt построчно</label>
          <input
            key={newTextFileKey}
            className="field-input"
            type="file"
            accept=".txt,text/plain"
            onChange={(e) => setNewTextFile(e.target.files?.[0] ?? null)}
          />
          {newTextFile && <p className="field-help">Будет добавлена каждая непустая строка: {newTextFile.name}</p>}
        </div>
        <TagPickerWithAdd tags={situationTags} selected={newTagIds} onChange={setNewTagIds} />
        <button type="submit" className="btn" disabled={busy || (!newText.trim() && !newTextFile)}>
          {newTextFile ? "Добавить из файла" : "Добавить"}
        </button>
      </form>
      <ColumnSettings columns={orderedColumns} visible={visibleColumns} labels={labels} onVisibleChange={setVisibleColumns} />
      {err && <p className="admin-error">{err}</p>}
      {selectedIDs.length > 0 && (
        <div className="admin-bulk-bar">
          <strong>Выбрано: {selectedIDs.length}</strong>
          <button type="button" className="btn-outline" disabled={busy} onClick={() => removeSituations(selectedIDs)}>В архив</button>
          <button type="button" className="btn-outline" disabled={busy} onClick={() => setSituationsActive(selectedIDs, false)}>Скрыть</button>
          <button type="button" className="btn-outline" disabled={busy} onClick={() => setSituationsActive(selectedIDs, true)}>Показать</button>
          <select className="field-input admin-bulk-select" disabled={busy} value="" onChange={(e) => addTagToSelected(e.target.value)}>
            <option value="">Добавить тег...</option>
            {situationTags.map((tag) => <option key={tag.id} value={tag.id}>{tag.label}</option>)}
          </select>
          <button type="button" className="btn-ghost" disabled={busy} onClick={() => setSelectedIDs([])}>Снять выбор</button>
        </div>
      )}
      <AdminTable className="admin-table-situations">
        <thead>
          <tr>
            {renderedColumns.map((key) => (
              <th key={key} className={`admin-col-${key}`} draggable onDragStart={(e) => e.dataTransfer.setData("text/plain", key)} onDragOver={(e) => e.preventDefault()} onDrop={(e) => moveColumn(e.dataTransfer.getData("text/plain") as SituationColumnKey, key)}>
                {key === "select" ? <input type="checkbox" checked={visibleRowsSelected} onChange={toggleVisibleRows} aria-label="Выбрать все ситуации" /> : labels[key]}
              </th>
            ))}
          </tr>
          <tr>
            {renderedColumns.map((key) => (
              <th key={key} className={`admin-col-${key}`}>
                {key === "select" && null}
                {key === "text" && <input className="field-input" value={filters.text} onChange={(e) => setFilters((f) => ({ ...f, text: e.target.value }))} placeholder="фильтр" />}
                {key === "tags" && (
                  <select className="field-input" value={filters.tag} onChange={(e) => setFilters((f) => ({ ...f, tag: e.target.value }))}>
                    <option value="">все</option>
                    {situationTags.map((t) => <option key={t.id} value={t.id}>{t.label}</option>)}
                  </select>
                )}
                {key === "status" && (
                  <select className="field-input" value={filters.status} onChange={(e) => setFilters((f) => ({ ...f, status: e.target.value as StatusFilter }))}>
                    <option value="all">все</option>
                    <option value="active">активные</option>
                    <option value="hidden">скрытые</option>
                  </select>
                )}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {rows.map((item) => {
            const draft = drafts[item.id] ?? item;
            const dirty = draft.text !== item.text || draft.isActive !== item.isActive || !sameStringSet(draft.tagIds, item.tagIds);
            return (
              <tr key={item.id} className={draft.isActive ? "" : "admin-inactive"}>
                {renderedColumns.map((key) => (
                  <td key={key} className={`admin-col-${key}`}>
                    {key === "select" && <input type="checkbox" checked={selectedIDs.includes(item.id)} onChange={() => toggleSelected(item.id)} aria-label={`Выбрать ситуацию ${item.text}`} />}
                    {key === "text" && <textarea className="field-input admin-situation-textarea" rows={2} value={draft.text} onChange={(e) => updateDraft(item.id, { text: e.target.value })} />}
                    {key === "tags" && <TagPickerWithAdd tags={situationTags} selected={draft.tagIds} onChange={(next) => updateDraft(item.id, { tagIds: next })} />}
                    {key === "status" && (
                      <label className="admin-inline-check">
                        <input type="checkbox" checked={draft.isActive} onChange={(e) => saveVisibility(item, e.target.checked)} />
                        активна
                      </label>
                    )}
                    {key === "actions" && (
                      <div className="admin-row-actions">
                        <button type="button" className="btn-outline" disabled={busy || !dirty || !draft.text.trim()} onClick={() => save(item)}>Сохранить</button>
                        {item.isActive && <button type="button" className="btn-outline" disabled={busy} onClick={() => remove(item)}>В архив</button>}
                      </div>
                    )}
                  </td>
                ))}
              </tr>
            );
          })}
        </tbody>
      </AdminTable>
    </div>
  );
};

const TagsTab: React.FC<{ onChanged: () => void }> = ({ onChanged }) => {
  const [tags, setTags] = useState<Tag[]>([]);
  const [drafts, setDrafts] = useState<Record<string, Tag>>({});
  const [selectedIDs, setSelectedIDs] = useState<string[]>([]);
  const [filters, setFilters] = useState({ slug: "", label: "", appliesTo: "all" as TagAppliesTo | "all", visibility: "all" as TagVisibilityFilter });
  const [columns, setColumns] = usePersistentState<TagColumnKey[]>("admin.tags.columns", tagColumnKeys);
  const [visibleColumns, setVisibleColumns] = usePersistentState<TagColumnKey[]>("admin.tags.visibleColumns", tagColumnKeys);
  const [slug, setSlug] = useState("");
  const [label, setLabel] = useState("");
  const [appliesTo, setAppliesTo] = useState<TagAppliesTo>("both");
  const [isFilterable, setIsFilterable] = useState(true);
  const [defaultMode, setDefaultMode] = useState<TagDefaultMode>("normal");
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<string | null>(null);

  const refresh = async () => {
    try {
      const loaded = await admin.listAdminTags();
      setTags(loaded);
      setDrafts(Object.fromEntries(loaded.map((t) => [t.id, t])));
      setErr(null);
    } catch (e: any) {
      setErr(e?.message ?? "Не удалось загрузить теги");
    }
  };

  useEffect(() => {
    refresh();
  }, []);

  useEffect(() => {
    setColumns((prev) => pinSelectFirst(prev, tagColumnKeys));
    setVisibleColumns((prev) => sanitizeVisibleColumns(prev.includes("select") ? prev : ["select", ...prev], tagColumnKeys));
  }, []);

  const rows = useMemo(() => {
    return tags.filter((t) => {
      if (filters.slug && !t.slug.toLowerCase().includes(filters.slug.toLowerCase())) return false;
      if (filters.label && !t.label.toLowerCase().includes(filters.label.toLowerCase())) return false;
      if (filters.appliesTo !== "all" && t.appliesTo !== filters.appliesTo && t.appliesTo !== "both") return false;
      if (filters.visibility === "visible" && !t.isFilterable) return false;
      if (filters.visibility === "hidden" && t.isFilterable) return false;
      if (filters.visibility === "safe" && !t.isSafeDefault) return false;
      if (filters.visibility === "explicit" && !t.requiresExplicitSelection) return false;
      return true;
    });
  }, [filters, tags]);
  const visibleRowsSelected = rows.length > 0 && rows.every((tag) => selectedIDs.includes(tag.id));
  const orderedColumns = pinSelectFirst(columns, tagColumnKeys);
  const renderedColumns = orderedColumns.filter((c) => c === "select" || visibleColumns.includes(c));

  const updateDraft = (id: string, patch: Partial<Tag>) => {
    setDrafts((prev) => {
      const current = prev[id];
      if (!current) return prev;
      return { ...prev, [id]: { ...current, ...patch } };
    });
  };

  const moveColumn = (fromKey: TagColumnKey, toKey: TagColumnKey) => {
    const from = columns.indexOf(fromKey);
    const to = columns.indexOf(toKey);
    if (from < 0 || to < 0) return;
    setColumns(moveItem(columns, from, to));
  };

  const toggleSelected = (id: string) => {
    setSelectedIDs((prev) => (prev.includes(id) ? prev.filter((x) => x !== id) : [...prev, id]));
  };

  const toggleVisibleRows = () => {
    const rowIDs = rows.map((tag) => tag.id);
    if (visibleRowsSelected) {
      setSelectedIDs((prev) => prev.filter((id) => !rowIDs.includes(id)));
    } else {
      setSelectedIDs((prev) => Array.from(new Set([...prev, ...rowIDs])));
    }
  };

  const setTagsVisible = async (ids: string[], isFilterable: boolean) => {
    setBusy(true);
    try {
      await Promise.all(ids.map((id) => admin.updateTag(id, { isFilterable })));
      setSelectedIDs((prev) => prev.filter((id) => !ids.includes(id)));
      await refresh();
      onChanged();
    } catch (e: any) {
      setErr(e?.message ?? "Не удалось изменить видимость тегов");
    } finally {
      setBusy(false);
    }
  };

  const setTagsActive = async (ids: string[], isActive: boolean) => {
    setBusy(true);
    try {
      await Promise.all(ids.map((id) => admin.updateTag(id, { isActive })));
      setSelectedIDs((prev) => prev.filter((id) => !ids.includes(id)));
      await refresh();
      onChanged();
    } catch (e: any) {
      setErr(e?.message ?? (isActive ? "Не удалось восстановить теги" : "Не удалось архивировать теги"));
    } finally {
      setBusy(false);
    }
  };

  const removeTags = async (ids: string[]) => {
    if (!confirm(`Перенести выбранные теги в архив: ${ids.length}? Связи с контентом сохранятся.`)) return;
    setBusy(true);
    try {
      await Promise.all(ids.map((id) => admin.deleteTag(id)));
      setSelectedIDs([]);
      await refresh();
      onChanged();
    } catch (e: any) {
      setErr(e?.message ?? "Не удалось архивировать теги");
    } finally {
      setBusy(false);
    }
  };

  const create = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    try {
      const defaultModeFlags = tagDefaultModePatch(defaultMode);
      const created = await admin.createTag({ slug: slug.trim(), label: label.trim(), appliesTo, isFilterable, ...defaultModeFlags });
      setTags((prev) => [...prev, created].sort((a, b) => a.label.localeCompare(b.label)));
      setDrafts((prev) => ({ ...prev, [created.id]: created }));
      setSlug("");
      setLabel("");
      setDefaultMode("normal");
      onChanged();
    } catch (e: any) {
      setErr(e?.message ?? "Не удалось создать тег");
    } finally {
      setBusy(false);
    }
  };

  const save = async (tag: Tag) => {
    const draft = drafts[tag.id] ?? tag;
    setBusy(true);
    try {
      const updated = await admin.updateTag(tag.id, {
        label: draft.label.trim(),
        appliesTo: draft.appliesTo,
        isFilterable: draft.isFilterable,
        isSafeDefault: draft.isSafeDefault,
        requiresExplicitSelection: draft.requiresExplicitSelection,
      });
      setTags((prev) => prev.map((t) => (t.id === tag.id ? updated : t)));
      setDrafts((prev) => ({ ...prev, [tag.id]: updated }));
      onChanged();
    } catch (e: any) {
      setErr(e?.message ?? "Не удалось сохранить тег");
    } finally {
      setBusy(false);
    }
  };

  const saveTagVisibility = async (tag: Tag, isFilterable: boolean) => {
    updateDraft(tag.id, { isFilterable });
    setBusy(true);
    try {
      const updated = await admin.updateTag(tag.id, { isFilterable });
      setTags((prev) => prev.map((t) => (t.id === tag.id ? updated : t)));
      setDrafts((prev) => ({ ...prev, [tag.id]: updated }));
      onChanged();
    } catch (e: any) {
      updateDraft(tag.id, { isFilterable: tag.isFilterable });
      setErr(e?.message ?? "Не удалось изменить видимость тега");
    } finally {
      setBusy(false);
    }
  };

  const remove = async (tag: Tag) => {
    if (!confirm("Перенести тег в архив? Связи с мемами и ситуациями сохранятся.")) return;
    setBusy(true);
    try {
      await admin.deleteTag(tag.id);
      await refresh();
      onChanged();
    } catch (e: any) {
      setErr(e?.message ?? "Не удалось архивировать тег");
    } finally {
      setBusy(false);
    }
  };

  const labels: Record<TagColumnKey, string> = {
    select: "",
    slug: "Slug",
    label: "Название",
    appliesTo: "Область",
    visibility: "Виден игрокам",
    defaultMode: "Режим включения",
    actions: "Действия",
  };

  return (
    <div className="admin-section">
      <form onSubmit={create} className="admin-form-card admin-tag-form">
        <input className="field-input" placeholder="slug" value={slug} onChange={(e) => setSlug(e.target.value)} />
        <input className="field-input" placeholder="Название" value={label} onChange={(e) => setLabel(e.target.value)} />
        <select aria-label="Область нового тега" className="field-input" value={appliesTo} onChange={(e) => setAppliesTo(e.target.value as TagAppliesTo)}>
          <option value="both">мемы и ситуации</option>
          <option value="meme">только мемы</option>
          <option value="situation">только ситуации</option>
        </select>
        <label className="admin-inline-check"><input type="checkbox" checked={isFilterable} disabled={defaultMode !== "normal"} onChange={(e) => setIsFilterable(e.target.checked)} />виден игрокам</label>
        <select
          aria-label="Режим включения нового тега"
          className="field-input"
          value={defaultMode}
          onChange={(e) => {
            const mode = e.target.value as TagDefaultMode;
            setDefaultMode(mode);
            if (mode !== "normal") setIsFilterable(true);
          }}
        >
          {(["normal", "safe", "explicit"] as TagDefaultMode[]).map((mode) => (
            <option key={mode} value={mode}>{tagDefaultModeLabels[mode]}</option>
          ))}
        </select>
        <button type="submit" className="btn" disabled={busy || !slug.trim() || !label.trim()}>Создать тег</button>
      </form>
      <ColumnSettings columns={orderedColumns} visible={visibleColumns} labels={labels} onVisibleChange={setVisibleColumns} />
      {err && <p className="admin-error">{err}</p>}
      {selectedIDs.length > 0 && (
        <div className="admin-bulk-bar">
          <strong>Выбрано: {selectedIDs.length}</strong>
          <button type="button" className="btn-outline" disabled={busy} onClick={() => removeTags(selectedIDs)}>В архив</button>
          <button type="button" className="btn-outline" disabled={busy} onClick={() => setTagsActive(selectedIDs, true)}>Восстановить</button>
          <button type="button" className="btn-outline" disabled={busy} onClick={() => setTagsVisible(selectedIDs, false)}>Скрыть</button>
          <button type="button" className="btn-outline" disabled={busy} onClick={() => setTagsVisible(selectedIDs, true)}>Показать</button>
          <button type="button" className="btn-ghost" disabled={busy} onClick={() => setSelectedIDs([])}>Снять выбор</button>
        </div>
      )}
      <AdminTable>
        <thead>
          <tr>
            {renderedColumns.map((key) => (
              <th key={key} className={`admin-col-${key}`} draggable onDragStart={(e) => e.dataTransfer.setData("text/plain", key)} onDragOver={(e) => e.preventDefault()} onDrop={(e) => moveColumn(e.dataTransfer.getData("text/plain") as TagColumnKey, key)}>
                {key === "select" ? <input type="checkbox" checked={visibleRowsSelected} onChange={toggleVisibleRows} aria-label="Выбрать все теги" /> : labels[key]}
              </th>
            ))}
          </tr>
          <tr>
            {renderedColumns.map((key) => (
              <th key={key} className={`admin-col-${key}`}>
                {key === "select" && null}
                {key === "slug" && <input className="field-input" value={filters.slug} onChange={(e) => setFilters((f) => ({ ...f, slug: e.target.value }))} placeholder="фильтр" />}
                {key === "label" && <input className="field-input" value={filters.label} onChange={(e) => setFilters((f) => ({ ...f, label: e.target.value }))} placeholder="фильтр" />}
                {key === "appliesTo" && (
                  <select className="field-input" value={filters.appliesTo} onChange={(e) => setFilters((f) => ({ ...f, appliesTo: e.target.value as TagAppliesTo | "all" }))}>
                    <option value="all">все</option>
                    <option value="both">мемы и ситуации</option>
                    <option value="meme">мемы</option>
                    <option value="situation">ситуации</option>
                  </select>
                )}
                {key === "visibility" && (
                  <select className="field-input" value={filters.visibility} onChange={(e) => setFilters((f) => ({ ...f, visibility: e.target.value as TagVisibilityFilter }))}>
                    <option value="all">все</option>
                    <option value="visible">видимые</option>
                    <option value="hidden">скрытые</option>
                    <option value="safe">по умолчанию</option>
                    <option value="explicit">только явно</option>
                  </select>
                )}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {rows.map((tag) => {
            const draft = drafts[tag.id] ?? tag;
            const dirty = draft.label !== tag.label || draft.appliesTo !== tag.appliesTo || draft.isFilterable !== tag.isFilterable || draft.isSafeDefault !== tag.isSafeDefault || draft.requiresExplicitSelection !== tag.requiresExplicitSelection;
            return (
              <tr key={tag.id} className={draft.isActive && draft.isFilterable ? "" : "admin-inactive"}>
                {renderedColumns.map((key) => (
                  <td key={key} className={`admin-col-${key}`}>
                    {key === "select" && <input type="checkbox" checked={selectedIDs.includes(tag.id)} onChange={() => toggleSelected(tag.id)} aria-label={`Выбрать тег ${tag.label}`} />}
                    {key === "slug" && <code>{tag.slug}</code>}
                    {key === "label" && <input className="field-input" value={draft.label} onChange={(e) => updateDraft(tag.id, { label: e.target.value })} />}
                    {key === "appliesTo" && (
                      <select className="field-input" value={draft.appliesTo} onChange={(e) => updateDraft(tag.id, { appliesTo: e.target.value as TagAppliesTo })}>
                        <option value="both">{appliesToLabel.both}</option>
                        <option value="meme">{appliesToLabel.meme}</option>
                        <option value="situation">{appliesToLabel.situation}</option>
                      </select>
                    )}
                    {key === "visibility" && <label className="admin-inline-check"><input type="checkbox" checked={draft.isFilterable} disabled={draft.isSafeDefault || draft.requiresExplicitSelection} onChange={(e) => saveTagVisibility(tag, e.target.checked)} />виден</label>}
                    {key === "defaultMode" && (
                      <select
                        className="field-input"
                        value={tagDefaultModeFromFlags(draft.isSafeDefault, draft.requiresExplicitSelection)}
                        onChange={(e) => {
                          const mode = e.target.value as TagDefaultMode;
                          updateDraft(tag.id, {
                            ...tagDefaultModePatch(mode),
                            ...(mode === "normal" ? {} : { isFilterable: true }),
                          });
                        }}
                      >
                        {(["normal", "safe", "explicit"] as TagDefaultMode[]).map((mode) => (
                          <option key={mode} value={mode}>{tagDefaultModeLabels[mode]}</option>
                        ))}
                      </select>
                    )}
                    {key === "actions" && (
                      <div className="admin-row-actions">
                        <button type="button" className="btn-outline" disabled={busy || !dirty || !draft.label.trim()} onClick={() => save(tag)}>Сохранить</button>
                        {tag.isActive ? (
                          <button type="button" className="btn-outline" disabled={busy} onClick={() => remove(tag)}>В архив</button>
                        ) : (
                          <button type="button" className="btn-outline" disabled={busy} onClick={() => setTagsActive([tag.id], true)}>Восстановить</button>
                        )}
                      </div>
                    )}
                  </td>
                ))}
              </tr>
            );
          })}
        </tbody>
      </AdminTable>
    </div>
  );
};

const SuggestionsTab: React.FC<{ onChanged: () => void }> = ({ onChanged }) => {
  const [items, setItems] = useState<admin.Suggestion[]>([]);
  const [status, setStatus] = useState("pending");
  const [busyId, setBusyId] = useState<string | null>(null);
  const [err, setErr] = useState<string | null>(null);

  const refresh = async () => {
    try {
      const loaded = await admin.listSuggestions(status === "all" ? undefined : status);
      setItems(loaded);
      setErr(null);
    } catch (e: any) {
      setErr(e?.message ?? "Не удалось загрузить предложения");
    }
  };

  useEffect(() => {
    refresh();
  }, [status]);

  const approve = async (id: string) => {
    setBusyId(id);
    try {
      await admin.approveSuggestion(id);
      await refresh();
      onChanged();
    } catch (e: any) {
      setErr(e?.message ?? "Не удалось принять предложение");
    } finally {
      setBusyId(null);
    }
  };

  const reject = async (id: string) => {
    setBusyId(id);
    try {
      await admin.rejectSuggestion(id);
      await refresh();
      onChanged();
    } catch (e: any) {
      setErr(e?.message ?? "Не удалось отклонить предложение");
    } finally {
      setBusyId(null);
    }
  };

  return (
    <div className="admin-section">
      <div className="admin-topbar">
        <select className="field-input" value={status} onChange={(e) => setStatus(e.target.value)}>
          <option value="pending">ожидают</option>
          <option value="approved">принятые</option>
          <option value="rejected">отклонённые</option>
          <option value="all">все</option>
        </select>
        <button type="button" className="btn-outline" onClick={refresh}>Обновить</button>
      </div>
      {err && <p className="admin-error">{err}</p>}
      <div className="admin-suggestions-list">
        {items.map((item) => (
          <article key={item.id} className="admin-suggestion-card">
            <div className="admin-suggestion-main">
              <span className="pill">{item.kind === "situation" ? "ситуация" : "мем"}</span>
              <strong>{item.kind === "situation" ? item.text : item.title}</strong>
              {item.imageUrl && <a href={resolveUrl(item.imageUrl)} target="_blank" rel="noreferrer" className="muted">{item.imageUrl}</a>}
              {item.notes && <p className="muted">{item.notes}</p>}
              {item.tagIds.length > 0 && <span className="muted">Тегов: {item.tagIds.length}</span>}
            </div>
            <div className="admin-row-actions">
              <span className="muted">{item.status}</span>
              {item.status === "pending" && (
                <>
                  <button type="button" className="btn-outline" disabled={busyId === item.id} onClick={() => reject(item.id)}>Отклонить</button>
                  <button type="button" className="btn" disabled={busyId === item.id} onClick={() => approve(item.id)}>Принять</button>
                </>
              )}
            </div>
          </article>
        ))}
        {items.length === 0 && <p className="muted">Предложений нет.</p>}
      </div>
    </div>
  );
};

const AdminTable: React.FC<{ children: React.ReactNode; className?: string }> = ({ children, className }) => (
  <div className="admin-table-wrap">
    <table className={["admin-table", className].filter(Boolean).join(" ")}>{children}</table>
  </div>
);
