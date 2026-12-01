package storage

import (
 "context"
 "path/filepath"
 "strings"
 "testing"
 "time"
)

func TestSlowMonitoringLifecycle(t *testing.T){
 db,e:=Open(filepath.Join(t.TempDir(),"test.db"));if e!=nil{t.Fatal(e)};defer db.Close()
 if e=db.SaveTelegram(TelegramSettings{Enabled:true});e!=nil{t.Fatal(e)}
 id,e:=db.CreateMonitor("Example","https://example.com",60,10,true);if e!=nil{t.Fatal(e)}
 ctx:=context.Background()
 record:=func(ms int64){t.Helper();if e:=db.Record(ctx,id,Check{CheckedAt:time.Now().UTC().Format(time.RFC3339),Success:true,Code:200,Latency:ms});e!=nil{t.Fatal(e)}}
 count:=func(want int){t.Helper();var n int;if e:=db.QueryRow("SELECT COUNT(*) FROM telegram_outbox").Scan(&n);e!=nil||n!=want{t.Fatalf("queue %d want %d: %v",n,want,e)}}
 record(2100);record(2200);count(0);record(2300);count(1);record(2400);count(1)
 m,e:=db.Monitor(id);if e!=nil||!m.Slow||m.Status!="UP"||m.SlowThreshold!=2000{t.Fatalf("monitor %+v %v",m,e)}
 record(2000);count(1);record(1000);count(2)
 m,e=db.Monitor(id);if e!=nil||m.Slow{t.Fatalf("monitor %+v %v",m,e)}
 msg,e:=db.NextTelegramMessage(ctx);if e!=nil||!strings.Contains(msg.Text,"медленно"){t.Fatalf("message %+v %v",msg,e)}
 if e=db.UpdateMonitor(id,"Example","https://example.com",60,10,true,0);e!=nil{t.Fatal(e)}
 for i:=0;i<4;i++{record(5000)};count(2)
}
