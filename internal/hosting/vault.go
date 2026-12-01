package hosting

import (
 "crypto/aes"
 "crypto/cipher"
 "crypto/rand"
 "encoding/base64"
 "errors"
 "fmt"
 "os"
 "path/filepath"
)

type Vault struct{ aead cipher.AEAD }

// Separate key from session and Telegram keys. Never regenerate a malformed key.
func OpenVault(dir string)(*Vault,error){
 path:=filepath.Join(dir,"hosting.key")
 key,err:=os.ReadFile(path)
 if os.IsNotExist(err){
  key=make([]byte,32)
  if _,err=rand.Read(key);err!=nil{return nil,err}
  f,e:=os.OpenFile(path,os.O_CREATE|os.O_EXCL|os.O_WRONLY,0600)
  if e!=nil{return nil,e}
  _,e=f.Write(key);if e==nil{e=f.Sync()};closeErr:=f.Close()
  if e!=nil{return nil,e};if closeErr!=nil{return nil,closeErr}
 }else if err!=nil{return nil,err}
 if len(key)!=32{return nil,errors.New("invalid hosting key")}
 block,err:=aes.NewCipher(key);if err!=nil{return nil,err}
 aead,err:=cipher.NewGCM(block);if err!=nil{return nil,err}
 return &Vault{aead:aead},nil
}
func (v *Vault) Seal(accountID int64,secret string)(string,error){
 if accountID<=0||secret==""{return "",errors.New("invalid hosting credential")}
 nonce:=make([]byte,v.aead.NonceSize())
 if _,err:=rand.Read(nonce);err!=nil{return "",err}
 data:=v.aead.Seal(nonce,nonce,[]byte(secret),[]byte(fmt.Sprintf("hosting:v1:%d",accountID)))
 return base64.RawStdEncoding.EncodeToString(data),nil
}
func (v *Vault) Unseal(accountID int64,encoded string)(string,error){
 data,err:=base64.RawStdEncoding.DecodeString(encoded)
 if err!=nil||len(data)<v.aead.NonceSize()+v.aead.Overhead(){return "",errors.New("invalid encrypted hosting credential")}
 n:=v.aead.NonceSize()
 plain,err:=v.aead.Open(nil,data[:n],data[n:],[]byte(fmt.Sprintf("hosting:v1:%d",accountID)))
 if err!=nil{return "",errors.New("cannot decrypt hosting credential")}
 return string(plain),nil
}
