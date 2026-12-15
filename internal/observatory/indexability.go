package observatory

import (
 "context"
 "time"

 "example.com/site-observatory/internal/storage"
)

// IndexabilityCounts is the public read-only representation. Incomplete
// overlaps the seven mutually exclusive status buckets.
type IndexabilityCounts struct {
 Indexable int `json:"indexable"`
 Noindex int `json:"noindex"`
 CrawlBlocked int `json:"crawl_blocked"`
 Noncanonical int `json:"noncanonical"`
 Redirect int `json:"redirect"`
 Unavailable int `json:"unavailable"`
 Unknown int `json:"unknown"`
 Incomplete int `json:"incomplete"`
}

type IndexabilitySummary struct {
 MonitorID int64 `json:"monitor_id"`
 EvaluatedAt string `json:"evaluated_at"`
 Total int `json:"total"`
 Checked int `json:"checked"`
 Unchecked int `json:"unchecked"`
 All IndexabilityCounts `json:"all"`
 Googlebot IndexabilityCounts `json:"googlebot"`
 Yandex IndexabilityCounts `json:"yandex"`
}

func presentIndexabilityCounts(v storage.PotentialIndexCounts)IndexabilityCounts{
 return IndexabilityCounts{Indexable:v.Indexable,Noindex:v.Noindex,CrawlBlocked:v.CrawlBlocked,Noncanonical:v.Noncanonical,Redirect:v.Redirect,Unavailable:v.Unavailable,Unknown:v.Unknown,Incomplete:v.Incomplete}
}

// Indexability reports potential technical eligibility, not actual indexing.
func(s *Service) Indexability(ctx context.Context,id int64)(IndexabilitySummary,error){
 if _,err:=s.DB.Monitor(id);err!=nil{return IndexabilitySummary{},err}
 now:=time.Now().UTC()
 v,err:=s.DB.PotentialIndexabilitySummary(ctx,id,now)
 if err!=nil{return IndexabilitySummary{},err}
 return IndexabilitySummary{MonitorID:id,EvaluatedAt:now.Format(time.RFC3339),Total:v.Total,Checked:v.Checked,Unchecked:v.Unchecked,All:presentIndexabilityCounts(v.All),Googlebot:presentIndexabilityCounts(v.Googlebot),Yandex:presentIndexabilityCounts(v.Yandex)},nil
}
