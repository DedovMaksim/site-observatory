package pageaudit

import (
 "net/http"
 "strings"
 "testing"
)

func TestDiagnoseCanonical(t *testing.T){
 for _,tc:=range []struct{
  name,body,header string
  known bool
  status CanonicalStatus
  target string
 }{
  {"absent","<title>Test</title>","",true,CanonicalMissing,""},
  {"self","<link rel='canonical' href='/a'>","",true,CanonicalSelf,"https://example.com/a"},
  {"other","<link rel='canonical' href='/A'>","",true,CanonicalOther,"https://example.com/A"},
  {"empty","<link rel='canonical'>","",true,CanonicalInvalid,""},
  {"invalid","<link rel='canonical' href='javascript:bad'>","",true,CanonicalInvalid,""},
  {"mixed invalid","<link rel='canonical' href='/a'><link rel='canonical'>","",true,CanonicalInvalid,""},
  {"conflict","<link rel='canonical' href='/a'><link rel='canonical' href='/b'>","",true,CanonicalConflict,""},
  {"duplicate","<link rel='canonical' href='/a'><link rel='canonical' href='https://EXAMPLE.COM:443/a'>","",true,CanonicalSelf,"https://example.com/a"},
  {"header","", "</a>; rel=canonical",false,CanonicalSelf,"https://example.com/a"},
  {"no HTML","", "",false,CanonicalUnknown,""},
  {"both agree","<link rel='canonical' href='/a'>","</a>; rel=canonical",true,CanonicalSelf,"https://example.com/a"},
  {"both conflict","<link rel='canonical' href='/a'>","</b>; rel=canonical",true,CanonicalConflict,""},
  {"anchored","", "</a>; rel=canonical; anchor=\"/other\"",true,CanonicalUnknown,""},
  {"malformed","<link rel='canonical' href='/a'>","<broken",true,CanonicalUnknown,""},
  {"outside head","<html><head></head><body><link rel='canonical' href='/a'></body></html>","",true,CanonicalMissing,""},
 }{
  t.Run(tc.name,func(t *testing.T){
   h:=http.Header{}
   if tc.header!="" {h.Set("Link",tc.header)}
   got:=DiagnoseCanonical("https://example.com/a",ParseSEO(tc.body,h),tc.known)
   if got.Status!=tc.status||got.Target!=tc.target {t.Fatalf("unexpected diagnosis: %+v",got)}
  })
 }
}

func TestCanonicalDiagnosisFlags(t *testing.T){
 meta:=ParseSEO("<base href='http://other.example/catalog/'><link rel='canonical' href='item#part'>",http.Header{"Link":[]string{"<https://example.com/a>; rel=canonical"}})
 got:=DiagnoseCanonical("https://example.com/a",meta,true)
 if got.Status!=CanonicalConflict||!got.HTMLHTTPConflict||!got.Multiple||got.Relative!=1||got.External!=1||got.HTTPDowngrade!=1||got.Fragment!=1 {t.Fatalf("unexpected: %+v",got)}
 got=DiagnoseCanonical("https://example.com/a",ParseSEO(strings.Repeat("<link rel='canonical' href='/a'>",40),nil),true)
 if !got.Incomplete||got.Status!=CanonicalUnknown||!got.Duplicate||got.HTMLCount!=40 {t.Fatalf("unexpected: %+v",got)}
 got=DiagnoseCanonical("https://example.com/a",ParseSEO("<link rel='canonical' href='/a'>",http.Header{"Link":[]string{"</a>; rel=canonical"}}),true)
 if got.HTMLHTTPConflict||!got.Multiple||!got.Duplicate||got.Status!=CanonicalSelf {t.Fatalf("unexpected: %+v",got)}
}
