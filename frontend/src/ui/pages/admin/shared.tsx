import React, { useEffect, useState } from "react";
import { useSearchParams } from "react-router-dom";
import {
  Button,
  Checkbox,
  Drawer,
  Empty,
  Input,
  Pagination,
  Popover,
  Segmented,
  Select,
  Space,
  Table,
  Tag,
} from "antd";
import type { TableColumnType } from "antd";
import {
  ArrowDownOutlined,
  ArrowUpOutlined,
  HolderOutlined,
  SearchOutlined,
  SettingOutlined,
} from "@ant-design/icons";
import { getApiBaseUrl } from "../../../api/client";
import { Failure, useLoad, errorText } from "./session";
export { Failure, useLoad, errorText, useAction, Waiting } from "./session";
import * as api from "../../../api/admin";

export type Refresh = { onChanged: () => void };
export function imageUrl(url: string) {
  try {
    return new URL(url, getApiBaseUrl()).href;
  } catch {
    return "";
  }
}
export function dateLabel(date: string) {
  return new Date(date).toLocaleString("ru-RU", {
    day: "2-digit",
    month: "short",
    year: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  });
}
export function useCompact() {
  const [compact, set] = useState(() => window.innerWidth < 900);
  useEffect(() => {
    const update = () => set(window.innerWidth < 900);
    window.addEventListener("resize", update);
    return () => window.removeEventListener("resize", update);
  }, []);
  return compact;
}
export function Blank({ children }: { children: React.ReactNode }) {
  return <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description={children} />;
}
export function usePage(size = 20) {
  const [params, setParams] = useSearchParams();
  const page = Math.min(1000000, Math.max(1, parseInt(params.get("page") || "1", 10) || 1));
  const change = (patch: Record<string, string>, replace = false) => {
    const updated = new URLSearchParams(params);
    updated.delete("page");
    for (const [k, v] of Object.entries(patch)) {
      if (v) updated.set(k, v);
      else updated.delete(k);
    }
    setParams(updated, { replace });
  };
  const get = (k: string, def = "") => params.get(k) || def;
  const oneOf = (k: string, values: string[]) => (values.includes(get(k)) ? get(k) : values[0]);
  const pagination = {
    pageSize: size,
    current: page,
    showSizeChanger: false,
    showLessItems: true,
    hideOnSinglePage: true,
    onChange: (n: number) => change({ page: String(n) }),
  };
  return {
    get,
    oneOf,
    change,
    params,
    key: params.toString(),
    page,
    pagination,
    range: { limit: size, offset: (page - 1) * size },
  };
}
export type Page = ReturnType<typeof usePage>;
export function Pager({ page, total }: { page: Page; total: number }) {
  const { current, pageSize, onChange } = page.pagination;
  const last = Math.max(1, Math.ceil(total / pageSize));
  useEffect(() => {
    if (current > last) page.change({ page: String(last) }, true);
  }, [last, current]);
  return (
    <div className="am-pager">
      <span>Всего {total}</span>
      <Pagination
        {...page.pagination}
        total={total}
        onChange={(n) => {
          onChange(n);
          window.scrollTo(0, 0);
        }}
      />
    </div>
  );
}
export function Search({ page, placeholder }: { page: Page; placeholder: string }) {
  const query = page.get("q");
  const [draft, setDraft] = useState(query);
  useEffect(() => setDraft(query), [query]);
  useEffect(() => {
    if (draft === query) return;
    const timer = setTimeout(() => page.change({ q: draft }, true), 300);
    return () => clearTimeout(timer);
  }, [draft, page.key]);
  return (
    <Input
      aria-label={placeholder}
      placeholder={placeholder}
      prefix={<SearchOutlined />}
      allowClear
      value={draft}
      onChange={(e) => setDraft(e.target.value)}
    />
  );
}
export function useContent(page: Page, type: "meme" | "situation") {
  const tagState = useLoad(() => api.listAdminTags({ appliesTo: type }), type);
  const tags = tagState.data ?? [];
  const status = page.oneOf(
    "status",
    type === "meme" ? ["active", "hidden", "all"] : ["all", "active", "hidden"],
  );
  const tagId = page.get("tagId");
  const opts = { ...page.range, status, tagId, q: page.get("q").trim() };
  const filters = (
    <div className="am-filters">
      <Segmented
        aria-label="Статус"
        value={status}
        options={[
          { value: "active", label: "Активные" },
          { value: "hidden", label: "Скрытые" },
          { value: "all", label: "Все" },
        ]}
        onChange={(v) => page.change({ status: String(v) })}
      />
      <Search page={page} placeholder={type === "meme" ? "Название или тег" : "Поиск по тексту"} />
      <Select
        showSearch
        optionFilterProp="label"
        aria-label="Фильтр по тегу"
        placeholder="Все теги"
        allowClear
        value={tagId || undefined}
        onChange={(v) => page.change({ tagId: v || "" })}
        options={tags.map((t) => ({ label: t.label, value: t.id }))}
      />
      <Failure error={tagState.error} retry={tagState.reload} />
    </div>
  );
  return { tags, opts, filters, status };
}
export function TagSelect({
  tags,
  value,
  onChange,
}: {
  tags: api.Tag[];
  value: string[];
  onChange: (ids: string[]) => void;
}) {
  return (
    <Select
      mode="multiple"
      aria-label="Теги"
      placeholder="Выберите теги"
      optionFilterProp="label"
      value={value}
      onChange={onChange}
      options={tags
        .filter((t) => t.isActive || value.includes(t.id))
        .map((t) => ({ value: t.id, label: t.label + (t.isActive ? "" : " · в архиве") }))}
    />
  );
}
export function Labels({ slugs }: { slugs: string[] }) {
  return (
    <div className="am-labels">
      {slugs.map((slug) => (
        <Tag key={slug}>{slug}</Tag>
      ))}
    </div>
  );
}
export function Status({ active, situation }: { active: boolean; situation?: boolean }) {
  return (
    <Tag bordered={false} color={active ? "green" : "default"}>
      {situation ? (active ? "Активна" : "Скрыта") : active ? "Активен" : "Скрыт"}
    </Tag>
  );
}
export function Editor({
  title,
  children,
  save,
  close,
  busy,
  error,
  disabled,
  label = "Сохранить",
}: {
  title: string;
  children: React.ReactNode;
  save: () => void;
  close: () => void;
  busy: boolean;
  error?: string;
  disabled?: boolean;
  label?: string;
}) {
  return (
    <Drawer
      open
      title={title}
      width={480}
      onClose={close}
      closable={!busy}
      maskClosable={!busy}
      keyboard={!busy}
      footer={
        <div className="am-stack">
          <Failure error={error} />
          <Space>
            <Button type="primary" loading={busy} disabled={disabled} onClick={save}>
              {label}
            </Button>
            <Button disabled={busy} onClick={close}>
              Отмена
            </Button>
          </Space>
        </div>
      }
    >
      <div className="am-stack">{children}</div>
    </Drawer>
  );
}
export function Field({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div className="am-field">
      <strong>{label}</strong>
      {children}
    </div>
  );
}

