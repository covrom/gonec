package core

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/covrom/gonec/names"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/agent/llmagent"
	"google.golang.org/adk/v2/model"
	"google.golang.org/adk/v2/model/anthropicmodel"
	"google.golang.org/adk/v2/model/gemini"
	"google.golang.org/adk/v2/model/openaimodel"
	"google.golang.org/adk/v2/runner"
	"google.golang.org/adk/v2/session"
	"google.golang.org/adk/v2/tool"
	"google.golang.org/adk/v2/tool/mcptoolset"
	"google.golang.org/adk/v2/tool/skilltoolset"
	"google.golang.org/adk/v2/tool/skilltoolset/skill"
	"google.golang.org/adk/v2/util/instructionutil"
	"google.golang.org/genai"
)

// agentPromptFiles — порядок файлов системного промпта в рабочей директории
var agentPromptFiles = []struct{ name, title string }{
	{"SOUL.md", "Характер"},
	{"USER.md", "О пользователе"},
	{"AGENTS.md", "Правила работы"},
	{"MEMORY.md", "Память"},
}

// agentSystemPrompt собирает системный промпт из файлов каталога;
// отсутствующие файлы пропускаются
func agentSystemPrompt(dir string) (string, error) {
	var b strings.Builder
	for _, f := range agentPromptFiles {
		data, err := os.ReadFile(filepath.Join(dir, f.name))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		fmt.Fprintf(&b, "## %s\n\n%s\n\n", f.title, strings.TrimSpace(string(data)))
	}
	return b.String(), nil
}

// vmMapGet ищет ключ в структуре языка без учёта регистра
func vmMapGet(m VMStringMap, key string) (VMValuer, bool) {
	k := names.FastToLower(key)
	for kk, vv := range m {
		if names.FastToLower(kk) == k {
			return vv, true
		}
	}
	return nil, false
}

func vmMapString(m VMStringMap, key string) (string, bool) {
	v, ok := vmMapGet(m, key)
	if !ok {
		return "", false
	}
	s, ok := v.(VMString)
	if !ok {
		return "", false
	}
	return string(s), true
}

func vmMapBool(m VMStringMap, key string) (bool, bool) {
	v, ok := vmMapGet(m, key)
	if !ok {
		return false, false
	}
	b, ok := v.(VMBool)
	if !ok {
		return false, false
	}
	return bool(b), true
}

// vmMapStringSlice извлекает массив строк из структуры
func vmMapStringSlice(m VMStringMap, key string) ([]string, bool) {
	v, ok := vmMapGet(m, key)
	if !ok {
		return nil, false
	}
	sl, ok := v.(VMSlice)
	if !ok {
		return nil, false
	}
	res := make([]string, len(sl))
	for i, e := range sl {
		s, ok := e.(VMString)
		if !ok {
			return nil, false
		}
		res[i] = string(s)
	}
	return res, true
}

//////////////////
// MCP-сервер — элемент конфигурации агента
type agentMCPServer struct {
	name     string
	endpoint string
	command  string
	args     []string
	env      []string
	apiKey   string
	headers  map[string]string
}

// agentAuthTransport добавляет bearer-токен и заголовки к HTTP-запросам MCP-сервера
type agentAuthTransport struct {
	token   string
	headers map[string]string
	base    http.RoundTripper
}

func (t *agentAuthTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	base := t.base
	if base == nil {
		base = http.DefaultTransport
	}
	if t.token != "" {
		req = req.Clone(req.Context())
		req.Header.Set("Authorization", "Bearer "+t.token)
	}
	for k, v := range t.headers {
		req = req.Clone(req.Context())
		req.Header.Set(k, v)
	}
	return base.RoundTrip(req)
}

// toolset создаёт toolset MCP-сервера
func (s agentMCPServer) toolset() (tool.Toolset, error) {
	cfg := mcptoolset.Config{ToolNamePrefix: s.name}
	if s.command != "" {
		cmd := exec.Command(s.command, s.args...)
		if len(s.env) > 0 {
			cmd.Env = append(os.Environ(), s.env...)
		}
		cfg.Transport = &mcp.CommandTransport{Command: cmd}
	} else {
		httpClient := http.DefaultClient
		if s.apiKey != "" || len(s.headers) > 0 {
			httpClient = &http.Client{Transport: &agentAuthTransport{
				token: s.apiKey, headers: s.headers, base: http.DefaultTransport,
			}}
		}
		cfg.Transport = &mcp.StreamableClientTransport{Endpoint: s.endpoint, HTTPClient: httpClient}
	}
	return mcptoolset.New(cfg)
}

