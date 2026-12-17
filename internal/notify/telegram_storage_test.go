package notify

import (
 "context"
 "encoding/json"
 "net/http"
 "net/http/httptest"
 "path/filepath"
 "sync/atomic"
 "testing"
 "time"

 "example.com/site-observatory/internal/storage"
)

func TestTelegramStorageFailureDoesNotResend(t *testing.T){
 for _,tc:=range []struct{name,trigger string;status int}{
  {"ack","DELETE",200},
  {"retry","UPDATE",503},
 }{
  t.Run(tc.name,func(t *testing.T){
   db,e:=storage.Open(filepath.Join(t.TempDir(),"test.db"));if e!=nil{t.Fatal(e)};defer db.Close()
   if e=db.SaveTelegram(storage.TelegramSettings{Enabled:true});e!=nil{t.Fatal(e)}
   for _,msg:=range []string{"first","second"}{
    if _,e=db.Exec("INSERT INTO telegram_outbox(message,next_attempt_at,category) VALUES(?,?,'slow')",msg,time.Now().Add(-time.Hour).UTC().Format(time.RFC3339));e!=nil{t.Fatal(e)}
   }
   if _,e=db.Exec("CREATE TRIGGER fail_write BEFORE "+tc.trigger+" ON telegram_outbox BEGIN SELECT RAISE(ABORT,'simulated storage failure'); END");e!=nil{t.Fatal(e)}
   var calls atomic.Int32
   server:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){calls.Add(1);w.WriteHeader(tc.status)}))
   defer server.Close()
   tg:=&Telegram{DB:db,client:server.Client(),relayURL:server.URL,relaySecret:"test"}
   ctx:=context.Background()
   tg.process(ctx)
   if calls.Load()!=1||tg.storageRetryAt.IsZero(){t.Fatal("worker did not pause")}
   tg.process(ctx)
   tg.storageRetryAt=time.Time{}
   tg.process(ctx)
   if calls.Load()!=1{t.Fatal("network send repeated while storage unavailable")}
   if _,e=db.Exec("DROP TRIGGER fail_write");e!=nil{t.Fatal(e)}
   tg.storageRetryAt=time.Time{}
   tg.process(ctx)
   if calls.Load()!=1{t.Fatal("recovery attempted another network send")}
   var count int
   if e=db.QueryRow("SELECT COUNT(*) FROM telegram_outbox").Scan(&count);e!=nil{t.Fatal(e)}
   want:=2;if tc.status==200{want=1}
   if count!=want{t.Fatalf("queue size %d want %d",count,want)}
   if tc.status!=200{
    var attempts int
    if e=db.QueryRow("SELECT attempts FROM telegram_outbox WHERE message='first'").Scan(&attempts);e!=nil||attempts!=1{t.Fatalf("retry not persisted: %d %v",attempts,e)}
   }
   tg.process(ctx)
   if calls.Load()!=2{t.Fatal("worker did not resume")}
  })
 }
}

func TestTelegramWorkerHonorsCategoryPreferences(t *testing.T) {
 db,e:=storage.Open(filepath.Join(t.TempDir(),"test.db"));if e!=nil{t.Fatal(e)}
 defer db.Close()
 s:=storage.TelegramSettings{Enabled:true,NotifyDown:true,NotifyUp:true}
 if e=db.SaveTelegram(s);e!=nil{t.Fatal(e)}
 prefs,e:=db.GetNotificationPreferences();if e!=nil{t.Fatal(e)}
 for _,row:=range []struct{category,message string}{{"sitemap","muted"},{"robots","allowed"}}{
  if _,e=db.Exec("INSERT INTO telegram_outbox(category,message,next_attempt_at) VALUES(?,?,?)",row.category,row.message,time.Now().UTC().Add(-time.Hour).Format(time.RFC3339));e!=nil{t.Fatal(e)}
 }
 received:=make(chan string,10)
 server:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  var body struct{Text string `json:"text"`}
  if e:=json.NewDecoder(r.Body).Decode(&body);e!=nil{w.WriteHeader(400);return}
  received<-body.Text
  w.WriteHeader(200)
 }))
 defer server.Close()
 tg:=&Telegram{DB:db,client:server.Client(),relayURL:server.URL,relaySecret:"test"}
 ctx:=context.Background()
 prefs.Sitemap=false
 if e=db.SaveNotificationPreferences(prefs);e!=nil{t.Fatal(e)}
 check:=func(want string){
  t.Helper()
  tg.process(ctx)
  select{
  case got:=<-received:
   if got!=want{t.Fatalf("sent %q want %q",got,want)}
  default:
   if want!=""{t.Fatalf("expected %q",want)}
  }
 }
 check("allowed")
 check("")
 var attempts int
 if e=db.QueryRow("SELECT attempts FROM telegram_outbox WHERE message='muted'").Scan(&attempts);e!=nil||attempts!=0{t.Fatalf("muted message retried: %d %v",attempts,e)}
 prefs.Sitemap=true
 if e=db.SaveNotificationPreferences(prefs);e!=nil{t.Fatal(e)}
 s.Enabled=false
 if e=db.SaveTelegram(s);e!=nil{t.Fatal(e)}
 check("")
 s.Enabled=true
 if e=db.SaveTelegram(s);e!=nil{t.Fatal(e)}
 check("muted")
 check("")
}

