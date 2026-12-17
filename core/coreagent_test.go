package core

import (
	"context"
	"iter"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/covrom/gonec/names"
	"google.golang.org/adk/v2/model"
	"google.golang.org/genai"
)

// mockAgentLLM — тестовая модель, возвращающая фиксированный ответ
type mockAgentLLM struct {
	resp    string
	lastReq *model.LLMRequest
}

func (m *mockAgentLLM) Name() string { return "mock" }

func (m *mockAgentLLM) Capabilities() model.Capabilities { return model.Capabilities{} }

func (m *mockAgentLLM) GenerateContent(ctx context.Context, req *model.LLMRequest, stream bool) iter.Seq2[*model.LLMResponse, error] {
	return func(yield func(*model.LLMResponse, error) bool) {
		m.lastReq = req
		yield(&model.LLMResponse{
			Content:      &genai.Content{Role: "model", Parts: []*genai.Part{{Text: m.resp}}},
			TurnComplete: true,
		}, nil)
	}
}

// systemInstructionText извлекает текст системной инструкции из запроса модели
func systemInstructionText(req *model.LLMRequest) string {
	if req == nil || req.Config == nil || req.Config.SystemInstruction == nil {
		return ""
	}
	var b strings.Builder
	for _, p := range req.Config.SystemInstruction.Parts {
		b.WriteString(p.Text)
	}
	return b.String()
}

func callAgentMethod(t *testing.T, a *VMAgent, method VMFunc, args ...VMValuer) VMSlice {
	t.Helper()
	var rets VMSlice
	if err := method(args, &rets, nil); err != nil {
		t.Fatal(err)
	}
	return rets
}

// TestAgentSystemPrompt проверяет сборку системного промпта из файлов
func TestAgentSystemPrompt(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "SOUL.md"), []byte("Ты — помощник."), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "USER.md"), []byte("Пользователь — Роман."), 0o644); err != nil {
		t.Fatal(err)
	}
	// MEMORY.md отсутствует — должен быть пропущен

	sp, err := agentSystemPrompt(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(sp, "## Характер") || !strings.Contains(sp, "Ты — помощник.") {
		t.Errorf("в промпте нет раздела Характера: %q", sp)
	}
	if !strings.Contains(sp, "## О пользователе") || !strings.Contains(sp, "Пользователь — Роман.") {
		t.Errorf("в промпте нет раздела о пользователе: %q", sp)
	}
	if strings.Contains(sp, "Память") {
		t.Errorf("отсутствующий MEMORY.md не должен появляться в промпте: %q", sp)
	}
	// порядок: Характер раньше О пользователе
	if strings.Index(sp, "Характер") > strings.Index(sp, "О пользователе") {
		t.Errorf("нарушен порядок файлов в промпте: %q", sp)
	}
}

// TestAgentAsk проверяет полный цикл: запрос → модель → ответ
func TestAgentAsk(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "SOUL.md"), []byte("Отвечай кратко."), 0o644); err != nil {
		t.Fatal(err)
	}
	mock := &mockAgentLLM{resp: "Привет!"}
	a, err := newAgent(context.Background(), mock, agentConfig{
		name:      "test",
		workspace: dir,
		appName:   "test",
	})
	if err != nil {
		t.Fatal(err)
	}

	rets := callAgentMethod(t, a, a.Запросить, VMString("s1"), VMString("Привет"), VMSlice{})
	if len(rets) != 1 {
		t.Fatalf("ожидался один возврат, получено %d", len(rets))
	}
	s, ok := rets[0].(VMString)
	if !ok || string(s) != "Привет!" {
		t.Errorf("ожидался ответ %q, получен %v", "Привет!", rets[0])
	}
	// системный промпт должен попасть в запрос модели
	if !strings.Contains(systemInstructionText(mock.lastReq), "Отвечай кратко.") {
		t.Errorf("системный промпт не передан модели: %q", systemInstructionText(mock.lastReq))
	}
}

// TestAgentPromptVariables проверяет подстановку {ключ} из состояния сессии
func TestAgentPromptVariables(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "USER.md"), []byte("Пользователя зовут {ИмяПользователя}."), 0o644); err != nil {
		t.Fatal(err)
	}
	mock := &mockAgentLLM{resp: "ok"}
	a, err := newAgent(context.Background(), mock, agentConfig{
		name:      "test",
		workspace: dir,
		appName:   "test",
	})
	if err != nil {
		t.Fatal(err)
	}

	// опция Состояние({"ИмяПользователя": "Роман"})
	stateOpt := VMStringMap{
		"Тип":      VMString("состояние"),
		"Значения": VMStringMap{"ИмяПользователя": VMString("Роман")},
	}
	callAgentMethod(t, a, a.Запросить, VMString("s1"), VMString("Привет"), VMSlice{stateOpt})

	si := systemInstructionText(mock.lastReq)
	if !strings.Contains(si, "Роман") {
		t.Errorf("переменная не подставлена в системный промпт: %q", si)
	}
	if strings.Contains(si, "{ИмяПользователя}") {
		t.Errorf("плейсхолдер не заменён: %q", si)
	}
}

