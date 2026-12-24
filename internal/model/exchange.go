package model

// Header is a single HTTP header surfaced in the inspector.
type Header struct {
	Name  string
	Value string
}

// Change is one stored field before and after an update. Sent tells whether
// the request named the field: PUT sends all of them, PATCH only some.
type Change struct {
	Name   string
	Before string
	After  string
	Sent   bool
}

// Exchange is one request/response captured for the HTTP inspector.
// Body holds the primary swap fragment only (never the inspector's own
// out-of-band block), so the inspector never renders itself recursively.
type Exchange struct {
	Method      string   // "DELETE"
	Path        string   // "/api/todos/42", with the query string if any
	Proto       string   // "HTTP/1.1"
	ReqHeaders  []Header // Host, HX-Request, HX-Target, HX-Trigger, Content-Type
	ReqBody     string   // "title=x\n&done=false", decoded; empty when nothing was sent
	Changes     []Change // what an update did to the stored fields
	Status      int      // 200
	StatusText  string   // "OK"
	RespCType   string   // "text/html; charset=utf-8"
	RespHeaders []Header // HX-* response headers (e.g. HX-Trigger)
	Body        string   // primary fragment, shown escaped
}
