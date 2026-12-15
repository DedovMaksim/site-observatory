package robots

import "testing"

func TestEvaluatePriority(t *testing.T){
 s:=ParseRules("User-agent: *\nDisallow: /\nAllow: /public/\nDisallow: /public/private/\nAllow: /equal\nDisallow: /equal\n")
 e:=s.Evaluator("googlebot")
 for _,tc:=range []struct{path,status,pattern string}{
  {"/","blocked","/"},
  {"/public/a","allowed","/public/"},
  {"/public/private/a","blocked","/public/private/"},
  {"/equal","allowed","/equal"},
 }{
  got:=e.Evaluate("https://example.com"+tc.path)
  if got.Status!=tc.status||!got.Matched||got.Rule.Pattern!=tc.pattern||got.Incomplete{t.Fatalf("%s: %+v",tc.path,got)}
 }
}
func TestEvaluateGroupsAndDefault(t *testing.T){
 s:=ParseRules("User-agent: *\nDisallow: /\nUser-agent: Googlebot\nDisallow: /private/\nUser-agent: Googlebot\nAllow: /private/public/\nUser-agent: Yandex\nDisallow:\n")
 for _,tc:=range []struct{agent,path,status string;matched bool}{
  {"googlebot","/","allowed",false},
  {"googlebot","/private/a","blocked",true},
  {"googlebot","/private/public/a","allowed",true},
  {"yandex","/","allowed",false},
  {"otherbot","/","blocked",true},
 }{
  got:=s.Evaluator(tc.agent).Evaluate("https://example.com"+tc.path)
  if got.Status!=tc.status||got.Matched!=tc.matched{t.Fatalf("%+v: %+v",tc,got)}
 }
}
func TestEvaluateIncomplete(t *testing.T){
 s:=ParseRules("User-agent: *\nDisallow: /a%ZZ\nAllow: /")
 got:=s.Evaluator("googlebot").Evaluate("https://example.com/")
 if got.Status!="unknown"||!got.Incomplete||!got.Matched{t.Fatalf("invalid rule %+v",got)}
 got=ParseRules("").Evaluator("googlebot").Evaluate("not a URL")
 if got.Status!="unknown"||!got.Incomplete{t.Fatalf("invalid URL %+v",got)}
 got=(RuleSet{Incomplete:true}).Evaluator("googlebot").Evaluate("https://example.com/")
 if got.Status!="unknown"||!got.Incomplete{t.Fatalf("incomplete rules %+v",got)}
}
func TestEvaluateOrderIndependentTie(t *testing.T){
 for _,source:=range []string{"Allow: /x\nDisallow: /x","Disallow: /x\nAllow: /x"}{
  got:=ParseRules("User-agent: *\n"+source).Evaluator("googlebot").Evaluate("https://example.com/x")
  if got.Status!="allowed"||!got.Rule.Allow{t.Fatalf("tie %+v",got)}
 }
}
