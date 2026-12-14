package web

import (
 "crypto/aes"
 "crypto/cipher"
 "encoding/base64"
 "encoding/json"
 "errors"
 "net/http"
 "time"
)

// EncryptedCookie protects a small typed cookie with AES-256-GCM, a random
// nonce and associated data binding it to its name. Key must contain exactly
// 32 random bytes dedicated to this purpose. It is not Cake's wire format.
type EncryptedCookie[T any] struct {
 Name string
 Key []byte
 MaxAge time.Duration
 Secure bool
 Cookie SessionCookieOptions
}

type encryptedPayload[T any] struct {
 Issued int64
 Value T
}

func(c EncryptedCookie[T]) setup()(cipher.AEAD,*http.Cookie,error){
 if c.Name==""||len(c.Key)!=32||c.MaxAge<0{return nil,nil,errors.New("web: cookie criptografado exige nome, chave de 32 bytes e duração válida")}
 options:=ServerSession[T]{Name:c.Name,Secure:c.Secure,Cookie:c.Cookie,MaxAge:c.MaxAge}
 if err:=options.ValidateCookie();err!=nil{return nil,nil,err}
 block,err:=aes.NewCipher(c.Key)
 if err!=nil{return nil,nil,err}
 aead,err:=cipher.NewGCMWithRandomNonce(block)
 return aead,options.cookie(),err
}

func(c EncryptedCookie[T]) Write(w http.ResponseWriter,value T)error{
 aead,cookie,err:=c.setup()
 if err!=nil{return err}
 data,err:=json.Marshal(encryptedPayload[T]{Issued:time.Now().Unix(),Value:value})
 if err!=nil{return err}
 cookie.Value=base64.RawURLEncoding.EncodeToString(aead.Seal(nil,nil,data,[]byte("vereda-cookie-v1:"+c.Name)))
 if len(cookie.String())>4096{return errors.New("web: cookie criptografado excede 4096 bytes")}
 http.SetCookie(w,cookie)
 return nil
}

func(c EncryptedCookie[T])Read(r *http.Request)(T,bool){
 var zero T
 aead,_,err:=c.setup()
 if err!=nil{return zero,false}
 cookie,err:=r.Cookie(c.Name)
 if err!=nil||len(cookie.Value)>4096{return zero,false}
 raw,err:=base64.RawURLEncoding.DecodeString(cookie.Value)
 if err!=nil{return zero,false}
 data,err:=aead.Open(nil,nil,raw,[]byte("vereda-cookie-v1:"+c.Name))
 if err!=nil{return zero,false}
 var payload encryptedPayload[T]
 if err=json.Unmarshal(data,&payload);err!=nil{return zero,false}
 age:=time.Since(time.Unix(payload.Issued,0))
 limit:=c.MaxAge
 if limit==0{limit=8*time.Hour}
 if age<0||age>limit{return zero,false}
 return payload.Value,true
}

func(c EncryptedCookie[T])Clear(w http.ResponseWriter)error{
 _,cookie,err:=c.setup()
 if err!=nil{return err}
 cookie.MaxAge=-1
 cookie.Expires=time.Unix(0,0).UTC()
 http.SetCookie(w,cookie)
 return nil
}
