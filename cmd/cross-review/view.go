package main

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/goldquality/cross-review/internal/client"
	"github.com/goldquality/cross-review/internal/mrurl"
)

// Модель окна у трея и тостов: чистые функции от состояния агента, без Wails, чтобы их проверяли
// тесты. Всё, что пришло от брокера (имена, тексты ошибок, ссылки из «Моих запросов»), проходит
// client.Clean здесь же; страница кладёт строки только в textContent.

// View — что показывает окно у трея.
type View struct {
	Version     string
	Name        string
	Kind        string // online, offline, paused, reviewing — цвет точки у имени, как у иконки трея
	StateKind   string // то же для строки состояния: без связи она серая, даже если ревью идёт
	StateWord   string // строка состояния: слово цветом состояния…
	StateRest   string // …и пояснение
	Balance     int
	Configured  bool
	Online      bool
	PausedUntil string // «15:04» или «02.01 15:04», пусто — паузы нет
	Update      string // вышедшая версия, пусто — обновляться не нужно
	Current     *CurrentView
	Team        []MemberView // кто онлайн, по баллам, за ними — из топа те, кого нет в сети; пусто без связи
	TeamOnline  int
	Projects    []ProjectView
	Settings    string // файл настроек
	SettingsErr string
	LastLog     bool // есть лог последнего ревью
	Autostart   bool
	Language    string // en или ru
	LanguageSet bool   // задан в файле настроек: в окне не меняется
	PauseHours  []int
	GiveMax     int      // сколько баллов можно передать: всё сверх GiveKeep
	GiveKeep    int      // сколько баллов остаётся после передачи
	GiveTo      []string // подсказки в поле «Кому»: команда без себя
}

// CurrentView — ревью, которое идёт сейчас.
type CurrentView struct {
	Short     string
	Requester string
	Started   int64 // unix, мс: минуты считает страница
}

// MemberView — участник в списках «Онлайн» и «Топ по баллам».
type MemberView struct {
	Name    string
	State   string // свободен, ревьюит, пауза, не в сети
	Kind    string // online, reviewing, paused, offline — цвет точки
	Balance int
	Me      bool
}

// ProjectView — проект из настроек.
type ProjectView struct {
	Repo    string
	Ignored bool // брокер не разрешает этот репо
}

// RequestView — мой запрос на ревью.
type RequestView struct {
	ID     int64 // для кнопки «закрыть»
	When   string
	Short  string
	Status string
	Open   bool
	Jobs   string // кто и в каком состоянии, одной строкой
}

var stateKind = map[trayState]string{stateOnline: "online", stateOffline: "offline", statePaused: "paused", stateReviewing: "reviewing"}

var (
	teammateState = map[string]string{"free": "свободен", "busy": "ревьюит", "paused": "пауза"}
	teammateKind  = map[string]string{"free": "online", "busy": "reviewing", "paused": "paused"}
)

// buildView собирает модель окна из состояния агента и настроек.
func buildView(st client.State, projects []client.Project, autostart bool) View {
	v := View{
		Version:    version,
		Name:       st.Name,
		Kind:       stateKind[iconState(st)],
		Balance:    st.Balance,
		Configured: st.Configured,
		Online:     st.Online,
		Update:     client.Clean(st.Update),
		Settings:   st.Settings,
		// Ошибка разбора YAML — не от брокера, но в ней бывают куски файла: чистим и её.
		SettingsErr: client.Clean(st.SettingsErr),
		LastLog:     st.LastLog != "",
		Autostart:   autostart,
		PauseHours:  PauseHours,
		GiveKeep:    client.KeepAfterGive,
	}
	if st.Configured {
		v.GiveMax = max(0, st.Balance-client.KeepAfterGive)
	}
	if v.Name == "" {
		v.Name = "cross-review"
	}
	if !st.PausedUntil.IsZero() {
		v.PausedUntil = clock(st.PausedUntil, time.Now())
	}
	if cur := st.Current; cur != nil {
		v.Current = &CurrentView{Short: cur.Short, Requester: client.Clean(cur.Requester), Started: cur.Started.UnixMilli()}
	}
	// Команду показываем, только пока есть связь: без неё список устарел бы молча.
	v.StateKind, v.StateWord, v.StateRest = stateLine(st)
	if st.Online && len(st.Team.Top) > 0 {
		v.Team, v.TeamOnline = teamView(st.Team, st.Name)
	}
	for _, m := range v.Team {
		if !m.Me {
			v.GiveTo = append(v.GiveTo, m.Name)
		}
	}
	ignored := map[string]bool{}
	for _, r := range st.Ignored {
		ignored[r] = true
	}
	for _, p := range projects {
		v.Projects = append(v.Projects, ProjectView{Repo: p.Repo, Ignored: ignored[p.Repo]})
	}
	return v
}

