import React from "react";
import { useTheme } from "../theme/ThemeProvider";

export const ThemeToggleButton: React.FC = () => {
  const { theme, setTheme } = useTheme();
	const isLight = theme === "light";
	const label = isLight ? "Включить тёмную тему" : "Включить светлую тему";

  return (
    <button
      type="button"
      className="btn-icon"
	  aria-label={label}
	  title={label}
	  onClick={() => setTheme(isLight ? "dark" : "light")}
    >
	  <span className="theme-toggle-mark" aria-hidden="true">{isLight ? "◐" : "◑"}</span>
    </button>
  );
};
