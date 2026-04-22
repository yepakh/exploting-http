package http

import (
	"bytes"
	"errors"
	"fmt"
	"log"
	"net"
	"slices"
	"strconv"
	"strings"
)

type HttpClient struct {
	url  string
	port int
}

type HttpResponse struct {
	HttpMessageBase
	StatusCode HttpStatusCode
}

func InitHttpClient(url string, port int) HttpClient {
	return HttpClient{url, port}
}

func (hc *HttpClient) GetFullUrl() string {
	return fmt.Sprintf("%v:%v", hc.url, hc.port)
}

func (hc *HttpClient) SendRequestAndPrintResponse(method HttpMethod, subPath string) error {
	conn, err := net.Dial("tcp", hc.GetFullUrl())

	if err != nil {
		log.Fatal(err)
		return nil
	}

	strB := strings.Builder{}
	fmt.Fprintf(&strB, "%v /%v HTTP/1.1\r\n", string(method), subPath)
	strB.WriteString("Host: " + hc.url + LineEnd)
	strB.WriteString(LineEnd)

	fmt.Println("=== SENDING ===")
	fmt.Println(strB.String())
	fmt.Println("=== END ===")

	conn.Write([]byte(strB.String()))

	return PrintConnectionResponse(conn)
}

func PrintConnectionResponse(conn net.Conn) error {
	defer conn.Close()
	resp, err := ReadHttpResponse(conn)

	if err != nil {
		return err
	}

	fmt.Printf("protocol: %v\n", resp.protocol)
	fmt.Printf("Status Code: %v\n", resp.StatusCode)
	fmt.Printf("headers: \n")
	for k, v := range resp.headers {
		fmt.Printf("\t%v : %v\n", k, v)
	}
	fmt.Printf("Body: \n%v\n", resp.GetRequestBody())

	return nil
}

func ReadHttpResponse(conn net.Conn) (*HttpResponse, error) {
	buf := make([]byte, BufferSize)
	leftOverData := make([]byte, 0)
	base := HttpMessageBase{"", make(map[string]string), strings.Builder{}}
	resp := HttpResponse{}
	resp.HttpMessageBase = base

	firstLineParsed := false
	headersParsed := false
	bodyParsed := false

	for {
		n, err := conn.Read(buf)
		if err != nil {
			return &HttpResponse{}, nil
		}

		data := slices.Concat(leftOverData, buf[:n])
		if !firstLineParsed {
			data, firstLineParsed = parseResponseFirstLine(data, &resp)
			if !firstLineParsed {
				leftOverData = data
				continue
			}
		}

		if !headersParsed {
			data, headersParsed = parseHeaders(data, &resp.HttpMessageBase)
			if !headersParsed {
				leftOverData = data
				continue
			}
		}

		isChunked := resp.headers["Transfer-Encoding"] == "chunked"
		if isChunked {
			data, bodyParsed, err = parseChunkedBody(data, &resp.HttpMessageBase)

			if err != nil {
				return nil, err
			}

			if !bodyParsed {
				leftOverData = data
				continue
			} else {
				return &resp, nil
			}
		}

		if contentLen, ok := resp.headers["Content-Length"]; ok {
			data, bodyParsed, err = parseLengthBody(data, &resp.HttpMessageBase, contentLen)
			if err != nil {
				return nil, err
			}

			if !bodyParsed {
				leftOverData = data
				continue
			} else {
				return &resp, nil
			}
		}

		return nil, errors.New("Unknown transfer")
	}
}

func parseResponseFirstLine(buf []byte, resp *HttpResponse) (unprocessedBuf []byte, finishedParsing bool) {
	i := bytes.Index(buf, LineEndBytes) // try to find an end of first line
	if i == -1 {
		// means we need more data
		return buf, false
	}

	subBufs := bytes.Split(buf[:i], []byte{' '})
	resp.protocol = string(subBufs[0])
	resp.SetStatusCode(string(subBufs[1]))
	return buf[i+2:], true
}

func (resp *HttpResponse) SetStatusCode(code string) error {
	intCode, err := strconv.Atoi(code)
	if err != nil {
		return err
	}

	newCode := HttpStatusCode(intCode)
	if !newCode.IsValid() {
		return errors.New("Incorrect HTTP Status Code")
	}

	resp.StatusCode = newCode
	return nil
}