// statusLine — строка состояния под именем и подсказка иконки трея.
func statusLine(st client.State) string {
	switch {
	case st.SettingsErr != "" && !st.Configured:
		return "Ошибка в настройках: " + client.Clean(st.SettingsErr)
	case !st.Configured && st.LastError != "":
		return client.Clean(st.LastError)
	case !st.Configured:
		return "Подключаюсь к брокеру…"
	case st.LastError != "":
		return "Нет связи: " + client.Clean(st.LastError)
	case st.Current != nil:
		return "ревьюю " + st.Current.Short
	case !st.PausedUntil.IsZero():
		return "пауза до " + st.PausedUntil.Format("15:04") + " — задания не приходят"
	case st.Online:
		return "онлайн, жду заданий"
	}
	return "подключаюсь…"
}

// teamViews — списки «Онлайн» и «Топ по баллам»; себя участник видит с пометкой.
// stateLine — строка состояния в окне: слово цветом состояния и пояснение. Порядок тот же, что у
// statusLine.
func stateLine(st client.State) (kind, word, rest string) {
	switch {
	case st.SettingsErr != "" && !st.Configured:
		return "offline", "ошибка в настройках", client.Clean(st.SettingsErr)
	case !st.Configured && st.LastError != "":
		return "offline", "не подключён", client.Clean(st.LastError)
	case !st.Configured:
		return "offline", "подключаюсь", "к брокеру…"
	case st.LastError != "":
		return "offline", "нет связи", client.Clean(st.LastError)
	case st.Current != nil:
		return "reviewing", "ревьюю " + st.Current.Short, ""
	case !st.PausedUntil.IsZero():
		return "paused", "пауза до " + clock(st.PausedUntil, time.Now()), ""
	case st.Online:
		return "online", "онлайн", "— жду заданий"
	}
	return "offline", "подключаюсь…", ""
}

// clock — время паузы: сегодня — только часы, иначе с датой.
// reviewLog — лог для кнопки «лог»: идущего ревью, а если ревью не идёт — последнего. Пока ревью
// идёт, лог прошлого не подставляется: его легко принять за текущий.
func reviewLog(st client.State) string {
	if st.Current != nil {
		return st.Current.LogPath
	}
	return st.LastLog
}

func clock(t, now time.Time) string {
	if y, m, d := t.Date(); y == now.Year() && m == now.Month() && d == now.Day() {
		return t.Format("15:04")
	}
	return t.Format("02.01 15:04")
}

// teamView — одна команда вместо «онлайн» и «топа»: кто онлайн — по баллам, за ними — из топа-5
// те, кого нет в сети.
func teamView(team client.Team, me string) (list []MemberView, online int) {
	on := slices.Clone(team.Online)
	slices.SortStableFunc(on, func(a, b client.Teammate) int { return b.Balance - a.Balance })
	seen := map[string]bool{}
	for _, m := range on {
		seen[strings.ToLower(m.Name)] = true
		list = append(list, MemberView{Name: client.Clean(m.Name), State: teammateState[m.State], Kind: teammateKind[m.State], Balance: m.Balance, Me: strings.EqualFold(m.Name, me)})
	}
	for _, m := range team.Top {
		if !seen[strings.ToLower(m.Name)] {
			list = append(list, MemberView{Name: client.Clean(m.Name), State: "не в сети", Kind: "offline", Balance: m.Balance, Me: strings.EqualFold(m.Name, me)})
		}
	}
	return list, len(on)
}

// requestViews — «Мои запросы» по ответу брокера.
func requestViews(list []client.RequestInfo) []RequestView {
	out := make([]RequestView, 0, len(list))
	for _, r := range list {
		short := client.Clean(r.MRURL)
		if mr, err := mrurl.ParseMR(r.MRURL); err == nil {
			short = mr.Short()
		}
		var jobs []string
		for _, j := range r.Jobs {
			who := client.Clean(j.Reviewer)
			if who == "" {
				who = "ждёт ревьюера"
			}
			jobs = append(jobs, who+": "+jobStatus(j.Status))
		}
		out = append(out, RequestView{
			ID:     r.ID,
			When:   time.Unix(r.CreatedAt, 0).Format("02.01 15:04"),
			Short:  short,
			Status: requestStatus(r.Status),
			Open:   r.Status == "open",
			Jobs:   strings.Join(jobs, "; "),
		})
	}
	return out
}

// offerLines — тексты вопроса о задании.
type offerLines struct {
	who   string // кто и что просит
	until string // до какого времени ждём ответа
}

// offerText — тексты вопроса о задании. Имя просящего пришло от брокера, поэтому проходит
// client.Clean.
func offerText(o client.JobOffer) offerLines {
	return offerLines{
		who:   fmt.Sprintf("%s просит отревьюить %s", client.Clean(o.Requester), o.MR.Short()),
		until: "до " + o.Until.Format("15:04"),
	}
}

func shorten(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}
