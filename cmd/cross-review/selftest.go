package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/goldquality/cross-review/internal/client"
	"github.com/goldquality/cross-review/internal/mrurl"
)

// selftestUI — `cross-review selftest-ui`: проверка окон на этой машине, без брокера и без своих
// настроек (папка клиента — временная). Сначала тосты: уведомление и вопрос о задании; перед -window
// снимок — где встала панель тостов, не забрала ли она фокус, жив ли мост JS ↔ Go. Потом окно у трея
// с показательным состоянием: загрузилась ли страница, видно ли окно, его размер и место. Через -exit
// отчёт; код выхода 1 — что-то не так. Нужна CI на трёх ОС и участнику, у которого не видно окон.
func selftestUI(args []string) error {
	fs := flag.NewFlagSet("selftest-ui", flag.ContinueOnError)
	delay := fs.Duration("delay", 2*time.Second, "пауза перед первым тостом")
	window := fs.Duration("window", 9*time.Second, "когда открыть окно у трея")
	exit := fs.Duration("exit", 13*time.Second, "когда напечатать отчёт и выйти")
	if err := fs.Parse(args); err != nil {
		return err
	}
	// Снимок тостов — когда уведомление уже закрылось само, а окно ещё не открыто.
	if *window < *delay+notifyLife+time.Second || *exit < *window+2*time.Second {
		return fmt.Errorf("нужно -window ≥ -delay + %s и -exit ≥ -window + 2s", notifyLife+time.Second)
	}
	tmp, err := os.MkdirTemp("", "cross-review-selftest-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	store, err := client.OpenStore(tmp, filepath.Join(tmp, client.SettingsFile))
	if err != nil {
		return err
	}
	prepareDesktop()
	d := newDesktop(tmp, store, false)
	d.agent = newAgent(tmp, store, d)
	d.toasts.trace = traceAdd
	d.fakeState, d.fakeRequests = selftestState, selftestRequests
	go watchForeground()
	d.app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		go func() {
			time.Sleep(*delay)
			d.Notify(appTitle, "Проверка окон: это уведомление закроется само")
			mr, _ := mrurl.ParseMR("https://gitlab.example.com/acme/shop/-/merge_requests/9")
			ctx, cancel := context.WithTimeout(d.ctx, *exit)
			defer cancel()
			// Имя с разметкой — как от враждебного брокера: на панели оно должно остаться текстом.
			go d.ask(ctx, client.JobOffer{MR: mr, Requester: hostileName, Command: "./dev review <LINK>", Workdir: tmp, Until: time.Now().Add(*exit)})
			time.Sleep(*window - *delay - 500*time.Millisecond)
			toasts, problems := toastsReport(d)
			time.Sleep(500 * time.Millisecond)
			showSelftestWindow(d)
			time.Sleep(*exit - *window - time.Second)
			// Код выхода — сразу: на macOS Quit() завершает процесс, не возвращаясь из Run().
			if problems = append(problems, windowReport(d, toasts)...); len(problems) > 0 {
				printReport(toasts, problems)
				os.Exit(1)
			}
			printReport(toasts, nil)
			d.app.Quit()
		}()
	})
	return d.app.Run()
}

// hostileName — имя как от враждебного брокера: в тосте и в окне оно должно остаться текстом.
const hostileName = `<img src=x onerror="alert(1)">Вася`

// selftestState — показательное состояние окна: команда во всех состояниях, имя с разметкой.
func selftestState() client.State {
	return client.State{
		Configured: true, Online: true, Name: "selftest", Balance: 3,
		Team: client.Team{
			Online: []client.Teammate{{Name: "anna", State: "free", Balance: 1}, {Name: hostileName, State: "busy", Balance: 5}, {Name: "selftest", State: "free", Balance: 3}, {Name: "dima", State: "paused", Balance: 2}},
			Top:    []client.Teammate{{Name: "kostya", Balance: 8}, {Name: hostileName, Balance: 5}, {Name: "selftest", Balance: 3}},
		},
	}
}

// selftestRequests — «Мои запросы»: один идёт, один закрыт.
func selftestRequests() []client.RequestInfo {
	open := client.RequestInfo{MRURL: "https://gitlab.example.com/acme/shop/-/merge_requests/43", CreatedAt: time.Now().Add(-time.Hour).Unix(), Status: "open"}
	done := client.RequestInfo{MRURL: "https://gitlab.example.com/acme/shop/-/merge_requests/41", CreatedAt: time.Now().Add(-5 * time.Hour).Unix(), Status: "done"}
	open.Jobs = append(open.Jobs, struct {
		Reviewer string `json:"reviewer"`
		Status   string `json:"status"`
	}{"", "pending"})
	done.Jobs = append(done.Jobs, struct {
		Reviewer string `json:"reviewer"`
		Status   string `json:"status"`
	}{"anna", "done"})
	return []client.RequestInfo{open, done}
}

// showSelftestWindow открывает окно у трея левее панели тостов: на скриншоте видно и то и другое.
// Не через иконку трея — в CI её не нажать, а без нажатия система не отдаёт окну фокус.
func showSelftestWindow(d *desktop) {
	x, y := d.toasts.corner()
	w, _ := d.popover.Size()
	d.popover.SetPosition(max(0, x-w-toastMargin), y)
	traceAdd("окно у трея")
	d.popover.Show()
}

