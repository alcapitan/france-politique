package an

import (
	"fmt"
	"strings"
)

// PhotoURL returns the official Assemblée nationale portrait URL for an actor
// UID (e.g. "PA842105") and legislature number (14..17).
// It returns an empty string if the UID is not a valid "PA<digits>" identifier
// or if the legislature is not positive.
func PhotoURL(uid string, legislature int16) string {
	if legislature <= 0 {
		return ""
	}
	num, ok := strings.CutPrefix(uid, "PA")
	if !ok || num == "" {
		return ""
	}
	for i := 0; i < len(num); i++ {
		if num[i] < '0' || num[i] > '9' {
			return ""
		}
	}
	return fmt.Sprintf("https://www.assemblee-nationale.fr/dyn/static/tribun/%d/photos/%s.jpg", legislature, num)
}