// TestAgentFiles проверяет прикладывание файлов к запросу
func TestAgentFiles(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "data.txt")
	if err := os.WriteFile(file, []byte("данные файла"), 0o644); err != nil {
		t.Fatal(err)
	}
	mock := &mockAgentLLM{resp: "ok"}
	a, err := newAgent(context.Background(), mock, agentConfig{
		name:      "test",
		workspace: dir,
		appName:   "test",
	})
	if err != nil {
		t.Fatal(err)
	}

	filesOpt := VMStringMap{"Тип": VMString("файлы"), "Пути": VMSlice{VMString(file)}}
	callAgentMethod(t, a, a.Запросить, VMString("s1"), VMString("Прочитай"), VMSlice{filesOpt})

	if mock.lastReq == nil {
		t.Fatal("модель не получила запрос")
	}
	var found bool
	for _, c := range mock.lastReq.Contents {
		for _, p := range c.Parts {
			if p.InlineData != nil && string(p.InlineData.Data) == "данные файла" {
				found = true
			}
		}
	}
	if !found {
		t.Error("файл не приложен к запросу модели")
	}
}

// TestAgentSession проверяет сохранение истории в сессии
func TestAgentSession(t *testing.T) {
	dir := t.TempDir()
	mock := &mockAgentLLM{resp: "ok"}
	a, err := newAgent(context.Background(), mock, agentConfig{
		name:      "test",
		workspace: dir,
		appName:   "test",
	})
	if err != nil {
		t.Fatal(err)
	}

	callAgentMethod(t, a, a.Запросить, VMString("s1"), VMString("Первый"), VMSlice{})
	callAgentMethod(t, a, a.Запросить, VMString("s1"), VMString("Второй"), VMSlice{})

	// во втором запросе модель должна видеть историю первого
	if mock.lastReq == nil {
		t.Fatal("модель не получила запрос")
	}
	var userMsgs int
	for _, c := range mock.lastReq.Contents {
		if c.Role == "user" {
			userMsgs++
		}
	}
	if userMsgs < 2 {
		t.Errorf("история сессии не сохранена: пользовательских сообщений %d", userMsgs)
	}
}

// TestAgentOptionFunctions проверяет функции-опции и СистемныйПромпт
func TestAgentOptionFunctions(t *testing.T) {
	env := NewEnv()
	Import(env)

	var rets VMSlice
	call := func(name string, args ...VMValuer) VMStringMap {
		t.Helper()
		f, err := env.Get(names.UniqueNames.Set(name))
		if err != nil {
			t.Fatal(err)
		}
		fn, ok := f.(VMFunc)
		if !ok {
			t.Fatalf("%s: ожидалась функция", name)
		}
		rets = rets[:0]
		var envout *Env
		if err := fn(args, &rets, &envout); err != nil {
			t.Fatal(err)
		}
		m, ok := rets[0].(VMStringMap)
		if !ok {
			t.Fatalf("%s: ожидалась структура", name)
		}
		return m
	}

	m := call("Файлы", VMString("a.txt"), VMString("b.txt"))
	if typ, _ := vmMapString(m, "Тип"); typ != "файлы" {
		t.Errorf("Файлы: неверный Тип %q", typ)
	}
	m = call("Текст", VMString("hello"))
	if s, _ := vmMapString(m, "Текст"); s != "hello" {
		t.Errorf("Текст: неверное значение %q", s)
	}
	m = call("Пользователь", VMString("u1"))
	if s, _ := vmMapString(m, "Имя"); s != "u1" {
		t.Errorf("Пользователь: неверное значение %q", s)
	}
	m = call("Состояние", VMStringMap{"К": VMString("В")})
	if typ, _ := vmMapString(m, "Тип"); typ != "состояние" {
		t.Errorf("Состояние: неверный Тип %q", typ)
	}

	// СистемныйПромпт
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "SOUL.md"), []byte("Душа."), 0o644); err != nil {
		t.Fatal(err)
	}
	rets = rets[:0]
	f, err := env.Get(names.UniqueNames.Set("СистемныйПромпт"))
	if err != nil {
		t.Fatal(err)
	}
	var envout *Env
	if err := f.(VMFunc)(VMSlice{VMString(dir)}, &rets, &envout); err != nil {
		t.Fatal(err)
	}
	if s, ok := rets[0].(VMString); !ok || !strings.Contains(string(s), "Душа.") {
		t.Errorf("СистемныйПромпт: неверный результат %v", rets[0])
	}
}

// TestAgentConstructor проверяет функцию Агент с конфигурацией языка
func TestAgentConstructor(t *testing.T) {
	env := NewEnv()
	Import(env)

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "SOUL.md"), []byte("Душа."), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := VMStringMap{
		"Имя": VMString("test-agent"),
		"РабочаяДиректория": VMString(dir),
		"Модель": VMStringMap{
			"Провайдер": VMString("openai"),
			"ИмяМодели": VMString("test-model"),
			"БазовыйURL": VMString("http://127.0.0.1:1/v1"),
			"Ключ":       VMString("test-key"),
		},
	}
	var rets VMSlice
	f, err := env.Get(names.UniqueNames.Set("Агент"))
	if err != nil {
		t.Fatal(err)
	}
	var envout *Env
	if err := f.(VMFunc)(VMSlice{cfg}, &rets, &envout); err != nil {
		t.Fatal(err)
	}
	a, ok := rets[0].(*VMAgent)
	if !ok {
		t.Fatalf("Агент: ожидался объект агента, получен %T", rets[0])
	}
	if a.runner == nil {
		t.Error("у агента нет раннера")
	}
	// методы должны быть зарегистрированы для языка (как при создании через Новый)
	for _, name := range []string{"Запросить", "ЗапроситьСобытия", "ПеречитатьСкиллы", "Закрыть"} {
		if _, ok := a.VMGetMethod(names.UniqueNames.Set(name)); !ok {
			t.Errorf("у агента не зарегистрирован метод %s", name)
		}
	}
}