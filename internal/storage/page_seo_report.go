package storage

import (
 "context"
 "database/sql"
 "fmt"
)

// One aggregate snapshot, not an event stream. Count only enabled audits
// with current sitemap membership; unknown metadata is not a missing tag.
func pageSEOReportLines(ctx context.Context,tx *sql.Tx)([]string,error){
 var sites,total,checked,known,description,h1,other int
 err:=tx.QueryRowContext(ctx,`SELECT COUNT(DISTINCT m.id),COUNT(su.url),COUNT(p.url),COUNT(x.url),
 COALESCE(SUM(CASE WHEN x.url IS NOT NULL AND x.description_length=0 THEN 1 ELSE 0 END),0),
 COALESCE(SUM(CASE WHEN x.url IS NOT NULL AND (x.h1_count=0 OR TRIM(x.h1)='') THEN 1 ELSE 0 END),0),
 COALESCE(SUM(CASE WHEN x.url IS NOT NULL AND (x.description_count>1 OR x.h1_count>1 OR x.empty_headings>0 OR x.heading_level_skips>0) THEN 1 ELSE 0 END),0)
 FROM monitors m JOIN page_audit_settings a ON a.monitor_id=m.id
 JOIN sitemap_settings sm ON sm.monitor_id=m.id
 LEFT JOIN sitemap_urls su ON su.monitor_id=m.id
 LEFT JOIN page_audit_results p ON p.monitor_id=su.monitor_id AND p.url=su.url
 LEFT JOIN page_audit_extended x ON x.monitor_id=p.monitor_id AND x.url=p.url AND x.checked_at=p.checked_at
 WHERE m.enabled=1 AND a.enabled=1 AND sm.enabled=1 AND sm.has_baseline=1`).Scan(&sites,&total,&checked,&known,&description,&h1,&other)
 if err!=nil{return nil,err}
 if sites==0{return nil,nil}
 lines:=[]string{"","🔎 SEO — текущий снимок",fmt.Sprintf("Сайтов: %d; проверено URL: %d/%d; расширенные данные: %d",sites,checked,total,known)}
 if known==0{return append(lines,"Расширенные SEO-данные пока недоступны."),nil}
 return append(lines,fmt.Sprintf("Без Description: %d; без H1: %d; прочие замечания: %d URL.",description,h1,other),"Подробности: раздел «Страницы» / API. Категории могут пересекаться."),nil
}
