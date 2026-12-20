import { Empty } from "antd";
import { useEffect, useRef, useState, type KeyboardEvent } from "react";
import type { MatchStateMeme } from "../../api/types";
import { MemeImage } from "./MemeImage";

type MemeCarouselProps = {
  items: MatchStateMeme[];
  selectedId?: string | null;
  readOnly?: boolean;
  onSelect?: (id: string) => void;
};

export const MemeCarousel = ({
  items,
  selectedId = null,
  readOnly = false,
  onSelect,
}: MemeCarouselProps) => {
  const [focusedIndex, setFocusedIndex] = useState(0);
  const itemRefs = useRef<Array<HTMLButtonElement | null>>([]);

  useEffect(() => {
    const selectedIndex = items.findIndex((item) => item.id === selectedId);
    setFocusedIndex((current) => {
      if (selectedIndex >= 0) return selectedIndex;
      return Math.min(current, Math.max(items.length - 1, 0));
    });
  }, [items, selectedId]);

  const moveFocus = (index: number) => {
    const nextIndex = Math.min(Math.max(index, 0), Math.max(items.length - 1, 0));
    setFocusedIndex(nextIndex);
    const next = itemRefs.current[nextIndex];
    next?.focus();
    next?.scrollIntoView?.({ behavior: "smooth", block: "nearest", inline: "center" });
  };

  const handleKeyDown = (event: KeyboardEvent<HTMLButtonElement>, index: number) => {
    if (event.key === "ArrowRight") {
      event.preventDefault();
      moveFocus(index + 1);
    } else if (event.key === "ArrowLeft") {
      event.preventDefault();
      moveFocus(index - 1);
    } else if (event.key === "Home") {
      event.preventDefault();
      moveFocus(0);
    } else if (event.key === "End") {
      event.preventDefault();
      moveFocus(items.length - 1);
    }
  };

  if (items.length === 0) {
    return <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="В руке пока нет мемов." />;
  }

  return (
    <div className="meme-carousel" role="group" aria-label="Моя рука">
      {items.map((item, index) => {
        const label = item.title?.trim() || `Мем ${index + 1}`;
        const selected = item.id === selectedId;
        return (
          <button
            key={item.id}
            ref={(node) => {
              itemRefs.current[index] = node;
            }}
            type="button"
            className={`meme-carousel-card${selected ? " meme-carousel-card-selected" : ""}`}
            aria-label={label}
            aria-disabled={readOnly}
            aria-pressed={selected}
            tabIndex={index === focusedIndex ? 0 : -1}
            onFocus={() => setFocusedIndex(index)}
            onKeyDown={(event) => handleKeyDown(event, index)}
            onClick={() => {
              moveFocus(index);
              if (!readOnly) onSelect?.(item.id);
            }}
          >
            <MemeImage className="meme-carousel-image" src={item.imageUrl} alt={label} />
            <span className="meme-carousel-caption">{label}</span>
          </button>
        );
      })}
    </div>
  );
};
