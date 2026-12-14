package calendar

import "time"

// AddMonthsClamped changes the civil month while clamping the day to its
// last valid day. Local nonexistent/ambiguous times follow time.Date.
func(c Calendar)AddMonthsClamped(value time.Time,months int)time.Time{
 local:=value.In(c.location())
 year,month,day:=local.Date()
 target:=time.Date(year,month+time.Month(months),1,0,0,0,0,time.UTC)
 y,m,_:=target.Date()
 last:=time.Date(y,m+1,0,0,0,0,0,time.UTC).Day()
 hour,minute,second:=local.Clock()
 return time.Date(y,m,min(day,last),hour,minute,second,local.Nanosecond(),c.location())
}

// CivilDaysBetween counts date boundaries, not elapsed 24-hour intervals.
// Use UTC civil dates to avoid DST and Sub's duration saturation.
func(c Calendar)CivilDaysBetween(from,to time.Time)int64{
 fy,fm,fd:=from.In(c.location()).Date()
 ty,tm,td:=to.In(c.location()).Date()
 a:=time.Date(fy,fm,fd,0,0,0,0,time.UTC)
 b:=time.Date(ty,tm,td,0,0,0,0,time.UTC)
 return b.Unix()/86400-a.Unix()/86400
}
