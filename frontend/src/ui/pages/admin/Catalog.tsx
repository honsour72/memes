import { useState } from "react";
import { Alert, Button, Checkbox, Input, Popconfirm, Segmented, Select, Space, Tag, Upload } from "antd";
import { EditOutlined, LinkOutlined, PlusOutlined, UploadOutlined } from "@ant-design/icons";
import * as api from "../../../api/admin";
import {
  Bulk,
  dateLabel,
  eachSelected,
  Editor,
  Failure,
  Field,
  Labels,
  Pager,
  Records,
  Refresh,
  Search,
  Status,
  TagSelect,
  useAction,
  useContent,
  useLoad,
  usePage,
  useSelection,
  Waiting,
} from "./shared";

export function Situations({ onChanged }: Refresh) {
  const page = usePage();
  const { opts, filters, tags } = useContent(page, "situation");
  const list = useLoad(() => api.listSituations(opts), page.key);
  const rows = list.data?.situations ?? [];
  const selected = useSelection(page.key);
  const [edit, setEdit] = useState<api.AdminSituation | null>();
  const [bulk, setBulk] = useState(false);
  const action = useAction();
  const refresh = () => {
    selected.clear();
    list.reload();
    onChanged();
  };
  const activate = (ids: string[], isActive: boolean) =>
    action.run(() => eachSelected(ids, (id) => api.updateSituation(id, { isActive })).finally(refresh));
  const actions = (s: api.AdminSituation) => (
    <Space wrap>
      <Button aria-label="Редактировать" icon={<EditOutlined />} onClick={() => setEdit(s)} />
      <Button disabled={action.busy} onClick={() => activate([s.id], !s.isActive)}>
        {s.isActive ? "Скрыть" : "Активировать"}
      </Button>
    </Space>
  );
  return (
    <div className="am-stack">
      <div>
        <Button type="primary" icon={<PlusOutlined />} onClick={() => setEdit(null)}>
          Добавить ситуацию
        </Button>
      </div>
      {filters}
      <Failure error={list.error} retry={list.reload} />
      <Failure error={action.error} />
      {list.loading && !list.data && <Waiting />}
      {list.data && (
        <>
          <Records
            settings="situations"
            rows={rows}
            onOpen={setEdit}
            selected={selected}
            columns={[
              { key: "text", title: "Ситуация", dataIndex: "text" },
              { key: "tags", title: "Теги", width: "20%", render: (_, s) => <Labels slugs={s.tagSlugs} /> },
              {
                key: "status",
                title: "Статус",
                width: 115,
                render: (_, s) => <Status situation active={s.isActive} />,
              },
              { key: "actions", title: "Действия", width: 210, render: (_, s) => actions(s) },
            ]}
            mobile={(s) => (
              <>
                <div className="am-between">
                  {selected.check(s.id, s.text)}
                  <Status situation active={s.isActive} />
                </div>
                <b>{s.text}</b>
                <Labels slugs={s.tagSlugs} />
                {actions(s)}
              </>
            )}
          />
          <Pager page={page} total={list.data.total} />
        </>
      )}
      <Bulk selected={selected}>
        <Button onClick={() => setBulk(true)}>Добавить теги</Button>
        <Button disabled={action.busy} onClick={() => activate(selected.ids, true)}>
          Активировать
        </Button>
        <Button disabled={action.busy} onClick={() => activate(selected.ids, false)}>
          Скрыть
        </Button>
      </Bulk>
      {(edit !== undefined || bulk) && (
        <SituationEditor
          item={edit ?? null}
          bulk={bulk ? rows.filter((s) => selected.ids.includes(s.id)) : []}
          tags={tags}
          close={() => {
            setBulk(false);
            setEdit(undefined);
          }}
          saved={(active) => {
            if (edit === null) page.change({ q: "", tagId: "", status: active ? "active" : "hidden" });
            refresh();
          }}
        />
      )}
    </div>
  );
}
function SituationEditor({
  item,
  bulk,
  tags,
  close,
  saved,
}: {
  item: api.AdminSituation | null;
  bulk: api.AdminSituation[];
  tags: api.Tag[];
  close: () => void;
  saved: (active: boolean) => void;
}) {
  const action = useAction();
  const [text, set] = useState(item?.text ?? "");
  const [active, setActive] = useState(true);
  const [tagIds, setTags] = useState(item?.tagIds ?? []);
  const [error, setError] = useState("");
  const submit = () =>
    action.run(
      async () => {
        if (bulk.length) {
          await eachSelected(
            bulk.map((s) => s.id),
            (id) =>
              api.updateSituation(id, {
                tagIds: [...new Set([...bulk.find((s) => s.id === id)!.tagIds, ...tagIds])],
              }),
          );
        } else if (item) {
          await api.updateSituation(item.id, {
            text: text.trim(),
            ...(item.tagIds !== tagIds ? { tagIds } : {}),
          });
        } else {
          const lines = text
            .split(/\r?\n/)
            .map((t) => t.trim())
            .filter(Boolean);
          for (let i = 0; i < lines.length; i++) {
            try {
              await api.createSituation({ text: lines[i], language: "ru", tagIds, isActive: active });
            } catch (e) {
              set(lines.slice(i).join("\n"));
              if (i > 0) saved(active);
              throw e;
            }
          }
        }
      },
      () => {
        saved(active);
        close();
      },
    );
  return (
    <Editor
      title={bulk.length ? "Добавить теги" : item ? "Изменить ситуацию" : "Добавить ситуации"}
      save={submit}
      close={close}
      busy={action.busy}
      error={error || action.error}
      disabled={bulk.length ? !tagIds.length : !text.trim()}
    >
      {!bulk.length && (
        <Field label={item ? "Ситуация" : "Одна ситуация на строку"}>
          <Input.TextArea
            aria-label="Текст ситуации"
            autoSize={{ minRows: 5, maxRows: 12 }}
            value={text}
            onChange={(e) => set(e.target.value)}
          />
          {!item && (
            <Upload
              accept=".txt,text/plain"
              showUploadList={false}
              beforeUpload={(file) => {
                setError("");
                file
                  .text()
                  .then(set)
                  .catch(() => setError("Не удалось прочитать файл"));
                return false;
              }}
            >
              <Button icon={<UploadOutlined />}>Загрузить из TXT</Button>
            </Upload>
          )}
        </Field>
      )}
      <Field label="Теги">
        <TagSelect tags={tags} value={tagIds} onChange={setTags} />
      </Field>
      {!item && !bulk.length && (
        <Field label="Статус">
          <Segmented
            block
            disabled={action.busy}
            value={active ? "active" : "hidden"}
            options={[
              { label: "Активна", value: "active" },
              { label: "Скрыта", value: "hidden" },
            ]}
            onChange={(v) => setActive(v === "active")}
          />
          {text.trim().includes("\n") && <small>Статус и теги применятся ко всем ситуациям.</small>}
        </Field>
      )}
    </Editor>
  );
}

