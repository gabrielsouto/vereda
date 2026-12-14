package web
import("net/http";"net/http/httptest";"testing")
func TestRedirectRouteRoundTrip(t *testing.T){
 mux:=http.NewServeMux();r:=NewRouterAt(mux,"/portal")
 r.HandleRoute("articles","GET /articles/{slug}",RouteOptions{Patterns:map[string]string{"slug":"[a-z-]+"}},http.HandlerFunc(func(w http.ResponseWriter,req *http.Request){w.Write([]byte(req.PathValue("slug")))}))
 r.RedirectRoute("legacy","GET /old/{slug}",RouteOptions{},"articles",301,func(req *http.Request)RouteURL{
  return RouteURL{Params:RouteDefaults(map[string]string{"slug":req.PathValue("slug")},nil),Query:KeepQuery(req.URL.Query(),"page")}
 })
 w:=httptest.NewRecorder();mux.ServeHTTP(w,httptest.NewRequest("GET","/portal/old/a-b?page=2&token=secret",nil))
 if w.Code!=301||w.Header().Get("Location")!="/portal/articles/a-b?page=2"{t.Fatal(w.Code,w.Header())}
 info,params,err:=MatchRoute(mux,"GET",w.Header().Get("Location"))
 if err!=nil||info.Name!="articles"||params["slug"]!="a-b"{t.Fatal(info,params,err)}
 w=httptest.NewRecorder();mux.ServeHTTP(w,httptest.NewRequest("GET","/portal/old/123",nil))
 if w.Code!=404{t.Fatal(w.Code)}
}
