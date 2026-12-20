import { useState } from "react";
import { Button, Input } from "antd";
import { CopyOutlined, QrcodeOutlined } from "@ant-design/icons";
import { QRCodeSVG } from "qrcode.react";

interface InviteLinkProps {
  code: string;
  url: string;
  qrInitiallyVisible?: boolean;
}

export const InviteLink = ({ code, url, qrInitiallyVisible = false }: InviteLinkProps) => {
  const [copyStatus, setCopyStatus] = useState<"idle" | "copied" | "manual">("idle");
  const [showQR, setShowQR] = useState(qrInitiallyVisible);

  const handleCopy = async () => {
    try {
      await navigator.clipboard.writeText(url);
      setCopyStatus("copied");
      setTimeout(() => setCopyStatus("idle"), 2000);
    } catch {
      setCopyStatus("manual");
    }
  };

  return (
    <section className="invite-block" aria-labelledby="invite-title">
      <div className="invite-code-wrap">
        <p id="invite-title" className="play-kicker">
          Код комнаты
        </p>
        <output className="invite-code">{code}</output>
      </div>
      <div className="invite-share-controls">
        <Input
          aria-label="Ссылка для входа"
          value={url}
          readOnly
          onFocus={(event) => event.currentTarget.select()}
        />
        <div className="invite-buttons">
          <Button icon={<CopyOutlined aria-hidden="true" />} onClick={handleCopy}>
            {copyStatus === "copied" ? "Скопировано" : "Копировать ссылку"}
          </Button>
          <Button
            icon={<QrcodeOutlined aria-hidden="true" />}
            aria-expanded={showQR}
            onClick={() => setShowQR((v) => !v)}
          >
            {showQR ? "Скрыть QR" : "Показать QR"}
          </Button>
        </div>
        {copyStatus === "manual" && (
          <span className="muted" role="status">
            Скопируйте ссылку вручную
          </span>
        )}
      </div>
      {showQR && (
        <div className="invite-qr">
          <QRCodeSVG
            value={url}
            size={200}
            level="M"
            includeMargin
            role="img"
            aria-label="QR-код для входа"
          />
        </div>
      )}
    </section>
  );
};
