package storage

import (
	"fmt"
	"os"
	"strings"
	"time"
	_ "time/tzdata"
)

// Presentation only: original errors and UTC timestamps remain in storage.
func notificationTime(raw string) string {
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return "не удалось определить время проверки"
	}
	zone := strings.TrimSpace(os.Getenv("APP_TIMEZONE"))
	if zone == "" {
		zone = "Europe/Moscow"
	}
	loc, err := time.LoadLocation(zone)
	if err != nil {
		loc = time.UTC
		zone = "UTC"
	}
	label := t.In(loc).Format("UTC-07:00")
	if zone == "Europe/Moscow" {
		label = "МСК"
	}
	return t.In(loc).Format("02.01.2006 в 15:04:05") + " (" + label + ")"
}

func notificationDate(raw string) string {
	t, err := time.Parse("2006-01-02", raw)
	if err != nil {
		return raw
	}
	return t.Format("02.01.2006")
}

func notificationSource(raw string) string {
	switch strings.ToLower(raw) {
	case "manual":
		return "указано вручную"
	case "rdap":
		return "реестр доменов (RDAP)"
	case "whois":
		return "реестр доменов (WHOIS)"
	default:
		return raw
	}
}

func notificationReason(raw string, code int) string {
	if code >= 400 {
		return notificationHTTP(code)
	}
	s := strings.ToLower(raw)
	if i := strings.Index(s, "\": "); i >= 0 {
		s = s[i+3:]
	}
	switch {
	case strings.Contains(s, "tls handshake timeout"):
		return "Не удалось вовремя установить защищённое соединение"
	case strings.Contains(s, "certificate has expired"):
		return "Истёк срок действия SSL-сертификата"
	case strings.Contains(s, "certificate signed by unknown authority"):
		return "SSL-сертификат не является доверенным"
	case strings.Contains(s, "certificate"), strings.Contains(s, "tls:"), strings.Contains(s, "x509:"):
		return "Ошибка SSL/TLS — не удалось проверить или установить защищённое соединение"
	case strings.Contains(s, "no such host"), strings.Contains(s, "target has no addresses"):
		return "Не удалось определить IP-адрес домена"
	case strings.Contains(s, "connection refused"):
		return "Сервер отклонил подключение"
	case strings.Contains(s, "connection reset"), strings.Contains(s, "broken pipe"), s == "eof":
		return "Соединение с сервером неожиданно прервано"
	case strings.Contains(s, "network is unreachable"), strings.Contains(s, "no route to host"):
		return "Сеть или сервер недоступны"
	case strings.Contains(s, "too many redirects"):
		return "Превышено допустимое количество перенаправлений"
	case strings.Contains(s, "target ip address is not allowed"):
		return "Подключение заблокировано правилами безопасности мониторинга"
	case strings.Contains(s, "lookup "):
		return "Ошибка DNS — не удалось получить адрес домена"
	case strings.Contains(s, "dial tcp") && strings.Contains(s, "timeout"):
		return "Превышено время ожидания подключения к серверу"
	case strings.Contains(s, "context deadline exceeded"), strings.Contains(s, "timeout"), strings.Contains(s, "timed out"):
		return "Превышено время ожидания ответа от сайта"
	case strings.Contains(s, "context canceled"):
		return "Проверка была отменена"
	}
	var status int
	if _, err := fmt.Sscanf(s, "http %d", &status); err == nil && status >= 100 && status <= 599 {
		return notificationHTTP(status)
	}
	if code > 0 {
		return notificationHTTP(code)
	}
	return "Не удалось выполнить проверку. Подробности доступны в Site Observatory"
}

func notificationHTTP(code int) string {
	description := map[int]string{
		401: "Требуется авторизация",
		403: "Сервер запретил доступ к странице",
		404: "Страница не найдена",
		408: "Сервер не дождался завершения запроса",
		429: "Превышен лимит запросов к сайту",
		500: "Внутренняя ошибка сервера",
		502: "Ошибка промежуточного сервера",
		503: "Сервис временно недоступен",
		504: "Сервер не дождался ответа от другого сервера",
	}[code]
	if description == "" {
		description = "Получен неожиданный HTTP-статус"
	}
	return fmt.Sprintf("HTTP %d — %s", code, description)
}
