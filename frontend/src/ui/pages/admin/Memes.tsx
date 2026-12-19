import { useEffect, useState } from "react";
import { Alert, Button, Checkbox, Input, Progress, Segmented, Upload, type UploadFile } from "antd";
import {
  EditOutlined,
  EyeInvisibleOutlined,
  EyeOutlined,
  InboxOutlined,
  PlusOutlined,
} from "@ant-design/icons";
import * as api from "../../../api/admin";
import {
  Blank,
  Bulk,
  eachSelected,
  Editor,
  errorText,
  Failure,
  Field,
  imageUrl,
  Labels,
  Pager,
  recordProps,
  Refresh,
  Status,
  TagSelect,
  useAction,
  useContent,
  useLoad,
  usePage,
  useSelection,
  Waiting,
} from "./shared";

export function Memes({ onChanged }: Refresh) {
  const page = usePage(24);
  const { tags, opts, filters, status } = useContent(page, "meme");
  const list = useLoad(() => api.listMemes(opts), page.key);
  const rows = list.data?.memes ?? [];
  const selected = useSelection(page.key);
  const [edit, setEdit] = useState<api.AdminMeme | null>();
  const [bulk, setBulk] = useState(false);
  const action = useAction();
  const refresh = () => {
    selected.clear();
    list.reload();
    onChanged();
  };
  const activate = (ids: string[], isActive: boolean) =>
    action.run(
      () => eachSelected(ids, (id) => api.updateMeme(id, { isActive })).finally(refresh),
      undefined,
      isActive ? "Мемы активированы" : "Мемы скрыты",
    );
  const allChecked = !!rows.length && rows.every((m) => selected.ids.includes(m.id));
  const canShow = rows.some((m) => !m.isActive && selected.ids.includes(m.id));
  const canHide = rows.some((m) => m.isActive && selected.ids.includes(m.id));
  return (
    <div className="am-stack">
      <div className="am-between">
        <Button
          type="primary"
          aria-label="Добавить мем"
          icon={<PlusOutlined />}
          onClick={() => setEdit(null)}
        >
          Добавить мем
        </Button>
        {!!rows.length && (
          <Checkbox
            checked={allChecked}
            indeterminate={!!selected.ids.length && !allChecked}
            onChange={(e) => selected.set(e.target.checked ? rows.map((m) => m.id) : [])}
          >
            Выбрать страницу
          </Checkbox>
        )}
      </div>
      {filters}
      <Failure error={list.error} retry={list.reload} />
      <Failure error={action.error} />
      {list.loading && !list.data && <Waiting />}
      {list.data && !rows.length && <Blank>Мемов по этим фильтрам нет</Blank>}
      <div className="am-gallery">
        {rows.map((m, i) => {
          const name = m.title || "Без названия";
          return (
            <article
              className={"am-meme" + (selected.ids.includes(m.id) ? " is-selected" : "")}
              key={m.id}
              {...recordProps(() => setEdit(m))}
            >
              <button
                type="button"
                className="am-picture"
                aria-label={"Редактировать " + name}
                onClick={() => setEdit(m)}
              >
                <img loading={i < 6 ? "eager" : "lazy"} alt={name} src={imageUrl(m.imageUrl)} />
                <EditOutlined />
              </button>
              <div className="am-meme-meta">
                <div className="am-between">
                  {selected.check(m.id, name)}
                  <Status active={m.isActive} />
                </div>
                <strong title={name}>{name}</strong>
                <Labels slugs={m.tagSlugs} />
                <Button
                  block
                  aria-label={m.isActive ? "Скрыть" : "Активировать"}
                  icon={m.isActive ? <EyeInvisibleOutlined /> : <EyeOutlined />}
                  onClick={() => activate([m.id], !m.isActive)}
                  disabled={action.busy}
                >
                  {m.isActive ? "Скрыть" : "Активировать"}
                </Button>
              </div>
            </article>
          );
        })}
      </div>
      {list.data && <Pager page={page} total={list.data.total} />}
      <Bulk selected={selected}>
        {canShow && (
          <Button disabled={action.busy} onClick={() => activate(selected.ids, true)}>
            Активировать
          </Button>
        )}
        {canHide && (
          <Button disabled={action.busy} onClick={() => activate(selected.ids, false)}>
            Скрыть
          </Button>
        )}
        <Button disabled={action.busy} onClick={() => setBulk(true)}>
          Изменить теги
        </Button>
      </Bulk>
      {bulk && (
        <BulkTags
          tags={tags}
          ids={selected.ids}
          close={() => setBulk(false)}
          saved={() => {
            setBulk(false);
            refresh();
          }}
        />
      )}
      {edit !== undefined && (
        <MemeEditor
          meme={edit}
          tags={tags}
          close={() => setEdit(undefined)}
          saved={(active) => {
            if (!edit || (status !== "all" && active !== edit.isActive))
              page.change({ status: active ? "active" : "hidden", q: "", tagId: "" });
            refresh();
          }}
        />
      )}
    </div>
  );
}
function BulkTags({
  tags,
  ids,
  close,
  saved,
}: {
  tags: api.Tag[];
  ids: string[];
  close: () => void;
  saved: () => void;
}) {
  const action = useAction();
  const [tagIds, set] = useState<string[]>([]);
  const [add, setAdd] = useState(true);
  return (
    <Editor
      title={"Теги мемов · " + ids.length}
      close={close}
      busy={action.busy}
      error={action.error}
      disabled={!tagIds.length || !ids.length}
      save={() =>
        action.run(
          () => api.bulkUpdateMemeTags({ ids, ...(add ? { addTagIds: tagIds } : { removeTagIds: tagIds }) }),
          saved,
        )
      }
    >
      <Segmented
        value={add ? "add" : "remove"}
        options={[
          { value: "add", label: "Добавить" },
          { value: "remove", label: "Снять" },
        ]}
        onChange={(v) => {
          setAdd(v === "add");
          set([]);
        }}
      />
      <TagSelect tags={tags} value={tagIds} onChange={set} />
    </Editor>
  );
}