export function useSelection(key: string) {
  const [ids, set] = useState<string[]>([]);
  useEffect(() => set([]), [key]);
  return {
    ids,
    set,
    clear: () => set([]),
    check: (id: string, name: string) => (
      <Checkbox
        aria-label={"Выбрать " + name}
        checked={ids.includes(id)}
        onChange={(e) => set(e.target.checked ? [...ids, id] : ids.filter((v) => v !== id))}
      />
    ),
  };
}
export type Selection = ReturnType<typeof useSelection>;
export function Bulk({ selected, children }: { selected: Selection; children: React.ReactNode }) {
  if (!selected.ids.length) return null;
  return (
    <div className="am-bulk">
      <b>Выбрано {selected.ids.length}</b>
      {children}
      <Button type="text" onClick={selected.clear}>
        Снять выбор
      </Button>
    </div>
  );
}
export async function eachSelected(ids: string[], action: (id: string) => Promise<unknown>) {
  const results = await Promise.allSettled(ids.map(action));
  const errors = results.filter((r) => r.status === "rejected");
  if (errors.length)
    throw new Error(
      "Не обработано " + errors.length + " из " + ids.length + ". " + errorText(errors[0].reason),
    );
}

type Column<T> = TableColumnType<T> & { title: string; key: string };
// Keep native buttons/links as the keyboard targets. A click on the rest of
// the record is a shortcut, except when selecting text or using a popover.
export function recordProps(open?: () => void) {
  if (!open) return {};
  return {
    "data-openable": true,
    onClick(event: React.MouseEvent<HTMLElement>) {
      const { currentTarget, target } = event;
      if (event.defaultPrevented || !(target instanceof Element) || !currentTarget.contains(target)) return;
      if (target.closest("a, button, input, label, select, textarea, [role=button], .ant-table-selection-column"))
        return;
      const selection = window.getSelection();
      if (selection && !selection.isCollapsed && currentTarget.contains(selection.anchorNode)) return;
      open();
    },
  };
}

