package acceptance

import(
 "context"
 "encoding/json"
 "os"
 "path/filepath"
 "reflect"
 "testing"
 "time"
 "github.com/gabrielsouto/vereda/app"
 "github.com/gabrielsouto/vereda/calendar"
 "github.com/gabrielsouto/vereda/container"
 "github.com/gabrielsouto/vereda/event"
 "github.com/gabrielsouto/vereda/nested"
 "github.com/gabrielsouto/vereda/validation"
)

func TestCakeAcceptance(t *testing.T){
 fixture:=os.Getenv("VEREDA_ACCEPTANCE_FIXTURE")
 if fixture==""{t.Skip("execute acceptance-fixture.php")}
 data,err:=os.ReadFile(fixture)
 if err!=nil{t.Fatal(err)}
 var want map[string]any
 if err=json.Unmarshal(data,&want);err!=nil{t.Fatal(err)}
 check:=func(t *testing.T,name string,value any){
  t.Helper()
  b,err:=json.Marshal(value);if err!=nil{t.Fatal(err)}
  var got any
  if err=json.Unmarshal(b,&got);err!=nil{t.Fatal(err)}
  if !reflect.DeepEqual(want[name],got){t.Errorf("%s: Go %#v; CakePHP %#v",name,got,want[name])}
 }
 t.Run("validation",func(t *testing.T){
  values:=[]any{}
  for _,v:=range []string{"é🙂","abc","","é","a"}{values=append(values,[]bool{validation.LengthBetween(2,2,"").Accept(v),validation.ByteLengthBetween(2,2,"").Accept(v)})}
  for _,v:=range []string{"a0b1c2d3-4567-489a-8bcd-0123456789ab","a0b1c2d3-4567-989a-8bcd-0123456789ab"}{values=append(values,validation.UUID("").Accept(v))}
  for _,v:=range []string{"::1","999.1.2.3"}{values=append(values,validation.IP("").Accept(v))}
  for _,v:=range []string{"2024-02-29","2025-02-29"}{values=append(values,validation.DateLayout("2006-01-02","").Accept(v))}
  for _,v:=range []int{-1,0,5,6}{values=append(values,validation.Range(0,5,"").Accept(v))}
  for _,v:=range []string{"ÁGUA","água","agua"}{values=append(values,validation.InListFold([]string{"ÁGUA"},"").Accept(v))}
  check(t,"validation",values)
 })
 t.Run("calendar",func(t *testing.T){
  loc,err:=time.LoadLocation("America/New_York");if err!=nil{t.Fatal(err)}
  c:=calendar.Calendar{Location:loc}
  date:=time.Date(2024,1,31,12,30,0,0,loc)
  from:=time.Date(2024,3,9,12,0,0,0,loc);to:=from.AddDate(0,0,2)
  check(t,"calendar",[]any{c.AddMonthsClamped(date,1).Format(time.RFC3339),c.AddMonthsClamped(date,-2).Format(time.RFC3339),c.CivilDaysBetween(from,to),c.CivilDaysBetween(to,from)})
 })
 t.Run("hash",func(t *testing.T){
  doc:=map[string]any{"rows":[]any{map[string]any{"id":1,"name":"a"},map[string]any{"id":2,"name":"b"}},"extra":map[string]any{"value":7}}
  ids,err:=nested.Extract(doc,"rows.{n}.id");if err!=nil{t.Fatal(err)}
  flat,err:=nested.Flatten(doc);if err!=nil{t.Fatal(err)}
  removed,ok,err:=nested.Remove(doc,"rows.0.name");if !ok||err!=nil{t.Fatal(ok,err)}
  check(t,"hash",[]any{ids,flat,removed})
 })
 t.Run("events",func(t *testing.T){
  var b event.Bus[int]
  order:=[]int{}
  b.On("fixture",20,func(context.Context,*event.Event[int])error{order=append(order,20);return nil})
  b.On("fixture",10,func(_ context.Context,e *event.Event[int])error{order=append(order,10);e.SetResult("final");e.Stop();return nil})
  b.On("fixture",1,func(_ context.Context,e *event.Event[int])error{order=append(order,1);e.SetResult("initial");return nil})
  e,err:=b.DispatchEvent(t.Context(),"fixture",0);if err!=nil{t.Fatal(err)}
  check(t,"events",[]any{order,e.Result(),e.Stopped()})
 })
 t.Run("services",func(t *testing.T){
  var reg container.Registry
  calls:=0
  factory:=func(context.Context)(int,error){calls++;return calls,nil}
  if err:=container.Register(&reg,container.Key[int]("shared"),container.Shared,factory);err!=nil{t.Fatal(err)}
  if err:=container.Register(&reg,container.Key[int]("transient"),container.Transient,factory);err!=nil{t.Fatal(err)}
  app,err:=reg.Build(t.Context());if err!=nil{t.Fatal(err)}
  scope:=app.Scope(t.Context());var values []int
  for _,name:=range []string{"shared","shared","transient","transient"}{
   v,err:=container.Resolve(scope,container.Key[int](name));if err!=nil{t.Fatal(err)};values=append(values,v)
  }
  check(t,"services",values)
 })
 t.Run("assets",func(t *testing.T){
  root:=t.TempDir()
  core,report,public:=filepath.Join(root,"core"),filepath.Join(root,"reports"),filepath.Join(root,"public")
  for _,dir:=range []string{core,report,public}{if err:=os.Mkdir(dir,0755);err!=nil{t.Fatal(err)}}
  write:=func(name,data string){t.Helper();if err:=os.WriteFile(name,[]byte(data),0600);err!=nil{t.Fatal(err)}}
  read:=func(name string)string{t.Helper();b,err:=os.ReadFile(name);if err!=nil{t.Fatal(err)};return string(b)}
  write(filepath.Join(core,"core.css"),"core")
  source:=filepath.Join(report,"report.css");write(source,"one")
  c,p:=app.Plugin{Name:"Core",AssetDirectory:core},app.Plugin{Name:"Reports",AssetDirectory:report}
  publish:=func(plugin app.Plugin,opt app.AssetPublishOptions){t.Helper();if _,err:=app.PublishAssetsWithOptions(t.Context(),public,plugin,opt);err!=nil{t.Fatal(err)}}
  remove:=func(plugin app.Plugin){t.Helper();if err:=app.RemovePublishedAssets(t.Context(),public,plugin);err!=nil{t.Fatal(err)}}
  target:=filepath.Join(public,"plugins","reports","report.css")
  publish(c,app.AssetPublishOptions{});publish(p,app.AssetPublishOptions{})
  values:=[]any{read(target)}
  write(source,"two");publish(p,app.AssetPublishOptions{SkipExisting:true});values=append(values,read(target))
  publish(p,app.AssetPublishOptions{Overwrite:true});values=append(values,read(target))
  remove(p);publish(p,app.AssetPublishOptions{Symlink:true,Relative:true})
  values=append(values,read(target))
  link,err:=os.Readlink(filepath.Dir(target));values=append(values,err==nil&&!filepath.IsAbs(link))
  remove(p);_,err=os.Stat(target)
  values=append(values,os.IsNotExist(err),read(filepath.Join(public,"plugins","core","core.css")),read(source))
  check(t,"assets",values)
 })
}
