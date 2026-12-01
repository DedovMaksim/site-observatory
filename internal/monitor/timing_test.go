package monitor

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHTTPCheckTiming(t *testing.T){
	s:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		if r.URL.Path=="/"{http.Redirect(w,r,"/done",http.StatusFound);return}
		w.WriteHeader(http.StatusOK)
	}))
	defer s.Close()
	c:=Checker{AllowPrivate:true}.Check(context.Background(),s.URL,5)
	if !c.Success||c.Timing==nil{t.Fatalf("check failed: %+v",c)}
	v:=c.Timing
	if v.DNSMS==nil||v.TCPMS==nil||v.TTFBMS==nil||v.TLSMS!=nil||v.Redirects!=1||v.IPVersion()!="IPv4"{t.Fatalf("unexpected timing: %+v",v)}
	if *v.TTFBMS>c.Latency{t.Fatalf("TTFB exceeds total: %d > %d",*v.TTFBMS,c.Latency)}
}

func TestBlockedCheckTiming(t *testing.T){
	c:=Checker{}.Check(context.Background(),"http://localhost/",5)
	if c.Success||c.Timing==nil||c.Timing.TCPMS!=nil||c.Timing.TTFBMS!=nil{t.Fatalf("blocked target: %+v",c)}
}