//////////////////
// VMAgent — объект ИИ-агента на базе Google ADK Go
type VMAgent struct {
	VMMetaObj
	runner       *runner.Runner
	skillsReload func(context.Context) error
}

func (x *VMAgent) VMRegister() {
	x.VMRegisterMethod("Запросить", x.Запросить)
	x.VMRegisterMethod("ЗапроситьСобытия", x.ЗапроситьСобытия)
	x.VMRegisterMethod("ПеречитатьСкиллы", x.ПеречитатьСкиллы)
	x.VMRegisterMethod("Закрыть", x.Закрыть)
}

// agentOptions разбирает массив опций запроса
type agentOptions struct {
	userID string
	state  map[string]any
	texts  []string
	files  []string
}

func parseAgentOptions(args VMSlice) (*agentOptions, error) {
	o := &agentOptions{userID: "default"}
	if len(args) < 3 {
		return o, nil
	}
	sl, ok := args[2].(VMSlice)
	if !ok {
		return nil, errors.New("Опции должны быть массивом")
	}
	for _, opt := range sl {
		m, ok := opt.(VMStringMap)
		if !ok {
			return nil, errors.New("Опция должна быть структурой")
		}
		typ, _ := vmMapString(m, "Тип")
		switch names.FastToLower(typ) {
		case "файлы":
			paths, ok := vmMapStringSlice(m, "Пути")
			if !ok {
				return nil, errors.New("Опция Файлы должна содержать массив Пути")
			}
			o.files = append(o.files, paths...)
		case "текст":
			s, ok := vmMapString(m, "Текст")
			if !ok {
				return nil, errors.New("Опция Текст должна содержать поле Текст")
			}
			o.texts = append(o.texts, s)
		case "пользователь":
			s, ok := vmMapString(m, "Имя")
			if !ok {
				return nil, errors.New("Опция Пользователь должна содержать поле Имя")
			}
			o.userID = s
		case "состояние":
			v, ok := vmMapGet(m, "Значения")
			if !ok {
				return nil, errors.New("Опция Состояние должна содержать поле Значения")
			}
			sm, ok := v.(VMStringMap)
			if !ok {
				return nil, errors.New("Значения Состояния должны быть структурой")
			}
			if o.state == nil {
				o.state = make(map[string]any)
			}
			for k, val := range sm {
				o.state[k] = vmValuerToGo(val)
			}
		default:
			return nil, fmt.Errorf("Неизвестная опция: %s", typ)
		}
	}
	return o, nil
}

// vmValuerToGo преобразует значение языка в значение Go для состояния сессии
func vmValuerToGo(v VMValuer) any {
	switch rv := v.(type) {
	case VMString:
		return string(rv)
	case VMInt:
		return int64(rv)
	case VMBool:
		return bool(rv)
	case VMStringMap:
		m := make(map[string]any, len(rv))
		for k, val := range rv {
			m[k] = vmValuerToGo(val)
		}
		return m
	case VMSlice:
		s := make([]any, len(rv))
		for i, val := range rv {
			s[i] = vmValuerToGo(val)
		}
		return s
	}
	return v
}

// buildAgentContent собирает сообщение пользователя из запроса и опций
func buildAgentContent(prompt string, o *agentOptions) (*genai.Content, error) {
	c := &genai.Content{Role: "user"}
	if prompt != "" {
		c.Parts = append(c.Parts, &genai.Part{Text: prompt})
	}
	for _, s := range o.texts {
		c.Parts = append(c.Parts, &genai.Part{Text: s})
	}
	for _, path := range o.files {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		mimeTyp := mime.TypeByExtension(filepath.Ext(path))
		if mimeTyp == "" {
			mimeTyp = "application/octet-stream"
		}
		c.Parts = append(c.Parts, &genai.Part{
			InlineData: &genai.Blob{MIMEType: mimeTyp, Data: data},
		})
	}
	return c, nil
}