func TestDirectTelegramPreferencesSurviveRestartAndManualTest(t *testing.T) {
 t.Setenv("RELAY_URL","")
 t.Setenv("RELAY_SECRET","")
 dir:=t.TempDir()
 path:=filepath.Join(dir,"test.db")
 db,e:=storage.Open(path);if e!=nil{t.Fatal(e)}
 t.Cleanup(func(){db.Close()})
 tg,e:=New(db,dir);if e!=nil{t.Fatal(e)}
 token,e:=tg.Encrypt("123:local_test");if e!=nil{t.Fatal(e)}
 s:=storage.TelegramSettings{Enabled:true,NotifyDown:true,NotifyUp:true,ChatID:"123",EncryptedToken:token}
 p,e:=db.GetNotificationPreferences();if e!=nil{t.Fatal(e)}
 p.DailyReport=false
 if e=db.SaveTelegramPreferences(s,p);e!=nil{t.Fatal(e)}
 for _,row:=range []struct{category,message string}{{"daily_report","paused"},{"hosting","allowed"}}{
  if _,e=db.Exec("INSERT INTO telegram_outbox(category,message,next_attempt_at) VALUES(?,?,?)",row.category,row.message,time.Now().UTC().Add(-time.Hour).Format(time.RFC3339));e!=nil{t.Fatal(e)}
 }
 if e=db.Close();e!=nil{t.Fatal(e)}
 db,e=storage.Open(path);if e!=nil{t.Fatal(e)}
 tg,e=New(db,dir);if e!=nil{t.Fatal(e)}
 received:=make(chan string,10)
 server:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  var body struct{ChatID string `json:"chat_id"`;Text string `json:"text"`}
  if e:=json.NewDecoder(r.Body).Decode(&body);e!=nil||body.ChatID!="123"{w.WriteHeader(400);return}
  received<-body.Text
  w.Header().Set("Content-Type","application/json")
  _,_=w.Write([]byte(`{"ok":true}`))
 }))
 defer server.Close()
 tg.client=server.Client()
 tg.apiURL=server.URL
 ctx:=context.Background()
 expect:=func(want string){
  t.Helper()
  select{
  case got:=<-received:
   if got!=want{t.Fatalf("sent %q want %q",got,want)}
  default:
   if want!=""{t.Fatalf("expected %q",want)}
  }
 }
 tg.process(ctx);expect("allowed")
 tg.process(ctx);expect("")
 s.Enabled=false
 if e=db.SaveTelegram(s);e!=nil{t.Fatal(e)}
 if e=tg.Test(ctx);e!=nil{t.Fatal(e)}
 expect("✅ Site Observatory: тестовое уведомление успешно отправлено.")
 tg.process(ctx);expect("")
 p.DailyReport=true
 s.Enabled=true
 if e=db.SaveTelegramPreferences(s,p);e!=nil{t.Fatal(e)}
 tg.process(ctx);expect("paused")
 tg.process(ctx);expect("")
}
