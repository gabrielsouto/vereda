package validation_test
import("testing";"github.com/gabrielsouto/vereda/validation")
func TestCatalog(t *testing.T){
 for _,tc:=range []struct{rule validation.ValueRule[string];yes,no string}{
  {validation.LengthBetween(2,2,"length"),"é🙂","abc"},
  {validation.ByteLengthBetween(2,2,"bytes"),"é","🙂"},
  {validation.InListFold([]string{"ÁGUA"},"list"),"água","agua"},
  {validation.UUID("uuid"),"a0b1c2d3-4567-489a-8bcd-0123456789ab","a0b1c2d3-4567-989a-8bcd-0123456789ab"},
  {validation.IP("ip"),"::1","999.1.2.3"},
  {validation.DateLayout("2006-01-02","date"),"2024-02-29","2025-02-29"},
 }{
  if !tc.rule.Accept(tc.yes)||tc.rule.Accept(tc.no){t.Fatal(tc.rule.Name,tc.yes,tc.no)}
 }
 values:=[]int{0,2}
 rule:=validation.InList(values,"list")
 values[0]=1
 if !rule.Accept(0)||rule.Accept(1){t.Fatal("list mutation")}
 if r:=validation.Range(0,5,"range");!r.Accept(0)||!r.Accept(5)||r.Accept(6){t.Fatal("range")}
 if _,err:=validation.Match("bad","[","bad");err==nil{t.Fatal("regexp")}
}
