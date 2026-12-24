package web

import (
 "time"
	"html/template"
 "example.com/site-observatory/internal/storage"
 "example.com/site-observatory/internal/hostingwatch"
	"bytes"
	"example.com/site-observatory/internal/version"
 "net/http"
 "net/http/httptest"
 "strings"
	"testing"
)

func TestTemplatesParse(t *testing.T) {
	_, err := template.New("base").Funcs(pageTemplateFuncs()).ParseFS(assets, "templates/*.html")
	if err != nil {
		t.Fatal(err)
	}
}

func TestRoutesDoNotConflictWithAPI(t *testing.T) {
 s:=&Server{mux:http.NewServeMux()}
 // Regression: a methodless /api/v1/ overlaps GET / and panics
 // when registered with the Go 1.22+ ServeMux.
 s.routes()
 cases:=[]struct{method,path,want string}{
  {"GET","/","GET /"},
  {"GET","/api/v1/summary","GET /api/v1/"},
  {"GET","/api/v1/monitors","GET /api/v1/"},
  {"POST","/api/v1/summary",""},
 }
 for _,tc:=range cases{
  req:=httptest.NewRequest(tc.method,tc.path,nil)
  _,pattern:=s.mux.Handler(req)
  if pattern!=tc.want{t.Errorf("%s %s: matched %q, want %q",tc.method,tc.path,pattern,tc.want)}
 }
}

func TestFooterCreditsProjectAuthor(t *testing.T) {
  content, err := assets.ReadFile("templates/layout.html")
  if err != nil { t.Fatal(err) }
  footer := string(content)
  if !strings.Contains(footer, "https://maksimdedov.ru/") || !strings.Contains(footer, "Maksim Dedov") {
    t.Fatal("footer is missing project author attribution")
  }
  if !strings.Contains(footer, `rel="noopener noreferrer"`) {
    t.Fatal("external author link needs safe rel attributes")
  }
}

func TestFooterUsesCurrentVersion(t *testing.T) {
	tpl, err := template.New("base").Funcs(pageTemplateFuncs()).ParseFS(assets, "templates/*.html")
	if err != nil { t.Fatal(err) }
	var out bytes.Buffer
	if err := tpl.ExecuteTemplate(&out, "foot", nil); err != nil { t.Fatal(err) }
	if !strings.Contains(out.String(), "Site Observatory "+version.Current+" (beta) · Go + SQLite") {
		t.Fatal("footer must display current application version")
	}
	if strings.Contains(out.String(), "Самостоятельное размещение") {
		t.Fatal("obsolete footer text")
	}
}

func TestHostingDashboardTemplatesExecute(t *testing.T) {
 tpl,err:=template.New("base").Funcs(pageTemplateFuncs()).ParseFS(assets,"templates/*.html")
 if err!=nil{t.Fatal(err)}
 zero:=0.0
 service:=hostingProfileService{HostingService:storage.HostingService{ID:1,AccountID:1,Name:"Shared",Kind:"shared"},KindLabel:"Виртуальный хостинг",Sites:[]hostingProfileSite{{ID:1,Name:"Example",URL:"https://example.com"}},AvailableSites:[]hostingProfileSite{{ID:2,Name:"Other",URL:"https://example.org"}}}
 a:=storage.HostingAccount{ID:1,Provider:"spaceweb",Name:"SpaceWeb",Login:"test"}
 b:=storage.HostingBilling{Connected:true,Days:14}
 for _,tc:=range []struct{page string;v view;want string}{
  {"hosting-dashboard.html",view{CSRF:"test-csrf",HostingAPIAvailable:true,HostingSummary:[]hostingSummary{{Account:a,Billing:b,SpaceWeb:storage.SpaceWebBilling{BonusBalance:&zero},ProfileServices:[]hostingProfileService{service},Sites:1}}},"Управление SpaceWeb API"},
  {"hosting-dashboard.html",view{HostingAPIAvailable:true,HostingSummary:[]hostingSummary{{Account:storage.HostingAccount{ID:2,Provider:"beget",Name:"Beget",Login:"test"}}}},"Управление Beget API"},
  {"hosting-dashboard.html",view{},"Нет аккаунтов"},
  {"hosting-dashboard-matches.html",view{HostingMatchAccount:a,HostingMatchService:1,HostingMatchDone:true,HostingMatches:[]hostingwatch.Match{{ID:2,Name:"Other",Host:"example.org",OtherHosting:true}}},"Есть другие привязки"},
  {"hosting-panel",view{Monitor:storage.Monitor{ID:1},HostingBindings:[]storage.HostingBinding{{Account:a,Service:service.HostingService,Billing:b}}},"Открыть профиль хостинга"},
 }{
  var out bytes.Buffer
  if err:=tpl.ExecuteTemplate(&out,tc.page,tc.v);err!=nil{t.Fatalf("%s: %v",tc.page,err)}
  if !strings.Contains(out.String(),tc.want){t.Fatalf("%s missing %q",tc.page,tc.want)}
  if strings.Contains(out.String(),"%!f("){t.Fatalf("%s malformed money",tc.page)}
 }
}

