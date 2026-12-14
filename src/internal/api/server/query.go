package server

import "github.com/gin-gonic/gin"

// otelgin records the query string on server spans (url.query), and a query
// string can carry users' search text. It has no option to leave it out, so
// hideQuery takes the query off the request before the span starts, and
// restoreQuery, registered right after otelgin, puts it back for the handlers.

const hiddenQueryKey = "hiddenQuery"

func hideQuery(c *gin.Context) {
	c.Set(hiddenQueryKey, c.Request.URL.RawQuery)
	c.Request.URL.RawQuery = ""
}

func restoreQuery(c *gin.Context) {
	c.Request.URL.RawQuery = c.GetString(hiddenQueryKey)
}
