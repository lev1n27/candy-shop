# Каталог Candy Shop на React

Исходный проект — https://github.com/lev1n27/candy-shop/tree/f47765b3b657d872b5b7dab5bbc285005b2d2ef1

## Запуск

Для просмотра каталога выполни npm ci и npm run dev в папке candy-shop. Команда соберёт каталог и откроет catalog.html. Для пересборки при изменениях JSX запусти npm run watch во втором терминале.
Для работы с серверным API используй go run . и адрес из терминала. Готовый assets/react/catalog.js уже включён в проект.

## Изменения

- В src/Catalog.jsx перенесены категории и параметр filter в URL, сортировка, карточки с переходом к товару и добавление товара через CandyStore.addSet. Общая корзина осталась в assets/js/store.js.
- Добавлены поиск по названию, описанию и составу, верхняя граница цены, избранное в localStorage и сравнение цены, веса и состава. Сравнение действует до перезагрузки страницы.
- В catalog.html добавлен корневой элемент React. Новый скрипт assets/react/catalog.js заменяет assets/js/catalog.js. Стили находятся в assets/css/style.css.
- Сборка описана в package.json, package-lock.json и vite.config.js. В .gitignore добавлен node_modules.
- Результаты Lighthouse в исходном README относятся к прежней версии.
