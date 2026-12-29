package storage

import (
 "context"
 "database/sql"
 "errors"
 "strings"
 "time"

 "example.com/site-observatory/internal/pageaudit"
)

type PageAuditConfig struct{
 MonitorID int64
 MonitorName,SiteURL string
 Enabled bool
 Total,Checked,Errors,Noindex int
}
type DuePage struct {
 MonitorID int64
 SiteURL,URL string
 ManualID int64
}
type PageAuditResult struct{
 URL,CheckedAt,Title,Canonical,Robots,Error string
 Status int
 Noindex bool
 IsHTML bool
 ExtendedKnown bool
 Indexability *PageIndexability
 Redirects *PageRedirectSnapshot
 LinkSiteURL string `json:"-"`
 Links *pageaudit.LinkSnapshot `json:"-"`
 Description,H1 string
 DescriptionCount,DescriptionLength int
 HeadingCounts [6]int
 EmptyHeadings,HeadingLevelSkips int
 MissingTitle,MissingCanonical,CanonicalMismatch,HTTPProblem bool
}
func decoratePageAudit(v *PageAuditResult){
 v.MissingTitle=strings.TrimSpace(v.Title)==""
 v.MissingCanonical=strings.TrimSpace(v.Canonical)==""
 v.CanonicalMismatch=!v.MissingCanonical && !strings.EqualFold(strings.TrimRight(v.Canonical,"/"),strings.TrimRight(v.URL,"/"))
 v.HTTPProblem=v.Status==0||v.Status>=400||v.Error!=""
}
type PageAuditEvent struct{
 CheckedAt,URL,Kind,Detail string
}
func(d *DB) MigratePageAudit()error{
 _,err:=d.Exec(`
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
 CREATE TABLE IF NOT EXISTS page_audit_redirects(
 monitor_id INTEGER NOT NULL,
 url TEXT NOT NULL,
 checked_at TEXT NOT NULL,
 observed INTEGER NOT NULL,
 loop INTEGER NOT NULL,
 long_chain INTEGER NOT NULL,
 limit_reached INTEGER NOT NULL,
 diagnostics_json TEXT NOT NULL,
 PRIMARY KEY(monitor_id,url),
 FOREIGN KEY(monitor_id,url) REFERENCES page_audit_results(monitor_id,url) ON DELETE CASCADE
 );
 CREATE TABLE IF NOT EXISTS page_audit_indexability(
 monitor_id INTEGER NOT NULL,
 url TEXT NOT NULL,
 checked_at TEXT NOT NULL,
 response_url TEXT NOT NULL,
 canonical_status TEXT NOT NULL,
 canonical_target TEXT NOT NULL,
 canonical_json TEXT NOT NULL,
 PRIMARY KEY(monitor_id,url),
 FOREIGN KEY(monitor_id,url) REFERENCES page_audit_results(monitor_id,url) ON DELETE CASCADE
 );
 CREATE TABLE IF NOT EXISTS page_audit_robots_diagnostics(
 monitor_id INTEGER NOT NULL,
 url TEXT NOT NULL,
 checked_at TEXT NOT NULL,
 googlebot_index_status TEXT NOT NULL,
 yandex_index_status TEXT NOT NULL,
 all_index_status TEXT NOT NULL,
 diagnostics_json TEXT NOT NULL,
 PRIMARY KEY(monitor_id,url),
 FOREIGN KEY(monitor_id,url) REFERENCES page_audit_indexability(monitor_id,url) ON DELETE CASCADE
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
 `)
 return err
}
func (d *DB) PageAuditConfigs()([]PageAuditConfig,error){
 rows,err:=d.Query(`SELECT m.id,m.name,m.url,COALESCE(a.enabled,0),
 (SELECT COUNT(*) FROM sitemap_urls su WHERE su.monitor_id=m.id),
 (SELECT COUNT(*) FROM page_audit_results pr JOIN sitemap_urls su ON su.monitor_id=pr.monitor_id AND su.url=pr.url WHERE pr.monitor_id=m.id),
 (SELECT COUNT(*) FROM page_audit_results pr JOIN sitemap_urls su ON su.monitor_id=pr.monitor_id AND su.url=pr.url WHERE pr.monitor_id=m.id AND (pr.http_status>=400 OR pr.http_status=0 OR pr.last_error<>'')),
 (SELECT COUNT(*) FROM page_audit_results pr JOIN sitemap_urls su ON su.monitor_id=pr.monitor_id AND su.url=pr.url WHERE pr.monitor_id=m.id AND pr.noindex=1)
 FROM monitors m LEFT JOIN page_audit_settings a ON a.monitor_id=m.id ORDER BY m.name`)
 if err!=nil{return nil,err}
 defer rows.Close()
 out:=[]PageAuditConfig{}
 for rows.Next(){
  var v PageAuditConfig;var enabled int
  if err=rows.Scan(&v.MonitorID,&v.MonitorName,&v.SiteURL,&enabled,&v.Total,&v.Checked,&v.Errors,&v.Noindex);err!=nil{return nil,err}
  v.Enabled=enabled==1;out=append(out,v)
 }
 return out,rows.Err()
}
func(d *DB) ConfigurePageAudit(id int64,enabled bool)error{
 var exists int
 if err:=d.QueryRow(`SELECT COUNT(*) FROM monitors WHERE id=?`,id).Scan(&exists);err!=nil{return err}
 if exists==0{return sql.ErrNoRows}
 _,err:=d.Exec(`INSERT INTO page_audit_settings(monitor_id,enabled) VALUES(?,?)
 ON CONFLICT(monitor_id) DO UPDATE SET enabled=excluded.enabled`,id,enabled)
 return err
}
func(d *DB) PageAuditDue(now time.Time,limit int)([]DuePage,error){
 if limit<1||limit>10{limit=5}
 cutoff:=now.UTC().Add(-24*time.Hour).Format(time.RFC3339)
 rows,err:=d.Query(`SELECT m.id,m.url,su.url,COALESCE(q.id,0)
 FROM sitemap_urls su JOIN monitors m ON m.id=su.monitor_id
 JOIN sitemap_settings sm ON sm.monitor_id=m.id
 JOIN page_audit_settings a ON a.monitor_id=m.id
 LEFT JOIN page_audit_results p ON p.monitor_id=su.monitor_id AND p.url=su.url
 LEFT JOIN page_audit_manual_queue q ON q.monitor_id=su.monitor_id AND q.url=su.url
 WHERE a.enabled=1 AND m.enabled=1 AND sm.enabled=1 AND sm.has_baseline=1
 AND (q.id IS NOT NULL OR p.checked_at IS NULL OR p.checked_at<=? OR EXISTS (
  SELECT 1 FROM page_audit_alerts alert WHERE alert.monitor_id=su.monitor_id
  AND alert.url=su.url AND alert.state='PENDING' AND alert.confirm_at<=?))
 ORDER BY CASE WHEN EXISTS (
  SELECT 1 FROM page_audit_alerts alert WHERE alert.monitor_id=su.monitor_id
  AND alert.url=su.url AND alert.state='PENDING' AND alert.confirm_at<=?) THEN 0 WHEN q.priority=2 THEN 1 WHEN q.priority=1 THEN 2 ELSE 3 END,
  q.id,p.checked_at ASC,su.monitor_id,su.url LIMIT ?`,cutoff,now.UTC().Format(time.RFC3339),now.UTC().Format(time.RFC3339),limit)
 if err!=nil{return nil,err}
 defer rows.Close()
 out:=[]DuePage{}
 for rows.Next(){var v DuePage;if err=rows.Scan(&v.MonitorID,&v.SiteURL,&v.URL,&v.ManualID);err!=nil{return nil,err};out=append(out,v)}
 return out,rows.Err()
}
func(d *DB) SavePageAudit(ctx context.Context,id int64,v PageAuditResult)error{
 return d.savePageAudit(ctx,id,v,0)
}