// eventText извлекает текст ответа из события инвокации
func eventText(ev *session.Event) string {
	if ev.Content == nil {
		return ""
	}
	var b strings.Builder
	for _, p := range ev.Content.Parts {
		if p.Text != "" && !p.Thought {
			b.WriteString(p.Text)
		}
	}
	return b.String()
}

// Запросить отправляет запрос в сессию и возвращает итоговый текст ответа
func (x *VMAgent) Запросить(args VMSlice, rets *VMSlice, envout *(*Env)) error {
	sessionID, err := vmArgString(args, 0)
	if err != nil {
		return err
	}
	prompt, err := vmArgString(args, 1)
	if err != nil {
		return err
	}
	o, err := parseAgentOptions(args)
	if err != nil {
		return err
	}
	content, err := buildAgentContent(prompt, o)
	if err != nil {
		return err
	}
	var b strings.Builder
	for ev, err := range x.runner.Run(context.Background(), o.userID, sessionID, content, agent.RunConfig{}, runner.WithStateDelta(o.state)) {
		if err != nil {
			return err
		}
		if ev.IsFinalResponse() {
			b.WriteString(eventText(ev))
		}
	}
	rets.Append(VMString(b.String()))
	return nil
}

// ЗапроситьСобытия возвращает все события инвокации запроса
func (x *VMAgent) ЗапроситьСобытия(args VMSlice, rets *VMSlice, envout *(*Env)) error {
	sessionID, err := vmArgString(args, 0)
	if err != nil {
		return err
	}
	prompt, err := vmArgString(args, 1)
	if err != nil {
		return err
	}
	o, err := parseAgentOptions(args)
	if err != nil {
		return err
	}
	content, err := buildAgentContent(prompt, o)
	if err != nil {
		return err
	}
	events := make(VMSlice, 0)
	for ev, err := range x.runner.Run(context.Background(), o.userID, sessionID, content, agent.RunConfig{}, runner.WithStateDelta(o.state)) {
		if err != nil {
			return err
		}
		events = append(events, VMStringMap{
			"Автор":       VMString(ev.Author),
			"Текст":       VMString(eventText(ev)),
			"Финальный":   VMBool(ev.IsFinalResponse()),
		})
	}
	rets.Append(events)
	return nil
}

// ПеречитатьСкиллы перечитывает скиллы с диска
func (x *VMAgent) ПеречитатьСкиллы(args VMSlice, rets *VMSlice, envout *(*Env)) error {
	if x.skillsReload == nil {
		return nil
	}
	return x.skillsReload(context.Background())
}

// Закрыть освобождает ресурсы агента
func (x *VMAgent) Закрыть(args VMSlice, rets *VMSlice, envout *(*Env)) error {
	return nil
}

//////////////////
// agentConfig — внутренняя конфигурация агента
type agentConfig struct {
	name        string
	workspace   string
	instruction string
	skillsDir   string
	mcpServers  []agentMCPServer
	appName     string
}

// newAgent создаёт агента с заданной моделью (модель передаётся извне для тестов)
func newAgent(ctx context.Context, llm model.LLM, cfg agentConfig) (*VMAgent, error) {
	var toolsets []tool.Toolset
	var reload func(context.Context) error
	if cfg.skillsDir != "" {
		source := skill.NewFileSystemSource(os.DirFS(cfg.skillsDir))
		source, rl, err := skill.WithCompletePreloadSource(ctx, source)
		if err != nil {
			return nil, err
		}
		ts, err := skilltoolset.New(ctx, skilltoolset.Config{Source: source})
		if err != nil {
			return nil, err
		}
		toolsets = append(toolsets, ts)
		reload = rl
	}
	for _, s := range cfg.mcpServers {
		ts, err := s.toolset()
		if err != nil {
			return nil, err
		}
		toolsets = append(toolsets, ts)
	}
	a, err := llmagent.New(llmagent.Config{
		Name:     cfg.name,
		Model:    llm,
		Toolsets: toolsets,
		InstructionProvider: func(ctx agent.ReadonlyContext) (string, error) {
			sp, err := agentSystemPrompt(cfg.workspace)
			if err != nil {
				return "", err
			}
			if cfg.instruction != "" {
				sp += "\n\n" + cfg.instruction
			}
			// подстановка {ключ} из состояния сессии
			return instructionutil.InjectSessionState(ctx, sp)
		},
	})
	if err != nil {
		return nil, err
	}
	r, err := runner.NewInMemory(cfg.appName, a)
	if err != nil {
		return nil, err
	}
	vmAgent := &VMAgent{runner: r, skillsReload: reload}
	// регистрация методов языка — как при создании через Новый (BinMAKE)
	vmAgent.VMInit(vmAgent)
	vmAgent.VMRegister()
	return vmAgent, nil
}

