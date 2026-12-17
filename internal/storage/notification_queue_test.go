package storage

import (
 "context"
 "database/sql"
 "errors"
 "path/filepath"
 "testing"
 "time"
)

func TestNotificationQueueSkipsMutedAndPreservesRetry(t *testing.T) {
 db,err:=Open(filepath.Join(t.TempDir(),"queue.db"));if err!=nil{t.Fatal(err)}
 defer db.Close()
 ctx:=context.Background()
 s:=TelegramSettings{Enabled:true,NotifyDown:true,NotifyUp:true}
 if err=db.SaveTelegram(s);err!=nil{t.Fatal(err)}
 prefs,err:=db.GetNotificationPreferences();if err!=nil{t.Fatal(err)}
 past:=time.Now().UTC().Add(-time.Hour).Format(time.RFC3339)
 future:=time.Now().UTC().Add(time.Hour).Format(time.RFC3339)
 for _,row:=range []struct{id int;category NotificationCategory;date string}{
  {1,NotificationSitemap,past},{2,NotificationRobots,past},
  {3,NotificationSitemap,future},{4,NotificationLegacy,past},
  {5,NotificationCategory("unknown"),past},
 }{
  if _,err=db.Exec("INSERT INTO telegram_outbox(id,message,attempts,next_attempt_at,category) VALUES(?,'test',4,?,?)",row.id,row.date,row.category);err!=nil{t.Fatal(err)}
 }
 prefs.Sitemap=false
 if err=db.SaveNotificationPreferences(prefs);err!=nil{t.Fatal(err)}
 next:=func(want int64){
  t.Helper()
  got,e:=db.NextDeliverableTelegramMessage(ctx)
  if want==0{
   if !errors.Is(e,sql.ErrNoRows){t.Fatalf("expected no deliverable, got %+v %v",got,e)}
  }else if e!=nil||got.ID!=want||got.Attempts!=4{t.Fatalf("wanted %d: %+v %v",want,got,e)}
 }
 next(2)
 if err=db.MarkTelegramSent(ctx,2);err!=nil{t.Fatal(err)}
 next(0)
 var at string;var attempts int
 if err=db.QueryRow("SELECT next_attempt_at,attempts FROM telegram_outbox WHERE id=1").Scan(&at,&attempts);err!=nil||at!=past||attempts!=4{t.Fatalf("paused retry modified: %s %d %v",at,attempts,err)}
 prefs.Sitemap=true
 if err=db.SaveNotificationPreferences(prefs);err!=nil{t.Fatal(err)}
 s.Enabled=false
 if err=db.SaveTelegram(s);err!=nil{t.Fatal(err)}
 next(0)
 s.Enabled=true
 if err=db.SaveTelegram(s);err!=nil{t.Fatal(err)}
 next(1)
 if err=db.MarkTelegramSent(ctx,1);err!=nil{t.Fatal(err)}
 next(4)
 if err=db.MarkTelegramSent(ctx,4);err!=nil{t.Fatal(err)}
 next(0)
}

func TestLegacyNotificationClassificationPreservesQueue(t *testing.T) {
 path:=filepath.Join(t.TempDir(),"legacy.db")
 db,err:=Open(path);if err!=nil{t.Fatal(err)}
 cases:=[]struct{message string;category NotificationCategory}{
  {"🔴 Сайт недоступен: Example",NotificationDown},
  {"⚠️ Возможный массовый сбой — продолжение",NotificationDown},
  {"🟢 Сайт восстановлен: Example",NotificationUp},
  {"🟠 Критическое замедление: Example",NotificationSlow},
  {"🟢 Скорость ответа восстановлена после критического замедления: Example",NotificationSlow},
  {"⚠️ До окончания регистрации домена example.com осталось 7 дн.",NotificationDomain},
  {"🔴 Срок регистрации домена example.com наступил или прошёл.",NotificationDomain},
  {"🟡 Site Observatory — хостинг\nExample",NotificationHosting},
  {"🔴 Sitemap недоступен: Example",NotificationSitemap},
  {"⚠️ Из sitemap исчезло много URL: Example",NotificationSitemap},
  {"🟢 Sitemap снова доступен: Example",NotificationSitemap},
  {"⚠️ Опасное правило в robots.txt: Example",NotificationRobots},
  {"ℹ️ Изменились директивы Sitemap в robots.txt: Example",NotificationRobots},
  {"🟢 robots.txt снова доступен: Example",NotificationRobots},
  {"🔴 Критическая SEO-проблема подтверждена",NotificationPages},
  {"🟠 Высокая SEO-проблема подтверждена",NotificationPages},
  {"🟢 Site Observatory: SEO-проблема устранена",NotificationPages},
  {"📊 Site Observatory — ежедневный отчёт",NotificationDailyReport},
  {"📊 Site Observatory — продолжение отчёта",NotificationLegacy},
  {"unknown",NotificationLegacy},
 }
 for i,tc:=range cases{
  if _,err=db.Exec("INSERT INTO telegram_outbox(id,message,attempts,next_attempt_at) VALUES(?,?,3,'2020-01-01T00:00:00Z')",i+1,tc.message);err!=nil{db.Close();t.Fatal(err)}
 }
 if err=db.Close();err!=nil{t.Fatal(err)}
 db,err=Open(path);if err!=nil{t.Fatal(err)}
 defer db.Close()
 if err=db.MigrateTelegram();err!=nil{t.Fatal(err)}
 for i,tc:=range cases{
  var msg,date string;var attempts int;var category NotificationCategory
  if err=db.QueryRow("SELECT message,attempts,next_attempt_at,category FROM telegram_outbox WHERE id=?",i+1).Scan(&msg,&attempts,&date,&category);err!=nil||msg!=tc.message||attempts!=3||date!="2020-01-01T00:00:00Z"||category!=tc.category{t.Fatalf("row %d: %s %s %d %s %v",i,msg,category,attempts,date,err)}
 }
}
