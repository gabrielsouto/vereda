package command
import("bytes";"os";"path/filepath";"testing";"testing/fstest";"github.com/gabrielsouto/vereda/app";"github.com/gabrielsouto/vereda/console")
func TestPluginAssetCommandsAll(t *testing.T){
 dir:=t.TempDir()
 p:=console.New("fixture")
 if err:=PluginAssets(p,[]app.Plugin{{Name:"Core",Assets:fstest.MapFS{"core.css":{Data:[]byte("core")}}},{Name:"Reports",Assets:fstest.MapFS{"report.css":{Data:[]byte("report")}}},{Name:"NoAssets"}},dir);err!=nil{t.Fatal(err)}
 run:=func(want string,args ...string){
  t.Helper();var out,diag bytes.Buffer
  if code:=p.Execute(t.Context(),args,console.Streams{Out:&out,Err:&diag});code!=console.ExitOK||out.String()!=want{t.Fatal(args,code,out.String(),diag.String())}
 }
 run("Core\tcopy\nReports\tcopy\n","plugin","assets","copy")
 run("Core\tunchanged\nReports\tunchanged\n","plugin","assets","copy")
 run("Reports\tcopy\n","plugin","assets","symlink","Reports","--relative","--overwrite")
 run("","plugin","assets","remove","Reports")
 if _,err:=os.Stat(filepath.Join(dir,"plugins","core","core.css"));err!=nil{t.Fatal(err)}
 run("","plugin","assets","remove")
 if _,err:=os.Stat(filepath.Join(dir,"plugins","core"));!os.IsNotExist(err){t.Fatal(err)}
}
