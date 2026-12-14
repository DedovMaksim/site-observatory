package storage

import (
 "context"
 "database/sql"
)

const pageAuditExtendedJoin = " LEFT JOIN page_audit_extended x ON x.monitor_id=p.monitor_id AND x.url=p.url AND x.checked_at=p.checked_at "
const pageAuditExtendedColumns = ", x.monitor_id IS NOT NULL, COALESCE(x.description,''), COALESCE(x.description_count,0), COALESCE(x.description_length,0), COALESCE(x.h1,''), COALESCE(x.h1_count,0), COALESCE(x.h2_count,0), COALESCE(x.h3_count,0), COALESCE(x.h4_count,0), COALESCE(x.h5_count,0), COALESCE(x.h6_count,0), COALESCE(x.empty_headings,0), COALESCE(x.heading_level_skips,0)"

func scanPageAuditExtended(rows *sql.Rows,v *PageAuditResult,noindex *int) error {
 return rows.Scan(&v.URL,&v.CheckedAt,&v.Status,&v.Title,&v.Canonical,&v.Robots,noindex,&v.Error,
 &v.ExtendedKnown,&v.Description,&v.DescriptionCount,&v.DescriptionLength,&v.H1,
 &v.HeadingCounts[0],&v.HeadingCounts[1],&v.HeadingCounts[2],&v.HeadingCounts[3],&v.HeadingCounts[4],&v.HeadingCounts[5],
 &v.EmptyHeadings,&v.HeadingLevelSkips)
}

// Save the extended snapshot in the same transaction as the HTTP result.
// A failed or non-HTML fetch must not appear to have missing SEO metadata.
func savePageAuditExtended(ctx context.Context,tx *sql.Tx,id int64,v PageAuditResult) error {
 if !v.ExtendedKnown || !v.IsHTML || v.Status<200 || v.Status>=300 || v.Error!="" {
  _,err:=tx.ExecContext(ctx,"DELETE FROM page_audit_extended WHERE monitor_id=? AND url=?",id,v.URL)
  return err
 }
 _,err:=tx.ExecContext(ctx,`INSERT INTO page_audit_extended(
 monitor_id,url,checked_at,description,description_count,description_length,h1,h1_count,h2_count,h3_count,h4_count,h5_count,h6_count,empty_headings,heading_level_skips)
 VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
 ON CONFLICT(monitor_id,url) DO UPDATE SET checked_at=excluded.checked_at,description=excluded.description,
 description_count=excluded.description_count,description_length=excluded.description_length,h1=excluded.h1,
 h1_count=excluded.h1_count,h2_count=excluded.h2_count,h3_count=excluded.h3_count,h4_count=excluded.h4_count,h5_count=excluded.h5_count,h6_count=excluded.h6_count,
 empty_headings=excluded.empty_headings,heading_level_skips=excluded.heading_level_skips`,
 id,v.URL,v.CheckedAt,v.Description,v.DescriptionCount,v.DescriptionLength,v.H1,
 v.HeadingCounts[0],v.HeadingCounts[1],v.HeadingCounts[2],v.HeadingCounts[3],v.HeadingCounts[4],v.HeadingCounts[5],v.EmptyHeadings,v.HeadingLevelSkips)
 return err
}

// PageAuditCoverage reads only the requested monitor in one SQL snapshot.
// Polling does not need issue aggregates or other monitors' configurations.
func(d *DB) PageAuditCoverage(id int64)(total,checked,known int,enabled bool,err error){
 err=d.QueryRow(`SELECT
 (SELECT COUNT(*) FROM sitemap_urls WHERE monitor_id=m.id),
 COUNT(p.url),COUNT(x.monitor_id),COALESCE(a.enabled,0)
 FROM monitors m LEFT JOIN page_audit_settings a ON a.monitor_id=m.id
 LEFT JOIN sitemap_urls su ON su.monitor_id=m.id
 LEFT JOIN page_audit_results p ON p.monitor_id=su.monitor_id AND p.url=su.url`+pageAuditExtendedJoin+`
 WHERE m.id=? GROUP BY m.id,a.enabled`,id).Scan(&total,&checked,&known,&enabled)
 return
}
