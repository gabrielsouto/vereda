package validation

import (
 "cmp"
 "net"
 "regexp"
 "slices"
 "strings"
 "unicode/utf8"
 "time"
)

// String rules operate on Unicode code points, like mb_strlen in CakePHP.
// ByteLengthBetween deliberately measures bytes rather than characters.
func LengthBetween(min,max int,message string) ValueRule[string] {
 return ValueRule[string]{Name:"lengthBetween",Message:message,Accept:func(v string)bool{
  n:=utf8.RuneCountInString(v)
  return utf8.ValidString(v)&&min>=0&&n>=min&&n<=max
 }}
}
func ByteLengthBetween(min,max int,message string) ValueRule[string] {
 return ValueRule[string]{Name:"lengthBetweenBytes",Message:message,Accept:func(v string)bool{return min>=0&&len(v)>=min&&len(v)<=max}}
}
func Range[T cmp.Ordered](min,max T,message string) ValueRule[T] {
 return ValueRule[T]{Name:"range",Message:message,Accept:func(v T)bool{return v>=min&&v<=max}}
}
func InList[T comparable](list []T,message string) ValueRule[T] {
 allowed:=slices.Clone(list)
 return ValueRule[T]{Name:"inList",Message:message,Accept:func(v T)bool{return slices.Contains(allowed,v)}}
}
func InListFold(list []string,message string)ValueRule[string]{
 allowed:=slices.Clone(list)
 return ValueRule[string]{Name:"inList",Message:message,Accept:func(v string)bool{
  return slices.ContainsFunc(allowed,func(a string)bool{return strings.EqualFold(a,v)})
 }}
}
var uuidPattern=regexp.MustCompile(`^[a-fA-F0-9]{8}-[a-fA-F0-9]{4}-[0-8][a-fA-F0-9]{3}-[089aAbB][a-fA-F0-9]{3}-[a-fA-F0-9]{12}$`)
func UUID(message string)ValueRule[string]{
 return ValueRule[string]{Name:"uuid",Message:message,Accept:uuidPattern.MatchString}
}
func IP(message string)ValueRule[string]{
 return ValueRule[string]{Name:"ip",Message:message,Accept:func(v string)bool{return net.ParseIP(v)!=nil}}
}
func Match(name,pattern,message string)(ValueRule[string],error){
 re,err:=regexp.Compile(pattern)
 if err!=nil{return ValueRule[string]{},err}
 return ValueRule[string]{Name:name,Message:message,Accept:re.MatchString},nil
}

// DateLayout uses an explicit Go layout and exact round-trip validation.
// It does not try PHP's many permissive date formats.
func DateLayout(layout,message string)ValueRule[string]{
 return ValueRule[string]{Name:"date",Message:message,Accept:func(v string)bool{
  d,e:=time.Parse(layout,v)
  return e==nil&&d.Year()>0&&d.Format(layout)==v
 }}
}