// newModelLLM создаёт модель по провайдеру
func newModelLLM(ctx context.Context, prov, name, apiKey, baseURL, api string) (model.LLM, error) {
	switch strings.ToLower(prov) {
	case "gemini":
		return gemini.NewModel(ctx, name, &genai.ClientConfig{APIKey: apiKey})
	case "openai":
		oc := &openaimodel.ClientConfig{APIKey: apiKey, BaseURL: baseURL}
		switch strings.ToLower(api) {
		case "", "responses":
			oc.API = openaimodel.APIResponses
		case "chat_completions", "chatcompletions":
			oc.API = openaimodel.APIChatCompletions
		default:
			return nil, fmt.Errorf("Неизвестный API модели: %s (доступно: responses, chat_completions)", api)
		}
		return openaimodel.NewModel(ctx, name, oc)
	case "anthropic":
		return anthropicmodel.NewModel(ctx, name, anthropicmodel.ClientConfig{APIKey: apiKey, BaseURL: baseURL})
	}
	return nil, fmt.Errorf("Неизвестный провайдер модели: %s", prov)
}

// newAgentFromConfig создаёт агента из конфигурации языка Гонец
func newAgentFromConfig(ctx context.Context, cfgMap VMStringMap) (*VMAgent, error) {
	name, ok := vmMapString(cfgMap, "Имя")
	if !ok || name == "" {
		return nil, errors.New("Конфигурация агента должна содержать Имя")
	}
	workspace, _ := vmMapString(cfgMap, "РабочаяДиректория")
	instruction, _ := vmMapString(cfgMap, "Инструкция")
	skillsDir, _ := vmMapString(cfgMap, "КаталогСкиллов")
	appName, _ := vmMapString(cfgMap, "ИмяПриложения")
	if appName == "" {
		appName = name
	}
	if skillsDir == "" {
		// по умолчанию — подкаталог skills рабочей директории, если существует
		candidate := filepath.Join(workspace, "skills")
		if fi, err := os.Stat(candidate); err == nil && fi.IsDir() {
			skillsDir = candidate
		}
	}

	var mcpServers []agentMCPServer
	if v, ok := vmMapGet(cfgMap, "MCPСерверы"); ok {
		if sl, ok := v.(VMSlice); ok {
			for i, e := range sl {
				sm, ok := e.(VMStringMap)
				if !ok {
					return nil, fmt.Errorf("MCPСерверы[%d] должен быть структурой", i+1)
				}
				s := agentMCPServer{}
				s.name, _ = vmMapString(sm, "Имя")
				s.endpoint, _ = vmMapString(sm, "Эндпоинт")
				s.command, _ = vmMapString(sm, "Команда")
				s.args, _ = vmMapStringSlice(sm, "Аргументы")
				s.env, _ = vmMapStringSlice(sm, "Окружение")
				s.apiKey, _ = vmMapString(sm, "Ключ")
				if v, ok := vmMapGet(sm, "Заголовки"); ok {
					if hm, ok := v.(VMStringMap); ok {
						s.headers = make(map[string]string, len(hm))
						for k, val := range hm {
							if vs, ok := val.(VMString); ok {
								s.headers[k] = string(vs)
							}
						}
					}
				}
				if s.endpoint == "" && s.command == "" {
					return nil, fmt.Errorf("MCPСерверы[%d] должен содержать Эндпоинт или Команду", i+1)
				}
				mcpServers = append(mcpServers, s)
			}
		}
	}

	// модель
	prov, modelName, apiKey, baseURL, api := "", "", "", "", ""
	if v, ok := vmMapGet(cfgMap, "Модель"); ok {
		sm, ok := v.(VMStringMap)
		if !ok {
			return nil, errors.New("Модель должна быть структурой")
		}
		prov, _ = vmMapString(sm, "Провайдер")
		modelName, _ = vmMapString(sm, "ИмяМодели")
		apiKey, _ = vmMapString(sm, "Ключ")
		baseURL, _ = vmMapString(sm, "БазовыйURL")
		api, _ = vmMapString(sm, "API")
	}
	if prov == "" || modelName == "" {
		return nil, errors.New("Конфигурация агента должна содержать Модель (Провайдер, ИмяМодели)")
	}
	llm, err := newModelLLM(ctx, prov, modelName, apiKey, baseURL, api)
	if err != nil {
		return nil, err
	}

	return newAgent(ctx, llm, agentConfig{
		name:        name,
		workspace:   workspace,
		instruction: instruction,
		skillsDir:   skillsDir,
		mcpServers:  mcpServers,
		appName:     appName,
	})
}

