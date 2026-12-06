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
 record(2100);record(2200);count(0);record(2300);count(0);record(2400);count(0)
 m,e:=db.Monitor(id);if e!=nil||!m.Slow||m.Status!="UP"||m.SlowThreshold!=2000{t.Fatalf("monitor %+v %v",m,e)}
 record(2000);count(0);record(1000);count(0)
 m,e=db.Monitor(id);if e!=nil||m.Slow{t.Fatalf("monitor %+v %v",m,e)}
 record(6000);record(6200);count(0);record(3000);record(6000);record(6500);count(0);record(7000);count(1);record(9000);count(1)
 record(2000);count(1);record(1000);count(2)
 msg,e:=db.NextTelegramMessage(ctx);if e!=nil||!strings.Contains(msg.Text,"Критическое замедление"){t.Fatalf("message %+v %v",msg,e)}
 if e=db.UpdateMonitor(id,"Example","https://example.com",60,10,true,0);e!=nil{t.Fatal(e)}
 for i:=0;i<4;i++{record(9000)};count(2)
}

func TestSlowHistoryAfterRecovery(t *testing.T){
 db,e:=Open(filepath.Join(t.TempDir(),"history.db"));if e!=nil{t.Fatal(e)};defer db.Close()
 ctx:=context.Background()
 id,e:=db.CreateMonitor("Example","https://example.com",60,10,true,1000);if e!=nil{t.Fatal(e)}
 now:=time.Date(2026,12,6,9,0,0,0,time.UTC)
 for i,ms:=range []int64{1400,1500,1600,3000,3500,4000,900,800}{
  if e=db.Record(ctx,id,Check{CheckedAt:now.Add(time.Duration(i-10)*time.Minute).Format(time.RFC3339),Success:true,Code:200,Latency:ms});e!=nil{t.Fatal(e)}
 }
 if e=db.UpdateMonitor(id,"Example","https://example.com",60,10,true,5000);e!=nil{t.Fatal(e)}
 tx,e:=db.BeginTx(ctx,nil);if e!=nil{t.Fatal(e)};defer tx.Rollback()
 lines,e:=appendSlowHistory(ctx,tx,nil,now.Add(-24*time.Hour).Format(time.RFC3339),now.Format(time.RFC3339));if e!=nil{t.Fatal(e)}
 got:=strings.Join(lines,"\n")
 for _,want:=range []string{"Сайтов с превышением порога: 1","Сайтов с подтверждённым критическим замедлением: 1","максимум 4000 мс; порог 1000 мс; медленных проверок: 6"}{if !strings.Contains(got,want){t.Errorf("missing %q: %s",want,got)}}
}
