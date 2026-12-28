package reveal

import (
	"regexp"
	"strings"

	"github.com/navingamage/facedown/internal/message"
)

var (
	aboutTime  = regexp.MustCompile(`(?i)\b(appointment|session|visit|meeting|hearing|interview|remind\w*|tomorrow|today|scan|check-?in)\b`)
	aboutMoney = regexp.MustCompile(`(?i)\b(pay\w*|balance|overdue|due|debt|loan|bill|invoice|rent|refund)\b`)
	aboutCode  = regexp.MustCompile(`(?i)\b(code|passcode|otp|pin)\b`)
	whenName   = regexp.MustCompile(`time|date|day|when|hour`)
)

// instead offers wording that does the same job. It keeps the time, since that
// is what a reminder is for, and leaves the rest until the phone is unlocked.
func instead(m *message.Message, fs []Finding) string {
	all := strings.Join([]string{m.Title, m.Subtitle, m.Subject, m.Body, m.Preheader}, " ")
	onlyName := true
	for _, f := range fs {
		onlyName = onlyName && f.Always
	}
	if onlyName {
		return "" // the words are fine, and the name is dealt with separately
	}
	if !m.English() {
		return ""
	}
	where := "Open the app"
	switch m.Channel {
	case message.SMS:
		where = "Reply or call us"
	case message.Email:
		where = "Sign in"
	}
	switch {
	case aboutCode.MatchString(all):
		return where + " to finish signing in."
	case aboutTime.MatchString(all):
		var when []string
		for _, v := range message.Vars(all) {
			if whenName.MatchString(v.Name) && !strings.Contains(strings.Join(when, " "), v.Raw) {
				when = append(when, v.Raw)
			}
		}
		if len(when) == 0 {
			return "This is your reminder. " + where + " for the details."
		}
		return "Reminder: " + strings.Join(when, ", ") + ". " + where + " for the details."
	case aboutMoney.MatchString(all):
		return "There is an update to your account. " + where + " to see it."
	}
	return "You have a new message. " + where + " to read it."
}
