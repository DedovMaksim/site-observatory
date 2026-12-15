package storage

import (
 "context"
 "path/filepath"
 "testing"
 "time"

 "example.com/site-observatory/internal/pageaudit"
 "example.com/site-observatory/internal/sitemap"
)

// The legacy SEO schemas below are taken from v0.10.2 main commit
// 8cd733ef38a2617487cab6596f086cad098c604d, not the current migrations.
const legacyV0102PageSchema = `
 CREATE TABLE IF NOT EXISTS page_audit_settings(
 monitor_id INTEGER PRIMARY KEY REFERENCES monitors(id) ON DELETE CASCADE,
 enabled INTEGER NOT NULL DEFAULT 0
 );
 CREATE TABLE IF NOT EXISTS page_audit_results(
 monitor_id INTEGER NOT NULL REFERENCES monitors(id) ON DELETE CASCADE,
 url TEXT NOT NULL,
 checked_at TEXT NOT NULL,
 http_status INTEGER NOT NULL,
 title TEXT NOT NULL DEFAULT '',
 canonical TEXT NOT NULL DEFAULT '',
 robots TEXT NOT NULL DEFAULT '',
 noindex INTEGER NOT NULL DEFAULT 0,
 last_error TEXT NOT NULL DEFAULT '',
 PRIMARY KEY(monitor_id,url)
 );
 CREATE TABLE IF NOT EXISTS page_audit_extended(
 monitor_id INTEGER NOT NULL,
 url TEXT NOT NULL,
 checked_at TEXT NOT NULL,
 description TEXT NOT NULL,
 description_count INTEGER NOT NULL,
 description_length INTEGER NOT NULL,
 h1 TEXT NOT NULL,
 h1_count INTEGER NOT NULL,
 h2_count INTEGER NOT NULL,
 h3_count INTEGER NOT NULL,
 h4_count INTEGER NOT NULL,
 h5_count INTEGER NOT NULL,
 h6_count INTEGER NOT NULL,
 empty_headings INTEGER NOT NULL,
 heading_level_skips INTEGER NOT NULL,
 PRIMARY KEY(monitor_id,url),
 FOREIGN KEY(monitor_id,url) REFERENCES page_audit_results(monitor_id,url) ON DELETE CASCADE
 );
 CREATE TABLE IF NOT EXISTS page_audit_manual_queue(
 id INTEGER PRIMARY KEY AUTOINCREMENT,
 monitor_id INTEGER NOT NULL,
 url TEXT NOT NULL,
 priority INTEGER NOT NULL CHECK(priority IN (1,2)),
 UNIQUE(monitor_id,url),
 FOREIGN KEY(monitor_id,url) REFERENCES sitemap_urls(monitor_id,url) ON DELETE CASCADE
 );
 CREATE TABLE IF NOT EXISTS page_audit_manual_progress(
 monitor_id INTEGER PRIMARY KEY REFERENCES monitors(id) ON DELETE CASCADE,
 started_at TEXT NOT NULL,
 full_site INTEGER NOT NULL DEFAULT 0,
 total INTEGER NOT NULL DEFAULT 0,
 completed INTEGER NOT NULL DEFAULT 0,
 skipped INTEGER NOT NULL DEFAULT 0,
 finished_at TEXT NOT NULL DEFAULT ''
 );
 INSERT OR IGNORE INTO page_audit_manual_progress(monitor_id,started_at,total)
 SELECT monitor_id,strftime('%Y-%m-%dT%H:%M:%SZ','now'),COUNT(*) FROM page_audit_manual_queue GROUP BY monitor_id;
 CREATE TRIGGER IF NOT EXISTS page_audit_manual_removed AFTER DELETE ON page_audit_manual_queue
 BEGIN
 UPDATE page_audit_manual_progress SET skipped=skipped+1,
 finished_at=CASE WHEN NOT EXISTS(SELECT 1 FROM page_audit_manual_queue WHERE monitor_id=OLD.monitor_id) THEN strftime('%Y-%m-%dT%H:%M:%SZ','now') ELSE '' END
 WHERE monitor_id=OLD.monitor_id;
 END;
 CREATE INDEX IF NOT EXISTS idx_page_audit_manual_priority ON page_audit_manual_queue(priority DESC,id);
 CREATE INDEX IF NOT EXISTS idx_page_audit_due ON page_audit_results(monitor_id,checked_at);
 CREATE TABLE IF NOT EXISTS page_audit_events(
 id INTEGER PRIMARY KEY,
 monitor_id INTEGER NOT NULL REFERENCES monitors(id) ON DELETE CASCADE,
 url TEXT NOT NULL,
 checked_at TEXT NOT NULL,
 kind TEXT NOT NULL,
 detail TEXT NOT NULL
 );
 CREATE INDEX IF NOT EXISTS idx_page_audit_events ON page_audit_events(monitor_id,id DESC);
 CREATE TABLE IF NOT EXISTS page_audit_alerts(
 monitor_id INTEGER NOT NULL REFERENCES monitors(id) ON DELETE CASCADE,
 url TEXT NOT NULL,
 kind TEXT NOT NULL,
 state TEXT NOT NULL CHECK(state IN ('PENDING','ACTIVE')),
 confirm_at TEXT NOT NULL DEFAULT '',
 notified INTEGER NOT NULL DEFAULT 0,
 PRIMARY KEY(monitor_id,url,kind)
 );
 CREATE INDEX IF NOT EXISTS idx_page_alert_pending ON page_audit_alerts(state,confirm_at);
 `
