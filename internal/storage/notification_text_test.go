package storage

import (
	"strings"
	"testing"
)

func TestNotificationTime(t *testing.T) {
	t.Setenv("APP_TIMEZONE", "")
	if got := notificationTime("2026-11-30T08:20:51Z"); got != "30.11.2026 в 11:20:51 (МСК)" {
		t.Fatal(got)
	}
	t.Setenv("APP_TIMEZONE", "UTC")
	if got := notificationTime("2026-11-30T23:59:59Z"); got != "30.11.2026 в 23:59:59 (UTC+00:00)" {
		t.Fatal(got)
	}
	t.Setenv("APP_TIMEZONE", "invalid/zone")
	if got := notificationTime("2026-11-30T08:20:51Z"); !strings.Contains(got, "08:20:51 (UTC+00:00)") {
		t.Fatal(got)
	}
}

func TestNotificationReason(t *testing.T) {
	for _, tc := range []struct{ raw string; code int; want string }{
		{`Get "https://example.com/": context deadline exceeded`, 0, "Превышено время ожидания ответа от сайта"},
		{"dial tcp: lookup example.com: no such host", 0, "Не удалось определить IP-адрес домена"},
		{"dial tcp: connection refused", 0, "Сервер отклонил подключение"},
		{"net/http: TLS handshake timeout", 0, "Не удалось вовремя установить защищённое соединение"},
		{"HTTP 403", 403, "HTTP 403 — Сервер запретил доступ к странице"},
		{"unexpected error", 0, "Подробности доступны в Site Observatory"},
	} {
		if got := notificationReason(tc.raw, tc.code); !strings.Contains(got, tc.want) {
			t.Errorf("%q: got %q; want %q", tc.raw, got, tc.want)
		}
	}
}
