(() => {
  const cartLink = document.querySelector(".site-header__row > .cart-link");
  if (!cartLink) return;

  let currentUser = null;
  const accountButton = document.createElement("button");
  accountButton.className = "cart-link account-header-button";
  accountButton.type = "button";
  accountButton.innerHTML = '<svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" aria-hidden="true"><path d="M12 12a4 4 0 1 0 0-8 4 4 0 0 0 0 8Zm-8 9a8 8 0 0 1 16 0"/></svg><span data-account-label>Войти</span>';
  accountButton.setAttribute("aria-label", "Войти или открыть профиль");
  const headerActions = document.createElement("div");
  headerActions.className = "site-header__actions";
  cartLink.before(headerActions);
  headerActions.append(accountButton, cartLink);

  const authDialog = document.createElement("dialog");
  authDialog.className = "account-dialog";
  authDialog.setAttribute("aria-labelledby", "auth-dialog-title");
  authDialog.innerHTML = `
    <button class="account-dialog__close" type="button" data-auth-close aria-label="Закрыть окно">×</button>
    <div data-signed-out>
      <p class="eyebrow">Личный кабинет</p>
      <h2 id="auth-dialog-title">Вход в аккаунт</h2>
      <p class="account-dialog__intro">Сохраняйте корзину, заказы и получайте уведомления.</p>
      <div class="auth-tabs" aria-label="Выбор действия">
        <button type="button" class="button button--dark button--small" data-auth-tab="login" aria-pressed="true">Вход</button>
        <button type="button" class="button button--outline button--small" data-auth-tab="register" aria-pressed="false">Регистрация</button>
      </div>
      <form class="account-form" data-login-form>
        <label class="field"><span>Логин</span><input name="login" type="text" minlength="3" maxlength="32" autocomplete="username" required></label>
        <label class="field"><span>Пароль</span><input name="password" type="password" minlength="8" maxlength="72" autocomplete="current-password" required></label>
        <p class="form-error" data-login-error role="alert" hidden></p>
        <button class="button button--primary" type="submit">Войти</button>
      </form>
      <form class="account-form" data-register-form hidden>
        <label class="field"><span>Имя</span><input name="name" type="text" maxlength="100" autocomplete="name"></label>
        <label class="field"><span>Логин *</span><input name="login" type="text" minlength="3" maxlength="32" autocomplete="username" required></label>
        <label class="field"><span>Пароль *</span><input name="password" type="password" minlength="8" maxlength="72" autocomplete="new-password" required></label>
        <p class="form-note">Пароль должен содержать не меньше 8 символов.</p>
        <p class="form-error" data-register-error role="alert" hidden></p>
        <button class="button button--primary" type="submit">Создать аккаунт</button>
      </form>
    </div>
    <div data-signed-in hidden>
      <p class="eyebrow">Личный кабинет</p>
      <h2 id="profile-dialog-title">Ваш профиль</h2>
      <div class="profile-card"><span class="profile-card__mark" aria-hidden="true">С</span><div><h3 data-profile-name></h3><p data-profile-login></p></div></div>
      <p class="account-dialog__intro">Серверная корзина включена. Заказы и уведомления привязаны к этому аккаунту.</p>
      <button class="button button--dark notification-profile-button" type="button" data-open-notifications>Уведомления <b class="notification-badge" data-notification-count hidden>0</b></button>
      <button class="button button--outline" type="button" data-logout>Выйти из аккаунта</button>
    </div>`;

  const notificationsDialog = document.createElement("dialog");
  notificationsDialog.className = "account-dialog notifications-dialog";
  notificationsDialog.setAttribute("aria-labelledby", "notifications-dialog-title");
  notificationsDialog.innerHTML = `
    <button class="account-dialog__close" type="button" data-notifications-close aria-label="Закрыть окно">×</button>
    <p class="eyebrow">Сладкие новости</p>
    <h2 id="notifications-dialog-title">Уведомления</h2>
    <p class="account-dialog__intro" data-notifications-summary>Новых уведомлений нет.</p>
    <button class="plain-button notifications-read-all" type="button" data-read-all>Прочитать все</button>
    <div class="notifications-list" data-notifications-list></div>`;
  document.body.append(authDialog, notificationsDialog);

  const loginForm = authDialog.querySelector("[data-login-form]");
  const registerForm = authDialog.querySelector("[data-register-form]");
  const notificationsList = notificationsDialog.querySelector("[data-notifications-list]");
  const notificationCount = authDialog.querySelector("[data-notification-count]");
  const typeNames = {
    "auth.welcome": "Аккаунт",
    "security.login": "Безопасность",
    "system.info": "Система",
    "promo.welcome": "Промокод",
    "promo.applied": "Скидка",
    "cart.added": "Корзина",
    "cart.updated": "Корзина",
    "cart.removed": "Корзина",
    "cart.cleared": "Корзина",
    "order.created": "Заказ",
    "payment.selected": "Оплата",
    "delivery.courier": "Доставка",
    "delivery.pickup": "Самовывоз",
  };

  async function api(url, options = {}) {
    const response = await fetch(url, options);
    const result = await response.json().catch(() => ({}));
    if (!response.ok) throw new Error(result.error || "Не удалось выполнить запрос.");
    return result;
  }

  function openDialog(dialog) {
    if (dialog.open) return;
    dialog.showModal();
    document.body.classList.add("dialog-open");
  }

  function switchAuth(mode) {
    const isLogin = mode === "login";
    loginForm.hidden = !isLogin;
    registerForm.hidden = isLogin;
    authDialog.querySelector("#auth-dialog-title").textContent = isLogin ? "Вход в аккаунт" : "Создать аккаунт";
    authDialog.querySelectorAll("[data-auth-tab]").forEach((button) => {
      const active = button.dataset.authTab === mode;
      button.setAttribute("aria-pressed", String(active));
      button.classList.toggle("button--dark", active);
      button.classList.toggle("button--outline", !active);
    });
  }

  function setUser(user) {
    currentUser = user;
    const authenticated = Boolean(user);
    authDialog.setAttribute("aria-labelledby", authenticated ? "profile-dialog-title" : "auth-dialog-title");
    authDialog.querySelector("[data-signed-out]").hidden = authenticated;
    authDialog.querySelector("[data-signed-in]").hidden = !authenticated;
    accountButton.querySelector("[data-account-label]").textContent = authenticated ? user.name : "Войти";
    if (authenticated) {
      authDialog.querySelector("[data-profile-name]").textContent = user.name;
      authDialog.querySelector("[data-profile-login]").textContent = `@${user.login}`;
    } else {
      notificationCount.hidden = true;
      notificationsList.replaceChildren();
    }
    window.dispatchEvent(new CustomEvent("candyauthchange", { detail: { authenticated, user } }));
  }

  function renderNotifications(data) {
    const unread = data.unread || 0;
    notificationCount.textContent = unread > 99 ? "99+" : unread;
    notificationCount.hidden = unread === 0;
    notificationsDialog.querySelector("[data-notifications-summary]").textContent = unread ? `Непрочитанных: ${unread}` : "Новых уведомлений нет.";
    notificationsList.replaceChildren();
    if (!data.items?.length) {
      const empty = document.createElement("p");
      empty.className = "notifications-empty";
      empty.textContent = "Здесь появятся сообщения о входах, корзине, заказах, оплате и доставке.";
      notificationsList.append(empty);
      return;
    }
    data.items.forEach((item) => {
      const article = document.createElement("article");
      article.className = `notification-item${item.read ? "" : " notification-item--unread"}`;
      const meta = document.createElement("div");
      meta.className = "notification-item__meta";
      const type = document.createElement("span");
      type.textContent = typeNames[item.type] || "Уведомление";
      const date = document.createElement("time");
      date.dateTime = item.createdAt;
      date.textContent = new Intl.DateTimeFormat("ru-RU", { day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" }).format(new Date(item.createdAt));
      meta.append(type, date);
      const title = document.createElement("h3");
      title.textContent = item.title;
      const message = document.createElement("p");
      message.textContent = item.message;
      article.append(meta, title, message);
      if (!item.read) {
        const read = document.createElement("button");
        read.className = "plain-button";
        read.type = "button";
        read.textContent = "Прочитать";
        read.addEventListener("click", async () => {
          try {
            await api(`/api/notifications/${item.id}/read`, { method: "POST" });
            await loadNotifications();
          } catch (error) {
            window.CandyStore.notify(error.message);
          }
        });
        article.append(read);
      }
      notificationsList.append(article);
    });
  }

  async function loadNotifications() {
    if (!currentUser) return;
    try {
      renderNotifications(await api("/api/notifications"));
    } catch (error) {
      window.CandyStore.notify(error.message);
    }
  }

  async function submitAuth(event, endpoint, errorSelector) {
    event.preventDefault();
    const form = event.currentTarget;
    const error = form.querySelector(errorSelector);
    error.hidden = true;
    if (!form.reportValidity()) return;
    const button = form.querySelector('button[type="submit"]');
    button.disabled = true;
    const fields = Object.fromEntries(new FormData(form));
    try {
      const result = await api(endpoint, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(fields),
      });
      setUser(result.user);
      form.reset();
      authDialog.close();
      await loadNotifications();
      window.CandyStore.notify(endpoint.endsWith("register") ? "Аккаунт создан!" : "Вы вошли в аккаунт.");
    } catch (requestError) {
      error.textContent = requestError.message;
      error.hidden = false;
    } finally {
      button.disabled = false;
    }
  }

  loginForm.addEventListener("submit", (event) => submitAuth(event, "/api/auth/login", "[data-login-error]"));
  registerForm.addEventListener("submit", (event) => submitAuth(event, "/api/auth/register", "[data-register-error]"));
  authDialog.querySelectorAll("[data-auth-tab]").forEach((button) => {
    button.addEventListener("click", () => switchAuth(button.dataset.authTab));
  });
  accountButton.addEventListener("click", () => openDialog(authDialog));
  authDialog.querySelector("[data-open-notifications]").addEventListener("click", async () => {
    authDialog.close();
    openDialog(notificationsDialog);
    await loadNotifications();
  });
  authDialog.querySelector("[data-logout]").addEventListener("click", async () => {
    try {
      await api("/api/auth/logout", { method: "POST" });
      setUser(null);
      authDialog.close();
      window.CandyStore.notify("Вы вышли из аккаунта.");
    } catch (error) {
      window.CandyStore.notify(error.message);
    }
  });
  authDialog.querySelector("[data-auth-close]").addEventListener("click", () => authDialog.close());
  notificationsDialog.querySelector("[data-notifications-close]").addEventListener("click", () => notificationsDialog.close());
  [authDialog, notificationsDialog].forEach((dialog) => {
    dialog.addEventListener("close", () => document.body.classList.remove("dialog-open"));
    dialog.addEventListener("click", (event) => {
      if (event.target === dialog) dialog.close();
    });
  });
  notificationsDialog.querySelector("[data-read-all]").addEventListener("click", async () => {
    try {
      await api("/api/notifications/read-all", { method: "POST" });
      await loadNotifications();
    } catch (error) {
      window.CandyStore.notify(error.message);
    }
  });
  window.addEventListener("candynotificationsrefresh", loadNotifications);
  window.addEventListener("candyordercreated", loadNotifications);

  api("/api/auth/me").then((result) => {
    setUser(result.user);
    loadNotifications();
  }).catch(() => setUser(null));
})();
