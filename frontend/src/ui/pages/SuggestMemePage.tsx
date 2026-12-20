import { Alert, Button, Input, Segmented, Select } from "antd";
import React, { useEffect, useState } from "react";
import { submitSuggestion } from "../../api/client";
import { listPublicTags, type Tag } from "../../api/admin";
import { FormPage } from "../components/GamePanels";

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
    let current = true;
    setTags([]);
    setTagIds([]);
    listPublicTags({ appliesTo: kind })
      .then((list) => {
        if (current) setTags(list);
      })
      .catch(() => {});
    return () => {
      current = false;
    };
  }, [kind]);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError(null);
    setDone(null);
    setBusy(true);
    try {
      await submitSuggestion({
        kind,
        title,
        imageUrl,
        text,
        notes,
        language: language || undefined,
        tagIds,
      });
      setDone("Спасибо! Предложение отправлено на проверку.");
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
    <FormPage title="Предложить">
      <form className="game-form" onSubmit={submit}>
        <Segmented
          block
          options={[
            { label: "Мем", value: "meme" },
            { label: "Ситуация", value: "situation" },
          ]}
          value={kind}
          onChange={setKind}
        />
        {kind === "meme" ? (
          <>
            <label htmlFor="suggestion-title">Название</label>
            <Input id="suggestion-title" value={title} onChange={(e) => setTitle(e.target.value)} required />
            <label htmlFor="suggestion-image-url">Ссылка на картинку</label>
            <Input
              id="suggestion-image-url"
              type="url"
              value={imageUrl}
              onChange={(e) => setImageUrl(e.target.value)}
              placeholder="https://example.com/meme.jpg"
              required
            />
          </>
        ) : (
          <>
            <label htmlFor="suggestion-text">Текст ситуации</label>
            <Input.TextArea
              id="suggestion-text"
              value={text}
              onChange={(e) => setText(e.target.value)}
              rows={4}
              required
            />
          </>
        )}
        <label htmlFor="suggestion-language">Язык</label>
        <Select
          id="suggestion-language"
          value={language}
          onChange={setLanguage}
          options={[
            { value: "", label: "Любой" },
            { value: "ru", label: "Русский" },
            { value: "en", label: "Английский" },
          ]}
        />
        <label htmlFor="suggestion-notes">Комментарий</label>
        <Input.TextArea
          id="suggestion-notes"
          value={notes}
          onChange={(e) => setNotes(e.target.value)}
          rows={3}
        />
        <label htmlFor="suggestion-tags">Теги</label>
        <Select
          mode="multiple"
          id="suggestion-tags"
          value={tagIds}
          onChange={setTagIds}
          optionFilterProp="label"
          placeholder="Выберите теги"
          options={tags.map((t) => ({ label: t.label, value: t.id }))}
        />
        {error && <Alert showIcon type="error" message={error} />}
        {done && <Alert showIcon type="success" message={done} />}
        <Button type="primary" htmlType="submit" loading={busy} disabled={busy}>
          Отправить
        </Button>
      </form>
    </FormPage>
  );
};
