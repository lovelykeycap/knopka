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

`make build` создаёт сервер для разработки в `build/`. Он и `go run .` ищут FFmpeg в `PATH` при необходимости преобразовать аудио или видео.

`make macos` на Mac с Apple Silicon и Command Line Tools собирает `release/Кнопка.app`. При первой сборке [скрипт](../packaging/macos/ffmpeg.sh) скачивает исходники FFmpeg, x264 и dav1d, проверяет контрольные суммы и собирает автономный конвертер. Повторные сборки используют кеш в `build/ffmpeg/macos`.

`make release` на том же Mac с Python 3 создаёт три ZIP в `dist/`. В macOS конвертер находится внутри приложения, в Windows и Linux — в папке `libexec` рядом с программой. [Скрипт упаковки](../packaging/ffmpeg.py) извлекает проверенные версии для x64 из архивов imageio-ffmpeg. Для сборки нужен интернет, для работы конвертера он не требуется. Чтобы проверить автоматический переход на совместимую дорожку, запустите `KNOPKA_BINARY="$PWD/release/Кнопка.app/Contents/MacOS/knopka-server" CHECK_FFMPEG=1 npm run check:browser`.

При отправке аннотированного тега вида `v1.1.0` [сценарий релиза](../.github/workflows/release.yml) запускает тесты и публикует сборки в GitHub Releases. Описание релиза берётся из сообщения тега. Команда `python3 packaging/ffmpeg.py sources` после `make release` собирает отдельный архив с исходниками FFmpeg для трёх платформ, зависимостями сборки macOS и рецептом сборки Linux.