type EditorProps = {
  meme: api.AdminMeme | null;
  tags: api.Tag[];
  close: () => void;
  saved: (active: boolean) => void;
};
function MemeEditor({ meme, tags, close, saved }: EditorProps) {
  const [picture, setPicture] = useState(meme?.imageUrl);
  const [title, setTitle] = useState(meme?.title ?? "");
  const [active, setActive] = useState(meme?.isActive ?? true);
  const [tagIds, setTags] = useState(meme?.tagIds ?? []);
  const [source, setSource] = useState(meme ? "keep" : "file");
  const [files, setFiles] = useState<UploadFile[]>([]);
  const [url, setUrl] = useState("");
  const [preview, setPreview] = useState("");
  const [problems, setProblems] = useState<string[]>([]);
  const [completed, setCompleted] = useState(0);
  const action = useAction();
  const multi = source === "file" && files.length > 1;
  useEffect(() => {
    if (files.length !== 1 || (files[0].size ?? 0) > 5 * 1024 * 1024) {
      setPreview("");
      return;
    }
    const reader = new FileReader();
    reader.onload = () => setPreview(String(reader.result));
    reader.readAsDataURL(files[0].originFileObj!);
    return () => reader.abort();
  }, [files]);
  const submit = () =>
    action.run(
      async () => {
        setProblems([]);
        if (meme) {
          if (source !== "keep") {
            const updated =
              source === "file"
                ? await api.replaceMemeImageFromFile(meme.id, { file: files[0].originFileObj! })
                : await api.replaceMemeImageFromURL(meme.id, { imageUrl: url.trim() });
            setSource("keep");
            setFiles([]);
            setUrl("");
            setPicture(updated.imageUrl);
            saved(meme.isActive);
            return;
          }
          const tagChange = tagIds === meme.tagIds ? {} : { tagIds };
          await api.updateMeme(meme.id, { title: title.trim(), isActive: active, ...tagChange });
        } else {
          const fields = { title: multi ? "" : title.trim(), language: "ru", tagIds, isActive: active };
          if (source === "url") await api.createMemeFromURL({ ...fields, imageUrl: url.trim() });
          else {
            const failed: UploadFile[] = [];
            const errors: string[] = [];
            setCompleted(0);
            for (const file of files) {
              try {
                await api.createMemeFromFile({ ...fields, file: file.originFileObj! });
              } catch (error) {
                failed.push(file);
                errors.push(file.name + " · " + errorText(error));
              }
              setCompleted((n) => n + 1);
            }
            if (failed.length) {
              if (failed.length < files.length) saved(active);
              setFiles(failed);
              setProblems(errors);
              throw new Error(
                "Загружено " +
                  (files.length - failed.length) +
                  " из " +
                  files.length +
                  ". Проверьте оставшиеся файлы.",
              );
            }
          }
        }
        saved(active);
        close();
      },
      undefined,
      "Готово",
    );
  const replacing = !!meme && source !== "keep";
  const invalid = source === "file" ? !files.length : source === "url" && !/^https:\/\//i.test(url.trim());
  return (
    <Editor
      title={replacing ? "Замена картинки" : meme ? "Редактировать мем" : "Добавить мем"}
      label={replacing ? "Заменить" : meme ? "Сохранить" : "Загрузить"}
      disabled={invalid}
      save={submit}
      close={close}
      busy={action.busy}
      error={action.error}
    >
      {source === "keep" && meme ? (
        <>
          <img className="am-preview" alt={title || "Мем"} src={imageUrl(picture ?? meme.imageUrl)} />
          <Button onClick={() => setSource("file")}>Заменить картинку</Button>
        </>
      ) : (
        <>
          {replacing && <Button onClick={() => setSource("keep")}>Вернуться к описанию</Button>}
          <Segmented
            block
            value={source}
            disabled={action.busy}
            onChange={(v) => setSource(String(v))}
            options={[
              { value: "file", label: "Файл" },
              { value: "url", label: "Ссылка" },
            ]}
          />
          {source === "file" ? (
            <>
              <Upload.Dragger
                accept="image/png,image/jpeg,image/gif,image/webp"
                disabled={action.busy}
                multiple={!meme}
                maxCount={meme ? 1 : undefined}
                beforeUpload={() => false}
                fileList={files}
                onChange={({ fileList }) => {
                  setProblems([]);
                  setFiles(fileList);
                }}
              >
                <InboxOutlined style={{ fontSize: 32 }} />
                <p>{meme ? "Выберите картинку" : "Выберите или перетащите файлы"}</p>
                <small>JPG, PNG, GIF, WebP · до 5 МБ · от 100 × 100</small>
              </Upload.Dragger>
              {preview && !multi && <img className="am-preview" src={preview} alt="Предпросмотр" />}
              {multi && action.busy && <Progress percent={Math.round((100 * completed) / files.length)} />}
              {problems.map((p, i) => (
                <Alert key={i} type="warning" message={p} />
              ))}
            </>
          ) : (
            <Field label="Ссылка на изображение">
              <Input
                aria-label="Ссылка на изображение"
                placeholder="https://"
                value={url}
                onChange={(e) => setUrl(e.target.value)}
              />
            </Field>
          )}
        </>
      )}
      {!replacing && (
        <>
          {!multi && (
            <Field label="Название">
              <Input
                aria-label="Название"
                placeholder="Без названия"
                value={title}
                onChange={(e) => setTitle(e.target.value)}
              />
            </Field>
          )}
          <Field label={multi ? "Теги для всех файлов" : "Теги"}>
            <TagSelect tags={tags} value={tagIds} onChange={setTags} />
          </Field>
          <Field label="Статус">
            <Segmented
              block
              disabled={action.busy}
              value={active ? "active" : "hidden"}
              options={[
                { label: "Активен", value: "active" },
                { label: "Скрыт", value: "hidden" },
              ]}
              onChange={(v) => setActive(v === "active")}
            />
          </Field>
          {multi && <Alert type="info" message="Статус и теги применятся ко всем файлам." />}
        </>
      )}
    </Editor>
  );
}
