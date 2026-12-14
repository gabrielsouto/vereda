package httpclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"strings"
)

func JSONRequest(ctx context.Context, method, target string, value any) (*http.Request,error) {
	body,err:=json.Marshal(value)
	if err!=nil{return nil,err}
	req,err:=http.NewRequestWithContext(ctx,method,target,bytes.NewReader(body))
	if err==nil{req.Header.Set("Content-Type","application/json")}
	return req,err
}

func FormRequest(ctx context.Context, method,target string, values url.Values) (*http.Request,error) {
	req,err:=http.NewRequestWithContext(ctx,method,target,strings.NewReader(values.Encode()))
	if err==nil{req.Header.Set("Content-Type","application/x-www-form-urlencoded")}
	return req,err
}

// FilePart holds a finite upload in memory. For large streams use
// http.NewRequestWithContext and multipart.Writer with a pipe instead.
type FilePart struct {
	Field, Filename, ContentType string
	Data []byte
}

var ErrBodyLimit=errors.New("httpclient: limite de corpo excedido")

type limitedBuffer struct {
	bytes.Buffer
	max int64
}
func(b *limitedBuffer)Write(p []byte)(int,error){
	if int64(len(p))>b.max-int64(b.Len()){return 0,ErrBodyLimit}
	return b.Buffer.Write(p)
}

// MultipartRequest builds a replayable request, bounded including multipart overhead.
func MultipartRequest(ctx context.Context,method,target string,values url.Values,files []FilePart,maxBytes int64)(*http.Request,error){
	if maxBytes<=0{return nil,ErrBodyLimit}
	buf:=&limitedBuffer{max:maxBytes}
	w:=multipart.NewWriter(buf)
	for key,items:=range values{
		if !validPartName(key){return nil,errors.New("httpclient: nome de campo inválido")}
		for _,value:=range items{if err:=w.WriteField(key,value);err!=nil{return nil,err}}
	}
	for _,file:=range files{
		if !validPartName(file.Field)||!validPartName(file.Filename){return nil,errors.New("httpclient: nome de arquivo ou campo inválido")}
		kind:=file.ContentType
		if kind==""{kind="application/octet-stream"}
		if _,_,err:=mime.ParseMediaType(kind);err!=nil||strings.ContainsAny(kind,"\r\n"){return nil,errors.New("httpclient: tipo de arquivo inválido")}
		header:=make(textproto.MIMEHeader)
		header.Set("Content-Disposition",mime.FormatMediaType("form-data",map[string]string{"name":file.Field,"filename":file.Filename}))
		header.Set("Content-Type",kind)
		part,err:=w.CreatePart(header)
		if err!=nil{return nil,err}
		if _,err=part.Write(file.Data);err!=nil{return nil,err}
	}
	if err:=w.Close();err!=nil{return nil,err}
	req,err:=http.NewRequestWithContext(ctx,method,target,bytes.NewReader(buf.Bytes()))
	if err==nil{req.Header.Set("Content-Type",w.FormDataContentType())}
	return req,err
}

func validPartName(s string)bool{
	return s!=""&&!strings.ContainsAny(s,"\r\n\x00")
}

// ReadBody consumes and closes a response, including on read/limit errors.
// The limit applies to the decoded bytes exposed by net/http.
func ReadBody(response *http.Response,maxBytes int64)([]byte,error){
	if response==nil||response.Body==nil{return nil,errors.New("httpclient: resposta ausente")}
	defer response.Body.Close()
	if maxBytes<0||maxBytes==int64(^uint64(0)>>1){return nil,ErrBodyLimit}
	body,err:=io.ReadAll(io.LimitReader(response.Body,maxBytes+1))
	if err!=nil{return nil,err}
	if int64(len(body))>maxBytes{return nil,ErrBodyLimit}
	return body,nil
}

// DecodeJSON requires a JSON media type, a bounded body and one JSON value.
func DecodeJSON(response *http.Response,maxBytes int64,target any)error{
	if response==nil||response.Body==nil{return errors.New("httpclient: resposta ausente")}
	kind,_,err:=mime.ParseMediaType(response.Header.Get("Content-Type"))
	if err!=nil||(kind!="application/json"&&!strings.HasSuffix(kind,"+json")){
		response.Body.Close()
		return fmt.Errorf("httpclient: resposta não é JSON")
	}
	body,err:=ReadBody(response,maxBytes)
	if err!=nil{return err}
	return json.Unmarshal(body,target)
}