// trace — лента событий selftest-ui: показ и сокрытие панели, её мерки и смены активного окна.
var trace = struct {
	sync.Mutex
	start time.Time
	lines []string
}{start: time.Now()}

func traceAdd(format string, args ...any) {
	trace.Lock()
	defer trace.Unlock()
	trace.lines = append(trace.lines, fmt.Sprintf("%5.2fs ", time.Since(trace.start).Seconds())+fmt.Sprintf(format, args...))
}

// watchForeground записывает в ленту каждую смену активного окна (только Windows).
func watchForeground() {
	if _, _, ok := foreground(); !ok {
		return
	}
	last := ""
	for range time.Tick(250 * time.Millisecond) {
		title, ours, _ := foreground()
		cur := fmt.Sprintf("активно «%s», наше: %v", title, ours)
		if cur != last {
			last = cur
			traceAdd("%s", cur)
		}
	}
}

// toastsReport — снимок панели тостов и её проблемы.
func toastsReport(d *desktop) (map[string]any, []string) {
	t := d.toasts
	t.mu.Lock()
	calls := map[string]int{}
	for k, v := range t.calls {
		calls[k] = v
	}
	n, height, visible := len(t.list), t.height, t.visible
	t.mu.Unlock()
	x, y := t.win.Position()
	w, h := t.win.Size()
	wantX, wantY := t.corner()
	r := map[string]any{
		"calls":  calls,
		"toasts": n,
		"panel":  map[string]any{"x": x, "y": y, "w": w, "h": h, "want": []int{wantX, wantY}, "measured": height, "visible": visible, "focused": t.win.IsFocused()},
	}
	if s := d.app.Screen.GetPrimary(); s != nil {
		r["screen"] = map[string]any{"bounds": s.Bounds, "workArea": s.WorkArea, "scale": s.ScaleFactor}
	}
	title, ours, known := foreground()
	if known {
		r["foreground"] = map[string]any{"title": title, "ours": ours}
	}

	var p []string
	for _, m := range []string{"Toasts", "PanelResize"} {
		if calls[m] == 0 {
			p = append(p, "панель тостов не вызвала "+m)
		}
	}
	// Уведомление к снимку уже закрылось само; вопрос о задании висит до конца.
	if n != 1 {
		p = append(p, fmt.Sprintf("тостов %d, а должен остаться один — вопрос о задании", n))
	}
	if !visible {
		p = append(p, "панель тостов не показана")
	}
	if abs(x-wantX) > 2 || abs(y-wantY) > 2 {
		p = append(p, fmt.Sprintf("панель в (%d,%d), а не в правом верхнем углу (%d,%d)", x, y, wantX, wantY))
	}
	if h < 100 {
		p = append(p, fmt.Sprintf("панель высотой %d: тосты не поместились", h))
	}
	if known && ours {
		p = append(p, "активно окно клиента: тост забрал фокус у «"+title+"»? (проверять, запустив другое окно после клиента)")
	} else if !known && t.win.IsFocused() {
		p = append(p, "панель тостов стала активным окном")
	}
	return r, p
}

// windowReport дописывает в отчёт окно у трея и возвращает его проблемы.
func windowReport(d *desktop, r map[string]any) []string {
	t := d.toasts
	t.mu.Lock()
	view, reqs := t.calls["View"], t.calls["Requests"]
	t.mu.Unlock()
	x, y := d.popover.Position()
	w, h := d.popover.Size()
	visible := d.popover.IsVisible()
	r["window"] = map[string]any{"x": x, "y": y, "w": w, "h": h, "visible": visible, "focused": d.popover.IsFocused(), "glass": glass,
		"calls": map[string]int{"View": view, "Requests": reqs}}

	var p []string
	if view == 0 {
		p = append(p, "окно у трея не вызвало View: страница не загрузилась или мост JS ↔ Go не работает")
	}
	if reqs == 0 {
		p = append(p, "окно у трея не спросило «Мои запросы»")
	}
	if !visible {
		p = append(p, "окно у трея не показалось")
	}
	if abs(w-popoverWidth) > 2 || abs(h-popoverHeight) > 2 {
		p = append(p, fmt.Sprintf("окно у трея %d×%d, а не %d×%d", w, h, popoverWidth, popoverHeight))
	}
	if s := d.app.Screen.GetPrimary(); s != nil {
		b := s.Bounds
		if x < b.X || y < b.Y || x+w > b.X+b.Width || y+h > b.Y+b.Height {
			p = append(p, fmt.Sprintf("окно у трея (%d,%d %d×%d) вылезает за экран", x, y, w, h))
		}
	}
	return p
}

// printReport печатает отчёт одной строкой REPORT с JSON: его разбирает CI.
func printReport(r map[string]any, problems []string) {
	trace.Lock()
	r["trace"] = append([]string(nil), trace.lines...)
	trace.Unlock()
	r["problems"] = problems
	b, _ := json.MarshalIndent(r, "", "  ")
	fmt.Println("REPORT " + string(b))
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
