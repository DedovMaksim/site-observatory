package storage

import (
 "context"
 "time"

 "example.com/site-observatory/internal/pageaudit"
)

// PotentialIndexCounts counts each sitemap URL once per crawler. Incomplete
// overlaps the status buckets and must not be added to their total.
type PotentialIndexCounts struct {
 Indexable int
 Noindex int
 CrawlBlocked int
 Noncanonical int
 Redirect int
 Unavailable int
 Unknown int
 Incomplete int
}

type PotentialIndexSummary struct {
 Total int
 Checked int
 Unchecked int
 All PotentialIndexCounts
 Googlebot PotentialIndexCounts
 Yandex PotentialIndexCounts
}

func(c *PotentialIndexCounts) add(d pageaudit.PotentialIndexDecision){
 switch d.Status{
 case pageaudit.PotentialIndexable:c.Indexable++
 case pageaudit.PotentialNoindex:c.Noindex++
 case pageaudit.PotentialCrawlBlocked:c.CrawlBlocked++
 case pageaudit.PotentialNoncanonical:c.Noncanonical++
 case pageaudit.PotentialRedirect:c.Redirect++
 case pageaudit.PotentialUnavailable:c.Unavailable++
 default:c.Unknown++
 }
 if d.Incomplete{c.Incomplete++}
}

// SummarizePotentialIndexability uses the same observations as page-level
// diagnostics. Checked means a saved audit exists, not successful retrieval.
func SummarizePotentialIndexability(rows map[string]PageConflictObservation) PotentialIndexSummary{
 out:=PotentialIndexSummary{Total:len(rows)}
 for _,row:=range rows{
  if row.CheckedAt!=""{out.Checked++}else{out.Unchecked++}
  out.All.add(row.Potential.All)
  out.Googlebot.add(row.Potential.Googlebot)
  out.Yandex.add(row.Potential.Yandex)
 }
 return out
}

// PotentialIndexabilitySummary is a read-only convenience for callers that
// only need a site summary. Call the pure summarizer directly when page
// observations are already loaded, to avoid duplicate database reads.
func(d *DB) PotentialIndexabilitySummary(ctx context.Context,id int64,now time.Time)(PotentialIndexSummary,error){
 rows,err:=d.PageConflictObservations(ctx,id,now)
 if err!=nil{return PotentialIndexSummary{},err}
 return SummarizePotentialIndexability(rows),nil
}
