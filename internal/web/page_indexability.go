package web

import (
 "time"

 "example.com/site-observatory/internal/storage"
)

type pageIndexabilityMetric struct{
 Label string
 Count int
}
type pageIndexabilityBot struct{
 Name string
 Indexable int
 Metrics []pageIndexabilityMetric
 Incomplete int
}
type pageIndexabilityView struct{
 Total,Checked,Unchecked int
 EvaluatedAt string
 Bots []pageIndexabilityBot
}
func makePageIndexabilityView(v storage.PotentialIndexSummary,now time.Time)*pageIndexabilityView{
 bot:=func(name string,c storage.PotentialIndexCounts)pageIndexabilityBot{
  return pageIndexabilityBot{Name:name,Indexable:c.Indexable,Incomplete:c.Incomplete,Metrics:[]pageIndexabilityMetric{
   {"Noindex",c.Noindex},{"Обход запрещён (robots.txt)",c.CrawlBlocked},{"Другой Canonical",c.Noncanonical},
   {"Перенаправления",c.Redirect},{"Недоступные",c.Unavailable},{"Неизвестно",c.Unknown},
  }}
 }
 return &pageIndexabilityView{Total:v.Total,Checked:v.Checked,Unchecked:v.Unchecked,EvaluatedAt:now.UTC().Format("2006-01-02 15:04:05"),Bots:[]pageIndexabilityBot{bot("Googlebot",v.Googlebot),bot("Yandex",v.Yandex)}}
}