//////////////////
// importAgent регистрирует встроенные функции создания ИИ-агентов
func importAgent(env *Env) {
	// Агент(конфигурация) — создание агента
	env.DefineS("агент", VMFunc(func(args VMSlice, rets *VMSlice, envout *(*Env)) error {
		*envout = env
		if len(args) != 1 {
			return VMErrorNeedArgs(1)
		}
		cfgMap, ok := args[0].(VMStringMap)
		if !ok {
			return errors.New("Конфигурация агента должна быть структурой")
		}
		a, err := newAgentFromConfig(context.Background(), cfgMap)
		if err != nil {
			return err
		}
		rets.Append(a)
		return nil
	}))

	// СистемныйПромпт(каталог) — сборка системного промпта из файлов
	env.DefineS("системныйпромпт", VMFuncMustParams(1, func(args VMSlice, rets *VMSlice, envout *(*Env)) error {
		*envout = env
		dir, err := vmArgString(args, 0)
		if err != nil {
			return err
		}
		sp, err := agentSystemPrompt(dir)
		if err != nil {
			return err
		}
		rets.Append(VMString(sp))
		return nil
	}))

	// Файлы(пути...) — опция приложения файлов к запросу
	env.DefineS("файлы", VMFunc(func(args VMSlice, rets *VMSlice, envout *(*Env)) error {
		*envout = env
		paths := make(VMSlice, len(args))
		for i, a := range args {
			s, ok := a.(VMString)
			if !ok {
				return errors.New("Путь к файлу должен быть строкой")
			}
			paths[i] = s
		}
		rets.Append(VMStringMap{"Тип": VMString("файлы"), "Пути": paths})
		return nil
	}))

	// Текст(текст) — опция добавления текста к запросу
	env.DefineS("текст", VMFuncMustParams(1, func(args VMSlice, rets *VMSlice, envout *(*Env)) error {
		*envout = env
		s, err := vmArgString(args, 0)
		if err != nil {
			return err
		}
		rets.Append(VMStringMap{"Тип": VMString("текст"), "Текст": VMString(s)})
		return nil
	}))

	// Пользователь(имя) — опция идентификатора пользователя
	env.DefineS("пользователь", VMFuncMustParams(1, func(args VMSlice, rets *VMSlice, envout *(*Env)) error {
		*envout = env
		s, err := vmArgString(args, 0)
		if err != nil {
			return err
		}
		rets.Append(VMStringMap{"Тип": VMString("пользователь"), "Имя": VMString(s)})
		return nil
	}))

	// Состояние(структура) — опция переменных состояния сессии
	env.DefineS("состояние", VMFuncMustParams(1, func(args VMSlice, rets *VMSlice, envout *(*Env)) error {
		*envout = env
		sm, ok := args[0].(VMStringMap)
		if !ok {
			return errors.New("Состояние должно быть структурой")
		}
		rets.Append(VMStringMap{"Тип": VMString("состояние"), "Значения": sm})
		return nil
	}))
}