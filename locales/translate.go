package locales

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/i18n"
)

// zh holds the Simplified Chinese messages, keyed by their English source.
// Translations live in zh_*.go files next to this one.
var zh = map[string]string{}

func add(en, cn string) { zh[en] = cn }

// Chinese reports whether the app shows Simplified Chinese.
func Chinese() bool {
	tag := i18n.Locale()
	return tag == "zh-Hans" || strings.HasPrefix(tag, "zh-Hans-")
}

// T returns the message in the app's language. English is the source text,
// so an untranslated message falls back to it.
func T(en string) string {
	if !Chinese() {
		return en
	}
	if s, ok := zh[en]; ok {
		return s
	}
	return en
}

// Tf formats the message T(en) with args.
func Tf(en string, args ...any) string {
	return fmt.Sprintf(T(en), args...)
}

// Plural picks one or many for n, then translates it.
func Plural(n int, one, many string) string {
	if n == 1 {
		return T(one)
	}
	return T(many)
}

// Tn formats a counted message, picking its singular or plural form.
func Tn(n int, one, many string) string {
	if n == 1 {
		return fmt.Sprintf(T(one), n)
	}
	return fmt.Sprintf(T(many), n)
}
