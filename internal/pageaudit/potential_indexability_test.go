package pageaudit

import "testing"

func potentialFixture() ConflictInput{
 u:="https://example.com/a"
 allowed:=CrawlSignal{Status:"allowed"}
 rules:=RobotsScopeDiagnosis{IndexStatus:"unspecified"}
 return ConflictInput{URL:u,ResponseURL:u,ResponseKnown:true,HTTPStatus:200,RedirectKnown:true,
  Canonical:&CanonicalDiagnosis{Status:CanonicalSelf,Target:u},
  Robots:&RobotsDiagnosis{All:rules,Googlebot:rules,Yandex:rules},
  Crawl:CrawlSignals{All:allowed,Googlebot:allowed,Yandex:allowed}}
}

func TestPotentialIndexabilityPriority(t *testing.T){
 for _,tc:=range []struct{name string;change func(*ConflictInput);want PotentialIndexStatus}{
  {"clean",func(*ConflictInput){},PotentialIndexable},
  {"missing canonical",func(i *ConflictInput){i.Canonical=&CanonicalDiagnosis{Status:CanonicalMissing}},PotentialIndexable},
  {"unknown canonical",func(i *ConflictInput){i.Canonical=nil},PotentialUnknown},
  {"conflicting canonical",func(i *ConflictInput){i.Canonical.Status=CanonicalConflict},PotentialUnknown},
  {"other",func(i *ConflictInput){i.Canonical=&CanonicalDiagnosis{Status:CanonicalOther,Target:"https://example.com/b"}},PotentialNoncanonical},
  {"noindex",func(i *ConflictInput){i.Robots.Googlebot.Combined.Noindex=true;i.Robots.Googlebot.IndexStatus="blocked"},PotentialNoindex},
  {"crawl block",func(i *ConflictInput){i.Crawl.Googlebot.Status="blocked";i.Robots.Googlebot.Combined.Noindex=true},PotentialCrawlBlocked},
  {"unknown crawl",func(i *ConflictInput){i.Crawl.Googlebot.Status="unknown"},PotentialUnknown},
  {"unknown redirects",func(i *ConflictInput){i.RedirectKnown=false},PotentialUnknown},
  {"redirect",func(i *ConflictInput){i.Redirected=true;i.ResponseURL="https://example.com/b"},PotentialRedirect},
  {"loop",func(i *ConflictInput){i.RedirectLoop=true;i.Redirected=true;i.ResponseKnown=false},PotentialUnavailable},
  {"http error",func(i *ConflictInput){i.HTTPStatus=404},PotentialUnavailable},
  {"unobserved",func(i *ConflictInput){i.ResponseKnown=false},PotentialUnknown},
  {"incomplete rules",func(i *ConflictInput){i.Robots.Googlebot.Incomplete=true},PotentialUnknown},
 }{
  t.Run(tc.name,func(t *testing.T){
   in:=potentialFixture();tc.change(&in)
   got:=AnalyzePotentialIndexability(in).Googlebot
   if got.Status!=tc.want{t.Fatalf("decision %+v want %s",got,tc.want)}
   if got.Status==PotentialIndexable&&got.Incomplete{t.Fatal("positive incomplete decision")}
  })
 }
}

func TestPotentialIndexabilityScopesAndAttribution(t *testing.T){
 in:=potentialFixture()
 in.Crawl.Googlebot.Status="blocked"
 in.Robots.Yandex.Combined.Noindex=true
 in.Robots.Yandex.IndexStatus="blocked"
 got:=AnalyzePotentialIndexability(in)
 if got.All.Status!=PotentialIndexable||got.Googlebot.Status!=PotentialCrawlBlocked||got.Yandex.Status!=PotentialNoindex{t.Fatalf("scopes %+v",got)}
 in.ResponseURL="https://example.com/b"
 in.Redirected=true
 got=AnalyzePotentialIndexability(in)
 if got.Yandex.Status!=PotentialRedirect{t.Fatalf("redirect %+v",got)}
 for _,reason:=range got.Yandex.Reasons{if reason=="noindex"{t.Fatalf("misattributed directive %+v",got)}}
}
