// Package i18n показывает русские тексты клиента по-английски, пока в настройках не выбран русский.
// Тексты в коде остаются русскими; перед показом человеку их прогоняет Tr. Нет перевода — виден русский.
package i18n

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"unicode"
)

var russian atomic.Bool

// Set выбирает язык из настроек: "ru" — русский, иначе английский.
func Set(lang string) { russian.Store(lang == "ru") }

type pattern struct {
	re *regexp.Regexp
	en string
}

var (
	once     sync.Once
	patterns []pattern
	verb     = regexp.MustCompile(`%[sdqvw]`)
	points   = regexp.MustCompile(`(-?\d+) балл(?:ов|а)?`)
	split    = regexp.MustCompile(`\n|; |: `)
	one      = regexp.MustCompile(`\b1 points\b`)
)

// load строит шаблоны из строк с подстановками, длинные первыми.
func load() {
	for ru, e := range en {
		if !strings.Contains(ru, "%") || strings.Contains(ru, "\n") {
			continue
		}
		var b strings.Builder
		b.WriteString("^")
		verbs := verb.FindAllString(ru, -1)
		for i, part := range verb.Split(ru, -1) {
			if i > 0 {
				switch verbs[i-1] {
				case "%d":
					b.WriteString(`(-?\d+)`)
				case "%q":
					b.WriteString(`("(?:[^"\\]|\\.)*")`)
				default:
					b.WriteString(`(.+?)`)
				}
			}
			b.WriteString(strings.ReplaceAll(regexp.QuoteMeta(part), "баллов", "балл(?:ов|а)?"))
		}
		b.WriteString("$")
		patterns = append(patterns, pattern{regexp.MustCompile("(?s)" + b.String()), e})
	}
	slices.SortFunc(patterns, func(a, b pattern) int { return len(b.re.String()) - len(a.re.String()) })
}

// Tr — английский текст для русского s; по-русски или без перевода возвращает s как есть. Строки
// с подстановками узнаются по шаблону, части от брокера внутри них переводятся так же, а составной
// текст («ответ; ответ», «кто: что», несколько строк) — по частям.
func Tr(s string) string {
	if russian.Load() || strings.IndexFunc(s, func(r rune) bool { return unicode.Is(unicode.Cyrillic, r) }) < 0 {
		return s
	}
	if e, ok := en[s]; ok {
		return e
	}
	once.Do(load)
	for _, p := range patterns {
		if m := p.re.FindStringSubmatch(s); m != nil {
			args := m[1:]
			return one.ReplaceAllString(verb.ReplaceAllStringFunc(p.en, func(string) string {
				a := args[0]
				args = args[1:]
				return Tr(a)
			}), "1 point")
		}
	}
	if parts := split.Split(s, -1); len(parts) > 1 {
		seps, out := split.FindAllString(s, -1), parts[0]
		out = Tr(out)
		for i, p := range parts[1:] {
			out += seps[i] + Tr(p)
		}
		return out
	}
	return one.ReplaceAllString(points.ReplaceAllString(s, "$1 points"), "1 point")
}

// Console пускает вывод в консоль через Tr; вернувшаяся функция дописывает остаток перед выходом.
func Console() (flush func()) {
	if russian.Load() {
		return func() {}
	}
	var wg sync.WaitGroup
	var closers []*os.File
	for _, f := range []**os.File{&os.Stdout, &os.Stderr} {
		r, w, err := os.Pipe()
		if err != nil {
			continue
		}
		out := *f
		*f = w
		closers = append(closers, w)
		wg.Add(1)
		go func() {
			defer wg.Done()
			sc := bufio.NewScanner(r)
			for sc.Scan() {
				fmt.Fprintln(out, Tr(sc.Text()))
			}
			io.Copy(out, r) // строка длиннее лимита сканера: дальше без перевода, но труба не встаёт
		}()
	}
	return func() {
		for _, w := range closers {
			w.Close()
		}
		wg.Wait()
	}
}
