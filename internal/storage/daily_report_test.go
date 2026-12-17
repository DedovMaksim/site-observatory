package storage

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf16"
)

func TestDailyReportQueue(t *testing.T){
	ctx:=context.Background()
	path:=filepath.Join(t.TempDir(),"test.db")
	db,err:=Open(path);if err!=nil{t.Fatal(err)}
	if err=db.SaveTelegram(TelegramSettings{Enabled:true});err!=nil{t.Fatal(err)}
	id,err:=db.CreateMonitor("Example","https://example.com",60,10,true);if err!=nil{t.Fatal(err)}
	if err=db.SyncMonitorDomain(id,"https://example.com");err!=nil{t.Fatal(err)}
	if err=db.SaveDomainManual("example.com","2026-12-02");err!=nil{t.Fatal(err)}
	now:=time.Date(2026,12,1,9,0,0,0,time.FixedZone("MSK",3*3600))
	if done,e:=db.QueueDailyReport(ctx,now,false,"");e!=nil||done{t.Fatalf("unconfigured direct: %v %v",done,e)}
	if _,err=db.Exec("UPDATE notification_preferences SET daily_report=0 WHERE id=1");err!=nil{t.Fatal(err)}
	if done,e:=db.QueueDailyReport(ctx,now,true,"");e!=nil||done{t.Fatalf("disabled daily report: %v %v",done,e)}
	if _,err=db.Exec("UPDATE notification_preferences SET daily_report=1 WHERE id=1");err!=nil{t.Fatal(err)}
	if done,e:=db.QueueDailyReport(ctx,now,true,"https://panel.example");e!=nil||!done{t.Fatalf("relay: %v %v",done,e)}
	var msg string
	if err=db.QueryRow("SELECT message FROM telegram_outbox").Scan(&msg);err!=nil{t.Fatal(err)}
	for _,want:=range []string{"example.com","осталось 1 дн.","02.12.2026","Всего: 1","Uptime: пока нет данных"}{if !strings.Contains(msg,want){t.Errorf("missing %q in %s",want,msg)}}
	if err=db.Close();err!=nil{t.Fatal(err)}
	db,err=Open(path);if err!=nil{t.Fatal(err)};defer db.Close()
	if done,e:=db.QueueDailyReport(ctx,now.Add(time.Hour),true,"");e!=nil||!done{t.Fatalf("restart: %v %v",done,e)}
	var n int
	if err=db.QueryRow("SELECT COUNT(*) FROM telegram_outbox").Scan(&n);err!=nil||n!=1{t.Fatalf("duplicate queue: %d %v",n,err)}
	if done,e:=db.QueueDailyReport(ctx,now.AddDate(0,0,1),true,"");e!=nil||!done{t.Fatalf("next day: %v %v",done,e)}
	if err=db.QueryRow("SELECT COUNT(*) FROM telegram_outbox").Scan(&n);err!=nil||n!=2{t.Fatalf("next report: %d %v",n,err)}
}

func TestSplitDailyReport(t *testing.T){
	parts:=splitDailyReport([]string{strings.Repeat("🔴",5000)})
	if len(parts)<2{t.Fatal("expected multiple messages")}
	for _,p:=range parts{if len(utf16.Encode([]rune(p)))>3500{t.Fatal("oversized message")}}
}
