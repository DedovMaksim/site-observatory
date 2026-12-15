package storage

import (
 "testing"

 "example.com/site-observatory/internal/pageaudit"
)

func TestPotentialIndexSummary(t *testing.T){
 statuses:=[]pageaudit.PotentialIndexStatus{
  pageaudit.PotentialIndexable,pageaudit.PotentialNoindex,pageaudit.PotentialCrawlBlocked,
  pageaudit.PotentialNoncanonical,pageaudit.PotentialRedirect,pageaudit.PotentialUnavailable,pageaudit.PotentialUnknown,
 }
 rows:=map[string]PageConflictObservation{}
 for i,status:=range statuses{
  checked:="2026-12-15T00:00:00Z"
  if status==pageaudit.PotentialUnknown{checked=""}
  rows[string(rune('a'+i))]=PageConflictObservation{CheckedAt:checked,Potential:pageaudit.PotentialIndexability{
   All:pageaudit.PotentialIndexDecision{Status:status,Incomplete:i>=4},
   Googlebot:pageaudit.PotentialIndexDecision{Status:status,Incomplete:i>=4},
   Yandex:pageaudit.PotentialIndexDecision{Status:pageaudit.PotentialUnknown,Incomplete:true},
  }}
 }
 got:=SummarizePotentialIndexability(rows)
 want:=PotentialIndexCounts{Indexable:1,Noindex:1,CrawlBlocked:1,Noncanonical:1,Redirect:1,Unavailable:1,Unknown:1,Incomplete:3}
 if got.Total!=7||got.Checked!=6||got.Unchecked!=1||got.All!=want||got.Googlebot!=want||got.Yandex!=(PotentialIndexCounts{Unknown:7,Incomplete:7}){t.Fatalf("summary %+v",got)}
 if empty:=SummarizePotentialIndexability(nil);empty!=(PotentialIndexSummary{}){t.Fatalf("empty %+v",empty)}
}

func TestPotentialIndexSummaryFutureStatus(t *testing.T){
 rows:=map[string]PageConflictObservation{"a":{Potential:pageaudit.PotentialIndexability{Googlebot:pageaudit.PotentialIndexDecision{Status:"future",Incomplete:true}}}}
 got:=SummarizePotentialIndexability(rows)
 if got.Total!=1||got.Unchecked!=1||got.Googlebot.Unknown!=1||got.All.Unknown!=1||got.Yandex.Unknown!=1{t.Fatalf("summary %+v",got)}
}
