import { useState } from "react";
import { resolveMediaURL } from "../../api/media";

type MemeImageProps = {
  src: string;
  alt: string;
  className?: string;
};

export const MemeImage = ({ src, alt, className }: MemeImageProps) => {
  const [failedSrc, setFailedSrc] = useState<string | null>(null);
  const [loadedSrc, setLoadedSrc] = useState<string | null>(null);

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
    <span className={["meme-image", className].filter(Boolean).join(" ")} aria-busy={loadedSrc !== src}>
      <img
        className="meme-image-content"
        src={resolveMediaURL(src)}
        alt={alt}
        decoding="async"
        onLoad={() => setLoadedSrc(src)}
        onError={() => setFailedSrc(src)}
      />
      {loadedSrc !== src && (
        <span className="meme-image-loading" role="status">
          <span className="meme-image-spinner" aria-hidden="true" />
          Загружаем мем…
        </span>
      )}
    </span>
  );
};
