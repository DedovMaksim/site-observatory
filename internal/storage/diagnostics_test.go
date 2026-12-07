package storage

import (
 "context"
 "path/filepath"
 "testing"
 "strings"
 "time"
)

func TestDiagnosticSnapshotsAndUptime(t *testing.T) {
 db,err:=Open(filepath.Join(t.TempDir(),"test.db"));if err!=nil{t.Fatal(err)}
 defer db.Close()
 id,err:=db.CreateMonitor("Example","https://example.com",60,10,true);if err!=nil{t.Fatal(err)}
 ctx:=context.Background()
 first:=Diagnostic{MonitorID:id,CheckedAt:time.Now().UTC().Format(time.RFC3339),TLSStatus:"OK",TLSDays:120,DNSSummary:"1.1.1.1",Title:"Example",SEOStatus:"OK"}
 if err=db.SaveDiagnostic(ctx,first);err!=nil{t.Fatal(err)}
 got,err:=db.Diagnostic(id);if err!=nil{t.Fatal(err)}
 if got.DNSChanged {t.Fatal("first snapshot cannot be a change")}
 first.DNSSummary="8.8.8.8"
 if err=db.SaveDiagnostic(ctx,first);err!=nil{t.Fatal(err)}
 got,err=db.Diagnostic(id);if err!=nil{t.Fatal(err)}
 if !got.DNSChanged {t.Fatal("DNS change not detected")}
 for i:=0;i<3;i++ {
  err=db.Record(ctx,id,Check{CheckedAt:time.Now().UTC().Format(time.RFC3339),Success:i<2,Code:200,Latency:100})
  if err!=nil{t.Fatal(err)}
 }
 stats,err:=db.Uptime(id,time.Now().Add(-24*time.Hour))
 if err!=nil{t.Fatal(err)}
 if stats.Total!=3 || stats.Successful!=2 || stats.AvgLatency!=100 {t.Fatalf("unexpected uptime stats %+v",stats)}
 points,err:=db.LastLatencies(id,100);if err!=nil||len(points)!=3{t.Fatalf("unexpected latency points %v %v",points,err)}
}

func TestUptimeFractionalAverageDoesNotBreakDetail(t *testing.T){
 db,err:=Open(filepath.Join(t.TempDir(),"fractional.db"))
 if err!=nil{t.Fatal(err)}
 defer db.Close()
 id,err:=db.CreateMonitor("Fractional","https://example.com",60,10,true)
 if err!=nil{t.Fatal(err)}
 now:=time.Now().UTC().Format(time.RFC3339)
 for _,latency:=range []int64{725,726}{
  if err=db.Record(context.Background(),id,Check{CheckedAt:now,Code:200,Latency:latency,Success:true});err!=nil{t.Fatal(err)}
 }
 stats,err:=db.Uptime(id,time.Now().Add(-time.Hour))
 if err!=nil{t.Fatalf("fractional SQL AVG must not fail integer scan: %v",err)}
 if stats.Total!=2||stats.AvgLatency!=725{t.Fatalf("unexpected truncated latency: %+v",stats)}
}

func TestSSLDiagnosticsPreference(t *testing.T){
 path:=filepath.Join(t.TempDir(),"ssl.db")
 db,e:=Open(path);if e!=nil{t.Fatal(e)}
 defer func(){db.Close()}()
 ctx:=context.Background()
 now:=time.Now().UTC()
 id,e:=db.CreateMonitor("SSL-Test","https://example.com",60,10,true);if e!=nil{t.Fatal(e)}
 other,e:=db.CreateMonitor("SSL-Other","https://example.org",60,10,true);if e!=nil{t.Fatal(e)}
 disabled,rev,e:=db.SSLDiagnosticsPreference(id);if e!=nil||disabled||rev!=0{t.Fatalf("default preference: %v %d %v",disabled,rev,e)}
 sample:=Diagnostic{MonitorID:id,CheckedAt:now.Format(time.RFC3339),TLSStatus:"EXPIRING",TLSDays:5,TLSExpiry:now.Add(5*24*time.Hour).Format(time.RFC3339),DNSSummary:"1.1.1.1",SEOStatus:"WARNING"}
 if e=db.SaveDiagnosticRevision(ctx,sample,rev);e!=nil{t.Fatal(e)}
 second:=sample;second.MonitorID=other
 if e=db.SaveDiagnostic(ctx,second);e!=nil{t.Fatal(e)}
 if e=db.SetSSLDiagnosticsDisabled(id,true);e!=nil{t.Fatal(e)}
 // A result started before the toggle must not restore the certificate.
 if e=db.SaveDiagnosticRevision(ctx,sample,rev);e!=nil{t.Fatal(e)}
 got,e:=db.Diagnostic(id);if e!=nil||got.TLSStatus!="DISABLED"||got.TLSExpiry!=""||got.SEOStatus!="WARNING"||got.DNSSummary!="1.1.1.1"{t.Fatalf("disabled snapshot: %+v %v",got,e)}
 problems,e:=db.DiagnosticProblems();if e!=nil{t.Fatal(e)}
 seo,otherSSL:=false,false
 for _,p:=range problems{
  if p.MonitorID==id&&p.Category=="SSL"{t.Fatal("disabled SSL warning")}
  if p.MonitorID==id&&p.Category=="SEO"{seo=true}
  if p.MonitorID==other&&p.Category=="SSL"{otherSSL=true}
 }
 if !seo||!otherSSL{t.Fatal("unrelated warnings suppressed")}
 tx,e:=db.BeginTx(ctx,nil);if e!=nil{t.Fatal(e)}
 lines,e:=dailyReportLines(ctx,tx,now,"");tx.Rollback();if e!=nil{t.Fatal(e)}
 report:=strings.Join(lines,"\n")
 if strings.Contains(report,"SSL-Test (https://example.com)")||!strings.Contains(report,"SSL-Other (https://example.org)"){t.Fatalf("incorrect SSL report: %s",report)}
 db.Close()
 db,e=Open(path);if e!=nil{t.Fatal(e)}
 disabled,disabledRev,e:=db.SSLDiagnosticsPreference(id);if e!=nil||!disabled||disabledRev<=rev{t.Fatal("preference not persisted")}
 if e=db.SetSSLDiagnosticsDisabled(id,false);e!=nil{t.Fatal(e)}
 if e=db.SaveDiagnosticRevision(ctx,sample,rev);e!=nil{t.Fatal(e)}
 got,e=db.Diagnostic(id);if e!=nil||got.TLSExpiry!=""||got.TLSStatus!="N/A"{t.Fatalf("stale revision accepted: %+v %v",got,e)}
 disabled,newRev,e:=db.SSLDiagnosticsPreference(id);if e!=nil||disabled||newRev<=disabledRev{t.Fatal("reenable revision")}
 if e=db.SaveDiagnosticRevision(ctx,sample,newRev);e!=nil{t.Fatal(e)}
 got,e=db.Diagnostic(id);if e!=nil||got.TLSStatus!="EXPIRING"||got.TLSExpiry==""{t.Fatalf("fresh snapshot rejected: %+v %v",got,e)}
}
