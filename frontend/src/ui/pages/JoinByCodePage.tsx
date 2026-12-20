import { Button, Input } from "antd";
import React, { useState } from "react";
import { useNavigate } from "react-router-dom";
import { FormPage } from "../components/GamePanels";

export const JoinByCodePage: React.FC = () => {
  const navigate = useNavigate();
  const [code, setCode] = useState("");

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    const c = code.trim().toUpperCase();
    if (c) navigate(`/match/${c}`);
  };

  return (
    <FormPage title="Войти по коду">
      <form className="game-form" onSubmit={handleSubmit}>
        <label htmlFor="join-code">Код комнаты</label>
        <Input
          id="join-code"
          placeholder="Например, ABCD2345"
          value={code}
          onChange={(event) => setCode(event.target.value.toUpperCase())}
          maxLength={12}
          autoCapitalize="characters"
          autoComplete="off"
          spellCheck={false}
        />
        <Button type="primary" htmlType="submit" disabled={!code.trim()}>
          Войти
        </Button>
      </form>
    </FormPage>
  );
};
