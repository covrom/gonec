package core

import (
	"testing"
	"time"

	"github.com/covrom/gonec/names"
	"github.com/gdamore/tcell/v2"
)

func newVMApplication(t *testing.T) *VMApplication {
	t.Helper()
	app := &VMApplication{}
	app.VMInit(app)
	app.VMRegister()
	return app
}

func newVMTextView(t *testing.T) *VMTextView {
	t.Helper()
	tv := &VMTextView{}
	tv.VMInit(tv)
	tv.VMRegister()
	return tv
}

// TestTviewWidgets проверяет создание объектов интерфейса и вызов их методов
func TestTviewWidgets(t *testing.T) {
	app := newVMApplication(t)
	tv := newVMTextView(t)
	in := &VMInputField{}
	in.VMInit(in)
	in.VMRegister()
	btn := &VMButton{}
	btn.VMInit(btn)
	btn.VMRegister()
	tbl := &VMTableWidget{}
	tbl.VMInit(tbl)
	tbl.VMRegister()
	lst := &VMList{}
	lst.VMInit(lst)
	lst.VMRegister()
	chk := &VMCheckbox{}
	chk.VMInit(chk)
	chk.VMRegister()
	ch := &VMChoice{}
	ch.VMInit(ch)
	ch.VMRegister()
	fx := &VMFlex{}
	fx.VMInit(fx)
	fx.VMRegister()
	g := &VMGrid{}
	g.VMInit(g)
	g.VMRegister()
	pg := &VMPages{}
	pg.VMInit(pg)
	pg.VMRegister()
	fm := &VMForm{}
	fm.VMInit(fm)
	fm.VMRegister()

	var rets VMSlice
	call := func(m VMFunc, args ...VMValuer) {
		a := make(VMSlice, len(args))
		copy(a, args)
		if err := m(a, &rets, nil); err != nil {
			t.Fatal(err)
		}
	}

	call(vmAppMethod(t, app, "УстановитьКорневойЭлемент"), fx)
	call(tv.УстановитьЗаголовок, VMString("Заголовок"))
	call(tv.УстановитьТекст, VMString("Текст"))
	call(tv.УстановитьГраницу, VMBool(true))
	call(tv.УстановитьЦвета, VMString("white"), VMString("black"))
	call(tv.ПрокрутитьВниз)
	call(in.УстановитьМетку, VMString("Метка"))
	call(in.УстановитьТекст, VMString("введённый текст"))
	call(in.УстановитьШиринуПоля, VMInt(20))
	call(btn.УстановитьНазвание, VMString("Кнопка"))
	call(btn.УстановитьЦвета, VMString("black"), VMString("white"))
	call(tbl.УстановитьКолонки, VMSlice{VMString("А"), VMString("Б")})
	call(tbl.ДобавитьСтроку, VMSlice{VMString("1"), VMString("2")})
	call(tbl.УстановитьВыбираемой, VMBool(true), VMBool(true))
	call(lst.ДобавитьЭлемент, VMString("Элемент"), VMString(""))
	call(chk.УстановитьНадпись, VMString("Чекбокс"))
	call(chk.УстановитьОтмеченным, VMBool(true))
	call(ch.ДобавитьВариант, VMString("Вариант"))
	call(fx.УстановитьГоризонтально, VMBool(false))
	call(fx.ДобавитьЭлемент, tv, VMInt(1))
	call(fx.ДобавитьФиксированныйЭлемент, in, VMInt(3))
	call(g.УстановитьКоличествоКолонок, VMInt(2))
	call(g.ДобавитьЭлемент, tv, VMInt(0), VMInt(0), VMInt(1), VMInt(1))
	call(pg.ДобавитьСтраницу, VMString("с"), tv, VMBool(true))
	call(pg.ПоказатьСтраницу, VMString("с"))
	call(fm.ДобавитьПоле, VMString("Поле"), in)
	call(fm.ДобавитьКнопку, VMString("Кнопка"), VMFunc(func(args VMSlice, rets *VMSlice, envout *(*Env)) error {
		return nil
	}))

	// проверка результатов
	rets = rets[:0]
	call(tv.Текст)
	if len(rets) != 1 || rets[0].(VMString) != "Текст" {
		t.Fatalf("Текст(): %v", rets)
	}
	call(tv.Очистить)
	rets = rets[:0]
	call(tv.Текст)
	if len(rets) != 1 || rets[0].(VMString) != "" {
		t.Fatalf("Текст() после Очистить: %v", rets)
	}
	rets = rets[:0]
	call(in.Текст)
	if len(rets) != 1 || rets[0].(VMString) != "введённый текст" {
		t.Fatalf("Текст(): %v", rets)
	}
	rets = rets[:0]
	call(chk.Отмечен)
	if len(rets) != 1 || rets[0].(VMBool) != true {
		t.Fatalf("Отмечен(): %v", rets)
	}
}

// vmAppMethod — хелпер для теста: метод обязан быть зарегистрирован
func vmAppMethod(t *testing.T, app *VMApplication, name string) VMFunc {
	t.Helper()
	m, ok := app.VMGetMethod(names.UniqueNames.Set(name))
	if !ok {
		t.Fatalf("метод %s не зарегистрирован", name)
	}
	return m
}

// TestTviewRunHeadless проверяет запуск интерфейса без терминала
func TestTviewRunHeadless(t *testing.T) {
	app := newVMApplication(t)
	tv := newVMTextView(t)
	var rets VMSlice
	if err := tv.УстановитьТекст(VMSlice{VMString("тест")}, &rets, nil); err != nil {
		t.Fatal(err)
	}
	screen := tcell.NewSimulationScreen("")
	app.app.SetScreen(screen)
	app.app.SetRoot(tv.VMPrimitive(), true)
	go func() {
		time.Sleep(200 * time.Millisecond)
		app.app.Stop()
	}()
	if err := app.app.Run(); err != nil {
		t.Fatal(err)
	}
}