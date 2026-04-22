package http

import (
	"bytes"
	"strconv"
	"strings"
)

var LineEndBytes []byte = []byte{'\r', '\n'}

const LineEnd string = "\r\n"
const BufferSize int = 4096

type HttpMethod string

const (
	GET    HttpMethod = "GET"
	POST   HttpMethod = "POST"
	PUT    HttpMethod = "PUT"
	DELETE HttpMethod = "DELETE"
	PATCH  HttpMethod = "PATCH"
)

type HttpMessageBase struct {
	protocol    string
	headers     map[string]string
	bodyBuilder strings.Builder
}

func (msg *HttpMessageBase) GetRequestBody() string {
	return msg.bodyBuilder.String()
}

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

func parseChunkedBody(buf []byte, msg *HttpMessageBase) (unprocessedBuf []byte, finishedParsing bool, err error) {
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

		msg.bodyBuilder.Write(buf[i+2 : chLen+i+2])
		buf = buf[chLen+i+4:] //2 chars for \r\n and 2 extra for \r\n separator between chunks
	}

	return buf, true, nil
}

func parseLengthBody(buf []byte, msg *HttpMessageBase, contentLenStr string) (unprocessedBuf []byte, finishedParsing bool, err error) {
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

	msg.bodyBuilder.Write(buf[:contentLen])
	return buf[contentLen:], true, nil
}

func parseHeaders(buf []byte, msg *HttpMessageBase) (unprocessedBuf []byte, finishedParsing bool) {
	i := bytes.Index(buf, []byte{'\r', '\n', '\r', '\n'})

	if i > 0 {
		lines := bytes.SplitSeq(buf[:i], LineEndBytes)
		for line := range lines {
			before, after, _ := bytes.Cut(line, []byte{':'})
			msg.headers[strings.TrimSpace(string(before))] = strings.TrimSpace(string(after))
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
		msg.headers[strings.TrimSpace(string(before))] = strings.TrimSpace(string(after))
	}
	return buf[lastNewLineInd+2:], false
}
