package app

import (
 "os"
 "path/filepath"
 "testing"
 "testing/fstest"
)

func TestPublishOptions(t *testing.T){
 webroot,source:=t.TempDir(),t.TempDir()
 file:=filepath.Join(source,"asset.txt")
 if err:=os.WriteFile(file,[]byte("one"),0600);err!=nil{t.Fatal(err)}
 plugin:=Plugin{Name:"Reports",AssetDirectory:source}
 publish:=func(options AssetPublishOptions)string{
  t.Helper();method,err:=PublishAssetsWithOptions(t.Context(),webroot,plugin,options)
  if err!=nil{t.Fatal(err)};return method
 }
 target:=filepath.Join(webroot,"plugins","reports")
 if got:=publish(AssetPublishOptions{});got!="copy"{t.Fatal(got)}
 if err:=os.WriteFile(file,[]byte("two"),0600);err!=nil{t.Fatal(err)}
 if got:=publish(AssetPublishOptions{SkipExisting:true});got!="unchanged"{t.Fatal(got)}
 if data,_:=os.ReadFile(filepath.Join(target,"asset.txt"));string(data)!="one"{t.Fatal(string(data))}
 method:=publish(AssetPublishOptions{Symlink:true,Relative:true,Overwrite:true})
 if method=="symlink"{
  if link,err:=os.Readlink(target);err!=nil||filepath.IsAbs(link){t.Fatal(link,err)}
 }
 if data,_:=os.ReadFile(filepath.Join(target,"asset.txt"));string(data)!="two"{t.Fatal(string(data))}
 if got:=publish(AssetPublishOptions{Overwrite:true});got!="copy"{t.Fatal(got)}
 if err:=RemovePublishedAssets(t.Context(),webroot,plugin);err!=nil{t.Fatal(err)}
 if data,_:=os.ReadFile(file);string(data)!="two"{t.Fatal("source removed")}
 manual:=filepath.Join(webroot,"plugins","manual")
 if err:=os.Mkdir(manual,0700);err!=nil{t.Fatal(err)}
 if _,err:=PublishAssetsWithOptions(t.Context(),webroot,Plugin{Name:"Manual",Assets:fstest.MapFS{}},AssetPublishOptions{Overwrite:true});err==nil{t.Fatal("overwrote unmanaged directory")}
}
