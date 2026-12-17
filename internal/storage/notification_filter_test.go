package storage

import (
 "context"
 "path/filepath"
 "testing"
 "time"
)

func TestNotificationCategoryFilter(t *testing.T) {
 db,err:=Open(filepath.Join(t.TempDir(),"filter.db"))
 if err!=nil{t.Fatal(err)}
 defer db.Close()
 ctx:=context.Background()
 if err=db.SaveTelegram(TelegramSettings{Enabled:true,NotifyDown:true,NotifyUp:true,ChatID:"123",EncryptedToken:"cipher"});err!=nil{t.Fatal(err)}
 cases:=[]struct{category NotificationCategory; table, column string}{
  {NotificationDown,"telegram_settings","notify_down"},
  {NotificationUp,"telegram_settings","notify_up"},
  {NotificationSlow,"notification_preferences","slow"},
  {NotificationDomain,"notification_preferences","domain"},
  {NotificationHosting,"notification_preferences","hosting"},
  {NotificationSitemap,"notification_preferences","sitemap"},
  {NotificationRobots,"notification_preferences","robots"},
  {NotificationPages,"notification_preferences","pages"},
  {NotificationDailyReport,"notification_preferences","daily_report"},
 }
 queue:=func(category NotificationCategory,want bool){
  t.Helper()
  tx,e:=db.BeginTx(ctx,nil);if e!=nil{t.Fatal(e)}
  defer tx.Rollback()
  got,e:=enqueueNotification(ctx,tx,category,"test",time.Now().UTC().Format(time.RFC3339),true)
  if e!=nil||got!=want{t.Fatalf("category %s queued=%v want=%v err=%v",category,got,want,e)}
  if e=tx.Commit();e!=nil{t.Fatal(e)}
 }
 for _,tc:=range cases{
  if _,err=db.Exec("UPDATE "+tc.table+" SET "+tc.column+"=0 WHERE id=1");err!=nil{t.Fatal(err)}
  queue(tc.category,false)
  for _,other:=range cases{if other.category!=tc.category{queue(other.category,true)}}
  if _,err=db.Exec("UPDATE "+tc.table+" SET "+tc.column+"=1 WHERE id=1");err!=nil{t.Fatal(err)}
  queue(tc.category,true)
 }
 if _,err=db.Exec("UPDATE telegram_settings SET enabled=0 WHERE id=1");err!=nil{t.Fatal(err)}
 for _,tc:=range cases{queue(tc.category,false)}
 if _,err=db.Exec("UPDATE telegram_settings SET enabled=1 WHERE id=1");err!=nil{t.Fatal(err)}
 queue(NotificationLegacy,false)
 queue(NotificationCategory("unknown"),false)
 var n int
 if err=db.QueryRow("SELECT COUNT(*) FROM telegram_outbox WHERE category='legacy'").Scan(&n);err!=nil||n!=0{t.Fatalf("unexpected legacy messages: %d %v",n,err)}
}

func TestSitemapAndRobotsPreferencesIndependent(t *testing.T) {
 db,err:=Open(filepath.Join(t.TempDir(),"independent.db"));if err!=nil{t.Fatal(err)}
 defer db.Close()
 ctx:=context.Background()
 if err=db.SaveTelegram(TelegramSettings{Enabled:true,ChatID:"123",EncryptedToken:"cipher"});err!=nil{t.Fatal(err)}
 id,err:=db.CreateMonitor("Example","https://example.com",60,10,true);if err!=nil{t.Fatal(err)}
 if err=db.ConfigureSitemap(id,true,"https://example.com/sitemap.xml");err!=nil{t.Fatal(err)}
 if err=db.ConfigureRobots(id,true);err!=nil{t.Fatal(err)}
 if _,err=db.Exec("UPDATE notification_preferences SET sitemap=0 WHERE id=1");err!=nil{t.Fatal(err)}
 if err=db.RecordSitemapError(ctx,id,context.DeadlineExceeded);err!=nil{t.Fatal(err)}
 if err=db.RecordRobotsError(ctx,id,context.DeadlineExceeded);err!=nil{t.Fatal(err)}
 msg,err:=db.NextTelegramMessage(ctx)
 if err!=nil||msg.Category!=NotificationRobots{t.Fatalf("robots message: %+v %v",msg,err)}
 state,err:=db.SitemapForMonitor(id)
 if err!=nil||state.Status!="ERROR"{t.Fatalf("sitemap status: %+v %v",state,err)}
 if _,err=db.Exec("UPDATE notification_preferences SET sitemap=1,robots=0 WHERE id=1");err!=nil{t.Fatal(err)}
 if err=db.RecordSitemap(ctx,id,[]string{"https://example.com/"},1);err!=nil{t.Fatal(err)}
 if err=db.RecordRobots(ctx,id,"User-agent: *\nDisallow: /");err!=nil{t.Fatal(err)}
 if err=db.MarkTelegramSent(ctx,msg.ID);err!=nil{t.Fatal(err)}
 msg,err=db.NextTelegramMessage(ctx)
 if err!=nil||msg.Category!=NotificationSitemap{t.Fatalf("sitemap message: %+v %v",msg,err)}
 var count int
 if err=db.QueryRow("SELECT COUNT(*) FROM telegram_outbox").Scan(&count);err!=nil||count!=1{t.Fatalf("outbox: %d %v",count,err)}
}
