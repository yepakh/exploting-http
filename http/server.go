package http

import (
	"bytes"
	"errors"
	"fmt"
	"net"
	"slices"
	"strings"
)

var AlreadyListeningError error = errors.New("Server is already listening")
var DoesNotListenError error = errors.New("Listener does not listen")

type HttpRequest struct {
	HttpMessageBase
	method HttpMethod
	path   string
}

type HttpListener struct {
	url         string
	port        int
	isListening bool
	stopCh      chan struct{}
	conn        net.Conn
}

func InitHttpListener(url string, port int) HttpListener {
	return HttpListener{url, port, false, nil, nil}
}

func (hl *HttpListener) GetFullUrl() string {
	return fmt.Sprintf("%v:%v", hl.url, hl.port)
}

func (hl *HttpListener) Listen() (<-chan *HttpRequest, <-chan error, error) {
	if hl.isListening {
		return nil, nil, AlreadyListeningError
	}

	conn, err := net.Dial("tcp", hl.GetFullUrl())
	if err != nil {
		return nil, nil, err
	}

	hl.isListening = true
	hl.stopCh = make(chan struct{})
	hl.conn = conn

	reqChan := make(chan *HttpRequest)
	errChan := make(chan error)

	go func() {
		defer close(reqChan)
		defer close(errChan)

		for {
			select {
			case <-hl.stopCh:
				return
			default:
				req, err := ReadHttpRequest(conn)
				if err != nil {
					errChan <- err
				} else {
					reqChan <- req
				}
			}
		}
	}()

	return reqChan, errChan, nil
}

func (hl *HttpListener) Close() error {
	if !hl.isListening {
		return DoesNotListenError
	}

	hl.stopCh <- struct{}{}
	err := hl.conn.Close()
	if err != nil {
		return err
	}

	hl.isListening = false
	return nil
}

func ReadHttpRequest(conn net.Conn) (*HttpRequest, error) {
	buf := make([]byte, BufferSize)
	leftOverData := make([]byte, 0)
	base := HttpMessageBase{"", make(map[string]string), strings.Builder{}}
	req := HttpRequest{}
	req.HttpMessageBase = base

	firstLineParsed := false
	headersParsed := false
	bodyParsed := false

	for {
		n, err := conn.Read(buf)
		if err != nil {
			return &HttpRequest{}, nil
		}

		data := slices.Concat(leftOverData, buf[:n])
		if !firstLineParsed {
			data, firstLineParsed, err = parseRequestFirstLine(data, &req)
			if err != nil {
				return nil, err
			}

			if !firstLineParsed {
				leftOverData = data
				continue
			}
		}

		if !headersParsed {
			data, headersParsed = parseHeaders(data, &req.HttpMessageBase)
			if !headersParsed {
				leftOverData = data
				continue
			}
		}

		isChunked := req.headers["Transfer-Encoding"] == "chunked"
		if isChunked {
			data, bodyParsed, err = parseChunkedBody(data, &req.HttpMessageBase)

			if err != nil {
				return nil, err
			}

			if !bodyParsed {
				leftOverData = data
				continue
			} else {
				return &req, nil
			}
		}

		if contentLen, ok := req.headers["Content-Length"]; ok {
			data, bodyParsed, err = parseLengthBody(data, &req.HttpMessageBase, contentLen)
			if err != nil {
				return nil, err
			}

			if !bodyParsed {
				leftOverData = data
				continue
			} else {
				return &req, nil
			}
		}

		return nil, errors.New("Unknown transfer")
	}
}

func parseRequestFirstLine(buf []byte, req *HttpRequest) (unprocessedBuf []byte, finishedParsing bool, err error) {
	i := bytes.Index(buf, LineEndBytes) // try to find an end of first line
	if i == -1 {
		// means we need more data
		return buf, false, nil
	}

	subBufs := bytes.Split(buf[:i], []byte{' '})
	method := HttpMethod(subBufs[0])
	if !method.IsValid() {
		return nil, true, errors.New("Invalid method: " + string(subBufs[0]))
	}

	req.path = string(subBufs[1])
	req.protocol = string(subBufs[2])
	return buf[i+2:], true, nil
}
