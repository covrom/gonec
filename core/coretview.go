package core

import (
	"errors"
	"fmt"
	"os"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

// VMPrimitiveer реализуют объекты-обёртки над примитивами tview,
// чтобы их можно было передавать друг другу (корневой элемент, страницы, контейнеры)
type VMPrimitiveer interface {
	VMPrimitive() tview.Primitive
}

// vmCall вызывает функцию языка Гонец без аргументов как колбэк tview;
// ошибки печати в стандартный вывод ошибки
func vmCall(f VMFunc) {
	args := make(VMSlice, 0)
	rets := make(VMSlice, 0)
	var env *Env
	if err := f(args, &rets, &env); err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
}

func vmArgString(args VMSlice, i int) (string, error) {
	if i >= len(args) {
		return "", VMErrorNeedArgs(i + 1)
	}
	s, ok := args[i].(VMString)
	if !ok {
		return "", errors.New(fmt.Sprintf("Аргумент %d должен быть строкой", i+1))
	}
	return string(s), nil
}

func vmArgInt(args VMSlice, i int) (int, error) {
	if i >= len(args) {
		return 0, VMErrorNeedArgs(i + 1)
	}
	n, ok := args[i].(VMInt)
	if !ok {
		return 0, errors.New(fmt.Sprintf("Аргумент %d должен быть целым числом", i+1))
	}
	return int(n), nil
}

func vmArgBool(args VMSlice, i int) (bool, error) {
	if i >= len(args) {
		return false, VMErrorNeedArgs(i + 1)
	}
	b, ok := args[i].(VMBool)
	if !ok {
		return false, errors.New(fmt.Sprintf("Аргумент %d должен быть булевым", i+1))
	}
	return bool(b), nil
}

// vmArgBoolOpt возвращает булево значение или false, если аргумент не передан
func vmArgBoolOpt(args VMSlice, i int) (bool, error) {
	if i >= len(args) {
		return false, nil
	}
	return vmArgBool(args, i)
}

func vmArgFunc(args VMSlice, i int) (VMFunc, error) {
	if i >= len(args) {
		return nil, VMErrorNeedArgs(i + 1)
	}
	f, ok := args[i].(VMFunc)
	if !ok {
		return nil, errors.New(fmt.Sprintf("Аргумент %d должен быть функцией", i+1))
	}
	return f, nil
}

// vmArgFuncOpt возвращает функцию или nil, если аргумент не передан или равен Неопределено
func vmArgFuncOpt(args VMSlice, i int) (VMFunc, error) {
	if i >= len(args) || args[i] == nil || args[i] == VMNil {
		return nil, nil
	}
	return vmArgFunc(args, i)
}

func vmArgPrimitive(args VMSlice, i int) (tview.Primitive, error) {
	if i >= len(args) {
		return nil, VMErrorNeedArgs(i + 1)
	}
	p, ok := args[i].(VMPrimitiveer)
	if !ok {
		return nil, errors.New(fmt.Sprintf("Аргумент %d должен быть элементом интерфейса", i+1))
	}
	return p.VMPrimitive(), nil
}

func vmArgStringSlice(args VMSlice, i int) ([]string, error) {
	if i >= len(args) {
		return nil, VMErrorNeedArgs(i + 1)
	}
	sl, ok := args[i].(VMSlice)
	if !ok {
		return nil, errors.New(fmt.Sprintf("Аргумент %d должен быть массивом строк", i+1))
	}
	res := make([]string, len(sl))
	for j, v := range sl {
		s, ok := v.(VMString)
		if !ok {
			return nil, errors.New(fmt.Sprintf("Элемент %d массива должен быть строкой", j+1))
		}
		res[j] = string(s)
	}
	return res, nil
}

func vmColor(s string) tcell.Color {
	return tcell.GetColor(s)
}

//////////////////
// VMApplication - обёртка над tview.Application, корневой объект интерфейса
type VMApplication struct {
	VMMetaObj
	app *tview.Application
}


func (x *VMApplication) VMRegister() {
	x.app = tview.NewApplication()
	x.VMRegisterMethod("УстановитьКорневойЭлемент", x.УстановитьКорневойЭлемент)
	x.VMRegisterMethod("Показать", x.Показать)
	x.VMRegisterMethod("Остановить", x.Остановить)
	x.VMRegisterMethod("ОбновитьВОчереди", x.ОбновитьВОчереди)
}

func (x *VMApplication) УстановитьКорневойЭлемент(args VMSlice, rets *VMSlice, envout *(*Env)) error {
	p, err := vmArgPrimitive(args, 0)
	if err != nil {
		return err
	}
	x.app.SetRoot(p, true)
	return nil
}

// Показать запускает интерфейс и блокирует до Остановить
func (x *VMApplication) Показать(args VMSlice, rets *VMSlice, envout *(*Env)) error {
	return x.app.Run()
}

func (x *VMApplication) Остановить(args VMSlice, rets *VMSlice, envout *(*Env)) error {
	x.app.Stop()
	return nil
}

// ОбновитьВОчереди выполняет функцию языка в основном потоке интерфейса
func (x *VMApplication) ОбновитьВОчереди(args VMSlice, rets *VMSlice, envout *(*Env)) error {
	f, err := vmArgFunc(args, 0)
	if err != nil {
		return err
	}
	x.app.QueueUpdateDraw(func() { vmCall(f) })
	return nil
}

//////////////////
// VMTextView - обёртка над tview.TextView, многострочный текст
type VMTextView struct {
	VMMetaObj
	tv *tview.TextView
}

func (x *VMTextView) VMPrimitive() tview.Primitive { return x.tv }

func (x *VMTextView) VMRegister() {
	x.tv = tview.NewTextView()
	x.VMRegisterMethod("УстановитьТекст", x.УстановитьТекст)
	x.VMRegisterMethod("ДобавитьТекст", x.ДобавитьТекст)
	x.VMRegisterMethod("Текст", x.Текст)
	x.VMRegisterMethod("УстановитьЗаголовок", x.УстановитьЗаголовок)
	x.VMRegisterMethod("УстановитьГраницу", x.УстановитьГраницу)
	x.VMRegisterMethod("УстановитьЦвета", x.УстановитьЦвета)
	x.VMRegisterMethod("ВключитьДинамическиеЦвета", x.ВключитьДинамическиеЦвета)
	x.VMRegisterMethod("ПрокрутитьВниз", x.ПрокрутитьВниз)
	x.VMRegisterMethod("ПрокрутитьВверх", x.ПрокрутитьВверх)
	x.VMRegisterMethod("Очистить", x.Очистить)
}

func (x *VMTextView) УстановитьТекст(args VMSlice, rets *VMSlice, envout *(*Env)) error {
	s, err := vmArgString(args, 0)
	if err != nil {
		return err
	}
	x.tv.SetText(s)
	return nil
}

func (x *VMTextView) ДобавитьТекст(args VMSlice, rets *VMSlice, envout *(*Env)) error {
	s, err := vmArgString(args, 0)
	if err != nil {
		return err
	}
	fmt.Fprint(x.tv, s)
	return nil
}

func (x *VMTextView) Текст(args VMSlice, rets *VMSlice, envout *(*Env)) error {
	rets.Append(VMString(x.tv.GetText(false)))
	return nil
}

func (x *VMTextView) УстановитьЗаголовок(args VMSlice, rets *VMSlice, envout *(*Env)) error {
	s, err := vmArgString(args, 0)
	if err != nil {
		return err
	}
	x.tv.SetTitle(s)
	return nil
}

func (x *VMTextView) УстановитьГраницу(args VMSlice, rets *VMSlice, envout *(*Env)) error {
	b, err := vmArgBool(args, 0)
	if err != nil {
		return err
	}
	x.tv.SetBorder(b)
	return nil
}

func (x *VMTextView) УстановитьЦвета(args VMSlice, rets *VMSlice, envout *(*Env)) error {
	tc, err := vmArgString(args, 0)
	if err != nil {
		return err
	}
	bc, err := vmArgString(args, 1)
	if err != nil {
		return err
	}
	x.tv.SetTextColor(vmColor(tc))
	x.tv.SetBackgroundColor(vmColor(bc))
	return nil
}

func (x *VMTextView) ВключитьДинамическиеЦвета(args VMSlice, rets *VMSlice, envout *(*Env)) error {
	b, err := vmArgBool(args, 0)
	if err != nil {
		return err
	}
	x.tv.SetDynamicColors(b)
	return nil
}

func (x *VMTextView) ПрокрутитьВниз(args VMSlice, rets *VMSlice, envout *(*Env)) error {
	x.tv.ScrollToEnd()
	return nil
}

func (x *VMTextView) ПрокрутитьВверх(args VMSlice, rets *VMSlice, envout *(*Env)) error {
	x.tv.ScrollToBeginning()
	return nil
}

func (x *VMTextView) Очистить(args VMSlice, rets *VMSlice, envout *(*Env)) error {
	x.tv.Clear()
	return nil
}

//////////////////
// VMInputField - обёртка над tview.InputField, однострочный ввод
type VMInputField struct {
	VMMetaObj
	in *tview.InputField
}

func (x *VMInputField) VMPrimitive() tview.Primitive { return x.in }

func (x *VMInputField) VMRegister() {
	x.in = tview.NewInputField()
	x.VMRegisterMethod("УстановитьТекст", x.УстановитьТекст)
	x.VMRegisterMethod("Текст", x.Текст)
	x.VMRegisterMethod("УстановитьЗаголовок", x.УстановитьЗаголовок)
	x.VMRegisterMethod("УстановитьМетку", x.УстановитьМетку)
	x.VMRegisterMethod("УстановитьШиринуПоля", x.УстановитьШиринуПоля)
	x.VMRegisterMethod("УстановитьЗавершениеВвода", x.УстановитьЗавершениеВвода)
	x.VMRegisterMethod("УстановитьИзменение", x.УстановитьИзменение)
}

func (x *VMInputField) УстановитьТекст(args VMSlice, rets *VMSlice, envout *(*Env)) error {
	s, err := vmArgString(args, 0)
	if err != nil {
		return err
	}
	x.in.SetText(s)
	return nil
}

func (x *VMInputField) Текст(args VMSlice, rets *VMSlice, envout *(*Env)) error {
	rets.Append(VMString(x.in.GetText()))
	return nil
}

func (x *VMInputField) УстановитьЗаголовок(args VMSlice, rets *VMSlice, envout *(*Env)) error {
	s, err := vmArgString(args, 0)
	if err != nil {
		return err
	}
	x.in.SetTitle(s)
	return nil
}

func (x *VMInputField) УстановитьМетку(args VMSlice, rets *VMSlice, envout *(*Env)) error {
	s, err := vmArgString(args, 0)
	if err != nil {
		return err
	}
	x.in.SetLabel(s)
	return nil
}

func (x *VMInputField) УстановитьШиринуПоля(args VMSlice, rets *VMSlice, envout *(*Env)) error {
	n, err := vmArgInt(args, 0)
	if err != nil {
		return err
	}
	x.in.SetFieldWidth(n)
	return nil
}

// УстановитьЗавершениеВвода задаёт реакцию на завершение ввода (Enter);
// функция вызывается с кодом клавиши
func (x *VMInputField) УстановитьЗавершениеВвода(args VMSlice, rets *VMSlice, envout *(*Env)) error {
	f, err := vmArgFunc(args, 0)
	if err != nil {
		return err
	}
	x.in.SetDoneFunc(func(key tcell.Key) {
		args := make(VMSlice, 1)
		args[0] = VMInt(key)
		rets := make(VMSlice, 0)
		var env *Env
		if e := f(args, &rets, &env); e != nil {
			fmt.Fprintln(os.Stderr, e)
		}
	})
	return nil
}

func (x *VMInputField) УстановитьИзменение(args VMSlice, rets *VMSlice, envout *(*Env)) error {
	f, err := vmArgFunc(args, 0)
	if err != nil {
		return err
	}
	x.in.SetChangedFunc(func(text string) {
		args := make(VMSlice, 1)
		args[0] = VMString(text)
		rets := make(VMSlice, 0)
		var env *Env
		if e := f(args, &rets, &env); e != nil {
			fmt.Fprintln(os.Stderr, e)
		}
	})
	return nil
}

//////////////////
// VMButton - обёртка над tview.Button
type VMButton struct {
	VMMetaObj
	btn *tview.Button
}

func (x *VMButton) VMPrimitive() tview.Primitive { return x.btn }

func (x *VMButton) VMRegister() {
	x.btn = tview.NewButton("")
	x.VMRegisterMethod("УстановитьНазвание", x.УстановитьНазвание)
	x.VMRegisterMethod("УстановитьРеакцию", x.УстановитьРеакцию)
	x.VMRegisterMethod("УстановитьЦвета", x.УстановитьЦвета)
	x.VMRegisterMethod("Отключить", x.Отключить)
}

func (x *VMButton) УстановитьНазвание(args VMSlice, rets *VMSlice, envout *(*Env)) error {
	s, err := vmArgString(args, 0)
	if err != nil {
		return err
	}
	x.btn.SetLabel(s)
	return nil
}

func (x *VMButton) УстановитьРеакцию(args VMSlice, rets *VMSlice, envout *(*Env)) error {
	f, err := vmArgFunc(args, 0)
	if err != nil {
		return err
	}
	x.btn.SetSelectedFunc(func() { vmCall(f) })
	return nil
}

func (x *VMButton) УстановитьЦвета(args VMSlice, rets *VMSlice, envout *(*Env)) error {
	tc, err := vmArgString(args, 0)
	if err != nil {
		return err
	}
	bc, err := vmArgString(args, 1)
	if err != nil {
		return err
	}
	x.btn.SetLabelColor(vmColor(tc))
	x.btn.SetBackgroundColor(vmColor(bc))
	return nil
}

func (x *VMButton) Отключить(args VMSlice, rets *VMSlice, envout *(*Env)) error {
	b, err := vmArgBool(args, 0)
	if err != nil {
		return err
	}
	x.btn.SetDisabled(b)
	return nil
}

//////////////////
// VMTableWidget - обёртка над tview.Table
type VMTableWidget struct {
	VMMetaObj
	tbl  *tview.Table
	rows int
}

func (x *VMTableWidget) VMPrimitive() tview.Primitive { return x.tbl }

func (x *VMTableWidget) VMRegister() {
	x.tbl = tview.NewTable()
	x.VMRegisterMethod("УстановитьКолонки", x.УстановитьКолонки)
	x.VMRegisterMethod("ДобавитьСтроку", x.ДобавитьСтроку)
	x.VMRegisterMethod("УстановитьРеакциюНаВыбор", x.УстановитьРеакциюНаВыбор)
	x.VMRegisterMethod("Выбрать", x.Выбрать)
	x.VMRegisterMethod("УстановитьВыбираемой", x.УстановитьВыбираемой)
	x.VMRegisterMethod("УстановитьЗаголовок", x.УстановитьЗаголовок)
	x.VMRegisterMethod("УстановитьГраницу", x.УстановитьГраницу)
}

// УстановитьКолонки записывает заголовки в первую строку таблицы
func (x *VMTableWidget) УстановитьКолонки(args VMSlice, rets *VMSlice, envout *(*Env)) error {
	cols, err := vmArgStringSlice(args, 0)
	if err != nil {
		return err
	}
	for j, c := range cols {
		x.tbl.SetCellSimple(0, j, c)
	}
	x.rows = 1
	return nil
}

func (x *VMTableWidget) ДобавитьСтроку(args VMSlice, rets *VMSlice, envout *(*Env)) error {
	cells, err := vmArgStringSlice(args, 0)
	if err != nil {
		return err
	}
	for j, c := range cells {
		x.tbl.SetCellSimple(x.rows, j, c)
	}
	x.rows++
	return nil
}

func (x *VMTableWidget) УстановитьРеакциюНаВыбор(args VMSlice, rets *VMSlice, envout *(*Env)) error {
	f, err := vmArgFunc(args, 0)
	if err != nil {
		return err
	}
	x.tbl.SetSelectedFunc(func(row, column int) {
		args := make(VMSlice, 2)
		args[0] = VMInt(row)
		args[1] = VMInt(column)
		rets := make(VMSlice, 0)
		var env *Env
		if e := f(args, &rets, &env); e != nil {
			fmt.Fprintln(os.Stderr, e)
		}
	})
	return nil
}

func (x *VMTableWidget) Выбрать(args VMSlice, rets *VMSlice, envout *(*Env)) error {
	row, err := vmArgInt(args, 0)
	if err != nil {
		return err
	}
	col, err := vmArgInt(args, 1)
	if err != nil {
		return err
	}
	x.tbl.Select(row, col)
	return nil
}

func (x *VMTableWidget) УстановитьВыбираемой(args VMSlice, rets *VMSlice, envout *(*Env)) error {
	rows, err := vmArgBool(args, 0)
	if err != nil {
		return err
	}
	cols, err := vmArgBool(args, 1)
	if err != nil {
		return err
	}
	x.tbl.SetSelectable(rows, cols)
	return nil
}

func (x *VMTableWidget) УстановитьЗаголовок(args VMSlice, rets *VMSlice, envout *(*Env)) error {
	s, err := vmArgString(args, 0)
	if err != nil {
		return err
	}
	x.tbl.SetTitle(s)
	return nil
}

func (x *VMTableWidget) УстановитьГраницу(args VMSlice, rets *VMSlice, envout *(*Env)) error {
	b, err := vmArgBool(args, 0)
	if err != nil {
		return err
	}
	x.tbl.SetBorders(b)
	return nil
}

//////////////////
// VMList - обёртка над tview.List
type VMList struct {
	VMMetaObj
	list *tview.List
}

func (x *VMList) VMPrimitive() tview.Primitive { return x.list }

func (x *VMList) VMRegister() {
	x.list = tview.NewList()
	x.VMRegisterMethod("ДобавитьЭлемент", x.ДобавитьЭлемент)
	x.VMRegisterMethod("УстановитьРеакциюИзмнения", x.УстановитьРеакциюИзмнения)
	x.VMRegisterMethod("УстановитьЗаголовок", x.УстановитьЗаголовок)
	x.VMRegisterMethod("УстановитьГраницу", x.УстановитьГраницу)
	x.VMRegisterMethod("Очистить", x.Очистить)
}

func (x *VMList) ДобавитьЭлемент(args VMSlice, rets *VMSlice, envout *(*Env)) error {
	main, err := vmArgString(args, 0)
	if err != nil {
		return err
	}
	secondary, err := vmArgString(args, 1)
	if err != nil {
		return err
	}
	f, err := vmArgFuncOpt(args, 2)
	if err != nil {
		return err
	}
	var selected func()
	if f != nil {
		selected = func() { vmCall(f) }
	}
	x.list.AddItem(main, secondary, 0, selected)
	return nil
}

func (x *VMList) УстановитьРеакциюИзмнения(args VMSlice, rets *VMSlice, envout *(*Env)) error {
	f, err := vmArgFunc(args, 0)
	if err != nil {
		return err
	}
	x.list.SetChangedFunc(func(index int, mainText string, secondaryText string, shortcut rune) {
		args := make(VMSlice, 3)
		args[0] = VMInt(index)
		args[1] = VMString(mainText)
		args[2] = VMString(secondaryText)
		rets := make(VMSlice, 0)
		var env *Env
		if e := f(args, &rets, &env); e != nil {
			fmt.Fprintln(os.Stderr, e)
		}
	})
	return nil
}

func (x *VMList) УстановитьЗаголовок(args VMSlice, rets *VMSlice, envout *(*Env)) error {
	s, err := vmArgString(args, 0)
	if err != nil {
		return err
	}
	x.list.SetTitle(s)
	return nil
}

func (x *VMList) УстановитьГраницу(args VMSlice, rets *VMSlice, envout *(*Env)) error {
	b, err := vmArgBool(args, 0)
	if err != nil {
		return err
	}
	x.list.SetBorder(b)
	return nil
}

func (x *VMList) Очистить(args VMSlice, rets *VMSlice, envout *(*Env)) error {
	x.list.Clear()
	return nil
}

//////////////////
// VMCheckbox - обёртка над tview.Checkbox
type VMCheckbox struct {
	VMMetaObj
	chk *tview.Checkbox
}

func (x *VMCheckbox) VMPrimitive() tview.Primitive { return x.chk }

func (x *VMCheckbox) VMRegister() {
	x.chk = tview.NewCheckbox()
	x.VMRegisterMethod("УстановитьНадпись", x.УстановитьНадпись)
	x.VMRegisterMethod("УстановитьОтмеченным", x.УстановитьОтмеченным)
	x.VMRegisterMethod("Отмечен", x.Отмечен)
	x.VMRegisterMethod("УстановитьРеакцию", x.УстановитьРеакцию)
}

func (x *VMCheckbox) УстановитьНадпись(args VMSlice, rets *VMSlice, envout *(*Env)) error {
	s, err := vmArgString(args, 0)
	if err != nil {
		return err
	}
	x.chk.SetLabel(s)
	return nil
}

func (x *VMCheckbox) УстановитьОтмеченным(args VMSlice, rets *VMSlice, envout *(*Env)) error {
	b, err := vmArgBool(args, 0)
	if err != nil {
		return err
	}
	x.chk.SetChecked(b)
	return nil
}

func (x *VMCheckbox) Отмечен(args VMSlice, rets *VMSlice, envout *(*Env)) error {
	rets.Append(VMBool(x.chk.IsChecked()))
	return nil
}

func (x *VMCheckbox) УстановитьРеакцию(args VMSlice, rets *VMSlice, envout *(*Env)) error {
	f, err := vmArgFunc(args, 0)
	if err != nil {
		return err
	}
	x.chk.SetChangedFunc(func(checked bool) {
		args := make(VMSlice, 1)
		args[0] = VMBool(checked)
		rets := make(VMSlice, 0)
		var env *Env
		if e := f(args, &rets, &env); e != nil {
			fmt.Fprintln(os.Stderr, e)
		}
	})
	return nil
}

//////////////////
// VMChoice - обёртка над tview.DropDown, выпадающий список
type VMChoice struct {
	VMMetaObj
	ch *tview.DropDown
}

func (x *VMChoice) VMPrimitive() tview.Primitive { return x.ch }

func (x *VMChoice) VMRegister() {
	x.ch = tview.NewDropDown()
	x.VMRegisterMethod("ДобавитьВариант", x.ДобавитьВариант)
	x.VMRegisterMethod("УстановитьВарианты", x.УстановитьВарианты)
	x.VMRegisterMethod("ВыбранныйВариант", x.ВыбранныйВариант)
	x.VMRegisterMethod("УстановитьНадпись", x.УстановитьНадпись)
}

func (x *VMChoice) ДобавитьВариант(args VMSlice, rets *VMSlice, envout *(*Env)) error {
	s, err := vmArgString(args, 0)
	if err != nil {
		return err
	}
	f, err := vmArgFuncOpt(args, 1)
	if err != nil {
		return err
	}
	var selected func()
	if f != nil {
		selected = func() { vmCall(f) }
	}
	x.ch.AddOption(s, selected)
	return nil
}

func (x *VMChoice) УстановитьВарианты(args VMSlice, rets *VMSlice, envout *(*Env)) error {
	texts, err := vmArgStringSlice(args, 0)
	if err != nil {
		return err
	}
	f, err := vmArgFuncOpt(args, 1)
	if err != nil {
		return err
	}
	var selected func(text string, index int)
	if f != nil {
		selected = func(text string, index int) {
			args := make(VMSlice, 2)
			args[0] = VMString(text)
			args[1] = VMInt(index)
			rets := make(VMSlice, 0)
			var env *Env
			if e := f(args, &rets, &env); e != nil {
				fmt.Fprintln(os.Stderr, e)
			}
		}
	}
	x.ch.SetOptions(texts, selected)
	return nil
}

func (x *VMChoice) ВыбранныйВариант(args VMSlice, rets *VMSlice, envout *(*Env)) error {
	index, text := x.ch.GetCurrentOption()
	rets.Append(VMInt(index), VMString(text))
	return nil
}

func (x *VMChoice) УстановитьНадпись(args VMSlice, rets *VMSlice, envout *(*Env)) error {
	s, err := vmArgString(args, 0)
	if err != nil {
		return err
	}
	x.ch.SetLabel(s)
	return nil
}

//////////////////
// VMFlex - обёртка над tview.Flex, гибкий контейнер
type VMFlex struct {
	VMMetaObj
	fx *tview.Flex
}

func (x *VMFlex) VMPrimitive() tview.Primitive { return x.fx }

func (x *VMFlex) VMRegister() {
	x.fx = tview.NewFlex()
	x.VMRegisterMethod("ДобавитьЭлемент", x.ДобавитьЭлемент)
	x.VMRegisterMethod("ДобавитьФиксированныйЭлемент", x.ДобавитьФиксированныйЭлемент)
	x.VMRegisterMethod("УстановитьГоризонтально", x.УстановитьГоризонтально)
	x.VMRegisterMethod("УстановитьЗаголовок", x.УстановитьЗаголовок)
	x.VMRegisterMethod("Очистить", x.Очистить)
}

func (x *VMFlex) ДобавитьЭлемент(args VMSlice, rets *VMSlice, envout *(*Env)) error {
	p, err := vmArgPrimitive(args, 0)
	if err != nil {
		return err
	}
	prop, err := vmArgInt(args, 1)
	if err != nil {
		return err
	}
	focus, err := vmArgBoolOpt(args, 2)
	if err != nil {
		return err
	}
	x.fx.AddItem(p, 0, prop, focus)
	return nil
}

func (x *VMFlex) ДобавитьФиксированныйЭлемент(args VMSlice, rets *VMSlice, envout *(*Env)) error {
	p, err := vmArgPrimitive(args, 0)
	if err != nil {
		return err
	}
	size, err := vmArgInt(args, 1)
	if err != nil {
		return err
	}
	focus, err := vmArgBoolOpt(args, 2)
	if err != nil {
		return err
	}
	x.fx.AddItem(p, size, 0, focus)
	return nil
}

func (x *VMFlex) УстановитьГоризонтально(args VMSlice, rets *VMSlice, envout *(*Env)) error {
	b, err := vmArgBool(args, 0)
	if err != nil {
		return err
	}
	if b {
		x.fx.SetDirection(tview.FlexColumn)
	} else {
		x.fx.SetDirection(tview.FlexRow)
	}
	return nil
}

func (x *VMFlex) УстановитьЗаголовок(args VMSlice, rets *VMSlice, envout *(*Env)) error {
	s, err := vmArgString(args, 0)
	if err != nil {
		return err
	}
	x.fx.SetTitle(s)
	return nil
}

func (x *VMFlex) Очистить(args VMSlice, rets *VMSlice, envout *(*Env)) error {
	x.fx.Clear()
	return nil
}

//////////////////
// VMGrid - обёртка над tview.Grid, табличный контейнер
type VMGrid struct {
	VMMetaObj
	g *tview.Grid
}

func (x *VMGrid) VMPrimitive() tview.Primitive { return x.g }

func (x *VMGrid) VMRegister() {
	x.g = tview.NewGrid()
	x.VMRegisterMethod("УстановитьКоличествоКолонок", x.УстановитьКоличествоКолонок)
	x.VMRegisterMethod("УстановитьКоличествоСтрок", x.УстановитьКоличествоСтрок)
	x.VMRegisterMethod("ДобавитьЭлемент", x.ДобавитьЭлемент)
	x.VMRegisterMethod("УстановитьГраницу", x.УстановитьГраницу)
	x.VMRegisterMethod("УстановитьЗаголовок", x.УстановитьЗаголовок)
}

func (x *VMGrid) УстановитьКоличествоКолонок(args VMSlice, rets *VMSlice, envout *(*Env)) error {
	n, err := vmArgInt(args, 0)
	if err != nil {
		return err
	}
	x.g.SetColumns(n)
	return nil
}

func (x *VMGrid) УстановитьКоличествоСтрок(args VMSlice, rets *VMSlice, envout *(*Env)) error {
	n, err := vmArgInt(args, 0)
	if err != nil {
		return err
	}
	x.g.SetRows(n)
	return nil
}

func (x *VMGrid) ДобавитьЭлемент(args VMSlice, rets *VMSlice, envout *(*Env)) error {
	p, err := vmArgPrimitive(args, 0)
	if err != nil {
		return err
	}
	row, err := vmArgInt(args, 1)
	if err != nil {
		return err
	}
	col, err := vmArgInt(args, 2)
	if err != nil {
		return err
	}
	rowSpan, err := vmArgInt(args, 3)
	if err != nil {
		return err
	}
	colSpan, err := vmArgInt(args, 4)
	if err != nil {
		return err
	}
	focus, err := vmArgBoolOpt(args, 5)
	if err != nil {
		return err
	}
	x.g.AddItem(p, row, col, rowSpan, colSpan, 0, 0, focus)
	return nil
}

func (x *VMGrid) УстановитьГраницу(args VMSlice, rets *VMSlice, envout *(*Env)) error {
	b, err := vmArgBool(args, 0)
	if err != nil {
		return err
	}
	x.g.SetBorders(b)
	return nil
}

func (x *VMGrid) УстановитьЗаголовок(args VMSlice, rets *VMSlice, envout *(*Env)) error {
	s, err := vmArgString(args, 0)
	if err != nil {
		return err
	}
	x.g.SetTitle(s)
	return nil
}

//////////////////
// VMPages - обёртка над tview.Pages, переключение страниц
type VMPages struct {
	VMMetaObj
	pg *tview.Pages
}

func (x *VMPages) VMPrimitive() tview.Primitive { return x.pg }

func (x *VMPages) VMRegister() {
	x.pg = tview.NewPages()
	x.VMRegisterMethod("ДобавитьСтраницу", x.ДобавитьСтраницу)
	x.VMRegisterMethod("ПоказатьСтраницу", x.ПоказатьСтраницу)
	x.VMRegisterMethod("УдалитьСтраницу", x.УдалитьСтраницу)
}

func (x *VMPages) ДобавитьСтраницу(args VMSlice, rets *VMSlice, envout *(*Env)) error {
	name, err := vmArgString(args, 0)
	if err != nil {
		return err
	}
	p, err := vmArgPrimitive(args, 1)
	if err != nil {
		return err
	}
	visible, err := vmArgBool(args, 2)
	if err != nil {
		return err
	}
	x.pg.AddPage(name, p, true, visible)
	return nil
}

func (x *VMPages) ПоказатьСтраницу(args VMSlice, rets *VMSlice, envout *(*Env)) error {
	name, err := vmArgString(args, 0)
	if err != nil {
		return err
	}
	x.pg.ShowPage(name)
	return nil
}

func (x *VMPages) УдалитьСтраницу(args VMSlice, rets *VMSlice, envout *(*Env)) error {
	name, err := vmArgString(args, 0)
	if err != nil {
		return err
	}
	x.pg.RemovePage(name)
	return nil
}

//////////////////
// VMForm - обёртка над tview.Form, форма с полями и кнопками
type VMForm struct {
	VMMetaObj
	fm *tview.Form
}

func (x *VMForm) VMPrimitive() tview.Primitive { return x.fm }

func (x *VMForm) VMRegister() {
	x.fm = tview.NewForm()
	x.VMRegisterMethod("ДобавитьПоле", x.ДобавитьПоле)
	x.VMRegisterMethod("ДобавитьКнопку", x.ДобавитьКнопку)
	x.VMRegisterMethod("УстановитьОтступы", x.УстановитьОтступы)
	x.VMRegisterMethod("УстановитьГоризонтально", x.УстановитьГоризонтально)
	x.VMRegisterMethod("УстановитьЗаголовок", x.УстановитьЗаголовок)
}

func (x *VMForm) ДобавитьПоле(args VMSlice, rets *VMSlice, envout *(*Env)) error {
	label, err := vmArgString(args, 0)
	if err != nil {
		return err
	}
	p, err := vmArgPrimitive(args, 1)
	if err != nil {
		return err
	}
	item, ok := p.(tview.FormItem)
	if !ok {
		return errors.New("Элемент должен быть поддерживаемым полем формы")
	}
	switch fi := p.(type) {
	case *tview.InputField:
		fi.SetLabel(label)
	case *tview.Checkbox:
		fi.SetLabel(label)
	case *tview.DropDown:
		fi.SetLabel(label)
	}
	x.fm.AddFormItem(item)
	return nil
}

func (x *VMForm) ДобавитьКнопку(args VMSlice, rets *VMSlice, envout *(*Env)) error {
	label, err := vmArgString(args, 0)
	if err != nil {
		return err
	}
	f, err := vmArgFunc(args, 1)
	if err != nil {
		return err
	}
	x.fm.AddButton(label, func() { vmCall(f) })
	return nil
}

func (x *VMForm) УстановитьОтступы(args VMSlice, rets *VMSlice, envout *(*Env)) error {
	n, err := vmArgInt(args, 0)
	if err != nil {
		return err
	}
	x.fm.SetItemPadding(n)
	return nil
}

func (x *VMForm) УстановитьГоризонтально(args VMSlice, rets *VMSlice, envout *(*Env)) error {
	b, err := vmArgBool(args, 0)
	if err != nil {
		return err
	}
	x.fm.SetHorizontal(b)
	return nil
}

func (x *VMForm) УстановитьЗаголовок(args VMSlice, rets *VMSlice, envout *(*Env)) error {
	s, err := vmArgString(args, 0)
	if err != nil {
		return err
	}
	x.fm.SetTitle(s)
	return nil
}