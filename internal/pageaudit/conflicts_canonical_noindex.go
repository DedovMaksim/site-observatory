package pageaudit

// A canonical pointing elsewhere from a noindex page is a potentially
// competing signal, not proof of an invalid canonical or indexing failure.
// A self canonical with noindex is often intentional and is left to the
// sitemap consistency rule rather than treated as a conflict by itself.
func(c *conflictContext) analyzeCanonicalNoindex(){
 in:=c.input
 if !c.ownResponse||in.Canonical==nil{return}
 canonical:=in.Canonical
 if canonical.Status!=CanonicalOther||canonical.Incomplete{return}
 target,err:=NormalizePageURL(canonical.Target)
 if err!=nil{c.result.Incomplete=true;return}
 source,err:=NormalizePageURL(in.URL)
 if err!=nil||source.URL==target.URL{c.result.Incomplete=true;return}
 if in.Robots!=nil{
  for _,v:=range robotsConflictScopes(in.Robots){
   if v.rules.Combined.Noindex{c.add("canonical_source_noindex",v.scope,target.URL)}
  }
 }
 // Never use the legacy broad Noindex flag, or directives obtained at a
 // different final URL. A target snapshot must identify this exact target.
 t:=in.Target
 if t==nil{c.result.Incomplete=true;return}
 observed,err:=NormalizePageURL(t.URL)
 if err!=nil||observed.URL!=target.URL||!t.HTTPKnown||t.HTTPStatus<200||t.HTTPStatus>=300||!t.RedirectKnown||t.Redirect||t.Robots==nil{
  c.result.Incomplete=true;return
 }
 if t.Robots.Incomplete{c.result.Incomplete=true}
 for _,v:=range robotsConflictScopes(t.Robots){
  if v.rules.Combined.Noindex{c.add("canonical_target_noindex",v.scope,target.URL)}
 }
}

type scopedRobotsConflict struct {
 scope ConflictScope
 rules RobotsScopeDiagnosis
}

// All represents generic directives. Bot scopes are reported separately
// only when a restriction is not already covered by the generic finding.
func robotsConflictScopes(d *RobotsDiagnosis)[]scopedRobotsConflict{
 if d.All.Combined.Noindex{return []scopedRobotsConflict{{ScopeAll,d.All}}}
 return []scopedRobotsConflict{{ScopeGooglebot,d.Googlebot},{ScopeYandex,d.Yandex}}
}
