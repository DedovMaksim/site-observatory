package notify

import (
 "context"
 "log"
 "os"
 "strings"
 "time"
)

func(t *Telegram) runHostingAlerts(ctx context.Context){
 zone:=strings.TrimSpace(os.Getenv("APP_TIMEZONE"));if zone==""{zone="Europe/Moscow"}
 loc,e:=time.LoadLocation(zone);if e!=nil{loc=time.UTC}
 ticker:=time.NewTicker(5*time.Minute);defer ticker.Stop()
 for{
  if e:=t.DB.QueueHostingAlerts(ctx,time.Now().In(loc),t.UsingRelay());e!=nil&&ctx.Err()==nil{log.Printf("hosting alerts: %v",e)}
  select{case <-ctx.Done():return;case <-ticker.C:}
 }
}
