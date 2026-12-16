# PROGRESS.md — журнал прогресса проекта gonec

Правила ведения — в `AGENTS.md`, раздел «Работа с PROGRESS.md».

## Текущее состояние

- Go 1.27 (`go.mod`), все зависимости — последние версии.
- `go vet ./...` чистый, `go test ./...` зелёный (`TestRun` стабилен).
- Ветка `master`, последний коммит: `c107ef9`.

## Журнал

### 2026-12-16

- Обновление Go 1.19 → 1.27 и всех зависимостей (serf 0.11.0, go-rootcerts 1.1.0, go-immutable-radix 1.3.1, golang-lru 1.0.2, go-isatty 0.0.24, x/sys v0.51.0; armon/go-metrics заменён на hashicorp/go-metrics v0.7.0).
- Исправлены замечания go vet: unreachable code (names, lexer, binvm), копирование RWMutex при кодировании .gnx (binstmt), unkeyed literal pos.Position, printf в gonecsvc.
- Исправлена гонка при старте сервера: `VMServer.Open` привязывает HTTP-слушатель синхронно — `TestRun` больше не виснет.
- Актуализирован `AGENTS.md` (go 1.27, тесты без `-vet=off`, убраны исправленные проблемы).
- Коммит `9175290`, запушен в `origin/master`.
- Консольный интерфейс TUI: зависимость `rivo/tview v0.42.0`, `core/coretview.go` — 12 объектов языка (приложение, текст, ввод, кнопка, таблица, список, чекбокс, выпадающий, гибкий, сетка, страницы, форма) с колбэками-функциями языка; демо `example/tui.gnc`; тесты `core/coretview_test.go`, `tui_test.go`. Коммит `839355e`.
- README: раздел о TUI. Коммит `c107ef9`.
- Актуализирован `AGENTS.md` (TUI-типы, пакет `core/`, тесты).

## Планы

- `parser/Makefile`: привести в соответствие с именем грамматического файла.
- Убрать закоммиченные артефакты профилирования `cpu.pdf`, `mem.pdf`.