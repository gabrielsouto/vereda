package view

import (
 "html/template"
 "strings"
 "github.com/gabrielsouto/vereda/orm"
)

type OptionGroup struct{Label string;Options []orm.Option}

// GroupedSelect renders optgroups with the same validation/error wrapper
// as Select. The labels and values are always HTML escaped.
func(f Form)GroupedSelect(field,label,empty string,groups []OptionGroup,required bool)template.HTML{
 current:=f.data.Values.Get(field)
 name:=formName(field)
 var b strings.Builder
 b.WriteString(`<select name="`+esc(name)+`" id="`+esc(domID(field))+`"`)
 if required{b.WriteString(` required="required"`)}
 b.WriteString(f.errorClass(field)+">")
 if empty!=""{
  selected:=""
  if current==""{selected=` selected="selected"`}
  b.WriteString(`<option value=""`+selected+">"+esc(empty)+"</option>")
 }
 for _,group:=range groups{
  b.WriteString(`<optgroup label="`+esc(group.Label)+`">`)
  for _,o:=range group.Options{
   selected:=""
   if o.Value==current{selected=` selected="selected"`}
   b.WriteString(`<option value="`+esc(o.Value)+`"`+selected+">"+esc(o.Label)+"</option>")
  }
  b.WriteString("</optgroup>")
 }
 b.WriteString("</select>")
 if required{return f.wrap("select",field,label,b.String())}
 return f.wrapClass("input select",field,label,b.String())
}
