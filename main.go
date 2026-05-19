package main

import "github.com/yepakh/http/http"

func main() {
	// httpClient := http.InitHttpClient("example.com", 80)
	httpClient := http.InitHttpClient("httpbin.org", 80)

	httpClient.SendRequestAndPrintResponse(http.GET, "bytes/1000")
}
