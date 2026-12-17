package core

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestAgentRealLLM прогоняет агента против реальной LLM.
// Параметры берутся из переменных окружения и в репозитории не сохраняются:
// LLM_BASE_URL, LLM_API_KEY, LLM_MODEL, LLM_API (необязательно, например chat_completions).
// Без установленных переменных тест пропускается.
func TestAgentRealLLM(t *testing.T) {
	baseURL := os.Getenv("LLM_BASE_URL")
	apiKey := os.Getenv("LLM_API_KEY")
	modelName := os.Getenv("LLM_MODEL")
	if baseURL == "" || apiKey == "" || modelName == "" {
		t.Skip("задайте LLM_BASE_URL, LLM_API_KEY и LLM_MODEL для прогона против реальной LLM")
	}
	api := os.Getenv("LLM_API")

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "SOUL.md"), []byte("Отвечай кратко."), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "USER.md"), []byte("Пользователя зовут {ИмяПользователя}."), 0o644); err != nil {
		t.Fatal(err)
	}

	a, err := newAgentFromConfig(context.Background(), VMStringMap{
		"Имя": VMString("real-test"),
		"РабочаяДиректория": VMString(dir),
		"Модель": VMStringMap{
			"Провайдер": VMString("openai"),
			"ИмяМодели": VMString(modelName),
			"БазовыйURL": VMString(baseURL),
			"Ключ":       VMString(apiKey),
			"API":        VMString(api),
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	// запрос с переменной состояния — подстановка {ИмяПользователя} должна пройти без ошибки
	stateOpt := VMStringMap{
		"Тип":      VMString("состояние"),
		"Значения": VMStringMap{"ИмяПользователя": VMString("Роман")},
	}
	rets := callAgentMethod(t, a, a.Запросить, VMString("real-s1"),
		VMString("Скажи одно слово: готов"), VMSlice{stateOpt})
	if len(rets) != 1 {
		t.Fatalf("ожидался один возврат, получено %d", len(rets))
	}
	s, ok := rets[0].(VMString)
	if !ok || strings.TrimSpace(string(s)) == "" {
		t.Fatalf("пустой ответ модели: %v", rets[0])
	}
	t.Logf("ответ модели: %s", s)

	// второй запрос в ту же сессию — история сохраняется
	rets = callAgentMethod(t, a, a.Запросить, VMString("real-s1"),
		VMString("Что ты сейчас сказал? Одно слово."), VMSlice{})
	s2, ok := rets[0].(VMString)
	if !ok || strings.TrimSpace(string(s2)) == "" {
		t.Fatalf("пустой ответ второго запроса: %v", rets[0])
	}
	t.Logf("ответ второго запроса: %s", s2)
}