import type { ReactNode } from "react";
import { Link, useHref, useLinkClickHandler } from "react-router-dom";
import { Button, type ButtonProps } from "antd";
import { ArrowLeftOutlined } from "@ant-design/icons";
import { ThemeToggleButton } from "./UtilityButtons";

export function ActionLink({
  to,
  ...props
}: Pick<ButtonProps, "type" | "block" | "className" | "icon" | "children"> & { to: string }) {
  const href = useHref(to);
  const follow = useLinkClickHandler<HTMLElement>(to);
  return <Button {...props} href={href} onClick={follow} />;
}

export function GameBar({ children, back = false }: { children?: ReactNode; back?: boolean }) {
  return (
    <header className="game-bar">
      {back ? (
        <ActionLink type="text" to="/" icon={<ArrowLeftOutlined aria-hidden="true" />}>
          На главную
        </ActionLink>
      ) : (
        <Link className="brand-link" to="/" aria-label="Мемы — на главную">
          <span>М</span>Мемы
        </Link>
      )}
      <div className="game-bar-actions">
        {children}
        <ThemeToggleButton />
      </div>
    </header>
  );
}
