import { useState } from "react";
import { Button, Input } from "antd";
import { CopyOutlined } from "@ant-design/icons";
import { QRCodeSVG } from "qrcode.react";

interface InviteLinkProps {
  code: string;
  url: string;
}

export const InviteLink = ({ code, url }: InviteLinkProps) => {
  const [copyStatus, setCopyStatus] = useState<"idle" | "copied" | "manual">("idle");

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
        <Button block icon={<CopyOutlined aria-hidden="true" />} onClick={handleCopy}>
          {copyStatus === "copied" ? "Скопировано" : "Копировать ссылку"}
        </Button>
        {copyStatus === "manual" && (
          <span className="muted" role="status">
            Скопируйте ссылку вручную
          </span>
        )}
      </div>
      <div className="invite-qr">
        <QRCodeSVG value={url} size={200} level="M" includeMargin role="img" aria-label="QR-код для входа" />
      </div>
    </section>
  );
};
