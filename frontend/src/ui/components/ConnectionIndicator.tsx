import React from "react";
import type { ConnectionStatus } from "../../api/client";

interface Props {
  status: ConnectionStatus;
}

const connectionCopy: Record<Exclude<ConnectionStatus, "open">, string> = {
  connecting: "Подключаемся…",
  reconnecting: "Переподключаемся…",
  closed: "Связь потеряна",
};

export const ConnectionIndicator: React.FC<Props> = ({ status }) => {
  if (status === "open") return null;

  return (
    <div
      className={`connection-indicator connection-indicator-${status}`}
      role="status"
      aria-live="polite"
    >
      {connectionCopy[status]}
    </div>
  );
};
