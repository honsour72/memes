import { useEffect, useState } from "react";
import { Alert, App, Button, Spin } from "antd";
export function errorText(error: unknown) {
  const text = error instanceof Error ? error.message : "";
  if (text === "admin auth required" || text === "invalid admin token")
    return "Сеанс истёк. Обновите страницу для входа.";
  if (text.includes("duplicate key")) return "Такая запись уже существует.";
  if (text.includes("download failed")) return "Не удалось скачать изображение. Проверьте ссылку HTTPS.";
  if (text.includes("image") || text.includes("file exceeds"))
    return "Проверьте размер и формат изображения.";
  return /[а-яё]/i.test(text) ? text : "Не удалось выполнить запрос. Попробуйте ещё раз.";
}

export function useLoad<T>(load: () => Promise<T>, key: string) {
  const [version, set] = useState(0);
  const [result, save] = useState<{ data?: T; error?: string; key: string; version: number }>();
  useEffect(() => {
    let current = true;
    load()
      .then((data) => {
        if (current) save({ data, key, version });
      })
      .catch((error) => {
        if (current) save({ error: errorText(error), key, version });
      });
    return () => {
      current = false;
    };
  }, [key, version]);
  return {
    data: result?.key === key ? result.data : undefined,
    loading: result?.key !== key || result.version !== version,
    error: result?.key === key ? result.error : undefined,
    reload: () => set((v) => v + 1),
  };
}
export function useAction() {
  const { message } = App.useApp();
  const [busy, set] = useState(false);
  const [error, setError] = useState("");
  async function run(task: () => Promise<unknown>, done?: () => void, success = "Изменения сохранены") {
    if (busy) return;
    set(true);
    setError("");
    try {
      await task();
      done?.();
      if (success) message.success(success);
    } catch (e) {
      setError(errorText(e));
    } finally {
      set(false);
    }
  }
  return { run, busy, error };
}
export function Failure({ error, retry }: { error?: string; retry?: () => void }) {
  return error ? (
    <Alert
      type="error"
      showIcon
      message={error}
      action={retry ? <Button onClick={retry}>Повторить</Button> : undefined}
    />
  ) : null;
}
export function Waiting() {
  return (
    <div className="am-wait" role="status">
      <Spin /> Загрузка…
    </div>
  );
}