// SaveQueuedPageAudit acknowledges only the exact queued request observed
// before fetching, atomically with the new result.
func(d *DB) SaveQueuedPageAudit(ctx context.Context,item DuePage,v PageAuditResult)error{
 if item.URL!=v.URL{return errors.New("page audit URL mismatch")}
 return d.savePageAudit(ctx,item.MonitorID,v,item.ManualID)
}

func(d *DB) savePageAudit(ctx context.Context,id int64,v PageAuditResult,manualID int64)error{
 tx,err:=d.BeginTx(ctx,nil);if err!=nil{return err}
 defer tx.Rollback()
 var old PageAuditResult;var oldNoindex int
 err=tx.QueryRowContext(ctx,`SELECT http_status,title,canonical,robots,noindex,last_error FROM page_audit_results WHERE monitor_id=? AND url=?`,id,v.URL).Scan(&old.Status,&old.Title,&old.Canonical,&old.Robots,&oldNoindex,&old.Error)
 baseline:=errors.Is(err,sql.ErrNoRows)
 if err!=nil&&!baseline{return err}
 old.Noindex=oldNoindex==1
 old.IsHTML=old.Status>=200&&old.Status<300
 now:=time.Now().UTC().Format(time.RFC3339)
 v.CheckedAt=now
 _,err=tx.ExecContext(ctx,`INSERT INTO page_audit_results(monitor_id,url,checked_at,http_status,title,canonical,robots,noindex,last_error)
 VALUES(?,?,?,?,?,?,?,?,?)
 ON CONFLICT(monitor_id,url) DO UPDATE SET checked_at=excluded.checked_at,http_status=excluded.http_status,title=excluded.title,canonical=excluded.canonical,robots=excluded.robots,noindex=excluded.noindex,last_error=excluded.last_error`,
 id,v.URL,now,v.Status,v.Title,v.Canonical,v.Robots,v.Noindex,v.Error)
 if err!=nil{return err}
 if err=savePageAuditExtended(ctx,tx,id,v);err!=nil{return err}
 if err=savePageIndexability(ctx,tx,id,v);err!=nil{return err}
 if err=savePageRedirects(ctx,tx,id,v);err!=nil{return err}
 if err=savePageLinks(ctx,tx,id,v);err!=nil{return err}
 if err=updatePageAlerts(ctx,tx,id,old,v,baseline,time.Now().UTC());err!=nil{return err}
 if !baseline {
  events:=[][2]string{}
  if old.Status!=v.Status{events=append(events,[2]string{"HTTP","HTTP status changed"})}
  if old.Title!=v.Title{events=append(events,[2]string{"TITLE","Title changed"})}
  if old.Canonical!=v.Canonical{events=append(events,[2]string{"CANONICAL","Canonical changed"})}
  if old.Noindex!=v.Noindex{events=append(events,[2]string{"NOINDEX","Noindex changed"})}
  if old.Robots!=v.Robots{events=append(events,[2]string{"ROBOTS","Robots directives changed"})}
  for _,event:=range events{
   if _,err=tx.ExecContext(ctx,`INSERT INTO page_audit_events(monitor_id,url,checked_at,kind,detail) VALUES(?,?,?,?,?)`,id,v.URL,now,event[0],event[1]);err!=nil{return err}
  }
 }
 _,err=tx.ExecContext(ctx,`DELETE FROM page_audit_events WHERE monitor_id=? AND id NOT IN (SELECT id FROM page_audit_events WHERE monitor_id=? ORDER BY id DESC LIMIT 500)`,id,id)
 if err!=nil{return err}
 if manualID!=0 {
  removed,err:=tx.ExecContext(ctx,"DELETE FROM page_audit_manual_queue WHERE id=? AND monitor_id=? AND url=?",manualID,id,v.URL)
  if err!=nil{return err}
  n,err:=removed.RowsAffected();if err!=nil{return err}
  if n==1 {
   // The deletion trigger counts all removals, including sitemap cascades.
   // A saved check converts this removal from skipped to completed.
   if _,err=tx.ExecContext(ctx,"UPDATE page_audit_manual_progress SET skipped=skipped-1,completed=completed+1 WHERE monitor_id=?",id);err!=nil{return err}
  }
 }
 return tx.Commit()
}
func(d *DB) PageAuditResults(id int64,limit int)([]PageAuditResult,error){
 if limit<1||limit>500{limit=100}
 rows,err:=d.Query(`SELECT p.url,p.checked_at,p.http_status,p.title,p.canonical,p.robots,p.noindex,p.last_error`+pageAuditExtendedColumns+`
 FROM page_audit_results p JOIN sitemap_urls s ON p.monitor_id=s.monitor_id AND p.url=s.url`+pageAuditExtendedJoin+`
 WHERE p.monitor_id=? ORDER BY (p.http_status>=400 OR p.last_error<>'' OR p.noindex=1) DESC,p.checked_at DESC LIMIT ?`,id,limit)
 if err!=nil{return nil,err}
 defer rows.Close()
 out:=[]PageAuditResult{}
 for rows.Next(){var v PageAuditResult;var noindex int;if err=scanPageAuditExtended(rows,&v,&noindex);err!=nil{return nil,err};v.Noindex=noindex!=0;out=append(out,v)}
 return out,rows.Err()
}
func(d *DB) PageAuditEvents(id int64)([]PageAuditEvent,error){
 rows,err:=d.Query(`SELECT checked_at,url,kind,detail FROM page_audit_events WHERE monitor_id=? ORDER BY id DESC LIMIT 100`,id)
 if err!=nil{return nil,err}
 defer rows.Close()
 out:=[]PageAuditEvent{}
 for rows.Next(){var v PageAuditEvent;if err=rows.Scan(&v.CheckedAt,&v.URL,&v.Kind,&v.Detail);err!=nil{return nil,err};out=append(out,v)}
 return out,rows.Err()
}