func TestHostingRoutesAndAuthentication(t *testing.T){
 s:=&Server{mux:http.NewServeMux()}
 s.routes()
 for _,tc:=range []struct{method,path,pattern string}{
  {"GET","/hosting","GET /hosting"},
  {"POST","/hosting/accounts","POST /hosting/accounts"},
  {"POST","/hosting/accounts/1/edit","POST /hosting/accounts/{id}/edit"},
  {"POST","/hosting/accounts/1/delete","POST /hosting/accounts/{id}/delete"},
  {"POST","/hosting/accounts/1/services/delete","POST /hosting/accounts/{id}/services/{action}"},
  {"POST","/hosting/accounts/1/bindings","POST /hosting/accounts/{id}/bindings"},
  {"POST","/hosting/accounts/1/beget","POST /hosting/accounts/{id}/beget"},
  {"POST","/hosting/accounts/1/spaceweb","POST /hosting/accounts/{id}/spaceweb"},
  {"POST","/hosting/accounts/1/regru","POST /hosting/accounts/{id}/regru"},
  {"POST","/hosting/accounts/1/regru-link","POST /hosting/accounts/{id}/regru-link"},
  {"POST","/hosting/accounts/1/matches","POST /hosting/accounts/{id}/matches"},
 }{
  req:=httptest.NewRequest(tc.method,tc.path,nil)
  _,pattern:=s.mux.Handler(req)
  if pattern!=tc.pattern{t.Fatalf("%s: %q want %q",tc.path,pattern,tc.pattern)}
  w:=httptest.NewRecorder()
  s.mux.ServeHTTP(w,req)
  if w.Code!=303||w.Header().Get("Location")!="/login"{t.Fatalf("unauthenticated %s: %d",tc.path,w.Code)}
 }
}

func TestHostingSummarySorting(t *testing.T){
 rows:=[]hostingSummary{
  {Account:storage.HostingAccount{ID:1,Name:"Alpha",Provider:"spaceweb"},Billing:storage.HostingBilling{Connected:true,Days:2,Balance:0},APIState:"Данные устарели",Sites:4},
  {Account:storage.HostingAccount{ID:2,Name:"Beta",Provider:"beget"},Billing:storage.HostingBilling{Connected:true,Days:14,Balance:0},APIState:"Подключён",Sites:2},
  {Account:storage.HostingAccount{ID:3,Name:"Gamma",Provider:"machost"},ManualDate:"2026-12-01",ManualDays:-2,Services:3},
  {Account:storage.HostingAccount{ID:4,Name:"Delta",Provider:"spaceweb"},Billing:storage.HostingBilling{Connected:true,Days:45,Balance:100},APIState:"Подключён",ManualDate:"2026-12-08",ManualDays:5,Sites:1},
 }
 for _,tc:=range []struct{order string;want []int64}{
  {"provider",[]int64{2,3,1,4}},
  {"name",[]int64{1,2,4,3}},
  {"deadline",[]int64{3,4,2,1}},
  {"balance",[]int64{2,4,1,3}},
  {"sites",[]int64{1,2,4,3}},
  {"services",[]int64{3,1,2,4}},
 }{
  got:=append([]hostingSummary(nil),rows...)
  sortHostingSummary(got,tc.order)
  for i,id:=range tc.want{if got[i].Account.ID!=id{t.Fatalf("%s index %d: got %d want %d",tc.order,i,got[i].Account.ID,id)}}
 }
}

