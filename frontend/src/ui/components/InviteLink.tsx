import React, { useState } from "react";
import { QRCodeSVG } from "qrcode.react";

interface InviteLinkProps {
  code: string;
  url: string;
  qrInitiallyVisible?: boolean;
}

export const InviteLink: React.FC<InviteLinkProps> = ({ code, url, qrInitiallyVisible = false }) => {
  const [copyStatus, setCopyStatus] = useState<"idle" | "copied" | "manual">("idle");
  const [showQR, setShowQR] = useState(qrInitiallyVisible);

  const handleCopy = async () => {
    try {
      if (!navigator.clipboard) throw new Error("clipboard unavailable");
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
        <p id="invite-title" className="play-kicker">Код комнаты</p>
        <output className="invite-code">{code}</output>
      </div>

      <div className="invite-share-controls">
        <label className="field-label" htmlFor="invite-url">Ссылка для входа</label>
        <input
          id="invite-url"
          className="invite-url"
          value={url}
          readOnly
          onFocus={(event) => event.currentTarget.select()}
        />
        <div className="invite-buttons">
        <button
          type="button"
          className="btn-secondary"
          onClick={handleCopy}
        >
          {copyStatus === "copied" ? "Скопировано" : "Копировать ссылку"}
        </button>
        <button
          type="button"
          className="btn-secondary"
          onClick={() => setShowQR((v) => !v)}
        >
          {showQR ? "Скрыть QR" : "Показать QR"}
        </button>
        </div>
        {copyStatus === "manual" && (
          <p className="field-help invite-copy-status" role="status">Скопируйте ссылку вручную</p>
        )}
      </div>

      {showQR && (
        <div className="qr-card invite-qr">
          <div className="qr-card-badge">Сканируй</div>
          <QRCodeSVG value={url} size={200} level="M" includeMargin />
        </div>
      )}
    </section>
  );
};
