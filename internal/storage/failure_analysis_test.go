package storage

import(
 "context"
 "path/filepath"
 "testing"
 "strings"
 "time"
)
func TestFailureAnalysis(t *testing.T){
 db,e:=Open(filepath.Join(t.TempDir(),"test.db"));if e!=nil{t.Fatal(e)};defer db.Close()
 ctx:=context.Background();now:=time.Now().UTC()
 if e=db.SaveTelegram(TelegramSettings{Enabled:true,NotifyDown:true});e!=nil{t.Fatal(e)}
 var ids []int64
 for _,url:=range []string{"https://example.com","https://www.example.com","https://example.org","https://example.net"}{
  id,e:=db.CreateMonitor(url,url,60,10,true);if e!=nil{t.Fatal(e)}
  if e=db.SyncMonitorDomain(id,url);e!=nil{t.Fatal(e)}
  ids=append(ids,id)
 }
 record:=func(id int64,ok bool,code int,reason string){t.Helper();if e:=db.Record(ctx,id,Check{CheckedAt:now.Format(time.RFC3339),Success:ok,Code:code,Error:reason});e!=nil{t.Fatal(e)}}
 for _,id:=range ids{record(id,true,200,"");record(id,true,200,"")}
 record(ids[0],false,0,"context deadline exceeded")
 record(ids[1],false,0,"timeout")
 record(ids[2],false,0,"timeout")
 analyze:=func(){t.Helper();if e:=db.AnalyzeMassFailures(ctx,now);e!=nil{t.Fatal(e)}}
 count:=func(want int){t.Helper();v,e:=db.MassFailures(10);if e!=nil||len(v)!=want{t.Fatalf("events %+v %v",v,e)}}
 analyze();count(0)
 record(ids[3],false,503,"HTTP 503");analyze();count(0)
 record(ids[3],false,0,"timeout");analyze();analyze();count(1)
 var messages int
 if e=db.QueryRow("SELECT COUNT(*) FROM telegram_outbox").Scan(&messages);e!=nil||messages!=1{t.Fatalf("queue %d %v",messages,e)}
 var message string
 if e=db.QueryRow("SELECT message FROM telegram_outbox").Scan(&message);e!=nil{t.Fatal(e)}
 for _,domain:=range []string{"example.com","example.org","example.net"}{if strings.Count(message,"• "+domain+"\n")!=1{t.Errorf("missing or duplicate domain %s: %s",domain,message)}}
 if strings.Contains(message,"www.example.com"){t.Fatal("duplicate registered domain")}
 record(ids[2],true,200,"");analyze();count(1)
 v,e:=db.MassFailures(10);if e!=nil||v[0].EndedAt==""{t.Fatalf("not closed: %+v %v",v,e)}
 tr,e:=db.TransientFailures(10);if e!=nil||len(tr)!=1||tr[0].Failures!=1{t.Fatalf("transient %+v %v",tr,e)}
 inc,e:=db.Incidents(0,10);if e!=nil||len(inc)!=0{t.Fatalf("incidents %+v %v",inc,e)}
}
