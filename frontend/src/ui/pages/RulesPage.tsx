import React from "react";
import { Link } from "react-router-dom";
import { ThemeToggleButton } from "../components/UtilityButtons";

const steps = [
  {
    title: "Создайте игру",
    body: "Укажите число игроков, длительность и способ выбора победителя. Игра создаст короткий код комнаты.",
  },
  {
    title: "Подключитесь с телефонов",
    body: "Поделитесь кодом или QR. Игроки заходят без регистрации и могут вернуться в матч после случайного закрытия вкладки.",
  },
  {
    title: "Ведущий меняется",
    body: "В каждом раунде один ведущий: он не отправляет мем и не голосует. Организатор отдельно управляет комнатой, может исключить игрока или пропустить раунд.",
  },
  {
    title: "Отправьте мемы",
    body: "Отправленные мемы сразу появляются на общем столе вместе с именами. Победителя выбирает ведущий или участники голосованием — как настроили до старта.",
  },
];

export const RulesPage: React.FC = () => {
  return (
    <div className="app-shell animate-fade-in">
      <main className="app-main">
        <section className="card animate-fade-in-up animate-slow">
          <header className="card-header">
            <div>
              <h2 className="card-title">Как играть</h2>
            </div>
            <div className="card-actions">
              <Link to="/" className="btn-ghost">
                ← На главную
              </Link>
              <ThemeToggleButton />
            </div>
          </header>

          <div className="row">
            <div className="col">
              <div className="hero-grid">
                {steps.map((step, index) => (
                  <article className="hero-card" key={step.title}>
                    <div className="hero-card-label">Шаг {index + 1}</div>
                    <div className="hero-card-title">{step.title}</div>
                    <div className="muted">{step.body}</div>
                  </article>
                ))}
              </div>
            </div>

            <div className="col">
              <div className="hero-card" style={{ marginBottom: "1rem" }}>
                <div className="hero-card-label">Что нужно игрокам</div>
                <div className="hero-card-title">Только браузер и код</div>
                <div className="muted">
                  Регистрация не нужна. Достаточно открыть ссылку или ввести код игры.
                </div>
              </div>

              <div className="hero-card" style={{ marginBottom: "1rem" }}>
                <div className="hero-card-label">Общий стол</div>
                <div className="hero-card-title">На любом экране</div>
                <div className="muted">
                  Игроки переключаются между рукой и общим столом на своём устройстве. Отдельный телевизор не обязателен, но его можно подключить без места игрока.
                </div>
              </div>

              <div className="hero-card">
                <div className="hero-card-label">После игры</div>
                <div className="hero-card-title">Смотрите итоговую таблицу</div>
                <div className="muted">
                  После последнего раунда откроются итоговые результаты, и можно сразу начать новую игру.
                </div>
              </div>
            </div>
          </div>
        </section>
      </main>
    </div>
  );
};
