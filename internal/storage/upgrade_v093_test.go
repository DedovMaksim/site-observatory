package storage

import (
 "context"
 "database/sql"
 "path/filepath"
 "testing"
 "time"
)

// Simulate a database with the original monitors/checks schema and no
// advanced monitoring metadata; startup must preserve the existing history.
func TestUpgradeLegacyMonitoringDatabase(t *testing.T) {
 path:=filepath.Join(t.TempDir(),"observatory.db")
 raw,e:=sql.Open("sqlite",path);if e!=nil{t.Fatal(e)}
 legacy:=&DB{raw}
 if e=legacy.Migrate();e!=nil{raw.Close();t.Fatal(e)}
 if _,e=raw.Exec("INSERT INTO monitors(id,name,url,status) VALUES(1,'Legacy','https://example.com','UP')");e!=nil{raw.Close();t.Fatal(e)}
 stamp:=time.Now().UTC().Add(-time.Minute).Format(time.RFC3339)
 if _,e=raw.Exec("INSERT INTO checks(monitor_id,checked_at,code,success,latency_ms) VALUES(1,?,200,1,100)",stamp);e!=nil{raw.Close();t.Fatal(e)}
 if e=raw.Close();e!=nil{t.Fatal(e)}
 db,e:=Open(path);if e!=nil{t.Fatal(e)}
 m,e:=db.Monitor(1);if e!=nil||m.Name!="Legacy"||m.SlowThreshold!=2000{db.Close();t.Fatalf("monitor %+v %v",m,e)}
 if e=db.Record(context.Background(),1,Check{CheckedAt:time.Now().UTC().Format(time.RFC3339),Success:true,Code:200,Latency:150});e!=nil{db.Close();t.Fatal(e)}
 if e=db.Close();e!=nil{t.Fatal(e)}
 db,e=Open(path);if e!=nil{t.Fatal(e)};defer db.Close()
 checks,e:=db.Checks(1,10);if e!=nil||len(checks)!=2||checks[1].Latency!=100{t.Fatalf("history %+v %v",checks,e)}
 var integrity string
 if e=db.QueryRow("PRAGMA integrity_check").Scan(&integrity);e!=nil||integrity!="ok"{t.Fatalf("integrity %s %v",integrity,e)}
}
