import React, { useEffect, useRef, useState } from "react";

const IDLE_MS = 30 * 60 * 1000;

export function useIdleWarning(active: boolean) {
  const [show, setShow] = useState(false);
  const lastActivity = useRef(Date.now());

  useEffect(() => {
    if (!active) {
      setShow(false);
      return;
    }

    const check = () => {
      if (Date.now() - lastActivity.current >= IDLE_MS) {
        setShow(true);
      }
    };
    const onActivity = () => {
      lastActivity.current = Date.now();
      setShow(false);
    };
    const events = ["mousedown", "keydown", "touchstart", "scroll"];
    events.forEach((e) => window.addEventListener(e, onActivity));
    const idleTimer = window.setInterval(check, 10000);

    return () => {
      window.clearInterval(idleTimer);
      events.forEach((e) => window.removeEventListener(e, onActivity));
    };
  }, [active]);

  return { show, dismiss: () => setShow(false) };
}

interface AFKWarningModalProps {
  show: boolean;
  onDismiss: () => void;
}

export const AFKWarningModal: React.FC<AFKWarningModalProps> = ({ show, onDismiss }) => {
  if (!show) return null;
  return (
    <div
      role="dialog"
      aria-modal="true"
      aria-labelledby="idle-warning-title"
      style={{
        position: "fixed",
        inset: 0,
        background: "rgba(0,0,0,0.85)",
        display: "flex",
        alignItems: "center",
        justifyContent: "center",
        zIndex: 9999,
        padding: "1rem",
      }}
      onClick={onDismiss}
    >
      <div
        className="card"
        style={{ maxWidth: "400px" }}
        onClick={(e) => e.stopPropagation()}
      >
        <h3 id="idle-warning-title" className="card-title">Вы ещё здесь?</h3>
        <p className="card-subtitle">
          Давно не было активности. Подтвердите, что продолжаете играть.
        </p>
        <button type="button" className="btn" onClick={onDismiss}>
          Я здесь
        </button>
      </div>
    </div>
  );
};
