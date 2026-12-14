package bake
import("strings";"testing";"testing/fstest")
func TestBakeThemePriority(t *testing.T){
 source:=Templates{Theme:fstest.MapFS{"command/command.go.tmpl":{Data:[]byte("theme")}},Local:fstest.MapFS{"command/command.go.tmpl":{Data:[]byte("local")},"other.tmpl":{Data:[]byte("fallback")}}}
 for name,want:=range map[string]string{"command/command.go.tmpl":"theme","other.tmpl":"fallback"}{got,err:=source.render(name,nil);if err!=nil||string(got)!=want{t.Fatal(name,string(got),err)}}
 root:=t.TempDir()
 writeFile(t,root,"go.mod","module example.com/fixture\n")
 writeFile(t,root,"vereda-bake.json",`{"themes":{"custom":"bake/custom"}}`)
 writeFile(t,root,"bake/custom/command/command.go.tmpl","package main\n// theme\n")
 cfg,err:=LoadConfig(root);if err!=nil{t.Fatal(err)}
 cfg.Theme="custom"
 got,err:=cfg.TemplatesFor(root).render("command/command.go.tmpl",nil)
 if err!=nil||!strings.Contains(string(got),"theme"){t.Fatal(string(got),err)}
 writeFile(t,root,"vereda-bake.json",`{"themes":{"bad":"../outside"}}`)
 if _,err=LoadConfig(root);err==nil{t.Fatal("unsafe theme")}
}
