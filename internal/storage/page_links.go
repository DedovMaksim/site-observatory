package storage

import (
 "context"
 "database/sql"
 "fmt"
 "strings"

 "example.com/site-observatory/internal/pageaudit"
)

// This is an edge limit per monitored site, not a network crawl limit.
// A link repeated on two source pages consumes two edges.
const MaxMonitorLinkEdges = 100000

func (d *DB) MigratePageLinks() error {
 _, err := d.Exec(`
 CREATE TABLE IF NOT EXISTS page_link_snapshots (
  monitor_id INTEGER NOT NULL,
  source_url TEXT NOT NULL,
  response_url TEXT NOT NULL,
  observed_at TEXT NOT NULL,
  fresh INTEGER NOT NULL,
  truncated INTEGER NOT NULL,
  link_count INTEGER NOT NULL,
  PRIMARY KEY(monitor_id,source_url),
  FOREIGN KEY(monitor_id,source_url) REFERENCES sitemap_urls(monitor_id,url) ON DELETE CASCADE
 );
 CREATE TABLE IF NOT EXISTS page_link_edges (
  monitor_id INTEGER NOT NULL,
  source_url TEXT NOT NULL,
  target_url TEXT NOT NULL,
  anchor TEXT NOT NULL,
  internal INTEGER NOT NULL,
  PRIMARY KEY(monitor_id,source_url,target_url),
  FOREIGN KEY(monitor_id,source_url) REFERENCES page_link_snapshots(monitor_id,source_url) ON DELETE CASCADE
 );
 CREATE INDEX IF NOT EXISTS idx_page_link_target ON page_link_edges(monitor_id,target_url);
 CREATE TRIGGER IF NOT EXISTS page_links_monitor_url_changed
 AFTER UPDATE OF url ON monitors WHEN OLD.url <> NEW.url
 BEGIN
  DELETE FROM page_link_snapshots WHERE monitor_id=OLD.id;
 END;
 `)
 return err
}

