import { Button } from "antd";
import { MoonOutlined, SunOutlined } from "@ant-design/icons";
import { useTheme } from "../theme/ThemeProvider";

export function ThemeToggleButton() {
  const { theme, setTheme } = useTheme();
  const light = theme === "light";
  const label = light ? "Включить тёмную тему" : "Включить светлую тему";
  return (
    <Button
      shape="circle"
      aria-label={label}
      title={label}
      icon={light ? <MoonOutlined /> : <SunOutlined />}
      onClick={() => setTheme(light ? "dark" : "light")}
    />
  );
}