type PageAuditFilter struct {
 MonitorID int64
 Search string
 Status string
 Page int
 PageSize int
}
type PageAuditPage struct {
 Results []PageAuditResult
 Total int
 Page int
 PageSize int
 HasPrevious bool
 HasNext bool
}
type PageAuditIssueCounts struct{
 HTTP,Noindex,Title,Canonical,CanonicalMismatch int
 ExtendedKnown,Description,H1,MultipleDescription,MultipleH1,EmptyHeadings,HeadingSkips int
}
func PageAuditFilterValid(status string)bool{
 switch status{
 case "all","http","noindex","title","canonical","mismatch","description","h1","multiple-description","multiple-h1","empty-headings","heading-skips","extended-unknown":return true
 default:return false
 }
}
func auditFilterSQL(filter PageAuditFilter)(string,[]any){
 where:=` WHERE p.monitor_id=?`
 args:=[]any{filter.MonitorID}
 if filter.Search!=""{
  // Literal substring matching: escape SQL LIKE wildcard characters.
  escaped:=strings.NewReplacer("!","!!","%","!%","_","!_").Replace(filter.Search)
  where+=` AND (p.url LIKE ? ESCAPE '!' OR p.title LIKE ? ESCAPE '!')`
  args=append(args,"%"+escaped+"%","%"+escaped+"%")
 }
 switch filter.Status {
 case "description":where+=` AND x.monitor_id IS NOT NULL AND x.description_length=0`
 case "h1":where+=` AND x.monitor_id IS NOT NULL AND (x.h1_count=0 OR TRIM(x.h1)='')`
 case "multiple-description":where+=` AND x.monitor_id IS NOT NULL AND x.description_count>1`
 case "multiple-h1":where+=` AND x.monitor_id IS NOT NULL AND x.h1_count>1`
 case "empty-headings":where+=` AND x.monitor_id IS NOT NULL AND x.empty_headings>0`
 case "heading-skips":where+=` AND x.monitor_id IS NOT NULL AND x.heading_level_skips>0`
 case "extended-unknown":where+=` AND x.monitor_id IS NULL`
 case "http":where+=` AND (p.http_status=0 OR p.http_status>=400 OR p.last_error<>'')`
 case "noindex":where+=` AND p.noindex=1`
 case "title":where+=` AND TRIM(p.title)=''`
 case "canonical":where+=` AND TRIM(p.canonical)=''`
 case "mismatch":where+=` AND TRIM(p.canonical)<>'' AND LOWER(RTRIM(p.canonical,'/'))<>LOWER(RTRIM(p.url,'/'))`
 }
 return where,args
}
func (d *DB) PageAuditFiltered(filter PageAuditFilter)(PageAuditPage,error){
 return d.pageAuditFiltered(filter,nil)
}

