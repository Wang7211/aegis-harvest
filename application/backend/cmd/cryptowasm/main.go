//go:build js && wasm

package main

import (
	"backend/secure"
	"encoding/json"
	"syscall/js"
)

var retained []js.Func

func main() {
	f := js.FuncOf(func(this js.Value, args []js.Value) any {
		var in struct {
			Op        string           `json:"op"`
			Plain     string           `json:"plain"`
			AAD       string           `json:"aad"`
			Policy    string           `json:"policy"`
			Public    []secure.Public  `json:"public"`
			Encrypted secure.Encrypted `json:"encrypted"`
			Keys      []secure.Key     `json:"keys"`
		}
		if len(args) != 1 {
			return `{"error":"one JSON argument required"}`
		}
		if e := json.Unmarshal([]byte(args[0].String()), &in); e != nil {
			return `{"error":"invalid JSON"}`
		}
		aad, e := secure.Bytes(in.AAD)
		var out any
		if e == nil {
			switch in.Op {
			case "encrypt":
				var plain []byte
				plain, e = secure.Bytes(in.Plain)
				if e == nil {
					out, e = secure.Encrypt(plain, aad, in.Policy, in.Public)
				}
			case "decrypt":
				var plain []byte
				plain, e = secure.Decrypt(in.Encrypted, aad, in.Keys)
				out = map[string]any{"plain": secure.B64(plain)}
			default:
				e = &opError{}
			}
		}
		if e != nil {
			out = map[string]string{"error": e.Error()}
		}
		b, _ := json.Marshal(out)
		return string(b)
	})
	retained = append(retained, f)
	js.Global().Set("fabricCrypto", f)
	select {}
}

type opError struct{}

func (*opError) Error() string { return "unknown crypto operation" }