const scopes = { both: "Мемы и ситуации", meme: "Мемы", situation: "Ситуации" };
const modes = { normal: "Обычный", safe: "По умолчанию", explicit: "Только по выбору" };
function options(labels: Record<string, string>) {
  return Object.entries(labels).map(([value, label]) => ({ value, label }));
}
function modeOf(t: api.Tag) {
  return t.isSafeDefault ? "safe" : t.requiresExplicitSelection ? "explicit" : "normal";
}
function visibility(t: api.Tag) {
  return t.isActive ? (t.isFilterable ? "Виден" : "Скрыт") : "В архиве";
}
export function Tags({ onChanged }: Refresh) {
  const page = usePage();
  const list = useLoad(() => api.listAdminTags(), "tags");
  const selected = useSelection(page.key);
  const action = useAction();
  const [edit, setEdit] = useState<api.Tag | null>();
  const scope = page.oneOf("scope", ["", ...Object.keys(scopes)]);
  const filter = page.oneOf("filter", ["", "visible", "hidden", "archived", ...Object.keys(modes)]);
  const query = page.get("q").trim().toLowerCase();
  const items = (list.data ?? []).filter((t) => {
    if (![t.slug, t.label].some((s) => s.toLowerCase().includes(query))) return false;
    if (scope && scope !== t.appliesTo && t.appliesTo !== "both") return false;
    if (filter === "archived") return !t.isActive;
    if (filter === "visible" || filter === "hidden")
      return t.isActive && t.isFilterable === (filter === "visible");
    return !filter || modeOf(t) === filter;
  });
  const rows = items.slice(page.range.offset, page.range.offset + page.range.limit);
  const refresh = () => {
    selected.clear();
    onChanged();
    list.reload();
  };
  function patch(ids: string[], changes: { isActive?: boolean; isFilterable?: boolean }) {
    return action.run(() => eachSelected(ids, (id) => api.updateTag(id, changes)).finally(refresh));
  }
  function archive(ids: string[]) {
    return (
      <Popconfirm
        title="Перенести теги в архив?"
        description="Связи с контентом сохранятся."
        onConfirm={() => patch(ids, { isActive: false })}
      >
        <Button disabled={action.busy}>В архив</Button>
      </Popconfirm>
    );
  }
  const actions = (t: api.Tag) => (
    <Space wrap>
      <Button icon={<EditOutlined />} aria-label={"Изменить " + t.label} onClick={() => setEdit(t)} />
      {t.isActive ? (
        archive([t.id])
      ) : (
        <Button disabled={action.busy} onClick={() => patch([t.id], { isActive: true })}>
          Восстановить
        </Button>
      )}
    </Space>
  );
  return (
    <div className="am-stack">
      <div>
        <Button
          type="primary"
          aria-label="Добавить тег"
          icon={<PlusOutlined />}
          onClick={() => setEdit(null)}
        >
          Добавить тег
        </Button>
      </div>
      <div className="am-filters">
        <Search page={page} placeholder="Название или код" />
        <Select
          aria-label="Область"
          value={scope}
          options={options({ "": "Любая область", ...scopes })}
          onChange={(scope) => page.change({ scope })}
        />
        <Select
          aria-label="Режим"
          value={filter}
          options={options({
            "": "Все режимы",
            visible: "Видимые",
            hidden: "Скрытые",
            archived: "В архиве",
            ...modes,
          })}
          onChange={(filter) => page.change({ filter })}
        />
      </div>
      <Failure error={list.error} retry={list.reload} />
      <Failure error={action.error} />
      {list.loading && !list.data ? (
        <Waiting />
      ) : (
        <>
          <Records
            settings="tags"
            rows={rows}
            onOpen={setEdit}
            selected={selected}
            columns={[
              { key: "label", title: "Название", dataIndex: "label" },
              { key: "slug", title: "Код", render: (_, t) => <Tag>{t.slug}</Tag> },
              { key: "appliesTo", title: "Область", render: (_, t) => scopes[t.appliesTo] },
              { key: "visibility", title: "Игрокам", render: (_, t) => visibility(t) },
              { key: "defaultMode", title: "Режим", render: (_, t) => modes[modeOf(t)] },
              { key: "actions", title: "Действия", width: 205, render: (_, t) => actions(t) },
            ]}
            mobile={(t) => (
              <>
                <Space>
                  {selected.check(t.id, t.label)}
                  <strong>{t.label}</strong>
                  <Tag>{t.slug}</Tag>
                </Space>
                <span>
                  {scopes[t.appliesTo]} · {visibility(t)}
                </span>
                <span>{modes[modeOf(t)]}</span>
                {actions(t)}
              </>
            )}
          />
          <Pager page={page} total={items.length} />
        </>
      )}
      <Bulk selected={selected}>
        <Button onClick={() => patch(selected.ids, { isFilterable: true })}>Показать игрокам</Button>
        <Button
          disabled={rows.some((t) => selected.ids.includes(t.id) && modeOf(t) !== "normal")}
          onClick={() => patch(selected.ids, { isFilterable: false })}
        >
          Скрыть от игроков
        </Button>
        {archive(selected.ids)}
        <Button onClick={() => patch(selected.ids, { isActive: true })}>Восстановить</Button>
      </Bulk>
      {edit !== undefined && (
        <TagEditor
          tag={edit}
          close={() => setEdit(undefined)}
          saved={() => {
            if (!edit) page.change({ q: "", filter: "", scope: "" });
            setEdit(undefined);
            refresh();
          }}
        />
      )}
    </div>
  );
}
function TagEditor({ tag, close, saved }: { tag: api.Tag | null; close: () => void; saved: () => void }) {
  const [slug, setSlug] = useState(tag?.slug ?? "");
  const [label, setLabel] = useState(tag?.label ?? "");
  const [scope, setScope] = useState<api.TagAppliesTo>(tag?.appliesTo ?? "both");
  const [mode, setMode] = useState<string>(tag ? modeOf(tag) : "normal");
  const [visible, setVisible] = useState(tag?.isFilterable ?? true);
  const action = useAction();
  const submit = () => {
    const fields = {
      label: label.trim(),
      appliesTo: scope,
      isSafeDefault: mode === "safe",
      requiresExplicitSelection: mode === "explicit",
      isFilterable: visible || mode !== "normal",
    };
    action.run(
      () => (tag ? api.updateTag(tag.id, fields) : api.createTag({ ...fields, slug: slug.trim() })),
      saved,
    );
  };
  return (
    <Editor
      title={tag ? "Изменить тег" : "Добавить тег"}
      close={close}
      save={submit}
      disabled={!slug.trim() || !label.trim()}
      busy={action.busy}
      error={action.error}
    >
      <Field label="Название">
        <Input aria-label="Название" value={label} onChange={(e) => setLabel(e.target.value)} />
      </Field>
      <Field label="Код">
        <Input
          aria-label="Код"
          placeholder="Например, cnb-tech"
          disabled={!!tag}
          value={slug}
          onChange={(e) => setSlug(e.target.value)}
        />
      </Field>
      <Field label="Область">
        <Select
          aria-label="Область тега"
          options={options(scopes)}
          value={scope}
          onChange={(v) => setScope(v as api.TagAppliesTo)}
        />
      </Field>
      <Field label="Режим включения">
        <Select aria-label="Режим включения" options={options(modes)} value={mode} onChange={setMode} />
      </Field>
      <Checkbox
        checked={visible || mode !== "normal"}
        disabled={mode !== "normal"}
        onChange={(e) => setVisible(e.target.checked)}
      >
        Виден игрокам
      </Checkbox>
      {mode === "explicit" && (
        <Alert type="info" message="Контент с этим тегом попадёт в игру только при явном выборе тега." />
      )}
    </Editor>
  );
}

