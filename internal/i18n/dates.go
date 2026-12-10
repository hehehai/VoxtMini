package i18n

import (
	"fmt"
	"time"
)

var esMonths = [...]string{
	"", "ene", "feb", "mar", "abr", "may", "jun",
	"jul", "ago", "sep", "oct", "nov", "dic",
}

// DateTime formats a moment for lists and cards in the active language:
// day, month and time, with the year when it is not the current one
// ("Jan 2 15:04" / "Jan 2, 2025 15:04"; "1月2日 15:04" / "2025年1月2日 15:04";
// "2 ene 15:04" / "2 ene 2025 15:04").
func DateTime(t time.Time) string {
	t = t.Local()
	sameYear := t.Year() == time.Now().Year()
	switch Locale() {
	case "zh-Hans":
		if sameYear {
			return fmt.Sprintf("%d月%d日 %s", t.Month(), t.Day(), t.Format("15:04"))
		}
		return fmt.Sprintf("%d年%d月%d日 %s", t.Year(), t.Month(), t.Day(), t.Format("15:04"))
	case "es":
		mon := esMonths[t.Month()]
		if sameYear {
			return fmt.Sprintf("%d %s %s", t.Day(), mon, t.Format("15:04"))
		}
		return fmt.Sprintf("%d %s %d %s", t.Day(), mon, t.Year(), t.Format("15:04"))
	}
	if sameYear {
		return t.Format("Jan 2 15:04")
	}
	return t.Format("Jan 2, 2006 15:04")
}