// PageAuditFilteredURLs intersects the existing SQL filters with a set of derived
// diagnostic matches before pagination. A non-nil empty set matches no rows.
func(d *DB) PageAuditFilteredURLs(filter PageAuditFilter,urls map[string]bool)(PageAuditPage,error){
 if urls==nil{urls=map[string]bool{}}
 return d.pageAuditFiltered(filter,urls)
}
func (d *DB) pageAuditFiltered(filter PageAuditFilter,urls map[string]bool)(PageAuditPage,error){
 if !PageAuditFilterValid(filter.Status){return PageAuditPage{},errors.New("invalid audit filter")}
 if filter.Page<1{filter.Page=1}
 if filter.PageSize<1||filter.PageSize>100{filter.PageSize=25}
 if len(filter.Search)>200{return PageAuditPage{},errors.New("search query too long")}
 where,args:=auditFilterSQL(filter)
 from:=` FROM page_audit_results p JOIN sitemap_urls s ON s.monitor_id=p.monitor_id AND s.url=p.url`
 if urls!=nil{return d.pageAuditIntersect(filter,urls,from,where,args)}
 var count int
 if err:=d.QueryRow(`SELECT COUNT(*)`+from+pageAuditExtendedJoin+where,args...).Scan(&count);err!=nil{return PageAuditPage{},err}
 maxPage:=1
 if count>0{maxPage=(count+filter.PageSize-1)/filter.PageSize}
 if filter.Page>maxPage{filter.Page=maxPage}
 result:=PageAuditPage{Total:count,Page:filter.Page,PageSize:filter.PageSize,HasPrevious:filter.Page>1,HasNext:filter.Page<maxPage,Results:[]PageAuditResult{}}
 query:=`SELECT p.url,p.checked_at,p.http_status,p.title,p.canonical,p.robots,p.noindex,p.last_error`+pageAuditExtendedColumns+from+pageAuditExtendedJoin+where+` ORDER BY (p.http_status>=400 OR p.http_status=0 OR p.last_error<>'' OR p.noindex=1) DESC,p.checked_at DESC,p.url ASC LIMIT ? OFFSET ?`
 args=append(args,filter.PageSize,(filter.Page-1)*filter.PageSize)
 rows,err:=d.Query(query,args...)
 if err!=nil{return PageAuditPage{},err}
 defer rows.Close()
 for rows.Next(){
  var v PageAuditResult;var noindex int
  if err=scanPageAuditExtended(rows,&v,&noindex);err!=nil{return PageAuditPage{},err}
  v.Noindex=noindex!=0
  decoratePageAudit(&v)
  result.Results=append(result.Results,v)
 }
 return result,rows.Err()
}
func (d *DB) PageAuditIssueCounts(id int64)(PageAuditIssueCounts,error){
 var c PageAuditIssueCounts
 err:=d.QueryRow(`SELECT
 COALESCE(SUM(CASE WHEN p.http_status=0 OR p.http_status>=400 OR p.last_error<>'' THEN 1 ELSE 0 END),0),
 COALESCE(SUM(CASE WHEN p.noindex=1 THEN 1 ELSE 0 END),0),
 COALESCE(SUM(CASE WHEN TRIM(p.title)='' THEN 1 ELSE 0 END),0),
 COALESCE(SUM(CASE WHEN TRIM(p.canonical)='' THEN 1 ELSE 0 END),0),
 COALESCE(SUM(CASE WHEN TRIM(p.canonical)<>'' AND LOWER(RTRIM(p.canonical,'/'))<>LOWER(RTRIM(p.url,'/')) THEN 1 ELSE 0 END),0)
,
 COALESCE(SUM(CASE WHEN x.monitor_id IS NOT NULL THEN 1 ELSE 0 END),0),
 COALESCE(SUM(CASE WHEN x.monitor_id IS NOT NULL AND x.description_length=0 THEN 1 ELSE 0 END),0),
 COALESCE(SUM(CASE WHEN x.monitor_id IS NOT NULL AND (x.h1_count=0 OR TRIM(x.h1)='') THEN 1 ELSE 0 END),0),
 COALESCE(SUM(CASE WHEN x.monitor_id IS NOT NULL AND x.description_count>1 THEN 1 ELSE 0 END),0),
 COALESCE(SUM(CASE WHEN x.monitor_id IS NOT NULL AND x.h1_count>1 THEN 1 ELSE 0 END),0),
 COALESCE(SUM(CASE WHEN x.monitor_id IS NOT NULL AND x.empty_headings>0 THEN 1 ELSE 0 END),0),
 COALESCE(SUM(CASE WHEN x.monitor_id IS NOT NULL AND x.heading_level_skips>0 THEN 1 ELSE 0 END),0)
 FROM page_audit_results p JOIN sitemap_urls s ON s.monitor_id=p.monitor_id AND s.url=p.url`+pageAuditExtendedJoin+` WHERE p.monitor_id=?`,id).
 Scan(&c.HTTP,&c.Noindex,&c.Title,&c.Canonical,&c.CanonicalMismatch,&c.ExtendedKnown,&c.Description,&c.H1,&c.MultipleDescription,&c.MultipleH1,&c.EmptyHeadings,&c.HeadingSkips)
 return c,err
}

