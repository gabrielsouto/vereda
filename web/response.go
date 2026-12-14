package web

import(
 "errors"
 "io"
 "mime"
 "net/http"
 "net/url"
 "strings"
 "time"
)

// RedirectLocal accepts an origin-relative URL. External redirects must
// be made explicitly by the application using net/http.
func RedirectLocal(w http.ResponseWriter,r *http.Request,target string,status int)error{
 if err:=localTarget(target);err!=nil{return err}
 if !redirectStatus(status){return errors.New("web: status de redirecionamento inválido")}
 http.Redirect(w,r,target,status)
 return nil
}

func redirectStatus(code int)bool{
 switch code{case 301,302,303,307,308:return true};return false
}
func localTarget(target string)error{
 parsed,err:=url.Parse(target)
 if err!=nil||!strings.HasPrefix(target,"/")||strings.HasPrefix(target,"//")||
  parsed.IsAbs()||parsed.Host!=""||parsed.User!=nil||strings.HasPrefix(parsed.Path,"//")||
  strings.ContainsAny(parsed.Path,"\\\r\n\x00")||strings.ContainsAny(target,"\\\r\n\x00"){
  return errors.New("web: redirecionamento exige caminho local")
 }
 return nil
}

// Redirect sets a local redirect before the controller commits its response.
func(r *ControllerResponse)Redirect(target string,status int)error{
 if err:=localTarget(target);err!=nil{return err}
 if !redirectStatus(status){return errors.New("web: status de redirecionamento inválido")}
 if r.Header==nil{r.Header=make(http.Header)}
 r.Header.Set("Location",target)
 r.Header.Del("Content-Length")
 r.Body=nil
 r.Status=status
 return nil
}

// Download delegates range/HEAD/conditional requests to net/http.ServeContent.
// The caller owns the seekable reader and must close it if necessary.
// Filename is presentation metadata, not a filesystem path.
func Download(w http.ResponseWriter,r *http.Request,filename,contentType string,modified time.Time,content io.ReadSeeker)error{
 if filename==""||filename=="."||filename==".."||strings.ContainsAny(filename,"/\\\r\n\x00")||content==nil{return errors.New("web: download inválido")}
 if contentType!=""{
  if _,_,err:=mime.ParseMediaType(contentType);err!=nil||strings.ContainsAny(contentType,"\r\n"){return errors.New("web: tipo de download inválido")}
  w.Header().Set("Content-Type",contentType)
 }
 w.Header().Set("Content-Disposition",mime.FormatMediaType("attachment",map[string]string{"filename":filename}))
 w.Header().Set("X-Content-Type-Options","nosniff")
 http.ServeContent(w,r,filename,modified,content)
 return nil
}
