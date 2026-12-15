package pageaudit

import "testing"

func TestCanonicalRedirectConflicts(t *testing.T){
 a,b:="https://example.com/a","https://example.com/b"
 for _,tc:=range []struct{name string;target ConflictTarget;code string}{
  {"direct",ConflictTarget{URL:b,RedirectKnown:true,HTTPKnown:true,HTTPStatus:200},""},
  {"redirect",ConflictTarget{URL:b,RedirectKnown:true,Redirect:true,HTTPKnown:true,HTTPStatus:200},"canonical_target_redirect"},
  {"loop",ConflictTarget{URL:b,RedirectKnown:true,Redirect:true,RedirectLoop:true},"canonical_target_redirect_loop"},
  {"limit",ConflictTarget{URL:b,RedirectKnown:true,Redirect:true,RedirectLimit:true},"canonical_target_redirect_limit"},
  {"loop takes precedence",ConflictTarget{URL:b,RedirectKnown:true,Redirect:true,RedirectLoop:true,RedirectLimit:true},"canonical_target_redirect_loop"},
  {"unknown",ConflictTarget{URL:b,Redirect:true},""},
  {"wrong target",ConflictTarget{URL:"https://example.com/c",RedirectKnown:true,Redirect:true},""},
 }{
  t.Run(tc.name,func(t *testing.T){
   in:=ConflictInput{URL:a,ResponseURL:a,ResponseKnown:true,HTTPStatus:200,Canonical:&CanonicalDiagnosis{Status:CanonicalOther,Target:b},Target:&tc.target}
   got:=AnalyzeConflicts(in)
   if tc.code==""{
    if len(got.Findings)!=0{t.Fatalf("unexpected findings %+v",got)}
   }else if len(got.Findings)!=1||got.Findings[0]!=(Conflict{Code:tc.code,Scope:ScopePage,URL:a,RelatedURL:b}){t.Fatalf("analysis %+v",got)}
  })
 }
}
func TestCanonicalRedirectResponseAttribution(t *testing.T){
 a,b,c:="https://example.com/a","https://example.com/b","https://example.com/c"
 in:=ConflictInput{URL:a,ResponseURL:b,ResponseKnown:true,HTTPStatus:200,RedirectKnown:true,Redirected:true,Canonical:&CanonicalDiagnosis{Status:CanonicalOther,Target:c},Target:&ConflictTarget{URL:c,RedirectKnown:true,Redirect:true}}
 if got:=AnalyzeConflicts(in);len(got.Findings)!=0{t.Fatalf("redirected source %+v",got)}
 in.ResponseURL=a;in.Redirected=false;in.Canonical.Incomplete=true
 if got:=AnalyzeConflicts(in);len(got.Findings)!=0{t.Fatalf("incomplete canonical %+v",got)}
 in.Canonical=&CanonicalDiagnosis{Status:CanonicalSelf,Target:a}
 if got:=AnalyzeConflicts(in);len(got.Findings)!=0{t.Fatalf("self canonical %+v",got)}
}