func TestHostingStatusColors(t *testing.T){
 for _,tc:=range []struct{days int;class string}{{-1,"domain-critical"},{0,"domain-critical"},{7,"domain-critical"},{8,"domain-warning"},{30,"domain-warning"},{31,"domain-safe"}}{
  if got:=hostingDaysClass(tc.days);got!=tc.class{t.Fatalf("days %d: %s",tc.days,got)}
 }
 for _,tc:=range []struct{row hostingSummary;class,label string}{
  {hostingSummary{},"domain-unknown","Нет сроков"},
  {hostingSummary{ManualDate:"2026-12-01",ManualDays:-2,Attention:true},"domain-critical","Просрочено"},
  {hostingSummary{Billing:storage.HostingBilling{Connected:true,Days:0},APIState:"Данные устарели",Attention:true},"domain-warning","Устаревшие данные"},
  {hostingSummary{APIState:"Ошибка синхронизации",Attention:true},"domain-critical","Ошибка API"},
  {hostingSummary{Billing:storage.HostingBilling{Connected:true,Days:45,Balance:0},APIState:"Подключён"},"domain-safe","Норма"},
 }{
  if tc.row.AttentionClass()!=tc.class||tc.row.AttentionLabel()!=tc.label{t.Fatalf("status: %s %s",tc.row.AttentionClass(),tc.row.AttentionLabel())}
 }
}

func TestHostingCombinedFilters(t *testing.T){
 rows:=[]hostingSummary{
  {Account:storage.HostingAccount{ID:1,Provider:"spaceweb",Name:"Основной",Login:"alpha"},Billing:storage.HostingBilling{Connected:true,Days:14},BlockDate:"2026-12-17",APIState:"Подключён",Attention:true,ProfileServices:[]hostingProfileService{{HostingService:storage.HostingService{Name:"Shared"},Sites:[]hostingProfileSite{{Name:"Example",URL:"https://example.com"}}}}},
  {Account:storage.HostingAccount{ID:2,Provider:"spaceweb",Name:"Резерв"},Billing:storage.HostingBilling{Connected:true,Days:0},APIState:"Данные устарели",Attention:true},
  {Account:storage.HostingAccount{ID:3,Provider:"machost",Name:"Рабочий"},ManualDate:"2026-12-01",ManualDays:-2,Attention:true},
  {Account:storage.HostingAccount{ID:4,Provider:"custom",Name:"Без срока"}},
 }
 for _,tc:=range []struct{filter hostingFilter;want []int64}{
  {hostingFilter{Provider:"spaceweb",Status:"attention",Search:"EXAMPLE.COM"},[]int64{1}},
  {hostingFilter{Search:" АЛЬФА "},nil},
  {hostingFilter{Search:" ALPHA "},[]int64{1}},
  {hostingFilter{Search:"shared"},[]int64{1}},
  {hostingFilter{Status:"critical"},[]int64{3}},
  {hostingFilter{Status:"unknown"},[]int64{2,4}},
  {hostingFilter{Status:"error"},[]int64{2}},
  {hostingFilter{Status:"api"},[]int64{1,2}},
  {hostingFilter{Status:"manual"},[]int64{3,4}},
  {hostingFilter{Provider:"custom",Status:"critical"},nil},
 }{
  got:=filterHostingSummary(rows,tc.filter)
  if len(got)!=len(tc.want){t.Fatalf("%+v: got %d want %d",tc.filter,len(got),len(tc.want))}
  for i,id:=range tc.want{if got[i].Account.ID!=id{t.Fatalf("%+v: got %d want %d",tc.filter,got[i].Account.ID,id)}}
 }
 got:=filterHostingSummary(rows,hostingFilter{Status:"attention"})
 sortHostingSummary(got,"deadline")
 for i,id:=range []int64{3,1,2}{if got[i].Account.ID!=id{t.Fatalf("combined sort: got %d want %d",got[i].Account.ID,id)}}
 if rows[0].Account.ID!=1||rows[1].Account.ID!=2{t.Fatal("original order modified")}
 accounts:=[]storage.HostingAccount{rows[0].Account,rows[1].Account,rows[2].Account,rows[3].Account}
 f:=readHostingFilter(httptest.NewRequest("GET","/hosting?provider=missing&status=invalid&sort=invalid&q=%20alpha%20",nil),accounts)
 if f.Provider!=""||f.Status!=""||f.Sort!="provider"||f.Search!="alpha"||len(f.Providers)!=3{t.Fatalf("invalid filter normalization: %+v",f)}
}

