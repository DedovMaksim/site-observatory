package pageaudit

// A canonical declaration on a successful direct response can point to a
// redirecting URL. This is a diagnostic signal, not proof of indexing failure.
// Canonical metadata from a redirected response belongs to its final URL.
func(c *conflictContext) analyzeCanonicalRedirects(){
 in:=c.input
 if !c.ownResponse||in.Canonical==nil||in.Canonical.Status!=CanonicalOther||in.Canonical.Incomplete{return}
 target,err:=NormalizePageURL(in.Canonical.Target)
 if err!=nil{c.result.Incomplete=true;return}
 source,err:=NormalizePageURL(in.URL)
 if err!=nil||source.URL==target.URL{c.result.Incomplete=true;return}
 t:=in.Target
 if t==nil{c.result.Incomplete=true;return}
 observed,err:=NormalizePageURL(t.URL)
 if err!=nil||observed.URL!=target.URL{c.result.Incomplete=true;return}
 if !t.RedirectKnown{c.result.Incomplete=true;return}
 switch{
 case t.RedirectLoop:
  c.add("canonical_target_redirect_loop",ScopePage,target.URL)
 case t.RedirectLimit:
  c.add("canonical_target_redirect_limit",ScopePage,target.URL)
 case t.Redirect:
  c.add("canonical_target_redirect",ScopePage,target.URL)
 }
}
