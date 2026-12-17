package web

import (
 "html/template"
 "net/http/httptest"
 "net/url"
 "path/filepath"
 "strings"
 "testing"

 "example.com/site-observatory/internal/notify"
 "example.com/site-observatory/internal/storage"
)

func TestRelaySettingsHideDirectCredentials(t *testing.T) {
 t.Setenv("RELAY_URL","https://example.org/relay")
 t.Setenv("RELAY_SECRET","test-secret")
 dir:=t.TempDir()
 db,err:=storage.Open(filepath.Join(dir,"test.db"))
 if err!=nil {t.Fatal(err)}
 defer db.Close()
 n,err:=notify.New(db,dir)
 if err!=nil {t.Fatal(err)}
 token,err:=n.Encrypt("123:sample")
 if err!=nil {t.Fatal(err)}
 old:=storage.TelegramSettings{Enabled:true,ChatID:"-123",EncryptedToken:token}
 if err=db.SaveTelegram(old);err!=nil {t.Fatal(err)}
 s:=&Server{DB:db,Notify:n}
 got,err:=s.telegramView("Settings","","")
 if err!=nil {t.Fatal(err)}
 tmpl,err:=template.New("base").Funcs(pageTemplateFuncs()).ParseFS(assets,"templates/*.html")
 if err!=nil {t.Fatal(err)}
 var out strings.Builder
 if err=tmpl.ExecuteTemplate(&out,"settings.html",got);err!=nil {t.Fatal(err)}
 s.templates=tmpl
 req:=httptest.NewRequest("POST","/settings/telegram",nil)
 req.PostForm=url.Values{"enabled":{"on"},"notify_down":{"on"},"chat_id":{"invalid"},"bot_token":{"invalid"}}
 w:=httptest.NewRecorder()
 s.saveTelegram(w,req)
 if w.Code!=200 {t.Fatalf("save status %d",w.Code)}
 saved,err:=db.GetTelegram()
 if err!=nil {t.Fatal(err)}
 if saved.ChatID!=old.ChatID || saved.EncryptedToken!=old.EncryptedToken || !saved.NotifyDown {t.Fatal("relay save lost direct credentials or flags")}
 if strings.Contains(out.String(),"name=\"bot_token\"") || strings.Contains(out.String(),"name=\"chat_id\"") {t.Fatal("direct credentials visible in relay mode")}
}

func TestNotificationSettingsFormSavesAllCategories(t *testing.T) {
 t.Setenv("RELAY_URL","https://example.org/relay")
 t.Setenv("RELAY_SECRET","test-secret")
 dir:=t.TempDir()
 db,err:=storage.Open(filepath.Join(dir,"test.db"));if err!=nil{t.Fatal(err)}
 defer db.Close()
 n,err:=notify.New(db,dir);if err!=nil{t.Fatal(err)}
 token,err:=n.Encrypt("123:sample");if err!=nil{t.Fatal(err)}
 old:=storage.TelegramSettings{Enabled:true,NotifyDown:true,NotifyUp:true,ChatID:"-123",EncryptedToken:token}
 if err=db.SaveTelegram(old);err!=nil{t.Fatal(err)}
 tmpl,err:=template.New("base").Funcs(pageTemplateFuncs()).ParseFS(assets,"templates/*.html");if err!=nil{t.Fatal(err)}
 s:=&Server{DB:db,Notify:n,templates:tmpl}
 submit:=func(values url.Values)*httptest.ResponseRecorder{
  t.Helper()
  req:=httptest.NewRequest("POST","/settings/telegram",nil)
  req.PostForm=values
  w:=httptest.NewRecorder()
  s.saveTelegram(w,req)
  if w.Code!=200{t.Fatalf("save status %d: %s",w.Code,w.Body.String())}
  return w
 }
 // The master switch is absent (unchecked), but selections are preserved.
 w:=submit(url.Values{
  "notification_preferences_present":{"1"},
  "notify_down":{"on"},"notify_domain":{"on"},"notify_robots":{"on"},"notify_daily_report":{"on"},
  "chat_id":{"invalid"},"bot_token":{"invalid"},
 })
 want:=storage.NotificationPreferences{Domain:true,Robots:true,DailyReport:true}
 if got,e:=db.GetNotificationPreferences();e!=nil||got!=want{t.Fatalf("preferences: %+v %v",got,e)}
 settings,e:=db.GetTelegram()
 if e!=nil||settings.Enabled||!settings.NotifyDown||settings.NotifyUp||settings.ChatID!=old.ChatID||settings.EncryptedToken!=old.EncryptedToken{t.Fatalf("telegram settings mismatch: %v",e)}
 html:=w.Body.String()
 for _,name:=range []string{"notify_down","notify_domain","notify_robots","notify_daily_report"}{
  if !strings.Contains(html,`name="`+name+`" checked`){t.Errorf("selected checkbox not rendered: %s",name)}
 }
 for _,name:=range []string{"enabled","notify_up","notify_slow","notify_hosting","notify_sitemap","notify_pages"}{
  if !strings.Contains(html,`name="`+name+`"`)||strings.Contains(html,`name="`+name+`" checked`){t.Errorf("unchecked checkbox not rendered: %s",name)}
 }
 // A legacy form submission may change the original settings only.
 submit(url.Values{"enabled":{"on"},"notify_down":{"on"}})
 if got,e:=db.GetNotificationPreferences();e!=nil||got!=want{t.Fatalf("legacy submission reset preferences: %+v %v",got,e)}
 // All category checkboxes can be off.
 submit(url.Values{"notification_preferences_present":{"1"}})
 if got,e:=db.GetNotificationPreferences();e!=nil||got!=(storage.NotificationPreferences{}){t.Fatalf("all unchecked: %+v %v",got,e)}
}