// savePageLinks participates in the same transaction as the SEO result.
// Unavailable HTML is not evidence that previously discovered links vanished.
func savePageLinks(ctx context.Context, tx *sql.Tx, id int64, v PageAuditResult) error {
 if v.LinkSiteURL == "" { return nil } // older callers have no link observation
 var eligible int
 err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM sitemap_urls su
 JOIN monitors m ON m.id=su.monitor_id
 JOIN sitemap_settings sm ON sm.monitor_id=m.id
 JOIN page_audit_settings a ON a.monitor_id=m.id
 WHERE m.id=? AND m.url=? AND su.url=? AND m.enabled=1 AND a.enabled=1 AND sm.enabled=1 AND sm.has_baseline=1`,
 id,v.LinkSiteURL,v.URL).Scan(&eligible)
 if err != nil { return err }
 if eligible != 1 { return nil }
 if v.Links == nil || v.Error != "" || !v.IsHTML || v.Status < 200 || v.Status >= 300 {
  _, err = tx.ExecContext(ctx, `UPDATE page_link_snapshots SET fresh=0 WHERE monitor_id=? AND source_url=?`,id,v.URL)
  return err
 }

 // Sum one small snapshot row per source, not all link edges. Replacing a
 // source releases its previous allocation before applying the site quota.
 var used int
 if err = tx.QueryRowContext(ctx,`SELECT COALESCE(SUM(link_count),0) FROM page_link_snapshots WHERE monitor_id=? AND source_url<>?`,id,v.URL).Scan(&used); err != nil { return err }
 available := max(0, MaxMonitorLinkEdges-used)
 links, truncated := boundedPageLinks(v.Links, available)
 _, err = tx.ExecContext(ctx,`INSERT INTO page_link_snapshots(monitor_id,source_url,response_url,observed_at,fresh,truncated,link_count)
 VALUES(?,?,?,?,1,?,?) ON CONFLICT(monitor_id,source_url) DO UPDATE SET
 response_url=excluded.response_url,observed_at=excluded.observed_at,fresh=1,truncated=excluded.truncated,link_count=excluded.link_count`,
 id,v.URL,v.Links.ResponseURL,v.CheckedAt,truncated,len(links))
 if err != nil { return err }
 // Delete only removed destinations: unchanged edges keep probe state.
 deleteSQL := `DELETE FROM page_link_edges WHERE monitor_id=? AND source_url=?`
 args := []any{id,v.URL}
 if len(links)>0 {
  deleteSQL += " AND target_url NOT IN ("+strings.TrimSuffix(strings.Repeat("?,",len(links)),",")+")"
  for _,link:=range links{args=append(args,link.URL)}
 }
 if _,err=tx.ExecContext(ctx,deleteSQL,args...);err!=nil{return err}
 if len(links)==0 { return nil }
 stmt,err := tx.PrepareContext(ctx,`INSERT INTO page_link_edges(monitor_id,source_url,target_url,anchor,internal) VALUES(?,?,?,?,?) ON CONFLICT(monitor_id,source_url,target_url) DO UPDATE SET anchor=excluded.anchor,internal=excluded.internal WHERE anchor<>excluded.anchor OR internal<>excluded.internal`)
 if err != nil { return err }
 defer stmt.Close()
 for _, link := range links {
  if _,err = stmt.ExecContext(ctx,id,v.URL,link.URL,link.Anchor,link.Internal); err != nil { return err }
 }
 return nil
}

// Defend the storage budget even for callers other than the HTML parser.
func boundedPageLinks(snapshot *pageaudit.LinkSnapshot, available int) ([]pageaudit.DiscoveredLink, bool) {
 limit := min(pageaudit.MaxPageLinks, max(0,available))
 links := make([]pageaudit.DiscoveredLink,0,min(limit,len(snapshot.Links)))
 truncated := snapshot.Truncated
 seen := make(map[string]bool)
 used := 0
 for _, link := range snapshot.Links {
  if seen[link.URL] { continue }
  if len(links)>=limit || len(link.URL)>pageaudit.MaxLinkURLBytes || len(link.Anchor)>pageaudit.MaxLinkAnchorBytes || used+len(link.URL)+len(link.Anchor)>pageaudit.MaxPageLinkBytes {
   truncated = true
   continue
  }
  seen[link.URL]=true
  used+=len(link.URL)+len(link.Anchor)
  links=append(links,link)
 }
 return links,truncated
}

type PageLinkInventory struct {
 SourceURL, ResponseURL, ObservedAt string
 Fresh, Truncated bool
 Links []pageaudit.DiscoveredLink
}

// PageLinksForURL returns nil for a page that has never been observed.
// A non-nil empty inventory is different: HTML was successfully observed.
// A single query gives readers a consistent snapshot during recrawl.
func (d *DB) PageLinksForURL(id int64, sourceURL string) (*PageLinkInventory,error) {
 rows,err := d.Query(`SELECT s.source_url,s.response_url,s.observed_at,s.fresh,s.truncated,e.target_url,e.anchor,e.internal
 FROM page_link_snapshots s LEFT JOIN page_link_edges e ON e.monitor_id=s.monitor_id AND e.source_url=s.source_url
 WHERE s.monitor_id=? AND s.source_url=? ORDER BY e.target_url`,id,sourceURL)
 if err != nil { return nil,err }
 defer rows.Close()
 var result *PageLinkInventory
 for rows.Next() {
  var item PageLinkInventory
  var target,anchor sql.NullString
  var internal sql.NullBool
  if err=rows.Scan(&item.SourceURL,&item.ResponseURL,&item.ObservedAt,&item.Fresh,&item.Truncated,&target,&anchor,&internal); err != nil { return nil,fmt.Errorf("read page links: %w",err) }
  if result==nil { item.Links=[]pageaudit.DiscoveredLink{}; result=&item }
  if target.Valid { result.Links=append(result.Links,pageaudit.DiscoveredLink{URL:target.String,Anchor:anchor.String,Internal:internal.Bool}) }
 }
 return result,rows.Err()
}
