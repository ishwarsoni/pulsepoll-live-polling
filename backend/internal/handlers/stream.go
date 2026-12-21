package handlers

import (
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"pulsepoll/backend/internal/store"
)

// stream pushes live results to the browser using Server-Sent Events.
// The browser opens one long-lived HTTP connection; every vote publishes
// to Redis, and we forward that message down the connection immediately.
// SSE is a good fit here because updates only flow server -> client.
func (a *API) stream(c *gin.Context) {
	slug := c.Param("slug")

	ctx, cancel := requestCtx(c)
	poll, err := a.store.PollBySlug(ctx, slug)
	cancel()
	if errors.Is(err, store.ErrNotFound) {
		fail(c, http.StatusNotFound, "poll not found")
		return
	}
	if err != nil {
		fail(c, http.StatusInternalServerError, "could not load poll")
		return
	}

	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no") // stop proxies buffering the stream

	sub := a.store.Subscribe(c.Request.Context(), slug)
	defer sub.Close()
	messages := sub.Channel()

	// Send the current results straight away so the page is never blank.
	c.SSEvent("results", poll)
	c.Writer.Flush()

	heartbeat := time.NewTicker(25 * time.Second)
	defer heartbeat.Stop()

	for {
		select {
		case <-c.Request.Context().Done():
			return // browser closed the tab or navigated away
		case msg, ok := <-messages:
			if !ok {
				return
			}
			// msg.Payload is already JSON (the updated poll, or a
			// {"deleted":true} notice). Forward it as-is.
			fmt.Fprintf(c.Writer, "event: results\ndata: %s\n\n", msg.Payload)
			c.Writer.Flush()
		case <-heartbeat.C:
			// Comment lines keep proxies from closing an idle stream.
			fmt.Fprint(c.Writer, ": heartbeat\n\n")
			c.Writer.Flush()
		}
	}
}
