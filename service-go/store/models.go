package store

type Session struct {
	ID           string
	Name         string
	TabScope     string
	StartedAt    string
	EndedAt      string
	RequestCount int
}

type Request struct {
	ID                  string
	SessionID           string
	TabID               int
	Method              string
	URL                 string
	URLHost             string
	URLPath             string
	URLQuery            string
	RequestHeaders      string // JSON string
	RequestBody         []byte
	RequestBodyEncoding string // "utf8" | "base64" | ""
	StatusCode          int
	ResponseHeaders     string // JSON string
	HasResponseBody     bool
	ResourceType        string // "static" | "dynamic"
	ContentType         string
	StartedAt           string
	CompletedAt         string
	DurationMs          int
}

type ResponseBody struct {
	RequestID string
	Body      []byte
	Encoding  string // "utf8" | "base64"
	Size      int
	Truncated bool
}

type ListReqFilters struct {
	URLContains  string
	Method       string
	ResourceType string
	Limit        int
}
