package storage

import (
 "context"
 "database/sql"
 "errors"
 "path/filepath"
 "testing"
 "time"
)

// Mute notifications, not the underlying check and incident lifecycle.
func TestMutedAvailabilityAndSlowNotificationsKeepMonitoring(t *testing.T) {
 db,err:=Open(filepath.Join(t.TempDir(),"regression.db"));if err!=nil{t.Fatal(err)}
 defer db.Close()
 ctx:=context.Background()
 id,err:=db.CreateMonitor("Example","https://example.com",60,10,true);if err!=nil{t.Fatal(err)}
 s:=TelegramSettings{Enabled:true,NotifyDown:false,NotifyUp:true}
 p,err:=db.GetNotificationPreferences();if err!=nil{t.Fatal(err)}
 p.Slow=false
 if err=db.SaveTelegramPreferences(s,p);err!=nil{t.Fatal(err)}
 stamp:=time.Now().UTC().Add(-time.Hour)
 record:=func(ok bool,ms int64,n int){
  t.Helper()
  for i:=0;i<n;i++{
   stamp=stamp.Add(time.Second)
   c:=Check{CheckedAt:stamp.Format(time.RFC3339),Success:ok,Latency:ms,Code:200}
   if !ok{c.Code=0;c.Error="timeout"}
   if e:=db.Record(ctx,id,c);e!=nil{t.Fatal(e)}
  }
 }
 count:=func(want int){
  t.Helper()
  var n int
  if e:=db.QueryRow("SELECT COUNT(*) FROM telegram_outbox").Scan(&n);e!=nil||n!=want{t.Fatalf("outbox=%d want=%d err=%v",n,want,e)}
 }
 expectStatus:=func(status string,slow bool){
  t.Helper()
  m,e:=db.Monitor(id)
  if e!=nil||m.Status!=status||m.Slow!=slow{t.Fatalf("monitor (%s, slow=%v): %+v %v",status,slow,m,e)}
 }
 record(true,100,2)
 record(false,0,3)
 expectStatus("DOWN",false)
 count(0)
 incidents,e:=db.Incidents(id,10)
 if e!=nil||len(incidents)!=1||incidents[0].EndedAt!=""{t.Fatalf("open incident: %+v %v",incidents,e)}
 record(true,100,2)
 expectStatus("UP",false)
 count(1)
 incidents,e=db.Incidents(id,10)
 if e!=nil||len(incidents)!=1||incidents[0].EndedAt==""{t.Fatalf("closed incident: %+v %v",incidents,e)}
 recovered,e:=db.NextDeliverableTelegramMessage(ctx)
 if e!=nil||recovered.Category!=NotificationUp{t.Fatalf("recovery: %+v %v",recovered,e)}
 if e=db.MarkTelegramSent(ctx,recovered.ID);e!=nil{t.Fatal(e)}
 record(true,7000,3)
 expectStatus("UP",true)
 count(0)
 var critical int
 if e=db.QueryRow("SELECT active FROM critical_slow_monitoring WHERE monitor_id=?",id).Scan(&critical);e!=nil||critical!=1{t.Fatalf("critical slow state: %d %v",critical,e)}
 record(true,100,2)
 expectStatus("UP",false)
 count(0)
 p.Slow=true
 s.NotifyDown=true
 s.NotifyUp=false
 if err=db.SaveTelegramPreferences(s,p);err!=nil{t.Fatal(err)}
 record(false,0,3)
 count(1)
 record(true,100,2)
 count(1)
 record(true,7000,3)
 record(true,100,2)
 count(3)
 // All observations were recorded, regardless of notification preferences.
 checks,e:=db.Checks(id,100)
 if e!=nil||len(checks)!=22{t.Fatalf("check history: %d %v",len(checks),e)}
 for _,category:=range []NotificationCategory{NotificationDown,NotificationSlow,NotificationSlow}{
  msg,e:=db.NextDeliverableTelegramMessage(ctx)
  if e!=nil||msg.Category!=category{t.Fatalf("expected %s: %+v %v",category,msg,e)}
  if e=db.MarkTelegramSent(ctx,msg.ID);e!=nil{t.Fatal(e)}
 }
 if _,e=db.NextDeliverableTelegramMessage(ctx);!errors.Is(e,sql.ErrNoRows){t.Fatalf("unexpected queue: %v",e)}
}
