package i18n

import "testing"

// Тексты брокера с именем участника: имя кириллицей остаётся как есть, остальное переводится.
func TestBrokerTextsWithNames(t *testing.T) {
	Set("en")
	for ru, want := range map[string]string{
		"по smsman-api!3279 уже идёт ревью по запросу участника Властелин: дождись конца или попроси закрыть запрос": "smsman-api!3279 is already under review, requested by Властелин: wait for it to finish or ask them to close the request",
		"smsman-api!3279: администратор закрыл запрос, можно попросить ревью заново":                                 "smsman-api!3279: the administrator closed the request, you can request a review again",
	} {
		if got := Tr(ru); got != want {
			t.Errorf("%q\n got %q\nwant %q", ru, got, want)
		}
	}
	Set("ru")
	defer Set("en")
	if s := "по api!1 уже идёт ревью по запросу участника Петя: дождись конца или попроси закрыть запрос"; Tr(s) != s {
		t.Error("по-русски текст не меняется:", Tr(s))
	}
}