const legacyV0102RobotsSchema = `
 CREATE TABLE IF NOT EXISTS robots_settings(
 monitor_id INTEGER PRIMARY KEY REFERENCES monitors(id) ON DELETE CASCADE,
 enabled INTEGER NOT NULL DEFAULT 0,
 status TEXT NOT NULL DEFAULT 'PENDING',
 last_error TEXT NOT NULL DEFAULT '',
 last_checked TEXT NOT NULL DEFAULT '',
 next_check TEXT NOT NULL DEFAULT '',
 content TEXT NOT NULL DEFAULT '',
 sitemap_list TEXT NOT NULL DEFAULT '',
 root_blocks TEXT NOT NULL DEFAULT '',
 has_baseline INTEGER NOT NULL DEFAULT 0
 );
 CREATE TABLE IF NOT EXISTS robots_changes(
 id INTEGER PRIMARY KEY,
 monitor_id INTEGER NOT NULL REFERENCES monitors(id) ON DELETE CASCADE,
 checked_at TEXT NOT NULL,
 kind TEXT NOT NULL,
 detail TEXT NOT NULL
 );
 CREATE INDEX IF NOT EXISTS idx_robots_changes ON robots_changes(monitor_id,id DESC);
 INSERT OR IGNORE INTO robots_settings(monitor_id) SELECT id FROM monitors;
 `