func TestDirectNotificationFormValidationDoesNotPartiallySave(t *testing.T) {
 t.Setenv("RELAY_URL","")
 t.Setenv("RELAY_SECRET","")
 dir:=t.TempDir()
 db,err:=storage.Open(filepath.Join(dir,"test.db"));if err!=nil{t.Fatal(err)}
 defer db.Close()
 n,err:=notify.New(db,dir);if err!=nil{t.Fatal(err)}
 token,err:=n.Encrypt("123:sample");if err!=nil{t.Fatal(err)}
 old:=storage.TelegramSettings{Enabled:true,NotifyDown:true,NotifyUp:true,ChatID:"-123",EncryptedToken:token}
 original:=storage.NotificationPreferences{Domain:true,Pages:true}
 if err=db.SaveTelegramPreferences(old,original);err!=nil{t.Fatal(err)}
 tmpl,err:=template.New("base").Funcs(pageTemplateFuncs()).ParseFS(assets,"templates/*.html");if err!=nil{t.Fatal(err)}
 s:=&Server{DB:db,Notify:n,templates:tmpl}
 submit:=func(chat,bot string,want int){
  t.Helper()
  req:=httptest.NewRequest("POST","/settings/telegram",nil)
  req.PostForm=url.Values{"notification_preferences_present":{"1"},"enabled":{"on"},"notify_robots":{"on"},"chat_id":{chat},"bot_token":{bot}}
  w:=httptest.NewRecorder()
  s.saveTelegram(w,req)
  if w.Code!=want{t.Fatalf("status %d want %d",w.Code,want)}
  if strings.Contains(w.Body.String(),token)||strings.Contains(w.Body.String(),"123:sample"){t.Fatal("bot credential leaked")}
 }
 submit("invalid","",400)
 submit("-123","invalid",400)
 if got,e:=db.GetTelegram();e!=nil||got!=old{t.Fatalf("invalid form changed Telegram settings: %v",e)}
 if got,e:=db.GetNotificationPreferences();e!=nil||got!=original{t.Fatalf("invalid form changed preferences: %+v %v",got,e)}
 submit("-123","",200)
 got,e:=db.GetTelegram()
 if e!=nil||got.EncryptedToken!=token||got.ChatID!="-123"||!got.Enabled||got.NotifyDown||got.NotifyUp{t.Fatalf("valid save did not preserve existing credentials: %v",e)}
 if got,e:=db.GetNotificationPreferences();e!=nil||got!=(storage.NotificationPreferences{Robots:true}){t.Fatalf("saved preferences: %+v %v",got,e)}
}
