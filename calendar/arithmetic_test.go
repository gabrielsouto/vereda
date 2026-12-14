package calendar
import("testing";"time")
func TestCivilArithmetic(t *testing.T){
 loc,err:=time.LoadLocation("America/New_York");if err!=nil{t.Fatal(err)}
 c:=Calendar{Location:loc}
 from:=time.Date(2024,1,31,12,30,0,0,loc)
 if got:=c.AddMonthsClamped(from,1).Format(time.RFC3339);got!="2024-02-29T12:30:00-05:00"{t.Fatal(got)}
 if got:=c.AddMonthsClamped(from,-2).Format(time.RFC3339);got!="2023-11-30T12:30:00-05:00"{t.Fatal(got)}
 a:=time.Date(2024,3,9,12,0,0,0,loc);b:=a.AddDate(0,0,2)
 if b.Sub(a)!=47*time.Hour||c.CivilDaysBetween(a,b)!=2||c.CivilDaysBetween(b,a)!=-2{t.Fatal(a,b)}
}
