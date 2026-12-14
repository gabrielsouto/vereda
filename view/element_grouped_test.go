package view
import("bytes";"net/http/httptest";"net/url";"strings";"testing";"testing/fstest";"github.com/gabrielsouto/vereda/orm";"github.com/gabrielsouto/vereda/validation";"io/fs")
func TestRenderElementTheme(t *testing.T){
 base:=fstest.MapFS{"layout/default.html":{Data:[]byte(`<main>{{template "content" .}}</main>`)},"index.html":{Data:[]byte("home")},"element/card.html":{Data:[]byte(`<b>{{.}}</b>`)}}
 v,err:=NewConfigured(base,Config{Themes:map[string]fs.FS{"alt":fstest.MapFS{"element/card.html":{Data:[]byte(`<i>{{.}}</i>`)}}}})
 if err!=nil{t.Fatal(err)}
 var out bytes.Buffer
 if err=v.RenderElement(&out,httptest.NewRequest("GET","/",nil),"alt","index","card","<x>");err!=nil||out.String()!="<i>&lt;x&gt;</i>"{t.Fatal(out.String(),err)}
 if err=v.RenderElement(&out,nil,"","index","../layout/default",nil);err==nil{t.Fatal("path")}
}
func TestGroupedSelectEscapesAndSelects(t *testing.T){
 f:=formHelper(FormData{Values:url.Values{"category":{"2"}},Errors:validation.Errors{"category":{"invalid":"<err>"}}})
 got:=string(f.GroupedSelect("category","Choose","Empty",[]OptionGroup{{Label:"<group>",Options:[]orm.Option{{Value:"2",Label:"<item>"}}}},true))
 for _,part:=range []string{`<optgroup label="&lt;group&gt;">`,`value="2" selected="selected"`, "&lt;item&gt;","&lt;err&gt;","required=","form-error"}{if !strings.Contains(got,part){t.Fatal(part,got)}}
}