func TestHostingDateFormatting(t *testing.T){
 t.Setenv("APP_TIMEZONE","UTC")
 if got:=hostingDate("2026-12-17");got!="17.12.2026"{t.Fatal(got)}
 if got:=hostingDate("");got!="—"{t.Fatal(got)}
 if got:=hostingTimestamp("2026-12-03T09:30:00Z");got!="03.12.2026 09:30 UTC"{t.Fatal(got)}
 t.Setenv("APP_TIMEZONE","Europe/Moscow")
 if got:=hostingTimestamp("2026-12-03T09:30:00Z");!strings.HasPrefix(got,"03.12.2026 12:30"){t.Fatal(got)}
}

func TestRegruDashboardEmptyAccount(t *testing.T){
 row:=hostingSummary{Account:storage.HostingAccount{ID:1,Provider:"reg.ru",Name:"Test",Login:"test"},Billing:storage.HostingBilling{Connected:true},Regru:storage.RegruBilling{Currency:"RUR",Services:[]storage.RegruService{}},APIState:"Подключён"}
 if _,known:=hostingNearestDays(row);known{t.Fatal("empty REG.RU account has a deadline")}
 if row.AttentionLabel()!="Нет сроков"{t.Fatal(row.AttentionLabel())}
 tpl,e:=template.New("base").Funcs(pageTemplateFuncs()).ParseFS(assets,"templates/*.html")
 if e!=nil{t.Fatal(e)}
 var out bytes.Buffer
 if e=tpl.ExecuteTemplate(&out,"hosting-dashboard.html",view{HostingSummary:[]hostingSummary{row},HostingAPIAvailable:true});e!=nil{t.Fatal(e)}
 for _,s:=range []string{"Управление REG.RU API","Нет услуг хостинга REG.RU","0.00 ₽","Нет сроков","/hosting/accounts/1/regru"}{if !strings.Contains(out.String(),s){t.Errorf("missing %q",s)}}
 row.RegruDeadline="2026-12-10";row.RegruDays=4
 if days,known:=hostingNearestDays(row);!known||days!=4{t.Fatal("REG.RU deadline not selected")}
 row.APIState="Данные устарели"
 if _,known:=hostingNearestDays(row);known{t.Fatal("stale REG.RU deadline accepted")}
}