func(d *DB) pageAuditIntersect(filter PageAuditFilter,urls map[string]bool,from,where string,args []any)(PageAuditPage,error){
 result:=PageAuditPage{Page:1,PageSize:filter.PageSize,Results:[]PageAuditResult{}}
 if len(urls)==0{return result,nil}
 // Keep the candidate scan and detail fetch in the same SQLite snapshot.
 tx,err:=d.Begin();if err!=nil{return PageAuditPage{},err};defer tx.Rollback()
 order:=` ORDER BY (p.http_status>=400 OR p.http_status=0 OR p.last_error<>'' OR p.noindex=1) DESC,p.checked_at DESC,p.url ASC`
 rows,err:=tx.Query(`SELECT p.url`+from+pageAuditExtendedJoin+where+order,args...)
 if err!=nil{return PageAuditPage{},err};defer rows.Close()
 requested:=[]string{}
 last:=[]string{}
 for rows.Next(){
  var raw string
  if err=rows.Scan(&raw);err!=nil{return PageAuditPage{},err}
  if !urls[raw]{continue}
  n:=result.Total
  if n%filter.PageSize==0{last=last[:0]}
  last=append(last,raw)
  if n/filter.PageSize==filter.Page-1{requested=append(requested,raw)}
  result.Total++
 }
 if err=rows.Err();err!=nil{return PageAuditPage{},err}
 if err=rows.Close();err!=nil{return PageAuditPage{},err}
 maxPage:=max(1,(result.Total+filter.PageSize-1)/filter.PageSize)
 result.Page=min(filter.Page,maxPage)
 result.HasPrevious=result.Page>1;result.HasNext=result.Page<maxPage
 selected:=requested
 if filter.Page>maxPage{selected=last}
 if len(selected)>0{
  // At most PageSize (100) URL parameters, independent of sitemap size.
  placeholders:=strings.TrimRight(strings.Repeat("?,",len(selected)),",")
  detailArgs:=[]any{filter.MonitorID}
  for _,raw:=range selected{detailArgs=append(detailArgs,raw)}
  query:=`SELECT p.url,p.checked_at,p.http_status,p.title,p.canonical,p.robots,p.noindex,p.last_error`+pageAuditExtendedColumns+from+pageAuditExtendedJoin+` WHERE p.monitor_id=? AND p.url IN (`+placeholders+`)`+order
  details,e:=tx.Query(query,detailArgs...);if e!=nil{return PageAuditPage{},e};defer details.Close()
  for details.Next(){
   var v PageAuditResult;var noindex int
   if e=scanPageAuditExtended(details,&v,&noindex);e!=nil{return PageAuditPage{},e}
   v.Noindex=noindex!=0;decoratePageAudit(&v)
   result.Results=append(result.Results,v)
  }
  if e=details.Err();e!=nil{return PageAuditPage{},e}
  if e=details.Close();e!=nil{return PageAuditPage{},e}
 }
 if err=tx.Commit();err!=nil{return PageAuditPage{},err}
 return result,nil
}
