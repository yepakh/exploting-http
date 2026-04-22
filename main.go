package main

import "github.com/yepakh/http/http"

func main() {
	httpListener := http.InitHttpListener("localhost", 80)
	httpClient := http.InitHttpClient("localhost", 80)

	reqChan, errChan, err := httpListener.Listen()
	if err != nil {
		return
	}

	httpClient.SendRequestAndPrintResponse(http.GET, "bytes/1000")
}