func TestRegruLinkDisplay(t *testing.T){
 remote:=storage.RegruService{RemoteID:"123",Domain:"example.com",ExpirationDate:"2027-01-15"}
 row:=hostingSummary{Account:storage.HostingAccount{ID:1,Provider:"reg.ru",Name:"Test"},Billing:storage.HostingBilling{Connected:true},APIState:"Подключён",Regru:storage.RegruBilling{Currency:"RUR",Services:[]storage.RegruService{remote}},ProfileServices:[]hostingProfileService{{HostingService:storage.HostingService{ID:5,AccountID:1,Kind:"shared",Name:"Local",ManualExpiry:"2027-02-01",HasDate:true}},{HostingService:storage.HostingService{ID:6,AccountID:1,Kind:"shared",Name:"Other"}}}}
 links:=[]storage.RegruLink{{ServiceID:5,RemoteID:"123"}}
 now,_:=time.Parse("2006-01-02","2027-01-10")
 applyRegruLinks(&row,links,now)
 if !row.RegruHasLinks||row.ProfileServices[0].RegruDays!=5||row.ProfileServices[0].RegruState!="Актуальный срок"||len(row.ProfileServices[1].RegruOptions)!=0{t.Fatal("incorrect mapping")}
 tpl,e:=template.New("base").Funcs(pageTemplateFuncs()).ParseFS(assets,"templates/*.html");if e!=nil{t.Fatal(e)}
 var out bytes.Buffer
 if e=tpl.ExecuteTemplate(&out,"hosting-dashboard.html",view{HostingSummary:[]hostingSummary{row}});e!=nil{t.Fatal(e)}
 for _,s:=range []string{"Соответствие услуги REG.RU","15.01.2027","01.02.2027","Удалить соответствие","/hosting/accounts/1/regru-link"}{if !strings.Contains(out.String(),s){t.Errorf("missing %q",s)}}
 row.Regru.Services=nil
 applyRegruLinks(&row,links,now)
 if !row.Attention||row.ProfileServices[0].RegruState!="Услуга отсутствует в API"{t.Fatal("missing service not flagged")}
}

func TestRegruUniqueSuggestion(t *testing.T){
 now:=time.Now()
 remote:=storage.RegruService{RemoteID:"123",Type:"srv_hosting_ispmgr",ExpirationDate:"2028-07-06"}
 row:=hostingSummary{Account:storage.HostingAccount{ID:1,Provider:"reg.ru",Name:"Test"},Billing:storage.HostingBilling{Connected:true},APIState:"Подключён",Regru:storage.RegruBilling{Currency:"RUR",Services:[]storage.RegruService{remote}},ProfileServices:[]hostingProfileService{{HostingService:storage.HostingService{ID:5,AccountID:1,Kind:"shared",Name:"Local"}}}}
 applyRegruLinks(&row,nil,now)
 if !row.ProfileServices[0].RegruSuggested||row.ProfileServices[0].RegruLink.RemoteID!=""{t.Fatal("expected suggestion without saved link")}
 tpl,e:=template.New("base").Funcs(pageTemplateFuncs()).ParseFS(assets,"templates/*.html");if e!=nil{t.Fatal(e)}
 var out bytes.Buffer
 if e=tpl.ExecuteTemplate(&out,"hosting-dashboard.html",view{HostingSummary:[]hostingSummary{row}});e!=nil{t.Fatal(e)}
 for _,want:=range []string{"Найдено возможное соответствие","Подтвердить соответствие",`value="123" selected`}{if !strings.Contains(out.String(),want){t.Errorf("missing %q",want)}}
 row.APIState="Данные устарели"
 applyRegruLinks(&row,nil,now)
 if row.ProfileServices[0].RegruSuggested{t.Fatal("stale suggestion")}
 row.APIState="Подключён"
 applyRegruLinks(&row,[]storage.RegruLink{{ServiceID:5,RemoteID:"123"}},now)
 if row.ProfileServices[0].RegruSuggested{t.Fatal("already linked suggestion")}
 row.Regru.Services=append(row.Regru.Services,storage.RegruService{RemoteID:"124"})
 applyRegruLinks(&row,nil,now)
 if row.ProfileServices[0].RegruSuggested{t.Fatal("ambiguous remote suggestion")}
 row.Regru.Services=row.Regru.Services[:1]
 row.ProfileServices=append(row.ProfileServices,hostingProfileService{HostingService:storage.HostingService{ID:6,Kind:"shared"}})
 applyRegruLinks(&row,nil,now)
 if row.ProfileServices[0].RegruSuggested||row.ProfileServices[1].RegruSuggested{t.Fatal("ambiguous local suggestion")}
}

