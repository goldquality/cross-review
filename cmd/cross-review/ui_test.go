package main

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

// Все экспортированные методы UI вызываются из JS. Новый метод — новая дверь из страницы в Go:
// он должен быть намерением (без команд, путей и адресов) и попасть в этот список осознанно.
func TestUIMethods(t *testing.T) {
	want := []string{
		"ClipboardMR", "CloseRequest", "Give", "HideWindow", "OpenLog", "OpenReleases", "OpenSettings", "PanelResize",
		"Pause", "Quit", "Request", "Requests", "SetAutostart", "SetLanguage", "StopCurrent", "ToastAction",
		"ToastHover", "Toasts", "Tr", "View",
	}
	typ := reflect.TypeOf(&UI{})
	var got []string
	for i := range typ.NumMethod() {
		m := typ.Method(i)
		got = append(got, m.Name)
		// Строку принимают только Request — её разбирает mrurl так же строго, как ссылку от брокера, —
		// и Give: имя участника брокер только ищет среди участников.
		for j := 1; j < m.Type.NumIn(); j++ {
			if m.Type.In(j).Kind() == reflect.String && m.Name != "Request" && m.Name != "Give" {
				t.Errorf("%s принимает строку: страница не должна передавать команды, пути и адреса", m.Name)
			}
		}
	}
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Fatalf("методы UI:\n  есть   %s\n  ждали  %s", strings.Join(got, " "), strings.Join(want, " "))
	}
}
