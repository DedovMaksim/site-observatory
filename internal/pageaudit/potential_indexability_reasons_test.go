package pageaudit

import "testing"

func TestPotentialIndexabilityExtendedReasons(t *testing.T){
 for _,tc:=range []struct{name string;change func(*ConflictInput);status PotentialIndexStatus;reason string}{
  {"fetch failure",func(i *ConflictInput){i.FetchFailed=true;i.ResponseKnown=false},PotentialUnavailable,"fetch_failed"},
  {"malformed redirect",func(i *ConflictInput){i.RedirectMalformed=true;i.Redirected=true;i.ResponseKnown=false},PotentialUnavailable,"redirect_malformed_location"},
  {"no content",func(i *ConflictInput){i.HTTPStatus=204},PotentialUnavailable,"response_without_full_content"},
  {"reset content",func(i *ConflictInput){i.HTTPStatus=205},PotentialUnavailable,"response_without_full_content"},
  {"partial content",func(i *ConflictInput){i.HTTPStatus=206},PotentialUnknown,"response_without_full_content"},
  {"canonical conflict",func(i *ConflictInput){i.Canonical.Status=CanonicalConflict},PotentialUnknown,"canonical_conflict"},
  {"invalid canonical",func(i *ConflictInput){i.Canonical.Status=CanonicalInvalid},PotentialUnknown,"canonical_invalid"},
  {"missing canonical",func(i *ConflictInput){i.Canonical.Status=CanonicalMissing},PotentialIndexable,"canonical_missing"},
  {"HTTP noindex",func(i *ConflictInput){i.Robots.Googlebot.Combined.Noindex=true;i.Robots.Googlebot.IndexStatus="blocked";i.Robots.Googlebot.IndexRestrictionSource="http"},PotentialNoindex,"noindex_http"},
  {"HTML noindex",func(i *ConflictInput){i.Robots.Googlebot.Combined.Noindex=true;i.Robots.Googlebot.IndexStatus="blocked";i.Robots.Googlebot.IndexRestrictionSource="html"},PotentialNoindex,"noindex_html"},
  {"contradictory status",func(i *ConflictInput){i.Robots.Googlebot.IndexStatus="blocked"},PotentialUnknown,"robots_unknown"},
 }{
  t.Run(tc.name,func(t *testing.T){
   in:=potentialFixture();tc.change(&in)
   got:=AnalyzePotentialIndexability(in).Googlebot
   if got.Status!=tc.status{t.Fatalf("decision %+v want %s",got,tc.status)}
   for _,reason:=range got.Reasons{if reason==tc.reason{return}}
   t.Fatalf("reason %s missing from %+v",tc.reason,got)
  })
 }
}
func TestPotentialNoindexBothSourcesAndCrawl(t *testing.T){
 in:=potentialFixture()
 in.Crawl.Googlebot.Status="blocked"
 in.Robots.Googlebot.Combined.Noindex=true
 in.Robots.Googlebot.IndexStatus="blocked"
 in.Robots.Googlebot.IndexRestrictionSource="both"
 in.Robots.Googlebot.IndexConflict=true
 got:=AnalyzePotentialIndexability(in).Googlebot
 if got.Status!=PotentialCrawlBlocked{t.Fatalf("decision %+v",got)}
 want:=map[string]bool{"crawl_blocked":true,"noindex":true,"noindex_html":true,"noindex_http":true,"robots_index_conflict":true}
 for _,reason:=range got.Reasons{delete(want,reason)}
 if len(want)!=0{t.Fatalf("missing %+v from %+v",want,got)}
}
