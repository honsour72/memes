import { Tag } from "antd";
import { useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";

type RoundHeaderProps = {
  roundIndex: number;
  situationLimit?: number;
  situation: string;
  viewKey?: string;
  deadlineAt?: string;
  serverTime?: string;
};

export function formatRoundLabel(roundIndex: number, situationLimit?: number): string {
  return situationLimit
    ? `Раунд ${roundIndex} из ${situationLimit}`
    : `Раунд ${roundIndex}`;
}

const RoundTimer = ({ deadlineAt, serverTime }: { deadlineAt: string; serverTime?: string }) => {
  const deadline = Date.parse(deadlineAt);
  const offset = useMemo(() => serverTime ? Date.parse(serverTime) - Date.now() : 0, [serverTime]);
  const [now, setNow] = useState(Date.now);

  useEffect(() => {
    setNow(Date.now());
    const interval = setInterval(() => setNow(Date.now()), 250);
    return () => clearInterval(interval);
  }, [deadlineAt, serverTime]);

  if (!Number.isFinite(deadline) || !Number.isFinite(offset)) return null;
  const remaining = Math.max(0, Math.ceil((deadline - now - offset) / 1000));
  const expired = remaining === 0;
  return (
    <Tag bordered={false} className={`round-timer${expired ? " round-timer-expired" : ""}`} role={expired ? "status" : "timer"} aria-label={expired ? undefined : "Осталось на раунд"}>
      {expired ? "Время вышло" : `${Math.floor(remaining / 60)}:${String(remaining % 60).padStart(2, "0")}`}
    </Tag>
  );
};

export const RoundHeader = ({ roundIndex, situationLimit, situation, viewKey, deadlineAt, serverTime }: RoundHeaderProps) => {
  const headerRef = useRef<HTMLElement>(null);
  useLayoutEffect(() => {
    headerRef.current?.scrollIntoView?.({ block: "start", behavior: "instant" });
  }, [roundIndex, viewKey]);

  return (
    <header ref={headerRef} className="round-header">
      <div className="round-header-meta">
        <p className="play-kicker">{formatRoundLabel(roundIndex, situationLimit)}</p>
        {deadlineAt && <RoundTimer deadlineAt={deadlineAt} serverTime={serverTime} />}
      </div>
      <h1 key={roundIndex} className="round-situation-enter situation-text">{situation}</h1>
    </header>
  );
};
