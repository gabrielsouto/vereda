package migrations_test

import(
 "context"
 "database/sql"
 "encoding/json"
 "os"
 "reflect"
 "testing"
 "github.com/gabrielsouto/vereda/orm"
)

func TestAssociationAcceptance(t *testing.T){
 ctx,db:=t.Context(),openSQLite(t)
 for _,stmt:=range []string{
  "CREATE TABLE authors (id INTEGER PRIMARY KEY, code INTEGER UNIQUE, name TEXT)",
  "CREATE TABLE profiles (id INTEGER PRIMARY KEY, author_id INTEGER, bio TEXT)",
  "CREATE TABLE articles (id INTEGER PRIMARY KEY, author_id INTEGER, title TEXT)",
  "CREATE TABLE tags (id INTEGER PRIMARY KEY, title TEXT)",
  "CREATE TABLE articles_tags (article_id INTEGER REFERENCES articles(id), tag_id INTEGER REFERENCES tags(id), PRIMARY KEY(article_id,tag_id))",
  "INSERT INTO authors VALUES (1,100,'A'),(2,200,'B'),(3,300,'C')",
  "INSERT INTO profiles VALUES (1,1,'public'),(2,2,'private')",
  "INSERT INTO articles VALUES (1,1,'one'),(2,1,'two'),(3,2,'three')",
  "INSERT INTO tags VALUES (1,'a'),(2,'b'),(3,'c')",
  "INSERT INTO articles_tags VALUES (1,1),(1,2),(2,2)",
 }{if _,err:=db.ExecContext(ctx,stmt);err!=nil{t.Fatal(err)}}
 type tag struct{ID int64;Title string}
 type article struct{ID,Owner int64;Tags []tag}
 type profile struct{ID,Owner int64;Bio string}
 type author struct{ID,Code int64;Profile *profile;Articles []article}
 tagProjection:=orm.Projection[tag]{Name:"tags",Columns:[]string{"id","title"},Targets:func(v *tag)[]any{return []any{&v.ID,&v.Title}}}
 tags:=orm.BelongsToMany[article,tag]{Through:"articles_tags",ForeignKey:"article_id",TargetForeignKey:"tag_id",Target:tagProjection,Sort:"id",ID:func(v *article)int64{return v.ID},Set:func(v *article,items []tag){v.Tags=items}}
 articles:=orm.HasMany[author,article]{Target:orm.Projection[article]{Name:"articles",Columns:[]string{"id","author_id"},Targets:func(v *article)[]any{return []any{&v.ID,&v.Owner}}},ForeignKey:"author_id",ID:func(v *author)int64{return v.ID},OwnerID:func(v *article)int64{return v.Owner},Set:func(v *author,rows []article){v.Articles=rows},Contains:[]orm.Association[article]{tags}}
 profiles:=orm.HasOne[author,profile]{Target:orm.Projection[profile]{Name:"profiles",Columns:[]string{"id","author_id","bio"},Targets:func(v *profile)[]any{return []any{&v.ID,&v.Owner,&v.Bio}}},ForeignKey:"author_id",ID:func(v *author)int64{return v.ID},OwnerID:func(v *profile)int64{return v.Owner},Set:func(v *author,p *profile){v.Profile=p}}
 profiles=profiles.With(func(q orm.Query[profile])orm.Query[profile]{return q.Where(orm.Condition{SQL:"{this}.bio = ?",Args:[]any{"public"}})})
 calls:=0
 observed:=orm.ObserveQueries(db,func(_ context.Context,o orm.QueryObservation){if o.Operation=="query"{calls++}})
 table:=orm.Table[author]{DB:observed,Projection:orm.Projection[author]{Name:"authors",Columns:[]string{"id","code"},Targets:func(v *author)[]any{return []any{&v.ID,&v.Code}}}}
 result,err:=table.Find().OrderByID().Contain(profiles,articles).All(ctx)
 if err!=nil||calls!=4{t.Fatal(result,calls,err)}
 report:=[]any{}
 for _,v:=range result{
  var bio any
  if v.Profile!=nil{bio=v.Profile.Bio}
  rows:=[]any{}
  for _,a:=range v.Articles{
   names:=[]string{}
   for _,tag:=range a.Tags{names=append(names,tag.Title)}
   rows=append(rows,map[string]any{"id":a.ID,"tags":names})
  }
  report=append(report,map[string]any{"id":v.ID,"profile":bio,"articles":rows})
 }
 expected:=[]byte(`[{"id":1,"profile":"public","articles":[{"id":1,"tags":["a","b"]},{"id":2,"tags":["b"]}]},{"id":2,"profile":null,"articles":[{"id":3,"tags":[]}]},{"id":3,"profile":null,"articles":[]}]`)
 if path:=os.Getenv("VEREDA_ASSOCIATION_FIXTURE");path!=""{expected,err=os.ReadFile(path);if err!=nil{t.Fatal(err)}}
 raw,err:=json.Marshal(report);if err!=nil{t.Fatal(err)}
 var want,got any
 if err=json.Unmarshal(expected,&want);err!=nil{t.Fatal(err)}
 if err=json.Unmarshal(raw,&got);err!=nil||!reflect.DeepEqual(want,got){t.Fatal(string(raw),string(expected),err)}

 type source struct{ID int64;Code sql.NullInt64;Author *author}
 if _,err=db.ExecContext(ctx,"CREATE TABLE sources (id INTEGER PRIMARY KEY, code INTEGER); INSERT INTO sources VALUES (1,100),(2,NULL),(3,999)");err!=nil{t.Fatal(err)}
 optional:=orm.OptionalBelongsTo[source,author]{Target:table.Projection,BindingKey:"code",ForeignID:func(v *source)(int64,bool){return v.Code.Int64,v.Code.Valid},ID:func(v *author)int64{return v.Code},Set:func(v *source,a *author){v.Author=a},Contains:[]orm.Association[author]{profiles}}
 sources:=orm.Table[source]{DB:observed,Projection:orm.Projection[source]{Name:"sources",Columns:[]string{"id","code"},Targets:func(v *source)[]any{return []any{&v.ID,&v.Code}}}}
 calls=0
 values,err:=sources.Find().OrderByID().Contain(optional).All(ctx)
 if err!=nil||calls!=3||len(values)!=3||values[0].Author==nil||values[0].Author.Profile==nil||values[1].Author!=nil||values[2].Author!=nil{t.Fatal(values,calls,err)}

 if err=tags.AppendLinks(ctx,db,1,[]int64{3,3});err!=nil{t.Fatal(err)}
 if err=tags.Unlink(ctx,db,1,1);err!=nil{t.Fatal(err)}
 if err=tags.Link(ctx,db,1,[]int64{2,2});err!=nil{t.Fatal(err)}
 // Force a junction constraint failure and verify the previous link survives.
 if _,err=db.ExecContext(ctx,"CREATE TRIGGER reject_tag BEFORE INSERT ON articles_tags WHEN NEW.tag_id=999 BEGIN SELECT RAISE(ABORT,'invalid'); END");err!=nil{t.Fatal(err)}
 if err=tags.Link(ctx,db,1,[]int64{999});err==nil{t.Fatal("expected rollback")}
 var count int
 if err=db.QueryRowContext(ctx,"SELECT count(*) FROM articles_tags WHERE article_id=1 AND tag_id=2").Scan(&count);err!=nil||count!=1{t.Fatal(count,err)}
}
