package bake

import (
 "slices"
 "strings"
 "testing"
 "github.com/gabrielsouto/vereda/console"
)

func TestExtensionCommands(t *testing.T){
 root:=t.TempDir()
 writeFile(t,root,"go.mod","module example.com/fixture\n")
 program:=bakeProgram(t)
 for _,k:=range extensionKinds{
  args:=[]string{"bake",k.name,"sample","--dir",root}
  if k.name=="enum"{args=append(args,"--values","draft,ready")}
  code,out:=runBake(t,program,args...)
  if code!=console.ExitOK||!strings.Contains(out,"criado"){t.Fatalf("%s: %d %s",k.name,code,out)}
 }
 for _,name:=range []string{"../escape","bad-name","1name","foo__bar"}{
  if _,err:=(Templates{}).Extension("middleware",name,"cmd/app","");err==nil{t.Fatal(name)}
 }
 if _,err:=(Templates{}).Extension("enum","sample","cmd/app","same,same");err==nil{t.Fatal("enum duplicado")}
 files,err:=(Templates{}).Extension("cell","sample","cmd/app","")
 if err!=nil||!slices.Contains(paths(files),"templates/cell/sample.html"){t.Fatal(err,paths(files))}
}
