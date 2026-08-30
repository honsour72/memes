import React, { useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { submitSuggestion } from "../../api/client";
import { listPublicTags, type Tag } from "../../api/admin";
import { ThemeToggleButton } from "../components/UtilityButtons";

export const SuggestMemePage: React.FC = () => {
  const [kind, setKind] = useState<"meme" | "situation">("meme");
  const [title, setTitle] = useState("");
  const [imageUrl, setImageUrl] = useState("");
  const [text, setText] = useState("");
  const [notes, setNotes] = useState("");
  const [language, setLanguage] = useState("");
  const [tags, setTags] = useState<Tag[]>([]);
  const [tagIds, setTagIds] = useState<string[]>([]);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [done, setDone] = useState<string | null>(null);

  useEffect(() => {
    listPublicTags({ appliesTo: kind })
      .then(setTags)
      .catch(() => setTags([]));
    setTagIds([]);
  }, [kind]);

  const toggleTag = (id: string) => {
    setTagIds((prev) => (prev.includes(id) ? prev.filter((x) => x !== id) : [...prev, id]));
  };

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError(null);
    setDone(null);
    setBusy(true);
    try {
      const res = await submitSuggestion({
        kind,
        title,
        imageUrl,
        text,
        notes,
        language: language || undefined,
        tagIds,
      });
      setDone(`Отправлено: ${res.suggestion.id}. Статус: ${res.suggestion.status}`);
      setTitle("");
      setImageUrl("");
      setText("");
      setNotes("");
      setLanguage("");
      setTagIds([]);
    } catch (err: any) {
      setError(err?.message ?? "Не удалось отправить предложение");
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="app-shell animate-fade-in">
      <main className="app-main">
        <section className="card animate-fade-in-up animate-slow">
          <header className="card-header">
            <div>
              <h2 className="card-title">Предложить</h2>
            </div>
            <div className="card-actions">
              <Link to="/" className="btn-ghost">
                ← На главную
              </Link>
              <ThemeToggleButton />
            </div>
          </header>

          <form onSubmit={submit}>
            <div className="field">
              <label className="field-label">Тип</label>
              <div className="pill-row">
                <button type="button" className={`pill ${kind === "meme" ? "pill-active" : ""}`} onClick={() => setKind("meme")}>Мем</button>
                <button type="button" className={`pill ${kind === "situation" ? "pill-active" : ""}`} onClick={() => setKind("situation")}>Ситуация</button>
              </div>
            </div>

            <div className="row">
              <div className="col">
                <div className="field">
                  <label className="field-label" htmlFor="suggestion-title">Название</label>
                  <input id="suggestion-title" className="field-input" value={title} onChange={(e) => setTitle(e.target.value)} required={kind === "meme"} disabled={kind === "situation"} />
                </div>
              </div>
              <div className="col">
                <div className="field">
                  <label className="field-label" htmlFor="suggestion-language">Язык</label>
                  <select id="suggestion-language" className="field-input" value={language} onChange={(e) => setLanguage(e.target.value)}>
                    <option value="">любой</option>
                    <option value="ru">русский</option>
                    <option value="en">английский</option>
                  </select>
                </div>
              </div>
            </div>

            {kind === "meme" ? (
              <div className="field">
                <label className="field-label" htmlFor="suggestion-image-url">Ссылка на картинку</label>
                <input
                  id="suggestion-image-url"
                  className="field-input"
                  type="url"
                  value={imageUrl}
                  onChange={(e) => setImageUrl(e.target.value)}
                  placeholder="https://example.com/meme.jpg"
                  required
                />
              </div>
            ) : (
              <div className="field">
                <label className="field-label" htmlFor="suggestion-text">Текст ситуации</label>
                <textarea
                  id="suggestion-text"
                  className="field-input admin-situation-textarea"
                  value={text}
                  onChange={(e) => setText(e.target.value)}
                  rows={4}
                  required
                />
              </div>
            )}

            <div className="field">
              <label className="field-label" htmlFor="suggestion-notes">Комментарий</label>
              <textarea
                id="suggestion-notes"
                className="field-input"
                value={notes}
                onChange={(e) => setNotes(e.target.value)}
                rows={4}
                placeholder={kind === "meme" ? "Почему этот мем нужен в игре" : "Комментарий для модератора"}
              />
            </div>

            <div className="field">
              <label className="field-label">Теги</label>
              <div className="pill-row">
                {tags.map((t) => (
                  <button
                    key={t.id}
                    type="button"
                    className={`pill ${tagIds.includes(t.id) ? "pill-active" : ""}`}
                    onClick={() => toggleTag(t.id)}
                  >
                    {t.label}
                  </button>
                ))}
              </div>
            </div>

            {error && <p className="field-help form-error" role="alert">{error}</p>}
            {done && <p className="field-help" role="status">{done}</p>}

            <button type="submit" className="btn" disabled={busy}>
              {busy ? "Отправляем..." : "Отправить"}
            </button>
          </form>
        </section>
      </main>
    </div>
  );
};
