package http

type HttpMethod string

const (
	GET    HttpMethod = "GET"
	POST   HttpMethod = "POST"
	PUT    HttpMethod = "PUT"
	DELETE HttpMethod = "DELETE"
	PATCH  HttpMethod = "PATCH"
)

func (m HttpMethod) IsValid() bool {
	switch m {
	case GET, POST, PUT, DELETE, PATCH:
		return true
	default:
		return false
	}
}

type HttpStatusCode int

const (
	OK            HttpStatusCode = 200
	InternalError HttpStatusCode = 500
)

func (c HttpStatusCode) IsValid() bool {
	switch c {
	case OK, InternalError:
		return true
	default:
		return false
	}
}