function readColumns(key: string, defaults: string[]): string[] {
  try {
    const parsed = JSON.parse(localStorage.getItem(key) ?? "null");
    if (Array.isArray(parsed)) return [...new Set(parsed.filter((k) => defaults.includes(k)))];
  } catch {}
  return defaults;
}
export function Records<T extends { id: string }>({
  rows,
  columns,
  settings,
  selected,
  mobile,
  onOpen,
  canOpen,
}: {
  rows: T[];
  columns: Column<T>[];
  settings?: string;
  selected?: Selection;
  mobile: (row: T) => React.ReactNode;
  onOpen?: (row: T) => void;
  canOpen?: (row: T) => boolean;
}) {
  const compact = useCompact();
  const propsFor = (row: T) =>
    recordProps(onOpen && (!canOpen || canOpen(row)) ? () => onOpen(row) : undefined);
  const keys = columns.map((c) => c.key);
  const prefix = "admin." + settings;
  const [order, reorder] = useState(() => [...new Set([...readColumns(prefix + ".columns", keys), ...keys])]);
  const [visible, show] = useState(() => readColumns(prefix + ".visibleColumns", keys));
  const ordered = order.map((k) => columns.find((c) => c.key === k)!).filter(Boolean);
  const change = (list: string[], sort: boolean) => {
    if (sort) reorder(list);
    else show(list);
    try {
      localStorage.setItem(prefix + (sort ? ".columns" : ".visibleColumns"), JSON.stringify(list));
    } catch {}
  };
  function move(from: number, to: number) {
    if (from < 0 || to < 0 || to >= order.length) return;
    const updated = [...order];
    updated.splice(to, 0, updated.splice(from, 1)[0]);
    change(updated, true);
  }
  if (compact)
    return (
      <div className="am-stack">
        {rows.length ? (
          rows.map((row) => (
            <article className="am-mobile" key={row.id} {...propsFor(row)}>
              {mobile(row)}
            </article>
          ))
        ) : (
          <Blank>Нет записей</Blank>
        )}
      </div>
    );
  const controls = (
    <div className="am-stack">
      {ordered.map(({ key, title }, i) => (
        <div
          key={key}
          className="am-between"
          draggable
          onDragStart={(e) => e.dataTransfer.setData("text/plain", key)}
          onDragOver={(e) => e.preventDefault()}
          onDrop={(e) => {
            e.preventDefault();
            move(order.indexOf(e.dataTransfer.getData("text/plain")), i);
          }}
        >
          <HolderOutlined />
          <Checkbox
            checked={visible.includes(key)}
            disabled={visible.length === 1 && visible.includes(key)}
            onChange={(e) =>
              change(e.target.checked ? [...visible, key] : visible.filter((v) => v !== key), false)
            }
          >
            {title}
          </Checkbox>
          <Space.Compact>
            <Button
              aria-label={title + " влево"}
              icon={<ArrowUpOutlined />}
              disabled={i === 0}
              onClick={() => move(i, i - 1)}
            />
            <Button
              aria-label={title + " вправо"}
              icon={<ArrowDownOutlined />}
              disabled={i === order.length - 1}
              onClick={() => move(i, i + 1)}
            />
          </Space.Compact>
        </div>
      ))}
    </div>
  );
  return (
    <>
      {settings && (
        <div className="am-columns">
          <Popover trigger="click" placement="bottomRight" content={controls}>
            <Button type="text" icon={<SettingOutlined />}>
              Столбцы
            </Button>
          </Popover>
        </div>
      )}
      <Table<T>
        rowKey="id"
        onRow={propsFor}
        pagination={false}
        size="middle"
        dataSource={rows}
        columns={settings && visible.length ? ordered.filter((c) => visible.includes(c.key)) : columns}
        rowSelection={
          selected
            ? { selectedRowKeys: selected.ids, onChange: (keys) => selected.set(keys.map(String)) }
            : undefined
        }
        scroll={{ x: 740 }}
        locale={{ emptyText: "Нет записей" }}
      />
    </>
  );
}
