# Простой API для создания ИИ-агентов на Google ADK Go

Документ описывает тонкую обёртку `agentkit` над библиотекой
[Google ADK Go](https://github.com/google/adk-go) (`google.golang.org/adk/v2`),
позволяющую создавать ИИ-агентов **минимальным количеством вызовов функций**:

- один вызов — создать агента (подключение к LLM + системный промпт из файлов
  + скиллы + MCP-серверы);
- один вызов — отправить запрос в сессию агента (включая прикладывание файлов)
  и получить результат.

Эталонная реализация API встроена в рантайм Гонец — `core/coreagent.go`
(объект `Агент`, методы `Запросить`/`ЗапроситьСобытия`/`ПеречитатьСкиллы`/`Закрыть`);
API на языке Гонец описан в `AI_AGENT_API_GONEC.md`.

## Принципы

1. **Два вызова на сценарий.** `agentkit.New(...)` — создание агента,
   `agent.Ask(...)` — запрос и ответ. Всё остальное (раннер, сессии, события,
   сборка промпта, подключение скиллов и MCP-серверов) скрыто внутри.
2. **Системный промпт из файлов.** Агент собирает инструкцию из четырёх файлов
   рабочей директории: `SOUL.md`, `USER.md`, `AGENTS.md`, `MEMORY.md`.
   Файлы перечитываются при каждом вызове — память и правила можно обновлять
   на лету.
3. **Сессии из коробки.** История диалога хранится в сессии ADK; повторные
   запросы с тем же `sessionID` продолжают контекст.
4. **Модель-агностичность.** Gemini, OpenAI-совместимые эндпоинты (в том числе
   self-hosted) и Anthropic подключаются одной структурой `ModelConfig`.
5. **Скиллы и MCP-серверы — декларативно.** Скиллы подключаются каталогом
   (`SkillsDir`), MCP-серверы — списком URL/команд (`MCPServers`); агент сам
   решает, когда их вызывать.

## Установка

```bash
go get google.golang.org/adk/v2
```

Требуется Go ≥ 1.27.

## Быстрый старт

```go
package main

import (
    "context"
    "log"

    "example.com/agentkit"
)

func main() {
    ctx := context.Background()

    // 1. Создание агента — один вызов.
    ag, err := agentkit.New(ctx, agentkit.Config{
        Name:      "assistant",
        Workspace: "./workspace", // USER.md, SOUL.md, AGENTS.md, MEMORY.md
        SkillsDir: "./workspace/skills",
        MCPServers: []agentkit.MCPServerConfig{
            {Name: "docs", Endpoint: "https://mcp.example.com/docs"},
        },
        Model: agentkit.ModelConfig{
            Provider: "openai", // "gemini" | "openai" | "anthropic"
            Model:    "qwen3-coder",
            BaseURL:  "http://192.168.169.12:5000/v1", // OpenAI-совместимый эндпоинт
            APIKey:   "sk-...",
        },
    })
    if err != nil {
        log.Fatal(err)
    }
    defer ag.Close()

    // 2. Запрос в сессию с приложенным файлом — один вызов.
    reply, err := ag.Ask(ctx, "session-1", "Кратко изложи приложенный отчёт",
        agentkit.Files("report.pdf"))
    if err != nil {
        log.Fatal(err)
    }
    println(reply)
}
```

## API

### Создание агента

```go
func New(ctx context.Context, cfg Config) (*Agent, error)
```

Создаёт агента за один вызов: подключает модель, собирает системный промпт из
файлов `Workspace`, подключает скиллы и MCP-серверы, создаёт раннер с
сессионным сервисом.

```go
type Config struct {
    Name        string            // имя агента (обязательно)
    Model       ModelConfig       // подключение к LLM
    Workspace   string            // каталог с USER.md, SOUL.md, AGENTS.md, MEMORY.md
    Instruction string            // дополнительная инструкция (добавляется к системному промпту)
    SkillsDir   string            // каталог скиллов (по умолчанию Workspace/skills, если существует)
    MCPServers  []MCPServerConfig // MCP-серверы (опционально)
    Tools       []tool.Tool       // дополнительные инструменты ADK (план, в текущей реализации не подключаются)
    AppName     string            // имя приложения для сессий (по умолчанию Name)
    Memory      bool              // долговременная память (план, в текущей реализации не подключается)
}

type ModelConfig struct {
    Provider string // "gemini" | "openai" | "anthropic"
    Model    string // имя модели, например "gemini-flash-latest", "gpt-4o-mini"
    APIKey   string // API-ключ (пусто — из переменных окружения провайдера)
    BaseURL  string // базовый URL для OpenAI-совместимых и прокси-эндпоинтов
    API      string // для openai: "responses" (по умолчанию) или "chat_completions"
}

type MCPServerConfig struct {
    Name     string            // имя сервера; используется как префикс имён инструментов
    Endpoint string            // URL MCP-сервера по Streamable HTTP (альтернатива Command)
    Command  string            // команда запуска MCP-сервера по stdio (альтернатива Endpoint)
    Args     []string          // аргументы команды
    Env      []string          // переменные окружения команды (формат KEY=VALUE)
    APIKey   string            // bearer-токен для HTTP-сервера (заголовок Authorization)
    Headers  map[string]string // дополнительные заголовки HTTP-запросов
}
```

### Системный промпт

```go
func SystemPrompt(dir string) (string, error)
```

Собирает системный промпт из файлов каталога `dir` в фиксированном порядке:

| Файл       | Раздел промпта     | Назначение                          |
|------------|--------------------|-------------------------------------|
| `SOUL.md`  | «Характер»         | личность, стиль, ценности агента    |
| `USER.md`  | «О пользователе»   | кто пользователь, его предпочтения  |
| `AGENTS.md`| «Правила работы»   | инструкции и ограничения            |
| `MEMORY.md`| «Память»           | факты, сохранённые между сессиями   |

Отсутствующие файлы пропускаются без ошибки. `New` использует этот же порядок
через `llmagent.Config.InstructionProvider`, поэтому промпт пересобирается при
каждом инвокации — изменения в `MEMORY.md` вступают в силу сразу.

#### Переменные в системном промпте

Файлы промпта могут содержать плейсхолдеры `{key}`, которые подставляются из
состояния сессии при каждой инвокации:

```markdown
<!-- USER.md -->
Пользователя зовут {ИмяПользователя}. Он предпочитает краткие ответы.
```

Правила подстановки (механизм ADK):

- `{key}` — значение из состояния сессии; ключ может иметь префикс
  `app:`, `user:` или `temp:` (уровни: приложение / пользователь / вызов);
- `{var?}` — необязательная переменная: если ключа нет, плейсхолдер
  остаётся пустым вместо ошибки;
- `{artifact.key}` — текстовое содержимое артефакта с именем `key`;
- `${key}` и `\{key}` — экранирование, плейсхолдер остаётся литералом.

Передачи переменных:

- опция `State(kv)` при вызове `Ask` — переменные только текущего вызова
  (`runner.WithStateDelta`);
- опция `State` с ключами `app:`/`user:` — переменные уровня приложения
  или пользователя, видимые во всех сессиях.

Внутри обёртка `InstructionProvider` вызывает
`instructionutil.InjectSessionState(ctx, шаблон)` — именно этот хелпер
подставляет плейсхолдеры из состояния (сам ADK при `InstructionProvider`
подстановку не делает).

Пример:

```go
reply, err := ag.Ask(ctx, "s1", "Приветствуй пользователя",
    agentkit.State(map[string]any{"ИмяПользователя": "Роман"}))
```

### Скиллы

Если `SkillsDir` задан (или существует `Workspace/skills`), каталог подключается
к агенту как toolset скиллов ADK (`tool/skilltoolset`). Агент видит список
скиллов (имя + описание из frontmatter) и подгружает инструкции по мере
необходимости.

Формат каталога скиллов — каждый скилл это подкаталог с файлом `SKILL.md`
(YAML-frontmatter + Markdown-инструкция), имя каталога совпадает с `name`:

```
skills/
├── report-writer/
│   ├── SKILL.md          # frontmatter: name, description, allowed-tools
│   ├── references/       # справочные материалы
│   ├── assets/           # шаблоны и ресурсы
│   └── scripts/          # скрипты
└── data-check/
    └── SKILL.md
```

Пример `SKILL.md`:

```markdown
---
name: report-writer
description: "Пишет аналитические отчёты по приложенным данным"
allowed-tools:
  - read_file
---

Инструкция: используй структуру «выводы → детали → приложения»...
```

Скиллы можно обновлять на лету: `WithCompletePreloadSource` возвращает
колбэк `reload`, который `New` сохраняет внутри агента (опционально можно
вызывать `ag.ReloadSkills()`).

### MCP-серверы

Каждый элемент `MCPServers` подключается к агенту как toolset MCP
(`tool/mcptoolset`): инструменты сервера становятся доступны модели.

- `Endpoint` — HTTP MCP-сервер (Streamable HTTP); при заданном `APIKey`
  запросам добавляется заголовок `Authorization: Bearer <token>`.
- `Command` (+ `Args`, `Env`) — локальный сервер по stdio: обёртка запускает
  процесс и общается с ним через stdin/stdout.
- `Name` — префикс имён инструментов сервера (`<name>_<tool>`), чтобы
  инструменты разных серверов не конфликтовали.

Примеры:

```go
MCPServers: []agentkit.MCPServerConfig{
    // удалённый сервер по HTTP
    {Name: "github", Endpoint: "https://api.githubcopilot.com/mcp/", APIKey: os.Getenv("GITHUB_PAT")},
    // локальный сервер по stdio
    {Name: "fs", Command: "npx", Args: []string{"-y", "@modelcontextprotocol/server-filesystem", "/data"}},
},
```

### Запрос в сессию

```go
func (a *Agent) Ask(ctx context.Context, sessionID, prompt string, opts ...Option) (string, error)
```

Отправляет запрос в сессию `sessionID` и возвращает итоговый текст ответа.
История сессии сохраняется автоматически: следующий вызов с тем же `sessionID`
продолжает диалог.

```go
func (a *Agent) AskEvents(ctx context.Context, sessionID, prompt string, opts ...Option) ([]*session.Event, error)
```

То же, но возвращает все события инвокации (вызовы инструментов, промежуточные
ответы) — для отладки и стриминга.

Опции:

```go
func Files(paths ...string) Option      // приложить файлы (байты → inline data)
func Text(s string) Option              // добавить текстовые части к запросу
func UserID(id string) Option           // идентификатор пользователя (по умолчанию "default")
func State(kv map[string]any) Option    // переменные состояния сессии
```

### Прочее

```go
func (a *Agent) Close() error           // освободить ресурсы (в текущей реализации — no-op)
func (a *Agent) ReloadSkills() error    // перечитать скиллы с диска
```

## Прикладывание файлов

`Files` читает файлы с диска и превращает их в части сообщения
`genai.Part.InlineData` (`genai.Blob{MIMEType, Data}`); MIME-тип определяется
по расширению. Текст запроса и файлы передаются одной частью `genai.Content`
с ролью `user`.

Замечания:

- Изображения и аудио поддерживаются большинством моделей напрямую.
- Для документов (PDF, DOCX) на OpenAI-совместимых эндпоинтах лучше
  извлекать текст и передавать его через `Text`, либо подключить инструмент
  чтения файлов в `Config.Tools`.

## Сессии

Сессия ADK идентифицируется парой `(userID, sessionID)` и хранит историю
событий и состояние. `New` создаёт раннер с `session.InMemoryService()`;
для персистентных сессий подставьте свой `session.Service` в
`runner.Config.SessionService`. Опция `State` пишет переменные в состояние
сессии, доступные агенту как `{key}` в шаблоне инструкции.

## Реализация на ADK Go v2

Обёртка не вводит новых абстракций рантайма — каждый элемент отображается на
примитив ADK:

| `agentkit`                          | ADK Go v2                                                        |
|-------------------------------------|------------------------------------------------------------------|
| `ModelConfig{Provider:"gemini"}`    | `model/gemini.NewModel(ctx, name, &genai.ClientConfig{APIKey})`  |
| `ModelConfig{Provider:"openai"}`    | `model/openaimodel.NewModel(ctx, name, &ClientConfig{APIKey, BaseURL})` |
| `ModelConfig{Provider:"anthropic"}` | `model/anthropicmodel.NewModel(ctx, name, ClientConfig{APIKey, BaseURL})` |
| Системный промпт                    | `llmagent.Config.InstructionProvider` (`func(agent.ReadonlyContext) (string, error)`) |
| Переменные `{key}` в промпте       | `instructionutil.InjectSessionState(ctx, шаблон)` + `runner.WithStateDelta` (опция `State`) |
| `SkillsDir`                         | `skill.NewFileSystemSource` + `skill.WithCompletePreloadSource` → `skilltoolset.New` |
| `MCPServers[].Endpoint`             | `mcptoolset.New(mcptoolset.Config{Endpoint})` (Streamable HTTP)  |
| `MCPServers[].Command`              | `mcptoolset.New(mcptoolset.Config{Transport: &mcp.CommandTransport{...}})` (stdio) |
| `New`                               | `llmagent.New(llmagent.Config{... Toolsets: ...})` + `runner.NewInMemory(appName, agent)` |
| `Ask` / `AskEvents`                 | `runner.Run(ctx, userID, sessionID, msg, agent.RunConfig{})` → `iter.Seq2[*session.Event, error]` |
| `Files`                             | `genai.Part{InlineData: &genai.Blob{MIMEType, Data}}`            |
| Сессии                              | `session.Service` (`session.InMemoryService()`)                  |
| `Memory: true`                      | `memory.InMemoryService()` в `runner.Config.MemoryService`       |
| Итоговый ответ                      | последний `*session.Event` с `IsFinalResponse() == true`, текстовые части `ev.Content.Parts` |

Скелет реализации:

```go
func New(ctx context.Context, cfg Config) (*Agent, error) {
    llm, err := newModel(ctx, cfg.Model) // gemini / openaimodel / anthropicmodel
    if err != nil {
        return nil, err
    }

    // Скиллы и MCP-серверы собираются в toolsets.
    var toolsets []tool.Toolset
    if dir := skillsDir(cfg); dir != "" {
        source := skill.NewFileSystemSource(os.DirFS(dir))
        source, reload, err := skill.WithCompletePreloadSource(ctx, source)
        if err != nil {
            return nil, err
        }
        ts, err := skilltoolset.New(ctx, skilltoolset.Config{Source: source})
        if err != nil {
            return nil, err
        }
        toolsets = append(toolsets, ts)
        // reload сохраняется в Agent для ReloadSkills()
    }
    for _, s := range cfg.MCPServers {
        ts, err := mcptoolset.New(mcptoolset.Config{
            Endpoint:       s.Endpoint, // или Transport: &mcp.CommandTransport{...} для stdio
            ToolNamePrefix: s.Name,
        })
        if err != nil {
            return nil, err
        }
        toolsets = append(toolsets, ts)
    }

    a, err := llmagent.New(llmagent.Config{
        Name:        cfg.Name,
        Model:       llm,
        Toolsets:    toolsets,
        InstructionProvider: func(ctx agent.ReadonlyContext) (string, error) {
            sp, err := SystemPrompt(cfg.Workspace) // файлы перечитываются каждый вызов
            if err != nil {
                return "", err
            }
            sp += "\n\n" + cfg.Instruction
            // подстановка {key} из состояния сессии
            return instructionutil.InjectSessionState(ctx, sp)
        },
    })
    if err != nil {
        return nil, err
    }
    r, err := runner.NewInMemory(cfg.AppName, a)
    if err != nil {
        return nil, err
    }
    return &Agent{runner: r}, nil
}

func (a *Agent) Ask(ctx context.Context, sessionID, prompt string, opts ...Option) (string, error) {
    content, err := buildContent(prompt, opts) // текст + Files → genai.Content{Role: "user"}
    if err != nil {
        return "", err
    }
    var sb strings.Builder
    for ev, err := range a.runner.Run(ctx, userID, sessionID, content, agent.RunConfig{}) {
        if err != nil {
            return "", err
        }
        if ev.IsFinalResponse() {
            for _, p := range ev.Content.Parts {
                if p.Text != "" {
                    sb.WriteString(p.Text)
                }
            }
        }
    }
    return sb.String(), nil
}
```

## Полный пример

```go
ctx := context.Background()

ag, err := agentkit.New(ctx, agentkit.Config{
    Name:      "research-agent",
    Workspace: "./workspace",
    MCPServers: []agentkit.MCPServerConfig{
        {Name: "search", Endpoint: "https://mcp.example.com/search", APIKey: "sk-mcp-..."},
    },
    Model: agentkit.ModelConfig{
        Provider: "gemini",
        Model:    "gemini-flash-latest",
        APIKey:   os.Getenv("GOOGLE_API_KEY"),
    },
})
if err != nil {
    log.Fatal(err)
}
defer ag.Close()

// Первый запрос: прикладываем изображение и текст.
reply, err := ag.Ask(ctx, "s1", "Что на изображении?",
    agentkit.Files("photo.png"),
    agentkit.Text("Ответь кратко."))

// Второй запрос в ту же сессию — контекст сохраняется.
reply, err = ag.Ask(ctx, "s1", "А теперь опиши его подробнее")
```

## Ограничения и заметки

- `Ask` возвращает только итоговый ответ; для стриминга используйте
  `AskEvents` (события приходят по мере генерации) или прямой `runner.Run`.
- `runner.Run` ограничен по числу вызовов модели (`agent.RunConfig.MaxLLMCalls`,
  по умолчанию 500) — защита от зацикливания инструментов.
- При `InstructionProvider` ADK не подставляет плейсхолдеры `{key}` сам —
  обёртка вызывает `util/instructionutil.InjectSessionState`; при прямой
  работе с ADK используйте этот же хелпер.
- Для продакшена замените `session.InMemoryService()` на персистентную
  реализацию (например, `memory/sqlitememory` для памяти).
- В текущей реализации (`core/coreagent.go`) `Close` — no-op заглушка;
  долговременная память (`Memory`) и дополнительные инструменты (`Tools`)
  не подключаются.
- MCP-серверы требуют зависимость `github.com/modelcontextprotocol/go-sdk`;
  HTTP-серверы подключаются по Streamable HTTP, локальные — по stdio
  (`mcp.CommandTransport`). Имена инструментов каждого сервера префиксуются
  полем `Name`, чтобы избежать конфликтов.
- Скиллы: каталог скилла должен содержать `SKILL.md`, чьё поле `name` во
  frontmatter совпадает с именем каталога; ресурсы — в подкаталогах
  `references/`, `assets/`, `scripts/`. Невалидные скиллы можно пропускать
  через `skill.FileSystemSourceConfig.OnListInvalidSkill`.