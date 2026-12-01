package notify

import (
	"context"
	"log"
	"os"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata"
)

func (t *Telegram) runDailyReports(ctx context.Context) {
	enabled := strings.TrimSpace(os.Getenv("DAILY_REPORT_ENABLED"))
	if enabled != "" {
		on, err := strconv.ParseBool(enabled)
		if err != nil {
			log.Print("daily report: invalid DAILY_REPORT_ENABLED; disabled")
			return
		}
		if !on { return }
	}
	zone := strings.TrimSpace(os.Getenv("APP_TIMEZONE"))
	if zone == "" { zone = "Europe/Moscow" }
	loc, err := time.LoadLocation(zone)
	if err != nil { log.Print("daily report: invalid APP_TIMEZONE; using UTC"); loc = time.UTC }
	raw := strings.TrimSpace(os.Getenv("DAILY_REPORT_TIME"))
	if raw == "" { raw = "09:00" }
	at, err := time.Parse("15:04", raw)
	if err != nil || at.Format("15:04") != raw {
		log.Print("daily report: invalid DAILY_REPORT_TIME; disabled")
		return
	}
	tick := time.NewTicker(30 * time.Second)
	defer tick.Stop()
	var queued string
	for {
		now := time.Now().In(loc)
		date := now.Format("2006-01-02")
		if queued != date && now.Hour()*60+now.Minute() >= at.Hour()*60+at.Minute() {
			done, err := t.DB.QueueDailyReport(ctx, now, t.UsingRelay(), os.Getenv("APP_PUBLIC_URL"))
			if err != nil && ctx.Err() == nil { log.Printf("daily report: %v", err) }
			if done { queued = date }
		}
		select {
		case <-ctx.Done(): return
		case <-tick.C:
		}
	}
}
