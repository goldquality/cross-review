package main

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/goldquality/cross-review/internal/client"
	"github.com/goldquality/cross-review/internal/i18n"
)

// UI — методы, которые зовут страницы окна и панели тостов. Каждый экспортированный метод доступен
// JS, поэтому здесь только намерения: прочитать состояние, попросить ревью по ссылке, поставить
// паузу, ответить на тост. Ни команды, ни пути, ни адреса для открытия страница не передаёт: лог,
// файл настроек, ссылку на MR и страницу релизов Go берёт сам. Ссылку на MR из поля ввода
// разбирает Agent.RequestReview так же строго, как ссылку от брокера. Список методов закреплён
// тестом TestUIMethods.
type UI struct{ d *desktop }

// View — состояние для окна у трея.
func (u *UI) View() View {
	u.d.toasts.count("View")
	c := u.d.store.Get()
	v := buildView(u.d.currentState(), c.Projects, autostartInstalled())
	v.Language, v.LanguageSet = c.Language, c.LanguageSet
	return v
}

// Requests — «Мои запросы» с брокера.
func (u *UI) Requests() ([]RequestView, error) {
	u.d.toasts.count("Requests")
	ctx, cancel := context.WithTimeout(u.d.ctx, 30*time.Second)
	defer cancel()
	list, err := u.d.myRequests(ctx)
	if err != nil {
		return nil, errors.New(client.Clean(err.Error()))
	}
	return requestViews(list), nil
}

// ClipboardMR — ссылка на MR из буфера обмена, чтобы подставить её в поле; пусто — ссылки нет.
func (u *UI) ClipboardMR() string { return u.d.clipboardMR() }

// Request просит ревью MR по ссылке из поля ввода.
func (u *UI) Request(link string) (string, error) {
	msg, err := u.d.request(link)
	if err != nil {
		return "", errors.New(client.Clean(err.Error()))
	}
	return client.Clean(msg), nil
}

// Give передаёт amount баллов участнику to — имени из поля формы. С именем брокер ничего не
// делает, только ищет его среди участников: ни команд, ни путей, ни адресов за ним нет.
func (u *UI) Give(to string, amount int) (string, error) {
	ctx, cancel := context.WithTimeout(u.d.ctx, 30*time.Second)
	defer cancel()
	g, err := u.d.agent.Give(ctx, to, amount)
	if err != nil {
		return "", errors.New(client.Clean(err.Error()))
	}
	return client.Clean(client.DescribeGive(g, amount)), nil
}

// CloseRequest закрывает мой запрос из «Моих запросов»: ожидание ревьюера отменяется, начатые ревью
// дорабатывают. Брокер закроет только запрос того, чей это ключ.
func (u *UI) CloseRequest(id int64) (string, error) {
	ctx, cancel := context.WithTimeout(u.d.ctx, 30*time.Second)
	defer cancel()
	c, err := u.d.agent.CloseRequest(ctx, id)
	if err != nil {
		return "", errors.New(client.Clean(err.Error()))
	}
	return client.Clean(client.DescribeClose(c)), nil
}

// Tr — английский текст для русских строк страницы, пока не выбран русский.
func (u *UI) Tr(texts []string) []string {
	out := make([]string, len(texts))
	for i, s := range texts {
		out[i] = i18n.Tr(s)
	}
	return out
}

// Pause ставит паузу на hours часов из PauseHours; 0 снимает её.
func (u *UI) Pause(hours int) error {
	if hours != 0 && !slices.Contains(PauseHours, hours) {
		return fmt.Errorf("пауза: 1, 3, 6, 12 или 24 часа")
	}
	return u.d.agent.SetPause(time.Duration(hours) * time.Hour)
}

// StopCurrent останавливает текущее ревью; оно уйдёт другому участнику.
func (u *UI) StopCurrent() {
	if u.d.agent.StopCurrent() {
		u.d.Notify(appTitle, "Ревью остановлено, задание уйдёт другому")
	}
}

// OpenLog открывает лог идущего ревью, а если ревью не идёт — последнего.
func (u *UI) OpenLog() {
	if p := reviewLog(u.d.currentState()); p != "" {
		openFile(p)
	}
}

// OpenSettings открывает файл настроек в редакторе; файла нет — создаёт шаблон.
func (u *UI) OpenSettings() error {
	if _, err := u.d.store.EnsureSettings(); err != nil {
		return err
	}
	openEditor(u.d.store.Path())
	return nil
}

// OpenReleases открывает страницу последнего релиза: наверху — команды установки для каждой ОС.
func (u *UI) OpenReleases() { openURL(client.ReleasesURL) }

// SetAutostart включает или выключает запуск при входе в систему.
func (u *UI) SetAutostart(on bool) error {
	if on {
		return install()
	}
	return uninstall()
}

// SetLanguage выбирает язык окна: русский или английский.
func (u *UI) SetLanguage(ru bool) error {
	lang := "en"
	if ru {
		lang = "ru"
	}
	if err := u.d.store.SetLanguage(lang); err != nil {
		return err
	}
	u.d.store.Get()
	u.d.setMenu()
	return nil
}

// HideWindow прячет окно у трея.
func (u *UI) HideWindow() { u.d.popover.Hide() }

// Quit — выход из клиента; текущее ревью останавливается.
func (u *UI) Quit() { u.d.quit() }

// Toasts — тосты для панели.
func (u *UI) Toasts() []ToastView { return u.d.toasts.views() }

// ToastAction — нажата кнопка action тоста id; -1 — клик по тосту без кнопок.
func (u *UI) ToastAction(id int64, action int) { u.d.toasts.action(id, action) }

// ToastHover — мышь над тостом: тост без кнопок не закрывается, пока его читают.
func (u *UI) ToastHover(id int64, on bool) { u.d.toasts.hover(id, on) }

// PanelResize — панель тостов измерила свою высоту.
func (u *UI) PanelResize(height int) { u.d.toasts.resize(height) }