func TestUpgradeV0102SEO(t *testing.T){
 path:=filepath.Join(t.TempDir(),"upgrade.db")
 db,e:=Open(path);if e!=nil{t.Fatal(e)}
 ctx:=context.Background()
 id,e:=db.CreateMonitor("Legacy","https://example.com",60,10,true);if e!=nil{t.Fatal(e)}
 a,b:="https://example.com/a","https://example.com/b"
 if e=db.ConfigureSitemap(id,true,"https://example.com/sitemap.xml");e!=nil{t.Fatal(e)}
 if e=db.RecordSitemap(ctx,id,[]string{a,b},1);e!=nil{t.Fatal(e)}
 // Recreate only the old SEO tables; unrelated subsystems retain their data.
 for _,table:=range []string{"page_audit_robots_diagnostics","page_audit_indexability","page_audit_redirects","robots_snapshot_origin","page_audit_extended","page_audit_manual_queue","page_audit_manual_progress","page_audit_events","page_audit_alerts","page_audit_results","page_audit_settings","robots_changes","robots_settings"}{
  if _,e=db.Exec("DROP TABLE "+table);e!=nil{t.Fatal(e)}
 }
 if _,e=db.Exec(legacyV0102PageSchema);e!=nil{t.Fatal(e)}
 if _,e=db.Exec(legacyV0102RobotsSchema);e!=nil{t.Fatal(e)}
 stamp:=time.Now().UTC().Add(-time.Minute).Format(time.RFC3339)
 if _,e=db.Exec("INSERT INTO page_audit_settings(monitor_id,enabled) VALUES(?,1)",id);e!=nil{t.Fatal(e)}
 if _,e=db.Exec("INSERT INTO page_audit_results(monitor_id,url,checked_at,http_status,title,canonical,robots,noindex) VALUES(?,?,?,200,'Legacy title',?,'noindex',1)",id,a,stamp,a);e!=nil{t.Fatal(e)}
 if _,e=db.Exec("INSERT INTO page_audit_extended VALUES(?,?,?,'Legacy description',1,18,'Legacy H1',1,0,0,0,0,0,0,0)",id,a,stamp);e!=nil{t.Fatal(e)}
 if _,e=db.Exec("INSERT INTO page_audit_events(monitor_id,url,checked_at,kind,detail) VALUES(?,?,?,'TITLE','Legacy event')",id,a,stamp);e!=nil{t.Fatal(e)}
 if _,e=db.Exec("INSERT INTO page_audit_manual_queue(monitor_id,url,priority) VALUES(?,?,1)",id,b);e!=nil{t.Fatal(e)}
 if _,e=db.Exec("UPDATE robots_settings SET enabled=1,status='OK',last_checked=?,content='User-agent: *',has_baseline=1 WHERE monitor_id=?",stamp,id);e!=nil{t.Fatal(e)}
 if e=db.Close();e!=nil{t.Fatal(e)}
 db,e=Open(path);if e!=nil{t.Fatal(e)}
 defer func(){db.Close()}()
 checkLegacy:=func(){
  t.Helper()
  p,e:=db.PageAuditFiltered(PageAuditFilter{MonitorID:id,Status:"all"});if e!=nil||p.Total!=1||p.Results[0].Title!="Legacy title"||!p.Results[0].Noindex||!p.Results[0].ExtendedKnown||p.Results[0].Description!="Legacy description"{t.Fatalf("legacy page %+v %v",p,e)}
  events,e:=db.PageAuditEvents(id);if e!=nil||len(events)!=1||events[0].Detail!="Legacy event"{t.Fatalf("legacy events %+v %v",events,e)}
  progress,e:=db.PageAuditManualProgress(id);if e!=nil||progress.Pending!=1||progress.Total!=1{t.Fatalf("legacy queue %+v %v",progress,e)}
  rows,e:=db.PageConflictObservations(ctx,id,time.Now());if e!=nil{t.Fatal(e)}
  if len(rows)!=2||rows[a].CheckedAt!=stamp||rows[a].Input.Canonical!=nil||rows[a].Input.Robots!=nil||rows[a].Redirects!=nil||rows[a].CrawlAccess.Reason!="missing_provenance"||!rows[a].Analysis.Incomplete||rows[b].CheckedAt!=""{t.Fatalf("legacy observations %+v",rows)}
  var integrity string
  if e=db.QueryRow("PRAGMA integrity_check").Scan(&integrity);e!=nil||integrity!="ok"{t.Fatalf("integrity %s %v",integrity,e)}
  fk,e:=db.Query("PRAGMA foreign_key_check");if e!=nil{t.Fatal(e)};defer fk.Close()
  if fk.Next(){t.Fatal("foreign key violation")};if e=fk.Err();e!=nil{t.Fatal(e)}
 }
 checkLegacy()
 if e=db.Close();e!=nil{t.Fatal(e)}
 db,e=Open(path);if e!=nil{t.Fatal(e)}
 checkLegacy()
 rules:=pageaudit.DiagnoseRobots(pageaudit.ParseSEO("<meta name=robots content=index>",nil),true,true,true)
 if e=db.RecordRobotsForSite(ctx,id,"https://example.com","User-agent: *\nAllow: /");e!=nil{t.Fatal(e)}
 if e=db.SavePageAudit(ctx,id,PageAuditResult{URL:b,Status:200,Title:"New title",IsHTML:true,ExtendedKnown:true,Indexability:&PageIndexability{ResponseURL:b,Canonical:pageaudit.CanonicalDiagnosis{Status:pageaudit.CanonicalSelf,Target:b},Robots:&rules},Redirects:NewPageRedirectSnapshot(sitemap.PageTrace{Status:200,FinalURL:b},nil)});e!=nil{t.Fatal(e)}
 rows,e:=db.PageConflictObservations(ctx,id,time.Now());if e!=nil{t.Fatal(e)}
 if rows[a].CheckedAt!=stamp||rows[a].Input.Canonical!=nil||rows[b].Input.Canonical==nil||rows[b].Input.Robots==nil||rows[b].Redirects==nil||rows[b].CrawlAccess.Reason!=""{t.Fatalf("after recrawl %+v",rows)}
}
