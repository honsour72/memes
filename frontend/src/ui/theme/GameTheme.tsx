import { useMemo } from "react";
import { ConfigProvider, theme, type ThemeConfig } from "antd";
import ruRU from "antd/locale/ru_RU";
import { Outlet } from "react-router-dom";
import { useTheme } from "./ThemeProvider";

export function GameTheme() {
  const { theme: mode } = useTheme();
  const config = useMemo<ThemeConfig>(() => {
    const dark = mode === "dark";
    return {
      algorithm: dark ? theme.darkAlgorithm : theme.defaultAlgorithm,
      token: {
        fontFamily: "var(--font-family)",
        fontSize: 16,
        controlHeight: 44,
        borderRadius: 10,
        colorPrimary: dark ? "#c8ed4a" : "#4c610c",
        colorText: dark ? "#f2eee2" : "#181812",
        colorTextSecondary: dark ? "#bdb9ac" : "#655f52",
        colorBgContainer: dark ? "#1b1d17" : "#fffdf7",
        colorBgElevated: dark ? "#24261e" : "#fffdf7",
        colorBorder: dark ? "#505448" : "#d3cfc4",
        colorLink: dark ? "#d9ff43" : "#485e0d",
      },
      components: {
        Button: {
          colorPrimary: "#d9ff43",
          colorPrimaryHover: "#cbf235",
          colorPrimaryActive: "#b9d938",
          primaryColor: "#181812",
          fontWeight: 650,
          primaryShadow: "none",
          defaultShadow: "none",
        },
        Card: { boxShadowTertiary: "none" },
        Input: { activeShadow: "none" },
        Segmented: { itemSelectedBg: "#d9ff43", itemSelectedColor: "#181812" },
      },
    };
  }, [mode]);
  return (
    <ConfigProvider locale={ruRU} theme={config} wave={{ disabled: true }}>
      <Outlet />
    </ConfigProvider>
  );
}
