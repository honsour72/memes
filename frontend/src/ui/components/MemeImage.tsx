import { useState } from "react";
import { resolveMediaURL } from "../../api/media";

type MemeImageProps = {
  src: string;
  alt: string;
  className?: string;
};

export const MemeImage = ({ src, alt, className }: MemeImageProps) => {
  const [failedSrc, setFailedSrc] = useState<string | null>(null);

  if (!src || failedSrc === src) {
    return (
      <div
        className={["meme-image-fallback", className].filter(Boolean).join(" ")}
        role="img"
        aria-label="Изображение не загрузилось"
      >
        <span aria-hidden="true">×</span>
        Изображение не загрузилось
      </div>
    );
  }

  return (
    <img
      className={className}
      src={resolveMediaURL(src)}
      alt={alt}
      onError={() => setFailedSrc(src)}
    />
  );
};
