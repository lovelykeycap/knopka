# Разработка

Нужны Go 1.26+, Node.js 24 и npm. Команды запускаются из корня проекта.

```sh
npm ci
npm run build
go run .
```

Для разработки интерфейса запустите `go run . -open=false -port 7890` и отдельно `npm run dev`. Порт 7890 должен быть свободен.

## Структура

- [Сервер](../internal/server) обслуживает комнаты, WebSocket и медиа.
- [Импорт SIQ](../internal/siq) преобразует пак в [модель](../internal/model).
- [Игровые правила](../internal/game) определяют действия по ролям. Формат сообщений описан в [contract.go](../internal/game/contract.go).
- [Клиент](../web/src) использует React и TypeScript. Сборка включает шрифты и [уведомления о лицензиях](../web/public/NOTICE.txt).
- [Правила игры и ограничения формата](game.md).

## Проверка

| Команда | Что проверяет |
| --- | --- |
| `make test` | Сборку клиента, Go-тесты с детектором гонок и `go vet` |
| `make check` | То же и браузерные сценарии в Chrome |
| `WEBKIT=1 npm run check:browser` | Игру в WebKit после `npx playwright-core install webkit` |
| `go run ./tests/fixture sample.siq` | Создаёт небольшой тестовый пак для ручной проверки |

Для проверки своего пака задайте `SIQ_TEST_FILE` и запустите `go test -count=1 -run TestPackWalkthrough -v ./internal/game` после сборки клиента. Браузерные сценарии `pack-audit.mjs`, `pack-live.mjs` и `interactive-audit.mjs` привязаны к структуре отдельного тестового пака из 120 вопросов. В репозитории этого файла нет.

## Сборка

`make build` создаёт исполняемый файл в `build/`. На Mac с установленными Command Line Tools команда `make macos` собирает `release/Кнопка.app`. Для сборки трёх архивов в `dist/` запустите `make release` на Mac с Python 3. В каждый архив входит только приложение для выбранной платформы.

При отправке тега вида `v1.0.0` в GitHub [сценарий релиза](../.github/workflows/release.yml) запускает тесты, собирает архивы и публикует их в GitHub Releases. Имена архивов совпадают со ссылками в [README](../README.md).
