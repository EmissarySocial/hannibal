package streams

import "net/http"

// HTTPHeader returns the http.Header object associated with this document
func (document Document) HTTPHeader() http.Header {
	return document.httpHeader
}

// SetHTTPHeader sets the http.Header object associated with this document
func (document *Document) SetHTTPHeader(httpHeader http.Header) {

	// RULE: A nil Document has nowhere to keep the header
	if document == nil {
		return
	}

	document.httpHeader = httpHeader
}