const suggestionStatus = { pending: "На проверке", approved: "Принято", rejected: "Отклонено" };
export function Suggestions({ onChanged }: Refresh) {
  const page = usePage();
  const status = page.oneOf("status", ["pending", "approved", "rejected", "all"]);
  const list = useLoad(
    () => api.listSuggestions({ ...page.range, status: status === "all" ? undefined : status }),
    page.key,
  );
  const tags = useLoad(() => api.listAdminTags(), "tags");
  const action = useAction();
  function moderate(s: api.Suggestion, approve: boolean) {
    return action.run(
      () => (approve ? api.approveSuggestion(s.id) : api.rejectSuggestion(s.id)),
      () => {
        list.reload();
        onChanged();
      },
      approve ? "Предложение принято" : "Предложение отклонено",
    );
  }
  const actions = (s: api.Suggestion) =>
    s.status === "pending" ? (
      <Space wrap>
        <Popconfirm title="Принять и активировать?" onConfirm={() => moderate(s, true)}>
          <Button type="primary" disabled={action.busy}>
            Принять
          </Button>
        </Popconfirm>
        <Popconfirm title="Отклонить предложение?" onConfirm={() => moderate(s, false)}>
          <Button disabled={action.busy}>Отклонить</Button>
        </Popconfirm>
      </Space>
    ) : (
      <Tag>{suggestionStatus[s.status as keyof typeof suggestionStatus]}</Tag>
    );
  const text = (s: api.Suggestion) => (
    <div className="am-field">
      <strong>{s.kind === "meme" ? s.title : s.text}</strong>
      {s.imageUrl && /^https:\/\//i.test(s.imageUrl) && (
        <a target="_blank" rel="noreferrer" href={s.imageUrl}>
          <LinkOutlined /> Открыть изображение
        </a>
      )}
      {s.notes && <span>{s.notes}</span>}
      <Labels slugs={(s.tagIds ?? []).map((id) => tags.data?.find((t) => t.id === id)?.label ?? id)} />
    </div>
  );
  return (
    <div className="am-stack">
      <div className="am-filters">
        <Select
          aria-label="Статус предложения"
          value={status}
          options={options({ ...suggestionStatus, all: "Все" })}
          onChange={(status) => page.change({ status })}
        />
        <Button onClick={list.reload} loading={list.loading}>
          Обновить
        </Button>
      </div>
      <Failure error={list.error} retry={list.reload} />
      <Failure error={action.error} />
      {list.loading && !list.data && <Waiting />}
      {list.data && (
        <>
          <Records
            rows={list.data.suggestions}
            columns={[
              { key: "date", title: "Получено", width: 155, render: (_, s) => dateLabel(s.createdAt) },
              {
                key: "kind",
                title: "Тип",
                width: 120,
                render: (_, s) => (s.kind === "meme" ? "Мем" : "Ситуация"),
              },
              { key: "title", title: "Предложение", render: (_, s) => text(s) },
              { key: "actions", title: "Модерация", width: 270, render: (_, s) => actions(s) },
            ]}
            mobile={(s) => (
              <>
                <small>
                  {s.kind === "meme" ? "Мем" : "Ситуация"} · {dateLabel(s.createdAt)}
                </small>
                {text(s)}
                {actions(s)}
              </>
            )}
          />
          <Pager page={page} total={list.data.total} />
        </>
      )}
    </div>
  );
}