func TestRegruImportControls(t *testing.T){
 row:=hostingSummary{Account:storage.HostingAccount{ID:1,Provider:"reg.ru",Name:"Test"},Billing:storage.HostingBilling{Connected:true},APIState:"Подключён",Regru:storage.RegruBilling{Currency:"RUR",Services:[]storage.RegruService{{RemoteID:"123",State:"A",Subtype:"Host-0-0420",ExpirationDate:"2028-07-06"}}}}
 applyRegruLinks(&row,nil,time.Now())
 row.SetupHint=hostingSetupHint(row)
 if len(row.RegruImportOptions)!=1{t.Fatal("missing import option")}
 tpl,e:=template.New("base").Funcs(pageTemplateFuncs()).ParseFS(assets,"templates/*.html");if e!=nil{t.Fatal(e)}
 var out bytes.Buffer
 if e=tpl.ExecuteTemplate(&out,"hosting-dashboard.html",view{HostingSummary:[]hostingSummary{row}});e!=nil{t.Fatal(e)}
 for _,want:=range []string{"Добавить из API","Следующий шаг: добавьте полученные через API услуги.","Активна (A)","Не указан"}{if !strings.Contains(out.String(),want){t.Errorf("missing %q",want)}}
 row.ProfileServices=[]hostingProfileService{{HostingService:storage.HostingService{ID:5,Kind:"shared"}}}
 row.Services=1
 applyRegruLinks(&row,nil,time.Now())
 if len(row.RegruImportOptions)!=0||!row.ProfileServices[0].RegruSuggested{t.Fatal("must map existing local service instead")}
 row.APIState="Данные устарели"
 row.ProfileServices=nil
 applyRegruLinks(&row,nil,time.Now())
 if len(row.RegruImportOptions)!=0{t.Fatal("stale import option")}
}

func TestSpaceWebUnknownDeadlineSummary(t *testing.T){
 row:=hostingSummary{Account:storage.HostingAccount{Provider:"spaceweb"}, Billing:storage.HostingBilling{Connected:true}, APIState:"Подключён"}
 if _,known:=hostingNearestDays(row);known{t.Fatal("missing API forecast treated as expiry")}
 if got:=filterHostingSummary([]hostingSummary{row},hostingFilter{Status:"unknown"});len(got)!=1{t.Fatal("unknown forecast not shown by unknown filter")}
 if got:=filterHostingSummary([]hostingSummary{row},hostingFilter{Status:"critical"});len(got)!=0{t.Fatal("unknown forecast shown as critical")}
 if got:=filterHostingSummary([]hostingSummary{row},hostingFilter{Status:"api"});len(got)!=1{t.Fatal("unknown forecast lost connected API state")}
 row.ManualDate="2026-12-30";row.ManualDays=6
 if days,known:=hostingNearestDays(row);!known||days!=6{t.Fatal("manual deadline not preserved")}
 row.BlockDate="2026-12-24"
 if days,known:=hostingNearestDays(row);!known||days!=0{t.Fatal("real zero-day forecast lost")}
}

func TestSpaceWebMissingStatusDisplay(t *testing.T){
 b:=storage.HostingBilling{Connected:true,Balance:42}
 row:=hostingSummary{Account:storage.HostingAccount{ID:1,Provider:"spaceweb",Name:"client"},Billing:b,SpaceWeb:storage.SpaceWebBilling{HostingBilling:b},APIState:"Подключён"}
 tpl,e:=template.New("base").Funcs(pageTemplateFuncs()).ParseFS(assets,"templates/*.html")
 if e!=nil{t.Fatal(e)}
 var out bytes.Buffer
 if e=tpl.ExecuteTemplate(&out,"hosting-dashboard.html",view{HostingSummary:[]hostingSummary{row},HostingAPIAvailable:true});e!=nil{t.Fatal(e)}
 for _,want:=range []string{"Не сообщён API","42.00 ₽","Нет данных API — используйте ручную дату"}{if !strings.Contains(out.String(),want){t.Fatalf("missing %q",want)}}
 if row.AttentionLabel()!="Нет сроков"{t.Fatal(row.AttentionLabel())}
}
