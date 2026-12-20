import type { ReactNode } from "react";
import { Alert, Button, Card, Popconfirm, Spin } from "antd";
import { ActionLink, GameBar } from "./GameLayout";

export function FormPage({
  title,
  children,
  wide = false,
}: {
  title: string;
  children: ReactNode;
  wide?: boolean;
}) {
  return (
    <div className="app-shell">
      <GameBar back />
      <main className={wide ? "form-page form-page-wide" : "form-page"}>
        <h1>{title}</h1>
        <Card variant="borderless" className="game-panel">
          {children}
        </Card>
      </main>
    </div>
  );
}

export function PageStatus({ error, text = "Загрузка…" }: { error?: string | null; text?: string }) {
  return (
    <main className="public-table-status">
      {error ? (
        <>
          <Alert showIcon type="error" message={error} />
          <ActionLink to="/">На главную</ActionLink>
        </>
      ) : (
        <>
          <Spin size="large" />
          <span role="status">{text}</span>
        </>
      )}
    </main>
  );
}

export function ConfirmAction({
  title,
  label,
  onConfirm,
  busy,
  danger = false,
}: {
  title: string;
  label: string;
  onConfirm: () => void;
  busy?: boolean;
  danger?: boolean;
}) {
  return (
    <Popconfirm
      title={title}
      placement="topRight"
      okText={label}
      cancelText="Отмена"
      okButtonProps={{ danger }}
      onConfirm={onConfirm}
      styles={{ root: { maxWidth: "min(340px, calc(100vw - 24px))", overflowWrap: "anywhere" } }}
    >
      <Button type={danger ? "text" : "default"} loading={busy} disabled={busy}>
        {label}
      </Button>
    </Popconfirm>
  );
}
