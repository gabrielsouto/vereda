package event

import("context";"reflect";"testing")
func TestDispatchResultAndSnapshot(t *testing.T){
 var b Bus[int]
 var order []int
 remove:=b.On("event",10,func(_ context.Context,e *Event[int])error{order=append(order,10);e.Data++;e.SetResult("final");e.Stop();return nil})
 b.On("event",1,func(_ context.Context,e *Event[int])error{order=append(order,1);e.SetResult("initial");remove();return nil})
 b.On("event",20,func(_ context.Context,e *Event[int])error{order=append(order,20);return nil})
 if info:=b.Listeners("event");len(info)!=3||info[0].Priority!=1||info[1].Priority!=10{t.Fatal(info)}
 e,err:=b.DispatchEvent(t.Context(),"event",7)
 if err!=nil||e.Data!=8||e.Result()!="final"||!e.Stopped()||!reflect.DeepEqual(order,[]int{1,10}){t.Fatal(e,err,order)}
 order=nil
 e,err=b.DispatchEvent(t.Context(),"event",7)
 if err!=nil||e.Stopped()||e.Result()!="initial"||!reflect.DeepEqual(order,[]int{1,20}){t.Fatal(e,err,order)}
}
