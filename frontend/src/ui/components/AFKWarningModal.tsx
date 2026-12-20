import { Button, Modal } from "antd";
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
  return (
    <Modal
      open={show}
      centered
      title="Вы ещё здесь?"
      onCancel={onDismiss}
      footer={
        <Button type="primary" onClick={onDismiss}>
          Я здесь
        </Button>
      }
    >
      Давно не было активности. Подтвердите, что продолжаете играть.
    </Modal>
  );
};
