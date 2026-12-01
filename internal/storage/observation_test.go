package storage

import(
 "context"
 "path/filepath"
 "testing"
 "time"
)
func TestObservationUptime(t *testing.T){
 db,e:=Open(filepath.Join(t.TempDir(),"test.db"));if e!=nil{t.Fatal(e)};defer db.Close()
 id,e:=db.CreateMonitor("Example","https://example.com",60,10,true);if e!=nil{t.Fatal(e)}
 ctx:=context.Background();base:=time.Date(2026,12,1,0,0,0,0,time.UTC)
 record:=func(seconds int,ok bool){t.Helper();if e:=db.Record(ctx,id,Check{CheckedAt:base.Add(time.Duration(seconds)*time.Second).Format(time.RFC3339),Success:ok});e!=nil{t.Fatal(e)}}
 // Clip the first pair to the requested window. Skip the long gap and the
 // final unbounded tail. The failed check carries its state until the next.
 record(0,true);record(60,false);record(120,true);record(600,true);record(660,true)
 s,e:=uptimeBetween(ctx,db.DB,id,base.Add(30*time.Second),base.Add(720*time.Second))
 if e!=nil{t.Fatal(e)}
 if s.Total!=4||s.Successful!=3||s.Uptime!=75||s.ObservedSeconds!=150||s.AvailableSeconds!=90||s.TimeUptime==nil||*s.TimeUptime!=60{t.Fatalf("stats %+v",s)}
 if e=db.UpdateMonitor(id,"Example","https://example.com",60,10,true);e!=nil{t.Fatal(e)}
 record(720,true)
 s,e=observationBetween(ctx,db.DB,id,base.Add(660*time.Second),base.Add(780*time.Second))
 if e!=nil||s.ObservedSeconds!=0||s.TimeUptime!=nil{t.Fatalf("configuration gap %+v %v",s,e)}
}
func TestObservationLegacyRows(t *testing.T){
 db,e:=Open(filepath.Join(t.TempDir(),"test.db"));if e!=nil{t.Fatal(e)};defer db.Close()
 id,e:=db.CreateMonitor("Example","https://example.com",60,10,true);if e!=nil{t.Fatal(e)}
 ctx:=context.Background();base:=time.Date(2026,12,1,0,0,0,0,time.UTC)
 for i:=0;i<2;i++{if _,e=db.Exec("INSERT INTO checks(monitor_id,checked_at,success) VALUES(?,?,1)",id,base.Add(time.Duration(i)*time.Minute).Format(time.RFC3339));e!=nil{t.Fatal(e)}}
 s,e:=uptimeBetween(ctx,db.DB,id,base,base.Add(2*time.Minute))
 if e!=nil||s.Total!=2||s.Uptime!=100||s.TimeUptime!=nil||s.Coverage!=0{t.Fatalf("legacy %+v %v",s,e)}
}
