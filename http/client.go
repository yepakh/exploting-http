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
	Protocol    string
	StatusCode  HttpStatusCode
	Headers     map[string]string
	bodyBuilder strings.Builder
}

const LineEnd string = "\r\n"
const BufferSize int = 4096

var LineEndBytes []byte = []byte{'\r', '\n'}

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
	resp, err := ReadHttpResponse1(conn)

	if err != nil {
		return err
	}

	fmt.Printf("Protocol: %v\n", resp.Protocol)
	fmt.Printf("Status Code: %v\n", resp.StatusCode)
	fmt.Printf("Headers: \n")
	for k, v := range resp.Headers {
		fmt.Printf("\t%v : %v\n", k, v)
	}
	fmt.Printf("Body: \n%v\n", resp.GetRequestBody())

	return nil
}

func ReadHttpResponse1(conn net.Conn) (*HttpResponse, error) {
	buf := make([]byte, BufferSize)
	leftOverData := make([]byte, 0)
	resp := HttpResponse{"", InternalError, make(map[string]string), strings.Builder{}}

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
			data, firstLineParsed = parseFirstLine(data, &resp)
			if !firstLineParsed {
				leftOverData = data
				continue
			}
		}

		if !headersParsed {
			data, headersParsed = parseHeaders(data, &resp)
			if !headersParsed {
				leftOverData = data
				continue
			}
		}

		isChunked := resp.Headers["Transfer-Encoding"] == "chunked"
		if isChunked {
			data, bodyParsed, err = parseChunkedBody(data, &resp)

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

		if contentLen, ok := resp.Headers["Content-Length"]; ok {
			data, bodyParsed, err = parseLengthBody(data, &resp, contentLen)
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

func parseLengthBody(buf []byte, resp *HttpResponse, contentLenStr string) (unprocessedBuf []byte, finishedParsing bool, err error) {
	contentLen, err := strconv.Atoi(contentLenStr)
	if err != nil {
		return nil, false, err
	}

	if contentLen == 0 {
		return buf, true, nil
	}

	if contentLen > len(buf) {
		return buf, false, nil
	}

	resp.bodyBuilder.Write(buf[:contentLen])
	return buf[contentLen:], true, nil
}

func parseChunkedBody(buf []byte, resp *HttpResponse) (unprocessedBuf []byte, finishedParsing bool, err error) {
	for len(buf) > 0 {
		i := bytes.Index(buf, []byte("\r\n"))
		// not found - need more data
		if i == -1 {
			return buf, false, nil
		}

		// if starts with new line char - trim and get more data
		if i == 0 {
			return buf[2:], false, nil
		}

		chLenLong, err := strconv.ParseInt(string(buf[:i]), 16, 32)
		if err != nil {
			return nil, false, err
		}
		chLen := int(chLenLong)

		// if 0 len chunk - all chunks were parsed
		if chLen == 0 {
			return buf[i+2:], true, nil
		}

		// if chunk is not completely in buffer - get more data
		if chLen+i+2 > len(buf) {
			return buf, false, nil
		}

		resp.bodyBuilder.Write(buf[i+2 : chLen+i+2])
		buf = buf[chLen+i+4:] //2 chars for \r\n and 2 extra for \r\n separator between chunks
	}

	return buf, true, nil
}

func parseHeaders(buf []byte, resp *HttpResponse) (unprocessedBuf []byte, finishedParsing bool) {
	i := bytes.Index(buf, []byte{'\r', '\n', '\r', '\n'})

	if i > 0 {
		lines := bytes.SplitSeq(buf[:i], LineEndBytes)
		for line := range lines {
			before, after, _ := bytes.Cut(line, []byte{':'})
			resp.Headers[strings.TrimSpace(string(before))] = strings.TrimSpace(string(after))
		}
		return buf[i+4:], true
	}

	lastNewLineInd := bytes.LastIndex(buf, LineEndBytes)
	if lastNewLineInd == -1 {
		return buf, false
	}

	lines := bytes.SplitSeq(buf[:lastNewLineInd], LineEndBytes)
	for line := range lines {
		before, after, _ := bytes.Cut(line, []byte{':'})
		resp.Headers[strings.TrimSpace(string(before))] = strings.TrimSpace(string(after))
	}
	return buf[lastNewLineInd+2:], false
}

func parseFirstLine(buf []byte, resp *HttpResponse) (unprocessedBuf []byte, finishedParsing bool) {
	i := bytes.Index(buf, LineEndBytes) // try to find an end of first line
	if i == -1 {
		// means we need more data
		return buf, false
	}

	subBufs := bytes.Split(buf[:i], []byte{' '})
	resp.Protocol = string(subBufs[0])
	resp.SetStatusCode(string(subBufs[1]))
	return buf[i+2:], true
}

func (resp *HttpResponse) GetRequestBody() string {
	return resp.bodyBuilder.String()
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
