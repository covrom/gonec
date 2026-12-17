// Демо MCP-сервер для примеров агента Гонец: инструменты по stdio.
// Запуск: go run ./example/mcpserver
package main

import (
	"context"
	"fmt"
	"log"
	"math/rand"
	"os"
	"os/signal"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type addInput struct {
	A float64 `json:"a" jsonschema:"первое слагаемое"`
	B float64 `json:"b" jsonschema:"второе слагаемое"`
}

type addOutput struct {
	Sum float64 `json:"sum" jsonschema:"сумма чисел"`
}

func add(ctx context.Context, req *mcp.CallToolRequest, in addInput) (*mcp.CallToolResult, addOutput, error) {
	return nil, addOutput{Sum: in.A + in.B}, nil
}

type timeInput struct {
	Format string `json:"format" jsonschema:"формат времени в Go-нотации, например 2006-01-02 15:04:05"`
}

type timeOutput struct {
	Time string `json:"time" jsonschema:"текущее время в заданном формате"`
}

func currentTime(ctx context.Context, req *mcp.CallToolRequest, in timeInput) (*mcp.CallToolResult, timeOutput, error) {
	format := in.Format
	if format == "" {
		format = "2006-01-02 15:04:05"
	}
	return nil, timeOutput{Time: time.Now().Format(format)}, nil
}

type diceInput struct {
	Sides int `json:"sides" jsonschema:"число граней кубика, целое число больше нуля"`
}

type diceOutput struct {
	Value int `json:"value" jsonschema:"выпавшее число от 1 до числа граней"`
}

func rollDice(ctx context.Context, req *mcp.CallToolRequest, in diceInput) (*mcp.CallToolResult, diceOutput, error) {
	sides := in.Sides
	if sides < 1 {
		sides = 6
	}
	return nil, diceOutput{Value: rand.Intn(sides) + 1}, nil
}

// единицы измерения: базовые коэффициенты к СИ (метры, килограммы)
var unitFactors = map[string]float64{
	"км": 1000, "м": 1, "см": 0.01, "мили": 1609.344,
	"кг": 1, "фунты": 0.45359237,
}

type convertInput struct {
	Value float64 `json:"value" jsonschema:"число для пересчёта, например 42"`
	From  string  `json:"from" jsonschema:"исходная единица: км, мили, м, см (длина), кг, фунты (масса), C, F (температура)"`
	To    string  `json:"to" jsonschema:"целевая единица из той же категории, например мили для исходной км"`
}

type convertOutput struct {
	Result float64 `json:"result" jsonschema:"пересчитанное значение"`
}

func convert(ctx context.Context, req *mcp.CallToolRequest, in convertInput) (*mcp.CallToolResult, convertOutput, error) {
	from, to := strings.ToLower(in.From), strings.ToLower(in.To)
	switch {
	case from == "c" && to == "f":
		return nil, convertOutput{Result: in.Value*9/5 + 32}, nil
	case from == "f" && to == "c":
		return nil, convertOutput{Result: (in.Value - 32) * 5 / 9}, nil
	case from == "c" || from == "f" || to == "c" || to == "f":
		return nil, convertOutput{}, fmt.Errorf("температура пересчитывается только между C и F")
	}
	f1, ok1 := unitFactors[from]
	f2, ok2 := unitFactors[to]
	if !ok1 || !ok2 {
		return nil, convertOutput{}, fmt.Errorf("неизвестная единица: %s или %s", in.From, in.To)
	}
	return nil, convertOutput{Result: in.Value * f1 / f2}, nil
}

type wordCountInput struct {
	Text string `json:"text" jsonschema:"исходный текст для подсчёта"`
}

type wordCountOutput struct {
	Words     int `json:"words" jsonschema:"число слов"`
	Chars     int `json:"chars" jsonschema:"число символов"`
	Sentences int `json:"sentences" jsonschema:"число предложений"`
}

func wordCount(ctx context.Context, req *mcp.CallToolRequest, in wordCountInput) (*mcp.CallToolResult, wordCountOutput, error) {
	sentences := strings.Count(in.Text, ".") + strings.Count(in.Text, "!") + strings.Count(in.Text, "?")
	if len(strings.TrimSpace(in.Text)) > 0 && sentences == 0 {
		sentences = 1
	}
	return nil, wordCountOutput{
		Words:     len(strings.Fields(in.Text)),
		Chars:     len([]rune(in.Text)),
		Sentences: sentences,
	}, nil
}

// заметки — состояние внутри процесса сервера
var (
	notesMu sync.Mutex
	notes   []string
)

type saveNoteInput struct {
	Text string `json:"text" jsonschema:"текст заметки, одна строка"`
}

type saveNoteOutput struct {
	Count int `json:"count" jsonschema:"всего заметок в памяти после сохранения"`
}

func saveNote(ctx context.Context, req *mcp.CallToolRequest, in saveNoteInput) (*mcp.CallToolResult, saveNoteOutput, error) {
	notesMu.Lock()
	defer notesMu.Unlock()
	notes = append(notes, in.Text)
	return nil, saveNoteOutput{Count: len(notes)}, nil
}

type listNotesOutput struct {
	Notes []string `json:"notes" jsonschema:"список сохранённых заметок в порядке добавления"`
}

func listNotes(ctx context.Context, req *mcp.CallToolRequest, in struct{}) (*mcp.CallToolResult, listNotesOutput, error) {
	notesMu.Lock()
	defer notesMu.Unlock()
	return nil, listNotesOutput{Notes: slices.Clone(notes)}, nil
}

func main() {
	server := mcp.NewServer(&mcp.Implementation{Name: "demo_server", Version: "v1.0.0"}, nil)
	mcp.AddTool(server, &mcp.Tool{Name: "add", Description: "Складывает два числа. Используйте, когда нужно вычислить сумму."}, add)
	mcp.AddTool(server, &mcp.Tool{Name: "current_time", Description: "Возвращает текущее время. Используйте, когда нужно узнать текущее время или дату."}, currentTime)
	mcp.AddTool(server, &mcp.Tool{Name: "roll_dice", Description: "Бросает кубик с указанным числом граней. Используйте, когда нужна случайная величина."}, rollDice)
	mcp.AddTool(server, &mcp.Tool{Name: "convert_units", Description: "Пересчитывает значение из одной единицы измерения в другую: длина (км, мили, м, см), масса (кг, фунты), температура (C, F). Используйте, когда нужно перевести километры в мили, килограммы в фунты или градусы Цельсия в Фаренгейты. Разные категории пересчитать нельзя."}, convert)
	mcp.AddTool(server, &mcp.Tool{Name: "word_count", Description: "Подсчитывает слова, символы и предложения в тексте. Используйте, когда нужно узнать объём текста или статистику символов."}, wordCount)
	mcp.AddTool(server, &mcp.Tool{Name: "save_note", Description: "Сохраняет заметку в память сервера. Используйте, когда просят запомнить или сохранить заметку."}, saveNote)
	mcp.AddTool(server, &mcp.Tool{Name: "list_notes", Description: "Возвращает все сохранённые заметки в порядке добавления. Используйте, когда просят показать или перечислить сохранённые заметки."}, listNotes)

	if _, err := server.Connect(context.Background(), &mcp.StdioTransport{}, nil); err != nil {
		log.Fatal(err)
	}
	// Connect не блокирует: сервер работает, пока процесс не завершён сигналом
	// (агент убивает подпроцесс MCP-сервера сам)
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	<-sig
}