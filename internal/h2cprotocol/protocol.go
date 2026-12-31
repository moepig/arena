package h2cprotocol

import "net/http"

func Client() *http.Protocols {
	p := new(http.Protocols)
	p.SetUnencryptedHTTP2(true)
	return p
}

func Server() *http.Protocols {
	p := Client()
	p.SetHTTP1(true)
	return p
}
