package pageaudit

import "testing"

func TestPotentialReviewAttribution(t *testing.T){
 for _,tc:=range []struct{name string;change func(*ConflictInput);want PotentialIndexStatus}{
  {"different final URL without trace",func(i *ConflictInput){i.ResponseURL="https://example.com/b";i.RedirectKnown=false},PotentialRedirect},
  {"redirect ending at source",func(i *ConflictInput){i.Redirected=true},PotentialRedirect},
  {"malformed redirect",func(i *ConflictInput){i.RedirectMalformed=true},PotentialUnavailable},
  {"failed response with stale metadata",func(i *ConflictInput){i.FetchFailed=true},PotentialUnavailable},
  {"partial response",func(i *ConflictInput){i.HTTPStatus=206},PotentialUnknown},
  {"no response content",func(i *ConflictInput){i.HTTPStatus=204},PotentialUnavailable},
  {"invalid response URL",func(i *ConflictInput){i.ResponseURL="not a URL"},PotentialUnknown},
 }{
  t.Run(tc.name,func(t *testing.T){
   in:=potentialFixture();in.InSitemap=true
   in.Robots.Googlebot.Combined.Noindex=true
   in.Robots.Googlebot.IndexStatus="blocked"
   tc.change(&in)
   got:=AnalyzePotentialIndexability(in).Googlebot
   if got.Status!=tc.want||!got.Incomplete{t.Fatalf("decision %+v want %s",got,tc.want)}
   for _,reason:=range got.Reasons{if reason=="noindex"{t.Fatalf("misattributed %+v",got)}}
   for _,finding:=range AnalyzeConflicts(in).Findings{
    if finding.Code=="sitemap_noindex"{t.Fatalf("misattributed conflict %+v",finding)}
   }
  })
 }
}

func TestPotentialReviewIndependentScopes(t *testing.T){
 in:=potentialFixture()
 in.Robots.Googlebot.Incomplete=true
 in.Robots.Googlebot.IndexStatus="unknown"
 in.Robots.Incomplete=true
 got:=AnalyzePotentialIndexability(in)
 if got.Googlebot.Status!=PotentialUnknown||!got.Googlebot.Incomplete||got.Yandex.Status!=PotentialIndexable||got.Yandex.Incomplete{t.Fatalf("scope contamination %+v",got)}
}
