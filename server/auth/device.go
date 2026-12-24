package auth

import (
	"cmp"
	"strings"
	"time"
	"uuid"

	"github.com/azrila-com/zehin-ai/server/db"
)

type Device struct {
	ID         uuid.UUID `json:"id"`
	Name       string    `json:"name" example:"Chrome on macOS"`
	Current    bool      `json:"current" doc:"True for the device that made this request"`
	SignedInAt time.Time `json:"signedInAt"`
	LastSeenAt time.Time `json:"lastSeenAt"`
}

type mark struct{ text, name string }

var browsers = []mark{
	{"ZehinDesktop/", "Desktop app"},
	{"Edg", "Edge"},
	{"OPR/", "Opera"},
	{"Firefox/", "Firefox"},
	{"FxiOS/", "Firefox"},
	{"CriOS/", "Chrome"},
	{"Chrome/", "Chrome"},
	{"Safari/", "Safari"},
}

var systems = []mark{
	{"iPhone", "iPhone"},
	{"iPad", "iPad"},
	{"Android", "Android"},
	{"Macintosh", "macOS"},
	{"Windows", "Windows"},
	{"Linux", "Linux"},
}

func present(device db.Device, current bool) Device {
	return Device{
		ID:         device.ID,
		Name:       deviceName(device.UserAgent),
		Current:    current,
		SignedInAt: device.CreatedAt,
		LastSeenAt: device.LastSeenAt,
	}
}

func deviceName(userAgent string) string {
	browser := find(browsers, userAgent)
	system := find(systems, userAgent)

	if browser == "" || system == "" {
		return cmp.Or(userAgent, "Unknown device")
	}

	return browser + " on " + system
}

func find(marks []mark, userAgent string) string {
	for _, mark := range marks {
		if strings.Contains(userAgent, mark.text) {
			return mark.name
		}
	}

	return ""
}
